# Design: profiles

## Context

El por qué está en `proposal.md`, y el comportamiento en `specs/profiles/spec.md` y en los deltas de `config-layers`, `hooks`, `create-worktree`, `sessions` y `list-worktrees`. Lo que ya existe y moldea el diseño:

- **`config.Resolve`** recibe capas (`Layer{Source, Origin, Values}`) y las ordena por `precedence` (`default < user < repo < env`), no por el orden de los argumentos. Las tablas con nombre (`Key.Table`) ya existen, con `Required`, `Check` por clave y `TableRule` (`Whole`, `Check`) por tabla. Un campo desconocido de una entrada ya da la advertencia `unknown key "<table>.<entry>.<field>"`.
- **Los hooks del repo** son una clave `RepoApart`: `Resolve` los guarda validados en `Config.RepoHooks`, fuera de la precedencia, y `hookPlanner.commands` (`cli/hooks.go`) los suma después de los del usuario. Es exactamente la forma que necesitan los hooks de un perfil.
- **`cli/repo.go`** arma las capas en `loadConfigQuiet(repoRoot)`: defaults (con `agent.Presets()` y `launch.Presets(goos)`), usuario, repo y entorno. Todos los comandos pasan por ahí.
- **El registro** (`internal/session`) se lee de forma tolerante con `Store.Load(id)`, guarda las claves que no conoce y se escribe con `Store.Update`. `session.Born(s, now, agent)` arma el de un worktree nuevo.
- **`agent.Select`** y **`agent.PlanResume`** deciden el agente de `create` y de `resume`/`session run`; **`launch.Select`** y `selectLaunches` (`cli/launchcmd.go`) deciden los launchers de `--in` y `--editor`, con sus errores de uso. `planLaunches` hace el `Preflight` antes de crear nada.
- **`wt resume`** chequea la shell integration en `validateResume`, antes de leer nada, salvo con `--in`.

## Goals / Non-Goals

**Goals:**
- Que el perfil sea una capa más de `Resolve`, no un caso especial de cada comando: el comando elige qué perfil se aplica y `config` hace el resto.
- Decisión pura y testeable sin git ni filesystem: cuál es el perfil de una sesión, qué agente corre y qué launchers se abren a partir de perfil más flags.
- Que nada cambie sin `default_profile` ni `--profile`: ningún archivo nuevo, ninguna lectura que pueda fallar donde hoy no falla.

**Non-Goals:**
- Más claves en un perfil, herencia entre perfiles, perfiles del repo, `doctor` (ver `proposal.md`).

## Decisions

### D1. Paquete `internal/profile`

```go
const Table = "profiles"

type Profile struct {
    Name     string
    Agent    string              // "" si no lo declara
    Terminal string
    Editor   string
    Hooks    map[string][]string // por clave de evento, hooks.<event>
}

func FromConfig(cfg *config.Config) map[string]Profile
func Select(ps map[string]Profile, name string) (Profile, error) // *UsageError: exit 2, hint con los perfiles ordenados

// OfSession es el perfil de una sesión: el del registro si existe; ninguno,
// con un aviso, si el registro nombra uno que no existe; si no, el de
// default_profile. recorded es "" sin registro o con un registro ilegible.
func OfSession(ps map[string]Profile, recorded, def string) (p *Profile, warning string)

// Launches decide los launchers de create y resume: los flags pisan al
// perfil, --no-launch lo apaga, y -x o --cd (solo create) apagan su terminal.
type LaunchFlags struct {
    In, Editor       string
    NoLaunch, Stay   bool // Stay: -x o --cd en create
}
type Choice struct{ Name, Field string } // Field: "" si vino de un flag, "profiles.<p>.terminal" si del perfil
func Launches(p *Profile, f LaunchFlags) (editor, terminal Choice)

// Agent decide si create corre el agente del perfil: solo si lo declara y
// no hay --agent, -x, --no-agent ni --json.
func StartsAgent(p *Profile, agentFlag, exec, noAgent, json bool) bool
```

