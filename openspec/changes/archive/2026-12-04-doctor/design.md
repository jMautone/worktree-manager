# Design: doctor

## Context

El por qué está en `proposal.md`, y el comportamiento en `specs/doctor/spec.md` y en los deltas de `agents`, `config-layers` y `cli-contract`. Lo que ya existe y moldea el diseño:

- **`loadConfigQuiet(repoRoot)`** (`cli/repo.go`) arma las capas (defaults con `agent.Presets()` y `launch.Presets(goos)`, usuario, repo, entorno) y llama a `config.Resolve`, que devuelve el primer error de validación y las advertencias en `Config.Warnings`. `loadConfig` las imprime; `doctor` las necesita como datos.
- **Las capas** (`config.Layer{Source, Origin, Values}`) dicen de qué archivo salió cada valor, y `Config.Get(key)` devuelve `Value.Source`. Saber si una entrada `[agents.x]` "aparece en el archivo del usuario" es mirar si alguno de sus campos tiene `Source == SourceUser`.
- **`agent.FromConfig`**, **`launch.FromConfig`** y **`profile.FromConfig`** devuelven las tres tablas como datos. `launch.Available(preset, goos)` dice si un preset existe en un OS, y `(Launcher).Terminal()`/`Editor()` de qué tipo es.
- **`(*app).lookPath`** (`cli/launchcmd.go`) busca un programa como lo hace un launch: ruta a un archivo existente o nombre en el `PATH`, con `PATHEXT` en Windows. Es la regla que la spec pide para agentes y launchers.
- **`git.Versions`** y `git.ParseVersion` (`git/state.go`) ya leen `git version`; `GitVersion.AtLeast` compara.
- **`shell.Active(getenv)`** dice si la corrida pasó por la función.
- **`loadRepoHooks`** (`cli/hookcmd.go`) lee `.wt.toml` y `approvals.toml`, y `hook.Entries` cruza los comandos con la aprobación.
- **El registro**: `session.Store.IDs()`, `Store.Load(id)` (con `*session.UnreadableError`) y `git.AdminIDs(common)`; `archiveOrphans` (`cli/state_record.go`) ya define "huérfano" como un id del store que git no conoce. `worktree.Prunable` da los worktrees que `wt prune` olvidaría.
- **`cli/table.go`** (`renderTable`) alinea columnas con ancho de terminal y color; `a.writeJSON` escribe un documento.

## Goals / Non-Goals

**Goals:**
- Que cada chequeo sea una decisión pura sobre datos ya leídos (un `Facts` armado en el borde), testeable con tests de tabla sin git, sin filesystem y sin `PATH`.
- Que `doctor` no tenga un camino propio para leer la config, los registros o los hooks: reusa los de los otros comandos y solo cambia qué hace con un error.
- Un reporte que el próximo change (`aliases-plugins`) extiende sumando una sección, sin tocar las demás.

**Non-Goals:**
- `--fix`, `--all-repos`, chequear comandos de hooks, aliases (ver `proposal.md`).

## Decisions

### D1. Paquete `internal/doctor`

```go
type Status string // "ok", "warning", "error", "skipped"

type Check struct {
    Section, Subject, Status, Message string
    Hints []string
}

type Report struct {
    Repo   string  // ruta del worktree principal, para el título de "repository"
    Checks []Check // en el orden del reporte
}

func (r Report) Counts() (errors, warnings int)
```

Una función pura por sección, cada una con lo que necesita ya leído:

```go
func Git(found bool, version string) []Check
func Shell(active bool, goos, shellVar string) []Check
func Config(userFile string, userExists bool, repoFile string, err error, warnings []string) []Check
func Roots(roots []RootFact) []Check            // RootFact{Written, Expanded, Problem}
func Agents(in []AgentFact) []Check             // AgentFact{Agent, Programs []Program, Detect *DetectResult}
func Launchers(in []LauncherFact, goos string) []Check
func Profiles(ps []profile.Profile, def string, agents map[string]agent.Agent, ls map[string]launch.Launcher, goos string) []Check
func Repository(r RepoFact) []Check
```

