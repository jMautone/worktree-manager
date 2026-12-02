# Design: launchers

## Context

El por qué está en `proposal.md`, y el comportamiento en `specs/launchers/spec.md` y en los deltas de `sessions`, `create-worktree` y `config-layers`. Lo que ya existe y moldea el diseño:

- **`config.Registry`** ya tiene tablas con nombre (`Key.Table`, `Required`, `Check`), y `cli/repo.go` arma la capa de defaults con `agent.Presets()`. Un campo de la tabla se mezcla campo por campo entre capas, que es lo que `agents` quiere y lo que `launchers` no (D2).
- **`internal/agent`** resuelve la elección (`Select`, `PlanResume`), el argv (`Argv`) y el entorno (`Environ`). `create` y `resume` corren el agente con `runExec` (extraído en `sessions`), que maneja exit code, señales y Ctrl-C.
- **`internal/process`** tiene `Command`/`ArgvLine` (el intérprete de `-x`: `sh -c` o `cmd.exe`, con el quoting de cada uno), `Run` y `StartDetached` (lo que usan los hooks en background, con `os.Executable()` como binario y un log en `<git-common-dir>/wt/logs/<name|sanitize>/`).
- **`wt resume`** (`internal/cli/resume.go`) ya está partido en `prepareCD`, `enterCD` y `finishCD`; el brief (`brief.go`) y el documento `wt.session.v1` (`sessioncmd.go`) son funciones que se pueden llamar desde otro comando.
- **`a.env.StdinTTY` e `a.env.IsTTY`** se inyectan en los tests, como hace el picker: alcanza para probar la shell final de `wt session run` sin una pty.

## Goals / Non-Goals

**Goals:**
- Que abrir afuera sea un dato: tres formas de launcher, presets como entradas de config, y ningún nombre de terminal en `create` ni en `resume`.
- Que el agente nunca pase por las comillas de un launcher: el argv es siempre `git-wt -C <ruta> session run @ …`.
- Decisión pura y testeable sin git, sin filesystem y en cualquier OS: qué launcher, qué argv, qué archivo escribe un preset y qué corre para abrirlo, y el documento `wt.launch.v1`.
- Que lo que no se puede probar en CI (abrir Warp, Terminal.app, una consola de Windows) sea lo más chico posible: un archivo y un comando, verificados a mano.

**Non-Goals:**
- `profiles` (editor y terminal por defecto, abrir sin flags), chequeos de `doctor`, `WT_SESSION` y compañía (M6), `launch_session` de MCP (M6).
- Más presets o presets de editor.

## Decisions

### D1. Paquete `internal/launch`

```go
const Table = "launchers"

type Launcher struct {
    Name    string
    Preset  string   // "" salvo preset
    Command []string // plantillas, como se escribieron
    Plugin  string   // el <x> de wt-launch-<x>
}

func (l Launcher) Terminal() bool // preset, plugin, o command con un elemento "{argv}"
func (l Launcher) Editor() bool   // command o plugin

type Mode int // ModeTerminal (--in) o ModeEditor (--editor)

func FromConfig(cfg *config.Config) map[string]Launcher
func Select(ls map[string]Launcher, name string, mode Mode) (Launcher, error) // *UsageError, exit 2
func Presets(goos string) map[string]any // la capa de defaults: {"launchers": {"warp": {"preset": "warp"}, …}}
```

`Select` da los errores de uso de "Terminals and editors" (nombre desconocido con la lista ordenada, `--in` con un editor con el hint `--editor=<name>`, `--editor` con un preset). La disponibilidad del preset en el OS y la existencia del programa o del plugin son de `Preflight` (D4), porque no son errores de uso: exit 1.

`launch` depende de `config`, `hook` (variables), `template` y `process`; no de `agent` ni de `session`, para no repetir el ciclo que `sessions` tuvo que esquivar. El documento de sesión le llega ya armado (D6).

Alternativa descartada: meter los launchers en `internal/agent`. Son otra tabla con otras reglas, y `profiles` los va a referenciar por separado.

### D2. La tabla `launchers` en `config`