`profile` depende de `config`; no de `agent`, `launch` ni `session`. El CLI cruza los nombres con `agent.FromConfig` y `launch.FromConfig`, y convierte un error de uso de `launch.Select` o `agent.Select` sobre un nombre que vino del perfil (`Choice.Field != ""`) en exit 1 con el campo, el archivo y el hint `--no-launch` (o la lista de agentes). Así el mismo `Select` sirve para los dos orígenes, y solo cambia cómo se reporta.

Alternativa descartada: meter la decisión en `internal/launch` y `internal/agent`. Cada uno tendría que conocer los perfiles, y `doctor` va a querer cruzar las tres tablas desde un solo lugar.

### D2. La capa de perfil en `config`

- `SourceProfile Source = "profile"`, entre `SourceRepo` y `SourceEnv` en `precedence`.
- `(*Config).ProfileLayer(name string) Layer` arma la capa a partir de una config ya resuelta: `Values` con `agent` (solo si el perfil lo declara **y** es un agente definido) y `hooks.<event>` por cada evento del perfil; `Origin` es `<archivo del usuario> [profiles.<name>]`, así los mensajes nombran el archivo y el perfil.
- En `Resolve`, una capa `SourceProfile` trata las claves `RepoApart` como la del repo, pero en `Config.ProfileHooks`; el resto de sus claves entra a la precedencia como cualquier capa. `Config.Profile` guarda el nombre, para `wt config list`.
- El CLI resuelve dos veces cuando hay perfil: la primera, sin perfil, para leer `profiles` y `default_profile`; la segunda, con la capa del perfil. Los archivos se leen y se parsean una sola vez: `Config` guarda las capas que resolvió, y `(*Config).WithProfile(name)` las vuelve a combinar con `(*Config).ProfileLayer(name)` al final, sin sus advertencias, que ya se imprimieron con la primera. Al implementarlo quedó así, como métodos de `Config`, en vez de partir `loadConfigQuiet` en `loadLayers` y `resolve`: ningún comando tiene que cargar la config de otra forma.

Por qué el `agent` del perfil se deja afuera si no existe: la clave `agent` tiene un `Check` que hace fallar la carga. Si la capa lo llevara, un perfil con un agente mal escrito trabaría `wt cd` y `wt remove`, y la spec dice que falla solo al usarse. El que lo usa (D6) ve que el perfil declara un agente que no está en la config y da el exit 1 con el campo.

Alternativa descartada: que `Resolve` sepa de sesiones y elija el perfil. `config` no lee registros, y `wt config get --profile` necesita elegirlo a mano.

Alternativa descartada: no hacer del perfil una capa y que cada comando lea `profiles.<p>.agent`. `wt config list` no podría mostrar la fuente `profile`, y la precedencia con `WT_AGENT` quedaría repartida por el código.

### D3. La tabla `profiles`

Cuatro `Key` con `Table: "profiles"`, todas `NoEnv`, fuera de `.wt.toml` y sin `Required`: `agent`, `terminal` y `editor` (string, `""`, `validateString`, `validateEntryName` si no es vacío) y `hooks` (tipo `"hook table"`, `{}`). Sin presets, así que no suma nada a la capa de defaults.

`hooks` es un tipo nuevo de valor: un `map[string][]string` por evento. Su `Validate` valida cada evento con el `validateCommands(e)` que ya usan los `[hooks]`. Para que un evento desconocido sea una advertencia y no un error, `Key` suma un campo opcional:

```go
// Unknown, en un campo cuyo valor es una tabla, devuelve las claves que
// el campo no conoce; Resolve las descarta y avisa <key>.<clave>.
Unknown func(v any) []string
```

`config get` imprime `<evento>=<comando>` por línea en el orden de `hook.Events`; `config list`, la tabla inline en ese orden; `--json`, un objeto de arrays. Es el formato de "Table values" extendido a listas.

`default_profile`: string, `""`, `InRepo: false`, con `FromEnv` nulo (string tal cual) y `Check: checkEntry("profiles", "profile")`, como `agent`.

