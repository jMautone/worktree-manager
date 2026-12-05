# Design: agents

## Context

El por qué está en `proposal.md`, y el comportamiento en `specs/agents/spec.md`, `specs/config-layers/spec.md` y `specs/create-worktree/spec.md`. Lo que ya existe y moldea el diseño:

- **`config.Registry`** (`internal/config/keys.go`) es una lista fija de `Key` con `Name`, `Type`, `Default`, `InRepo`, `Validate`, `FromEnv`, `NoEnv` y `RepoApart`. `Resolve` (`resolve.go`) aplana las tablas cuyo nombre el registro usa como prefijo (`[hooks]` → `hooks.post-create`) en `flattenTables`, y busca cada clave con `Lookup` por nombre exacto. No hay forma de declarar "cualquier `<nombre>` bajo `agents`".
- **`Config.Values`** está en el orden del registro, y `wt config list|get` (`internal/cli/configcmd.go`) recorren esa lista. `displayValue` sabe de strings, booleanos, enteros y `[]string`.
- **`-x`** (`internal/cli/create.go`) es un flag string con nombre interno `-x`. Corre con `process.Run(dir, cmdline, env, …)` (`internal/process/process.go`), que arma `sh -c <línea>` o `cmd.exe /d /s /c "<línea>"` (`Command`) y maneja Ctrl-C y el exit code. `shell.ChildEnviron` saca `WT_DIRECTIVE_CD_FILE` y `WT_PREVIOUS_DIR`.
- **`process.Line(goos, words)`** (`line.go`) ya cita un argv para `sh` (comillas simples) o para `cmd.exe` (runtime de C más los operadores escapados). Lo usa `wt each`. Con **una sola palabra** devuelve la palabra tal cual, para que `wt each 'a && b'` la lea el intérprete.
- **Las variables de los hooks de `create`** (`hook.TemplateVars(hook.PostCreate)`) y sus valores (`worktree.HookVars`, que `planCreate` ya arma para `pre-create` y `post-create`) ya existen: `{repo}`, `{repo_parent}`, `{repo_path}`, `{name}`, `{branch}`, `{path}`, `{base}` y `{var.<k>}`.
- **pflag** admite un valor opcional con `NoOptDefVal`: `--agent` sin valor toma el valor por defecto, y `--agent=x`/`-ax` toman `x`. `--agent x` deja `x` como argumento posicional.

## Goals / Non-Goals

**Goals:**
- Un solo lugar que define qué es un agente y cómo corre, para que `create` hoy y `resume`, `session run` y `launchers` después lo llamen igual.
- Un tipo de clave "tabla con nombre" en `config` que sirva sin cambios para `launchers` y `profiles`.
- Que el agente corra exactamente con la semántica de `-x` (intérprete, exit code, Ctrl-C, entorno), sin reimplementarla.
- Decisión pura y testeable sin git ni filesystem: elegir el agente, validar su definición y armar su línea.

**Non-Goals:**
- Guardar el agente en el registro de sesión (`sessions`).
- Leer `resume` (`sessions` lo usa; acá solo se valida y se muestra).
- Verificar que el programa del agente existe antes de correrlo (`doctor`).

## Decisions

### D1. Tablas con nombre en `config.Registry`

`Key` suma un campo `Table string`. Una clave con `Table: "agents"` y `Name: "command"` es un **campo** de una tabla con nombre: el registro la declara una vez y vale para cada entrada. Los tres campos de `agents` se declaran así, con `NoEnv: true` e `InRepo: false`. `Registry.Lookup(name)` sigue buscando las claves simples por nombre exacto, y una función nueva `Registry.Field(table, field)` busca los campos.

Los presets entran como un `Layer` con `Source: SourceDefault` que arma `agent.Presets()` (`{"agents": {"claude": {"command": […], "resume": […]}, …}}`) y que `loadConfig` pasa a `Resolve` antes de la capa del usuario. Así "un preset es un valor por defecto" sale gratis: los campos que el usuario no declara conservan el valor y la fuente `default` del preset.

`Resolve` cambia en tres lugares:

1. `flattenTables` reconoce las tablas con nombre: `agents` tiene que ser una tabla de tablas (si no, error con la clave y el archivo), cada nombre tiene que cumplir la regla de nombres (error), y cada campo se aplana a `agents.<nombre>.<campo>`. Un campo que el registro no declara queda como clave desconocida (`agents.<nombre>.prompt`, warning).
2. En la capa del repo, una tabla con nombre entera es una clave que el repo no puede poner: un solo warning con `agents` y el archivo, sin aplanarla.
3. Después de todas las capas, las entradas se completan: a cada entrada que apareció en alguna capa le faltan los campos que nadie puso, que toman su `Default` (`resume = []`, `env = {}`). Una entrada sin `command` es un error (`agents.<nombre>.command`), salvo que venga de un preset, que siempre lo trae.