Tres `Key` con `Table: "launchers"`: `preset` (string, `""`), `command` (lista de argumentos, `[]`) y `plugin` (string, `""`), todas `NoEnv` y fuera de `.wt.toml`. Ninguna es `Required`, porque la regla es "exactamente una".

Dos cosas que el registro hoy no sabe y que se suman como regla de tabla, no como caso especial de `launchers`:

```go
type TableRule struct {
    Whole bool                          // una entrada del usuario reemplaza entera a la de defaults
    Check func(fields map[string]any) error // valida la entrada ya resuelta; el error nombra la entrada
}
```

La regla cuelga de una `Key` de la tabla (`Key.Rule`, en `launchers.<name>.preset`), así que no hace falta un registro aparte de tablas.

- **`Whole`**: en `Resolve`, cuando la capa del usuario define algún campo de una entrada, se descartan los campos de esa entrada que venían de capas anteriores. Así `[launchers.warp] plugin = "x"` no termina con `preset = "warp"` y `plugin = "x"` a la vez. `agents` no lo usa y sigue pisando campo por campo.
- **`Check`**: "exactamente uno de `preset`, `command`, `plugin`", con el error que nombra `launchers.<name>` y el archivo.

Las validaciones de campo van en cada `Key.Validate`: `preset` contra la lista fija de presets (de todos los OS, así una config compartida carga en cualquier máquina); `plugin` con `[A-Za-z0-9_-]+`; `command` con `validateArgv` sobre las variables de los hooks de `cd` más `title` y `argv`, y la regla de que `{argv}` es un elemento entero.

`Presets(goos)` entra en la misma capa de defaults que `agent.Presets()`: `cli/repo.go` las junta. `wt config list` ordena tabla por tabla en el orden del registro (`agents`, `launchers`), que es lo que ya hace `tables(reg)`.

Alternativa descartada: pisar campo por campo y que `command` o `plugin` "ganen" sobre `preset`. Es la misma regla con una excepción más difícil de explicar en `wt config list`.

### D3. El argv de la sesión

```go
type Agent struct {
    Name  string // "" sin agente
    Fresh bool   // su command en vez de su resume
}

func SessionArgv(self, path string, a Agent) []string
// [self, "-C", path, "session", "run", "@", "--agent=claude"]            resume
// [self, "-C", path, "session", "run", "@", "--agent=claude", "--fresh"] create --agent, resume --fresh
// [self, "-C", path, "session", "run", "@", "--no-agent"]                sin agente
```

`self` es `os.Executable()` con `filepath.EvalSymlinks` (en macOS, Homebrew instala un symlink; la ruta real no cambia hasta el próximo `brew upgrade`, y una terminal se abre ya). Si `os.Executable()` falla, `wt` falla con exit 1 antes de crear nada: no hay un `git-wt` del `PATH` de respaldo, porque la terminal nueva puede tener otro `PATH`.

`-C <ruta>` y `@` resuelven el worktree sin `repos_root` y sin ambigüedad. `--agent=<name>` explícito hace que la terminal nueva no dependa de que el registro se haya escrito (escribirlo es un warning si falla).

Alternativa descartada: `wt session run <repo>:<name>`. Depende de que el repo esté bajo las raíces y de que el nombre no sea ambiguo en ese momento.

### D4. Del launcher a una acción: plan puro y efecto

```go
type Values map[string]string // variables de cd, más "title"

type Action struct {
    Kind     ActionKind // Detached, Plugin, Preset
    Line     string     // Detached: la línea del intérprete
    Program  string     // Plugin: wt-launch-<x>; Preset: el primer elemento de Opener
    Files    []File     // Preset: archivos a escribir antes de abrir
    Opener   []string   // Preset: el argv que pide a la terminal que abra
    Console  []string   // Preset pwsh: el argv a correr en una consola nueva
    Title    string
    Doc      []byte     // Plugin: wt.launch.v1
}

func Plan(l Launcher, mode Mode, v Values, argv []string, env Env) (Action, error)
func Preflight(a Action, lookPath func(string) (string, error)) error // exit 1
func Run(ctx context.Context, a Action, fx Effects) error             // el único efecto
```