`terminal` y `editor` en la raíz siguen siendo claves desconocidas; `Resolve` le suma al texto de esa advertencia `"; it belongs in a profile: [profiles.<name>]"` cuando el nombre es uno de los dos. Es una tabla de dos entradas en `config`, no un mecanismo general.

### D4. El registro

`session.State` suma `Profile string`, que `Decode` lee de `profile` (string, o error "profile is not a string") y la escritura pone solo si no es vacío. `session.Born(s, now, agent, profile string)` lo recibe. `wt resume --profile` lo escribe en el mismo `Update` que `last_used` y `--agent` (`touch` pasa a recibir un `recordChange` con agente y perfil opcionales, en vez de `setAgent, agent`).

### D5. Qué perfil se aplica en cada comando

Un helper en `cli`:

```go
// sessionConfig es cfg con la capa del perfil de la sesión del worktree w:
// lee el registro (tolerante), elige con profile.OfSession, avisa si hace
// falta y vuelve a resolver. Sin perfil, devuelve cfg tal cual.
func (a *app) sessionConfig(ctx context.Context, cfg *config.Config, store session.Store, w worktree.Worktree) (*config.Config, *profile.Profile, error)
```

| Comando | Cuándo |
|---|---|
| `create` | después de leer la config, con `--profile` o `default_profile`, antes de elegir agente y launchers |
| `cd` | después de resolver el destino, antes de `prepareCD` |
| `resume` | después de `readSession`, antes de `PlanResume`; con `--profile`, el de la flag |
| `session show`, `session run` | después de resolver el target |
| `remove`, `merge`, `step` | antes de armar el `hookPlanner` |
| `list` | no re-resuelve: `profile.OfSession` y `profile.SessionAgent` (D6) por worktree, puros |
| `config list`, `config get` | solo con `--profile` |

El registro de `cd` ya se leía después de la directiva (`touchCD`); ahora se lee una vez antes, y la advertencia de registro ilegible se da una sola vez. Un registro ilegible cuenta como "sin perfil guardado" (sigue a `default_profile`) en todos, salvo en `resume` y `session show`, que ya fallan con exit 1.

Sin `default_profile` ni perfil guardado, `sessionConfig` no lee nada más que el registro que el comando ya leía o que se lee barato, y devuelve la misma config: ningún comando cambia de comportamiento.

### D6. El agente

- **`create`**: con `profile.StartsAgent`, se elige como `--agent` pelado (`agent.Select(…, bare=true, configString(cfg, "agent"))`) sobre la config con la capa. Si el perfil declara un agente que no está definido, exit 1 con `profiles.<p>.agent` antes del fetch. `plan.Agent` se graba en el registro solo si vino de `--agent` (`createPlan.recordAgent`).
- **`resume` y `session run`**: `agent.PlanResume` suma un parámetro `profileAgent string`, que se usa cuando el registro no nombra agente. Si no está definido, el mismo error con el campo del perfil.
- **El agente efectivo en documentos y brief**: `profile.SessionAgent(recorded string, p *Profile, envAgent string) string`: el guardado; si no hay, el del perfil, salvo que `WT_AGENT` lo pise (la precedencia de la capa, sin re-resolver por worktree en `list`).
- **`--no-agent` en `create`**: un bool más en `createFlags`, con sus errores de uso en `validate`.

### D7. Terminal y editor

`selectLaunches(cfg, launchFlags)` pasa a `selectLaunches(cfg, p *profile.Profile, f launchFlags, stay bool)`: llama a `profile.Launches` y después a `launch.Select` por cada `Choice`, con el error de uso (flag) o de config (perfil) según `Field`. El resto (`planLaunches`, `Preflight`, `runLaunches`, las líneas `launched` y `would launch`) no cambia: el perfil solo cambia qué nombres llegan.

`createPlan.CD` usa `terminal(steps)` en vez de `f.in != ""` para no mover la shell, y `plan.Exec` del agente queda vacío cuando hay terminal, venga del flag o del perfil.

**Shell integration en `resume`**: `validateResume` sigue chequeando antes de leer nada cuando no hay `--in` y ningún perfil de la config del usuario declara `terminal` (o hay `--no-launch`): ahí ya se sabe que la sesión va a quedar acá, y el picker no se abre para fallar después. Si algún perfil declara `terminal`, el chequeo se muda a después de `sessionConfig` y antes de `prepareCD`, con el mismo mensaje.

