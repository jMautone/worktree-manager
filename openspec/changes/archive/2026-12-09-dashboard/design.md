# Design: dashboard

## Context

Lo que ya existe y este change usa:

- **El picker** (`internal/picker`, M4). Un `Model` de datos puros (filas de `Cell`, filtro, cursor, scroll) con `Update` y `View` que los tests manejan sin terminal, y un `Run` que es la única parte con `bubbletea` (`charm.land/bubbletea/v2`). Recibe `RowUpdate` por un canal mientras está abierto. `internal/cli/pick.go` arma las filas con `pickSet` (las de `wt list` o `--all-repos`, sus registros y los `stateJob` que leen el estado) y `readStatesEach` las va completando.
- **`wt resume`** (`internal/cli/resume.go`): `planResumeRun(ctx, cdTarget, resumeFlags)` chequea todo antes de cualquier hook, y `resumeRun(ctx, run, f, report, launched)` corre `pre-cd`, mueve la shell o lanza, toca `last_used` y corre `post-cd`; después `resume` corre el agente con `runExec`. `orderByUse` ordena el picker de `wt resume`.
- **Las operaciones** (PR 59 y 61, `internal/cli/ops.go`): `noteOp(ctx, dir, target, text, dryRun)`, `removeOp(ctx, dir, target, removeFlags{stay: true})`, y `launch_session` de MCP, que ya es `planResumeRun` + `resumeRun` con `launchFlags{noEditor: true, terminalFor: …}` y `a.json = true`.
- **Hooks con `--json`**: con `a.json`, los bloqueantes escriben en `<common>/wt/logs/<name>/<event>.log`, con stdin vacío, y un fallo es código 7 con la ruta del log en los hints. Es lo que usa MCP, y lo que necesita un tablero que ocupa la pantalla.
- **El agente en foreground**: `runExec` → `runCommand` → `process.Run`, que hace `cmd.Start()` y `cmd.Wait()`. Hoy nadie se entera del pid.
- **El registro**: `session.Store` (`Dir(id)`, `Path(id)`, `replace` atómico con temporal y rename, `Archive` y `Discard` mueven o borran el directorio entero).

## Goals / Non-Goals

**Goals:**

- Que cada acción del tablero sea la operación de un comando que ya existe, con sus chequeos y sus errores, sin lógica propia.
- Que el modelo del tablero sea datos puros, probado sin terminal como el picker, y que `bubbletea` quede en un solo archivo.
- Que el refresco no bloquee las teclas: leer git en 20 repos no puede congelar el cursor.
- Que `run.toml` no cambie nada visible de `create`, `resume` ni `session run`.

**Non-Goals:**

- Generalizar el picker en un componente compartido. Comparten la forma, no el código de las acciones.
- Un watch del filesystem o un daemon.
- Ver la salida de los agentes.

## Decisions

### D1. Teclas y filtro con `/` (decidir)

El tablero tiene modos, y el `Model` sabe en cuál está:

| Modo | Entra con | Teclas | Sale con |
|---|---|---|---|
| `normal` | | `Enter`, `l`, `n`, `x`, `/`, `r`, `q`, movimiento | `q`, `Esc` (sin filtro), `Ctrl-C` |
| `filter` | `/` | texto, `Backspace`, `Ctrl-U` | `Enter` (deja el filtro), `Esc` (lo borra) |
| `choose` | `l` | `↑`/`↓`/`j`/`k` | `Enter` (lanza), `Esc` |
| `note` | `n` | texto, `Backspace`, `Ctrl-U` | `Enter` (anota), `Esc` |
| `confirm` | `x` | `y` | cualquier otra |
| `busy` | una acción | `Ctrl-C` | el resultado de la acción |

El movimiento suma `j`/`k` y `Home`/`End` a las teclas del picker, porque en modo `normal` las letras no filtran. El filtro reusa la regla del picker (`picker.Matches`, que se exporta), sobre `REPO`, `NAME`, `AGENT` y `MARK`.

Alternativas descartadas:
- **Tipear filtra, acciones con `Ctrl`**: `Ctrl-N` ya es "abajo" en el picker, y `Ctrl-L` es "redibujar" en muchas terminales.
- **Acciones en un menú (`Enter` abre un menú)**: una tecla más para la acción más común, retomar.

### D2. Lanzar: lista de terminales, solo terminal, el tablero sigue (decidir)

`l` arma la lista con `launch.Terminals(cfg)` (las entradas que `selectLaunches` acepta para `--in`, que hoy calcula `completeIn`), ordenada, y el cursor en `profile.Terminal` de la sesión si está. Al elegir, la acción es la de `launch_session`:

```go
f := resumeFlags{noHooks: dash.noHooks, launchFlags: launchFlags{in: chosen, noEditor: true}}
run, err := a.planResumeRun(ctx, t, f)   // con a.json = true
v, err := a.resumeRun(ctx, run, f, nil, nil)
```

El mensaje sale de `launchOf(run.launches, …)`: `launched <title> in <launcher>`.

Alternativas descartadas:
- **Solo la terminal del perfil**: sin perfil, `l` no sirve.
- **Abrir también el editor del perfil**: lanzar cinco sesiones abriría cinco editores, como en `launch_session`.
- **Cerrar el tablero después de lanzar**: el tablero es justo para lanzar varias y seguirlas.

### D3. Cerrar: `y`, sin forzar, ni el propio worktree (decidir)

`x` corre `removeOp` con `a.dryRun = true` y `removeFlags{stay: true, noHooks: …}`. Del `worktree.RemovePlan` sale la pregunta (`remove feat and delete its merged branch feat? [y/N]`), y del error, si lo hay, el mensaje sin preguntar (principal: 2, cambios: 5). Antes, como `CloseSession` de MCP, compara con `samePath` el worktree de la fila con el que contiene el directorio de arranque, y lo rechaza con el hint `wt remove @`. Con `y`, el mismo `removeOp` con `a.dryRun` como venga de `--dry-run`. `run` vivo suma `an agent is running there` a la pregunta.

Alternativas descartadas:
- **`--force` con una segunda confirmación**: borra trabajo sin commitear con dos teclas.
- **Cerrar el propio worktree y escribir la directiva al salir**: el tablero seguiría abierto en un directorio borrado, y en Windows no se puede borrar el directorio de trabajo de un proceso vivo.

### D4. `run.toml`: el pid del intérprete, y `run` en el JSON (decidir)

`internal/session/run.go`:

```go
type Run struct {
    Agent   string    `toml:"agent"`
    PID     int       `toml:"pid"`
    Started time.Time `toml:"started"`
}
func (s Store) WriteRun(id string, r Run) error          // replace atómico, crea el directorio
func (s Store) ClearRun(id string, pid int) error        // borra solo si el pid coincide
func (s Store) LoadRun(id string) (*Run, error)          // nil si no existe o no parsea
```

`process.Run` suma una variante con `started func(pid int)` (o un campo en una struct de opciones) que se llama después de `cmd.Start()`. `runExec`, cuando `agentName != ""` y no es `--dry-run`, escribe el `Run` en ese callback y hace `defer ClearRun(id, pid)`. Los errores se descartan: es una pista. `-x` no pasa `agentName`, así que no escribe nada.

`internal/process/alive_unix.go` y `alive_windows.go`:

| | Vivo |
|---|---|
| macOS, Linux | `unix.Kill(pid, 0)` es `nil` o `EPERM` |
| Windows | `OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION)` funciona y `GetExitCodeProcess` da `STILL_ACTIVE` |

`pid <= 0` no está vivo. En Unix, `sh -c "<línea>"` suele hacer `exec` del programa cuando la línea es un solo comando, así que el pid es el del agente; si no, es el de `sh`, que vive lo mismo. En Windows es el de `cmd.exe`.

`wt.list.v1` y `wt.session.v1` suman `run *runJSON` (`agent`, `pid`, `started`, `alive`), leído junto con el registro en `readRecord`/`stateJob` y en `sessionShowOp`. Los tests de `internal/cli` que cuentan campos de `wt.list.v1` (hoy 26) pasan a 27. Los `outputSchema` de MCP salen de los tipos, así que cambian solos; los tests de MCP que validan contra el schema lo cubren.

Lo que muestra `AGENT` es una función pura, `dash.Activity(state *AgentState, run *Run, alive bool) (name, word string)`, con la tabla de la spec.

Alternativas descartadas:
- **Comparar la hora de inicio del proceso** para descartar un pid reusado: tres implementaciones (`/proc/<pid>/stat`, `sysctl kern.proc.pid`, `GetProcessTimes`) para un caso raro en una pista.
- **El pid de `wt`** en lugar del del agente: en `wt session run`, `wt` sigue vivo con la shell después de que el agente termina.
- **Solo el tablero lee `run.toml`**: el agente líder de MCP se queda sin saber si la sesión que lanzó sigue viva.
- **Un lock de archivo en vez de un pid**: no se puede leer desde otro proceso de forma portable sin tomarlo.

### D5. Orden por último uso y dos ritmos (decidir)

Las filas se ordenan con el `orderByUse` de `wt resume`. Al refrescar, el cursor sigue a la fila por su ruta (`Row.Key`), no por su índice.

El refresco vive en `internal/cli/dash.go`, en una goroutine con dos `time.Ticker`:

- **Cada 2 s, liviano**: para cada fila, `store.Load(id)`, `LoadRun(id)` + `process.Alive`, y la primera línea del siguiente paso. Son tres lecturas de archivos chicos por fila, sin git.
- **Cada 10 s, pesado**: `pickSet` de nuevo (que lista los worktrees y arma los `stateJob`) y `readStatesEach`, como al abrir.
- **`r`** dispara los dos; **una acción** relee su fila con los dos.

Cada lectura manda un `dash.Snapshot` (filas completas, con su clave) por el canal, y el `Model` lo aplica conservando el cursor. Una lectura pesada que todavía no terminó no se pisa con otra: el ticker la saltea.

Alternativas descartadas:
- **Ordenar por estado** (esperando primero): las filas saltan con cada turno de un agente.
- **Todo cada 2 s**: con `--all-repos` sobre 20 repos son decenas de `git status` cada 2 s.
- **`fsnotify`**: una dependencia nueva, y en macOS y Windows los registros bajo `.git` no siempre avisan igual.

### D6. Paquetes

- **`internal/dash`** (nuevo): `Model`, `Row` (celdas, texto de búsqueda, `Key`, `Status`, y lo que las acciones necesitan saber: si es el principal, el terminal del perfil), `Snapshot`, los modos de D1, y `Run(ctx, Options, Model, snapshots <-chan Snapshot, actions Actions)`. `Actions` es una interfaz chica:

  ```go
  type Actions interface {
      Terminals(key string) (names []string, preferred int, err error)
      Launch(key, launcher string) (msg string, err error)
      Note(key, text string) (msg string, err error)
      PlanClose(key string) (question string, err error)
      Close(key string) (msg string, err error)
      CanResume(key string) error
  }
  ```

  Cada acción corre en un `tea.Cmd` (en su goroutine), con el modo `busy` mientras tanto. `Run` devuelve `(Result{Resume: key} | Result{Quit} | Result{Interrupted}, error)`.
- **`internal/cli/dash.go`**: el comando cobra, el armado de filas (reusa `pickSet`, `pickerCells` y las celdas de `wt list`), el refresco de D5, la implementación de `Actions` sobre las operaciones, y al salir con `Resume`, el camino de `resume` con un `cdTarget` ya resuelto (como el picker de `wt resume`).
- **`internal/picker`**: exporta `Matches` (la regla del filtro) y el dibujo de una línea recortada al ancho, para no duplicarlos.

Lo puro, probado sin terminal ni git: el `Model` de `internal/dash` (modos, teclas, filtro, cursor que sigue a su clave, scroll, dibujo con y sin color, ancho), `Activity`, la pregunta de cerrar a partir de un `RemovePlan`, y `LoadRun` sobre bytes. El efecto: `Run`, `process.Alive`, `WriteRun`/`ClearRun`, y `dash.go`.

### D7. Errores de las acciones en la línea de estado

Un `*Error` de una operación se muestra como `wt` lo escribiría en stderr, en una línea: el mensaje, y el primer hint después de ` · `. Un código 7 incluye la ruta del log que trae en los hints. El mensaje queda hasta la próxima tecla.

### D8. Sin terminal, sin `--json`

`wt dash` chequea `term.IsTerminal` de stdin y stdout antes de leer la config, como `wt cd` sin target. `--json` es error de uso con el hint `wt list --json`. Con `-C`, el directorio de arranque para D3 es el de `-C`, porque es donde el tablero "está"; la shell real del usuario no se mueve con ninguna acción salvo retomar.

## Risks / Trade-offs

- **Pid reusado → falso `running`.** Aceptado en D4: es una pista, y desaparece cuando ese proceso termina o cuando `wt` vuelve a correr un agente ahí.
- **`agent_state` y `run.toml` se contradicen.** La tabla de "Agent column" lo resuelve en un orden fijo (`stopped` gana), y está probada con una tabla de casos.
- **Una acción lenta** (un `pre-remove` que tarda) deja el tablero en `busy`: se ve, se puede salir con `Ctrl-C`, y la acción termina antes de que `wt dash` salga.
- **Windows**: borrar un worktree donde corre un agente falla por archivos abiertos; el tablero muestra el error de `wt remove` y avisa antes con `an agent is running there`. El pase manual final lo prueba con un agente real.
- **Pantalla completa**: a diferencia del picker, que dibuja en línea, el tablero usa la pantalla alternativa de la terminal (la `View` de `bubbletea` con `AltScreen`), así que al salir la terminal queda como estaba sin borrar nada a mano. Con menos de 6 líneas muestra solo la fila marcada y la de estado; el ancho se recorta como en el picker.
- **`run.toml` en un registro sin otras claves**: no mantiene vivo un registro vacío (la spec lo dice), así que `Record format` sigue borrando el directorio cuando el registro queda vacío; si en ese momento hay un `run.toml`, el directorio se queda con él. Se prueba.