`Env` lleva `GOOS`, `HOME`, `APPDATA`, `TMPDIR` y un sufijo aleatorio: todo lo que un preset necesita para decidir rutas, inyectado. `Plan` y `Preflight` son puros (con `lookPath` inyectado); los tests de presets corren en Linux con `GOOS: "darwin"` o `"windows"`.

`Preflight` corre antes de `fetch`/`create` en `create`, y antes de `pre-cd` en `resume`: preset no disponible en el OS, programa de un `command` que no está, `wt-launch-<x>` que no está. `exec.LookPath` ya respeta `PATHEXT` en Windows.

`Run` hace, según `Kind`:

| Kind | Efecto | Espera | Falla si |
|---|---|---|---|
| `Detached` | `process.StartDetachedLine` del intérprete con `Line`, log en `wt/logs/<name>/launch.log` | no | no arranca |
| `Plugin` | `process.Run` del intérprete con `wt-launch-<x>`, `Doc` por stdin, stdout y stderr a stderr de `wt` | sí | exit ≠ 0 |
| `Preset` | escribe `Files` (atómico) y corre `Line`, el opener, con el intérprete | hasta que el opener vuelve | el opener falla |

El entorno de todos es el de `wt` sin `WT_DIRECTIVE_CD_FILE` ni `WT_PREVIOUS_DIR` (`process` ya los saca).

### D5. Los presets, por OS

Los comandos exactos se verifican al implementar, con las tareas **[macOS]** y **[Windows]**. Lo que fija el diseño:

**`terminal` (macOS).** Un script `$TMPDIR/wt-launch-<aleatorio>.command`, modo `0700`:

```sh
#!/bin/sh
rm -f -- "$0"
printf '\033]0;%s\007' 'api:feat'
cd -- '/src/api.worktrees/feat' || exit
exec '/opt/homebrew/Cellar/wt/1.0.0/bin/git-wt' -C '/src/api.worktrees/feat' session run @ '--agent=claude'
```

Se abre con `open -a Terminal <archivo>`, que vuelve en cuanto Terminal.app lo recibe. Sin AppleScript no hace falta el permiso de Automatización, y el quoting es uno solo (POSIX, `'` → `'\''`). El script se borra a sí mismo al empezar.

Alternativa descartada: `osascript -e 'tell application "Terminal" to do script "…"'`. Pide el permiso de Automatización la primera vez (y falla sin diálogo si se denegó), y apila comillas de AppleScript sobre las de sh.

**`warp` (macOS y Windows).** Warp abre una "launch configuration" en YAML por su URI. `wt` escribe una por sesión, `wt-<repo>-<name|sanitize>.yaml`, que se pisa cada vez, en la carpeta de launch configurations de Warp (`~/.warp/launch_configurations/` en macOS; en Windows, la que documente Warp bajo `%APPDATA%`, a confirmar al implementar):

```yaml
---
name: "wt api:feat"
windows:
  - tabs:
      - title: "api:feat"
        layout:
          cwd: "/src/api.worktrees/feat"
          commands:
            - exec: "exec '/…/git-wt' -C '/src/api.worktrees/feat' session run @ '--agent=claude'"
```

Los escalares se escriben como strings JSON (un subconjunto válido de YAML), así que no hace falta una librería de YAML. El comando lo tipea Warp en la shell de la pestaña: en macOS se escribe con `exec` y quoting POSIX (anda en zsh, bash y fish); en Windows, en sintaxis de PowerShell (`& 'C:\…\git-wt.exe' -C '…' session run @ '--agent=claude'`, `'` → `''`), que es la shell soportada en Windows. Se abre con `open 'warp://launch/<archivo>'` en macOS y con `rundll32 url.dll,FileProtocolHandler <uri>` en Windows (sin `cmd.exe /c start`, que interpreta `&` y `^` de la URI).

Los archivos quedan en la paleta de launch configurations de Warp, uno por sesión: es el costo de no depender de un mecanismo más frágil. Se anota en el help de `wt resume`.

Alternativa descartada: `warp://action/new_tab?path=…`. Abre la carpeta pero no corre ningún comando.