`Program{Name, Path string; Template, Found bool}` es un programa buscado (o no buscable). `doctor` depende de `config`, `agent`, `launch`, `profile` y `hook`; no de `cli`, `git` ni `session`, cuyos datos le llegan como hechos.

Qué está "en uso" también es puro:

```go
// AgentsInUse: el de agent, los de los perfiles, los que tienen un campo
// con fuente user, y los recorded; solo los definidos, en orden alfabético.
func AgentsInUse(cfg *config.Config, ps []profile.Profile, recorded []string) []string
func LaunchersInUse(cfg *config.Config, ps []profile.Profile) []string
```

Alternativa descartada: que cada paquete (`agent`, `launch`, `profile`) tenga su `Check()`. El cruce entre tablas (un perfil nombra un launcher que es un editor) no es de ninguno, y el reporte tiene que salir en un orden fijo.

### D2. El borde: `cli/doctor.go`

`(*app).doctorCommand()` junta los hechos en orden y llama a las funciones de D1:

1. **git**: `git version` por `a.git`; `git.ErrNotInstalled` es "no encontrado". La versión se parsea con `git.ParseVersion`; la comparación con 2.36 y 2.38 queda en `doctor.Git`.
2. **shell**: `shell.Active(a.env.Getenv)` y `SHELL`.
3. **config**: `loadRepository` opcional (sin git o fuera de un repo, sin capa de repo), y después `loadConfigQuiet(repo.root())`. Su error no corta: va a `doctor.Config` y las secciones siguientes no se arman. Las advertencias se pasan como datos y no se imprimen.
4. **repos_root**: `workspace.Roots(raw, goos, home)`, que ya expande `~` y avisa cuando falta el home, más un `os.Stat` por raíz expandida. `doctor` no recorre las raíces.
5. **agentes**: `AgentsInUse`, y por cada uno `lookPath` de los programas (D4) y, si corresponde, el `detect` (D3).
6. **launchers**: `LaunchersInUse`, `lookPath` de `command[0]` o de `wt-launch-<x>`, y `launch.Installed` para los presets (D5).
7. **perfiles**: `profile.FromConfig`, sin efectos.
8. **repositorio**: si hay repo y git: `loadRepoHooks` sin cortar en error, `worktree.Prunable`, y el store (`IDs`, `AdminIDs`, `Load` por worktree) para huérfanos, ilegibles y el `agent`/`profile` guardado. Los agentes guardados se leen antes del paso 5, porque cuentan como "en uso".

`--json` escribe el documento con `a.writeJSON`; si no, `doctor.Render(w, report, color)` (D6). Después, si hay errores, devuelve `&Error{Code: ExitError, Msg: "1 error found", Reported: true}`. `cli.Error` suma el campo `Reported`: el reporte ya está en stdout, así que con `--json` `Run` no escribe el `wt.error.v1` (stderr queda vacío) y sin `--json` imprime `wt: <msg>` como siempre. `wt each` no lo necesita: su error sin `--json` ya se imprime así, y con `--json` no tiene documento propio.

### D3. `detect`

- **Config**: `agents.<name>.detect`, `Table: "agents"`, tipo lista de argumentos, `NoEnv`, fuera de `.wt.toml`, default `[]`, con un `Validate` que rechaza elementos vacíos o de solo espacios y **no** parsea plantillas (a diferencia de `command` y `resume`). `agent.Agent` suma `Detect []string`, y `agent.presets` suma `detect` a los cinco: `[]string{name, "--version"}`.
- **Correrlo**: una función nueva en `internal/process`:

  ```go
  // Probe corre argv (sin intérprete) en dir con env y stdin vacío,
  // captura stdout y stderr, y lo corta al vencer timeout.
  func Probe(ctx context.Context, dir string, argv, env []string, timeout time.Duration) (code int, stdout, stderr []byte, err error)
  ```

  Con `exec.CommandContext` y `Cmd.WaitDelay` (para que un nieto que hereda los pipes no deje colgado el `Wait`). Al vencer, `context.DeadlineExceeded` es el "no terminó en 10 segundos". En unix, `Cancel` manda `SIGKILL` al grupo de procesos (`Setpgid`), así un `node` que lanzó el wrapper también muere; en Windows, `TerminateProcess` del proceso (Go no tiene grupos ahí; `WaitDelay` cubre los pipes). La salida se limita a 64 KiB por stream.