`Config.Values` queda en el orden de la spec: las claves simples en el orden del registro, y después cada entrada de cada tabla ordenada por nombre, con sus campos en el orden del registro. `Config.Entries(table) []string` devuelve los nombres ordenados, para las completions y los hints.

**La clave `agent`** es una clave simple (`string`, `""`, `InRepo: false`, con `WT_AGENT`). Que nombre un agente definido es una validación **entre claves**, así que no entra en `Key.Validate`: `Resolve` corre, al final, una lista de chequeos de registro (`Registry.Checks`, funciones `func(*Config) error`), y `agents` registra uno que falla con la clave, el valor y su origen.

Alternativas descartadas:
- Una `Key` por agente generada al cargar: el registro dejaría de ser estático y `wt config get agents.x.command` necesitaría leer los archivos para saber si la clave existe, que ya hace igual, pero mezclando registro y valores.
- Decodificar `[agents]` aparte, fuera de `Resolve`: perdería las fuentes, los warnings del repo y el formato de los errores que `config` ya da a todas las claves.
- Presets como `Default` de cada `Key`: no hay una `Key` por agente; una capa default lo expresa sin casos especiales.

### D2. Valores "tabla de strings"

`env` se valida con `validateStringTable`: acepta `map[string]any` con valores `string`, claves no vacías y sin `=`, y devuelve `map[string]string`. `displayValue` lo muestra como tabla inline de TOML con las claves ordenadas (`{ A = "1", B = "2" }`, `{}`), y `wt config get` como `CLAVE=valor` por línea. En JSON, un `map[string]string` ya sale como objeto; vacío, `{}`.

### D3. `internal/agent`: definición, elección y línea, sin efectos

```go
type Agent struct {
    Name    string
    Command []string // plantillas, como se escribieron
    Resume  []string
    Env     map[string]string
}

func Presets() map[string]any            // la capa default de D1
func ValidName(name string) error         // ^[a-z][a-z0-9-]*$
func FromConfig(cfg *config.Config) map[string]Agent
func Select(agents map[string]Agent, flag string, bare bool, def string) (Agent, error)
func (a Agent) Argv(argv []string, values map[string]string) ([]string, error)
func Environ(base []string, env map[string]string, goos string) []string
```

- `Select` devuelve un `*UsageError` (exit 2) para un nombre desconocido (con los nombres ordenados en el hint) y para `--agent` sin nombre con `agent` vacío.
- `Argv` renderiza cada elemento con las variables de `hook.TemplateVars(hook.PostCreate)`. No falla con una config ya validada, pero devuelve el error en vez de confiar en el que llama, como `hook.Plan`.
- `Environ` suma `env` sobre `base`, reemplazando la variable del mismo nombre; con `goos == "windows"`, el nombre se compara sin mayúsculas, como hace Windows.

El efecto es uno solo y ya existe: `process.Run(dir, process.ArgvLine(goos, argv), env, stdin, stdout, stderr)`.

### D4. Una línea que cita siempre: `process.ArgvLine`

`process.Line` deja una palabra sola sin citar, a propósito, para `wt each`. Para un agente eso es un error: `command = ["/Applications/My Tool/agent"]` se partiría en el espacio. `ArgvLine(goos, words)` cita **cada** palabra con las mismas reglas de `Line` (`shQuote`, `msvcrtQuote` y `cmdEscape`); en la práctica `["claude"]` queda `claude` igual, porque `shQuote` y `msvcrtQuote` no citan una palabra sin caracteres especiales. `Line` pasa a llamar a `ArgvLine` cuando hay más de una palabra, así las dos comparten una sola implementación.

Pasar por `sh -c`/`cmd.exe` en vez de `exec` directo es lo que da, sin código nuevo, la misma semántica que `-x`: el exit code 127/9009 de un programa que no existe, las señales, Ctrl-C, y en Windows la búsqueda de `claude.cmd` por `PATHEXT` que hace `cmd.exe`. `exec.Command("claude")` en Windows también encuentra `.cmd` con `LookPath`, pero lo corre con reglas de comillas distintas y rechaza argumentos con ciertos caracteres (la mitigación de BatBadBut de Go); `cmd.exe` con la línea ya escapada es lo que `wt each` usa y prueba hoy.

| | macOS y Linux | Windows |
|---|---|---|
| `["claude", "--model", "opus 4"]` | `/bin/sh -c "claude --model 'opus 4'"` | `cmd.exe /d /s /c "claude --model \"opus 4\""` |
| Programa que no existe | `sh` sale con 127 | `cmd.exe` sale con 9009 |
| `claude.cmd` de npm | n/a | lo encuentra `cmd.exe` por `PATHEXT` |