**`pwsh` (Windows).** El opener es `start "<title>" /D <path> <argv>` por `cmd.exe`: `start` abre una consola nueva con el título y el directorio del worktree, y `cmd.exe` vuelve enseguida. La consola corre `git-wt session run` directamente, sin shell en el medio ni comillas de PowerShell; la shell (`pwsh -NoLogo`) la abre `session run` al final. En Windows 11 con Windows Terminal como terminal por defecto, la consola nueva se abre ahí: es lo esperado.

Se pensó un `process.StartConsole` con `CREATE_NEW_CONSOLE` y `STARTUPINFO.lpTitle`, pero `syscall.SysProcAttr` de Go no deja poner el título de la consola; `start` sí, y deja al preset como un plan puro más (una `Line`), testeable desde cualquier OS.

En Linux `Presets("linux")` no define entradas, y un `preset = "…"` del usuario falla en `Preflight`.

### D6. `wt.launch.v1`

```go
type Doc struct {
    Schema   string            `json:"schema"`   // "wt.launch.v1"
    Launcher string            `json:"launcher"`
    Path     string            `json:"path"`
    Title    string            `json:"title"`
    Argv     []string          `json:"argv"`     // [] para un editor, nunca null
    Env      map[string]string `json:"env"`      // {} en 1.0
    Session  json.RawMessage   `json:"session"`  // wt.session.v1, armado por cli
}
```

`cli` arma `Session` con la misma función que `wt session show --json`, y se la pasa a `Plan`. Solo se calcula para un plugin, porque lee el estado del worktree (sin red).

### D7. `--in` y `--editor` en `create`

- Flags: `--in` (string) y `--editor` (string con `NoOptDefVal` centinela, como `--agent`, que da el error de uso con el hint `--editor=<launcher>`).
- Validación (antes del fetch): `--in` con `--cd` o `-x`; `Select` de cada launcher; `Plan` y `Preflight` con valores provisorios (la ruta ya se conoce después de `planCreate`, que es puro).
- `--in` fuerza "no mover la shell": entra en la decisión de `planCreate` igual que `--no-cd`.
- Después de crear, `post-create`, el registro y la directiva: línea `created worktree`, editor, terminal, `launched …` por cada uno, y después `-x`/agente solo sin `--in`.
- `--dry-run`: `would launch <title> in <launcher>` en el orden de la spec, a partir de los mismos `Plan`, sin `Run`.

### D8. `--in` y `--editor` en `resume`

`resume` ya es `prepareCD` → `enterCD` → `finishCD` más el agente. Con `--in`:

- `validateResume` suma las reglas de launcher; `Preflight` va después de elegir el agente y antes de `pre-cd`.
- La shell integration solo se exige sin `--in` (el chequeo sigue en `validateResume`, antes de leer nada, pero se saltea con `--in`).
- Se corre `pre-cd` sin `enterCD`, así que no se escribe la directiva; el sello del registro y `post-cd` siguen igual.
- En vez del brief, solo las líneas `launched <title> in <launcher>`; el brief lo imprime `session run` en la terminal nueva. Con `--json --no-agent`, el documento como siempre y ninguna línea `launched`.
- Con `--editor` sin `--in`, el brief y después la línea `launched` del editor, como en `create`.
- El agente elegido (`PlanResume`) no corre: pasa a `SessionArgv` con `Fresh` según `--fresh` o según que el agente no tenga `resume`.

`--editor` se lanza después de imprimir el brief y antes de `post-cd`.

### D9. `wt session run`

Subcomando de `wt session`, al lado de `show`:

1. Resuelve el target como `session show` (`@` incluido), exit 3 si el directorio no existe.
2. `agent.PlanResume` con `--agent`, `--fresh` y `--no-agent`, y el agente del registro (lectura tolerante: un registro ilegible es un error, como en `resume`).
3. Imprime el brief (`brief.go`).
4. Corre el agente con `runExec`, sin hooks, sin directiva, sin tocar el registro.
5. Si `a.env.StdinTTY && a.env.IsTTY`, abre la shell.