### D8. Hooks

`hookPlanner.commands(e)` suma `p.cfg.ProfileHooks[e.Key()]` después de los del repo. `check` (la aprobación) solo mira `RepoHooks`, así que no cambia. Los `previewHook` de `--dry-run` ya imprimen los comandos de `commands`, así que muestran los del perfil sin código nuevo.

### D9. `wt config --profile`

`configListCommand` y `configGetCommand` suman `--profile <p>` con `completeProfiles`; con el flag, `loadConfig` resuelve con `ProfileLayer`. La columna de fuente ya imprime `Value.Source`, así que `profile` aparece solo; `wt.config.list.v1` y `wt.config.get.v1` aceptan el valor nuevo sin cambiar de versión.

### D10. Completions y help

`completeProfiles` para `--profile` de `create`, `resume`, `config list` y `config get`, con `loadConfigQuiet("")` (los perfiles son del usuario). Help: `wt create --help` y `wt resume --help` (perfiles, `--profile`, `--no-launch`, `--no-agent`), `wt config --help` (`[profiles.<name>]`, `default_profile` y la capa), y los flags de `wt config list` y `get`.

### D11. Docs

`README.md`: una sección "Profiles" después de "Open a session elsewhere", con el ejemplo de `bugfix`. `docs/design/product.md`: §4 (las filas de `create`, `resume` y `config`), §5 (el ejemplo con `[profiles.bugfix.hooks]` y la precedencia) y la fila de `profiles` en §7 con las diferencias de `proposal.md`. `CHANGELOG.md`, bajo `[Unreleased]`.

## Decisión pura y efecto

| Puro (tests de tabla, sin git ni filesystem) | Efecto (tests in-process con repos reales) |
|---|---|
| `profile.OfSession`, `Select`, `Launches`, `StartsAgent`, `SessionAgent` | leer el registro y re-resolver (`sessionConfig`) |
| `config.ProfileLayer`, `Resolve` con `SourceProfile`, la tabla `profiles`, `Unknown` | escribir `profile` en el registro (`create`, `resume`) |
| `agent.PlanResume` con el agente del perfil | correr agente, launchers y hooks, que ya existen |

## Diferencias por OS

Ninguna nueva. Lo único que depende del OS es qué launchers existen (D7 los cruza con `launch.FromConfig`, que ya los arma por `GOOS`), y los tests de "Preset of another operating system in a profile" inyectan `GOOS` como los de `launchers`.

## Risks / Trade-offs

- **[Cada comando sobre una sesión lee el registro antes]** → Es un archivo chico que `cd`, `remove` y `merge` ya leían más tarde; se lee una vez y se reusa. Sin `default_profile` ni perfil guardado no se re-resuelve nada.
- **[Cambiar `default_profile` cambia el perfil de todas las sesiones que no guardaron uno, viejas incluidas]** → Es lo que pide 0003, y lo dice el help de `default_profile`. Quien quiera fijarlo usa `--profile` (o `wt resume --profile`).
- **[El agente del perfil no se guarda, así que borrar el perfil deja a la sesión sin agente]** → `wt resume` avisa que el perfil no existe y no corre agente; `--agent` se lo da y lo guarda.
- **[Un perfil con `terminal` hace que `wt resume` chequee la shell integration más tarde]** → Solo cuando algún perfil declara `terminal`; el chequeo sigue siendo antes de cualquier hook.
- **[Un perfil con `agent` cambia qué hace `wt create` sin flags]** → Solo con `--profile` o `default_profile`, que el usuario escribió; `--no-agent` y `-x` lo apagan.
- **[Dos resoluciones por comando]** → `Resolve` es lineal en las claves y no lee archivos; los TOML se parsean una vez.

## Migration Plan

Nada que migrar: los registros sin `profile` siguen a `default_profile`, que por defecto está vacío. Revertir el change deja registros con una clave `profile` que la versión anterior conserva sin leer.