- **Entorno**: `agent.Environ(a.env.Environ, ag.Env, goos)`, igual que al correr el agente; `a.env.Environ` ya viene sin las variables del protocolo de la shell.
- **Paralelismo**: un `errgroup`-like con `sync.WaitGroup` y un slice indexado; a lo sumo `stateReads()` a la vez (el mismo límite que `list`). El orden del reporte es el de `AgentsInUse`.
- **Ctrl-C**: `doctor` corre los probes con el `ctx` del comando, que se cancela con la interrupción; el comando sale con 130 como cualquier otro.

Por qué sin plantillas: `doctor` no tiene worktree, así que `{path}` o `{branch}` no tienen valor. Un `detect` que los necesite no tiene sentido; uno que use `{` literal (un `sh -c 'echo {x}'`) se respeta tal cual.

Alternativa descartada: `detect` como línea de shell (string) como los hooks. Un argv es lo que ya usan `command` y `resume`, y no depende de `sh` o `cmd.exe`.

### D4. Buscar programas

`doctor.Program` se arma en el borde: si el elemento tiene una expresión de plantilla (`template.ParseVars` devuelve variables), `Template: true` y no se busca; si no, `a.lookPath(elem)`. El primer elemento de `resume` se busca solo si `resume` no está vacío y su primer elemento es distinto del de `command`. Si falta un programa, el `detect` no corre.

### D5. ¿Está instalada la terminal de un preset?

`internal/launch` suma:

```go
// Installed dice si la terminal del preset está en esta máquina, y dónde.
// probe abstrae el filesystem y el registro para los tests.
func Installed(preset string, e InstallEnv) (where string, ok bool)

type InstallEnv struct {
    GOOS, Home string
    Exists     func(path string) bool        // os.Stat de un directorio
    LookPath   func(string) (string, error)
    URIScheme  func(scheme string) bool       // solo Windows
}
```

- `terminal` (macOS): siempre `Terminal`.
- `warp` en macOS: `/Applications/Warp.app` o `<Home>/Applications/Warp.app`. En Windows: `URIScheme("warp")`, que en el borde lee `HKEY_CURRENT_USER\Software\Classes\warp` y después `HKEY_CLASSES_ROOT\warp` con `golang.org/x/sys/windows/registry` (archivo con build tag `windows`; en los otros OS la función es `nil`).
- `pwsh` (Windows): `LookPath("pwsh")`.

Es el mismo camino por el que `wt` abre cada preset (el URI de Warp, `open` de Terminal, `start` de una consola que termina en `pwsh`), así que si `doctor` dice `ok`, el launch tiene lo que necesita.

Alternativa descartada: buscar Warp con `mdfind` (Spotlight). Depende de que el índice esté al día y es lento; un `Warp.app` fuera de las dos carpetas es un caso raro que deja un `error` falso, no uno escondido.

### D6. El reporte en texto

`doctor.Render(w io.Writer, r Report, color bool)`: por sección, el título, y una tabla de tres columnas (estado, sujeto, mensaje) con `renderTable` (o su equivalente en `doctor`, si `renderTable` no se puede mover sin arrastrar `cli`), con dos espacios de sangría. Cada hint va en su propia línea, alineado con la columna del sujeto, como `hint: <texto>`. El color: verde `ok`, amarillo `warning`, rojo `error`, tenue `skipped`, con la misma regla de `cli` (`NO_COLOR`, `--no-color`, TTY). Al final, una línea vacía y el resumen (`no problems found`, `1 error, 2 warnings`).

El mensaje de un hint de `shell` sale de una tabla (shell → archivo y línea) que hoy vive en el help de `wt shell init`; se mueve a `internal/shell` como datos (`shell.InstallLine(name) (file, line string)`) para que el help y `doctor` lean lo mismo.

### D7. Documento `wt.doctor.v1`