Para que un error no cierre la ventana, `RunE` envuelve los pasos 1 a 4: si fallan, escribe el error como lo escribe `exit.go` y sigue al paso 5 (en el directorio de trabajo de `wt` si no hubo worktree). Si no hay shell que abrir, devuelve el error con su exit code de siempre.

La shell:

| OS | Programa | Argumentos |
|---|---|---|
| macOS, Linux | `$SHELL`, o `/bin/sh` | `-l` |
| Windows | `pwsh` (por `exec.LookPath`) | `-NoLogo` |

Corre directo (sin intérprete), en foreground con la misma espera y el mismo manejo de señales que `runExec`, y `wt` sale con su exit code.

Alternativa descartada: que cada launcher declare si deja su propia shell (`shell = false`). Es un campo más en cada entrada y en `wt.launch.v1`, para ahorrar un `exit` solo en Warp de Windows (en macOS el preset usa `exec`, y `pwsh` no tiene shell en el medio). Si Nacho lo prefiere, entra en este change sin tocar el resto del diseño.

### D10. Completions

`--in` ofrece `Terminal()`, `--editor` ofrece `Editor()`, los dos ordenados; `session` suma `run`, y `session run` completa targets como `mark` y agentes como `resume`. Nada abre un launcher ni lee el estado de git para completar.

### D11. Docs y help

- `wt create --help` y `wt resume --help`: `--in`, `--editor`, qué queda en tu terminal y qué en la nueva, y el ejemplo `[launchers.code]`.
- `wt session run --help`: que es lo que corre un launcher, el argv, y la shell del final.
- `wt config --help`: `[launchers.<name>]` con las tres formas, los presets por OS y que `.wt.toml` no los declara.
- `README.md`: una sección corta "Open a session elsewhere" con `--in warp` y `--editor=code`.
- `docs/design/product.md`: §4 (filas de `wt create` sin `--detach`, `wt resume` y `wt session run` con sus flags) y la fila de `launchers` de §7 con las diferencias de `proposal.md`.

## Diferencias por OS

| | macOS | Windows | Linux |
|---|---|---|---|
| Presets por defecto | `terminal`, `warp` | `pwsh`, `warp` | ninguno |
| Cómo se abre un preset | `open -a Terminal <.command>`, `open warp://…` | `CreateProcess` con consola nueva, `rundll32 url.dll,FileProtocolHandler warp://…` | n/a |
| Quoting del comando que tipea Warp | POSIX | PowerShell | n/a |
| Intérprete de `command` y plugins | `sh -c` | `cmd.exe` | `sh -c` |
| Shell al final de `session run` | `$SHELL -l` | `pwsh -NoLogo` | `$SHELL -l` |

## Riesgos / Trade-offs

- **Warp cambia el formato o la ruta de sus launch configurations** → El preset es un archivo y una URI; si se rompe, el arreglo es de datos, y mientras tanto `plugin` o `command` lo reemplazan sin tocar `wt`.
- **La consola nueva de Windows y el `wt.exe` de Windows Terminal** → El argv usa la ruta absoluta de `git-wt.exe`, nunca `wt`, y `pwsh` no pasa por ninguna shell para arrancarlo.
- **Un launcher `command` que no abre nada y no da error** (`wt` no lo espera) → El log `launch.log` guarda lo que escribió, y `doctor` va a chequear el programa.
- **Shell dentro de shell en Warp de Windows** → Ver D9; es una decisión pedida en el PR.
- **No se prueba en CI abrir una terminal de verdad** → Los presets se prueban como plan en los tres OS, y abrir de verdad queda en tareas manuales **[macOS]** y **[Windows]**, diferidas al pase manual final según la política del proyecto.

## Migration Plan

Nada que migrar: sin `--in` ni `--editor`, `wt` hace lo mismo que hoy. `--detach` nunca existió en el código.

## Open Questions

Las marcadas **(decidir)** en `proposal.md`: la shell al final de `session run`, `--editor` sin valor hasta `profiles`, y plugins declarados en vez de descubiertos. El diseño sigue la recomendación de cada una y cambiar cualquiera no toca las otras.