Alternativa descartada: `exec` directo del argv. Duplica el manejo de Ctrl-C y del exit code de `process.Run`, y en Windows cambia cómo se citan los argumentos de un `.cmd`.

### D5. `--agent` en `wt create`

`createFlags` suma `agent string` y `agentSet bool`. El flag se registra con `fs.StringVarP(&f.agent, "agent", "a", "", …)` y `fs.Lookup("agent").NoOptDefVal = agentDefault`, una constante que no puede ser un nombre válido (`"\x00default"`), para distinguir `--agent` de `--agent=x`.

En `validate`, antes de leer config: `--agent` con `-x` o con `--json` es exit 2. El error de "dos argumentos" de `exactArgs("name")` se intercepta en `create` solo cuando `--agent` vino sin valor: si el segundo argumento es una palabra que cumple `ValidName`, el hint dice `--agent=<palabra>`. En `planCreate`, ya con la config: `agent.Select` (exit 2 antes de hacer fetch). El `CreatePlan` suma `Agent *agent.Agent`, y `previewCreate` imprime `would run <ArgvLine(…)>` en el lugar de `would run <cmd>`.

`create` corre el agente donde hoy corre `-x`, con el mismo camino: `runCommand(plan.Path, line, agent.Environ(shell.ChildEnviron(…), a.Env, goos), …)`, y el mismo `exitStatus`. Un `Error` de exit 1 si `process.Run` no pudo arrancar el intérprete, nombrando al agente.

Las completions de `--agent` (`RegisterFlagCompletionFunc`) cargan la config con `loadConfigQuiet` y devuelven `Config.Entries("agents")`; ante cualquier error, nada.

Alternativas descartadas:
- `--agent <nombre>` obligatorio y sin forma corta para el agente por defecto: contradice [`0003`](../../../docs/decisions/0003-orquestacion-de-sesiones.md) §3, y `wt create feat -a` es el uso de todos los días.
- `-x` sin argumento como agente por defecto: rompe `wt create feat -x claude`, que hoy funciona (ver "Diferencias con el desglose" en `proposal.md`).
- Aceptar `--agent codex` tomando el segundo argumento: depende del orden (`wt create --agent codex feat` crearía `codex`).

### D6. Presets

| Agente | `command` | `resume` |
|---|---|---|
| `claude` | `["claude"]` | `["claude", "--continue"]` |
| `codex` | `["codex"]` | `["codex", "resume", "--last"]` |
| `gemini` | `["gemini"]` | `["gemini", "--resume"]` |
| `opencode` | `["opencode"]` | `["opencode", "--continue"]` |
| `copilot` | `["copilot"]` | `["copilot", "--continue"]` |

Son los cinco de `wt agent install` (M6). Los `resume` se verifican contra la documentación de cada CLI en la tarea 1.3; si alguno no tiene forma de retomar la última conversación, su `resume` queda `[]` y la spec se ajusta. Viven en `internal/agent/presets.go` como datos, y sumar uno es un PR de datos.

### D7. Docs

- `wt create --help`: `--agent`, la forma `--agent=<nombre>` y que corre como `-x`.
- `wt config --help`: una sección "Agents" con `[agents.<nombre>]`, sus tres campos, los presets, cómo se pisan y `agent`.
- `README.md`: `wt create feat -a` en el ejemplo de agentes y la tabla `[agents.*]` en la sección de config.
- `docs/design/product.md`: §4 (la fila de `wt create` con `--agent`, y `--profile`/`--in` que siguen llegando después), §5 (el ejemplo sin `detect`) y la fila de `agents` en §7.

## Risks / Trade-offs

- **`--agent codex` es un error, no un atajo** → el hint con `--agent=codex` lo resuelve en el primer intento, y `-a` solo, que es lo común, no tiene la trampa.
- **Un preset con un `resume` equivocado** → se verifica en la tarea 1.3, se pisa con dos líneas de config, y nadie lo lee hasta `sessions`.
- **`wt config list` suma quince filas de presets** → es lo que "valor por defecto" significa en esta tabla; un filtro (`wt config list agents`) se puede sumar si molesta.
- **Una clave `agent` mal escrita rompe todos los comandos** → es la regla de cualquier valor inválido en `config-layers` ("un archivo roto se arregla, no se tapa"), y el mensaje dice qué clave, qué valor y dónde.
- **Windows: `cmd.exe` interpreta `%VAR%` dentro de un argumento** aun entre comillas → `cmdEscape` no puede escaparlo; es la misma limitación que `wt each` y queda en el help. Un `%` literal en un argumento de agente es raro.