```go
type docJSON struct {
    Schema   string      `json:"schema"`   // "wt.doctor.v1"
    Errors   int         `json:"errors"`
    Warnings int         `json:"warnings"`
    Checks   []checkJSON `json:"checks"`
}
type checkJSON struct {
    Section, Subject, Status, Message string // snake_case en los tags
    Hints []string `json:"hints"` // [] y no null
}
```

### D8. Help y docs

`wt doctor --help` explica las secciones, "en uso", los estados y el exit code. `wt config --help` suma `detect` a la descripción de `[agents.<name>]`. `README.md`: una sección "Check your setup" con un ejemplo de salida. `docs/design/product.md`: §4 (la fila de `wt doctor` con `--json` y el exit code), §5 (`detect` en `[agents.claude]`), §6 (la fila de `doctor`, y el conteo de capabilities) y la fila de `doctor` en §7. `CHANGELOG.md`, bajo `[Unreleased]`.

## Decisión pura y efecto

| Puro (tests de tabla, sin git ni filesystem) | Efecto (tests in-process con repos reales) |
|---|---|
| `doctor.Git`, `Shell`, `Config`, `Roots`, `Agents`, `Launchers`, `Profiles`, `Repository` | `git version`, `lookPath`, `os.Stat` de raíces y de `Warp.app` |
| `AgentsInUse`, `LaunchersInUse` | leer la config sin cortar en el error |
| `launch.Installed` con un `InstallEnv` falso | leer el registro de Windows (`URIScheme`) |
| `doctor.Render` y el documento | correr los `detect` (`process.Probe`) |
| validar `agents.<name>.detect` | leer registros, aprobaciones y worktrees |

## Diferencias por OS

| | macOS | Windows | Linux |
|---|---|---|---|
| `warp` instalado | `Warp.app` en `/Applications` o `~/Applications` | esquema `warp` en `HKCU\Software\Classes` o `HKCR` | preset no disponible (advertencia) |
| `pwsh` | preset no disponible | `pwsh` en el `PATH` | preset no disponible |
| `terminal` | siempre `ok` | preset no disponible | preset no disponible |
| hint de `shell` | la línea de `$SHELL` (`zsh`, `bash`, `fish`; si no, las tres) | la línea de `pwsh` | como macOS |
| cortar un `detect` | `SIGKILL` al grupo de procesos | `TerminateProcess` | como macOS |
| buscar programas | `PATH` | `PATH` con `PATHEXT` | `PATH` |

Los tests de Windows (`URIScheme` real, `PATHEXT`, el corte de un `detect`) corren en el job de Windows del PR de release; en el PR al milestone los cubren `cross-build` y los tests con `InstallEnv` y `GOOS` inyectados.

## Risks / Trade-offs

- **[`detect` de los presets agrega segundos]** → Corren en paralelo y solo para agentes en uso; `claude --version` y `codex --version` tardan menos de un segundo. El límite de 10 s acota el peor caso.
- **[Correr `copilot --version` puede chequear actualizaciones]** → Es lo que hace el CLI de cada agente; si molesta, `detect = ["copilot", "version"]` o cualquier otro argv lo reemplaza. El flag `--version` de los cinco se verifica en la tarea 1.2 contra la documentación de cada CLI.
- **[Un `Warp.app` instalado en otra carpeta da un error falso]** → El mensaje nombra las dos rutas que se miraron; el usuario puede reemplazar el preset por un `command` (`["open", "-a", "/ruta/Warp.app", …]`).
- **[La shell integration es una advertencia aunque `wt cd` no ande sin ella]** → `doctor` solo ve esta corrida, no el archivo de la shell; correr `git wt doctor` a propósito no tiene que salir con 1.
- **[`doctor` y los demás comandos podrían divergir en qué es un error]** → `doctor` reusa `loadConfigQuiet`, `lookPath`, `launch.Available` y la lectura del registro; solo decide la severidad.

## Migration Plan

Nada que migrar: `detect` es opcional, y una config que ya tenía `detect` en un agente (una clave desconocida hasta hoy, con advertencia) pasa a validarse como lista de argumentos; si su valor no era un array de strings, la carga falla con exit 1 nombrando `agents.<name>.detect`, como con cualquier valor de tipo equivocado.
