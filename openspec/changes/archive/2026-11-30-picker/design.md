# Design: picker

## Context

El por qué está en `proposal.md`, y el comportamiento en `specs/`. Lo que ya existe y moldea el diseño:

- **`wt cd`** (`internal/cli/cd.go`) resuelve el target con `a.cdDestination`, chequea `mustExist`, arma los hooks con `a.planCD(..., cdTarget)` y escribe la directiva con `shell.WriteDirective`. `cdTarget` ya admite un destino con su `*worktree.Worktree` y su `*repository` ya leídos: el picker produce exactamente eso, sin volver a resolver por nombre.
- **La directiva va a un archivo** (`WT_DIRECTIVE_CD_FILE`), no a stdout. Las cuatro funciones de shell (`internal/shell/scripts/`) dejan stdin, stdout y stderr de `git-wt` conectados a la terminal; en PowerShell, `& $exe @args` tampoco captura la salida. El picker puede dibujar en stdout sin romper el protocolo.
- **`wt list`** (`internal/cli/list.go`) separa leer de dibujar: `loadRepository` / `workspaceWorktrees` dan los worktrees (un `git worktree list` por repo), `listStates` arma los `stateJob` y `readStates` (`internal/cli/state.go`) los lee en paralelo (`min(8, NumCPU)`), y `listRows` convierte worktrees + estados en `[][]cell` con estilos. El marcador viene del registro (`session.Store`), que es leer un archivo chico, no un proceso de git.
- **La tabla** (`internal/cli/table.go`) mide con `textWidth` (runewidth con condición fija, más el ajuste de `U+FE0F`), y aplica el color después del padding.
- **`Env`** (`internal/cli/run.go`) ya tiene `IsTTY` (stdout es terminal con ANSI), `StdinTTY`, `Stdin`, `Stdout`, `Stderr`, `Now` y `GOOS`. `main.go` los llena con `os.Stdin`/`os.Stdout`.
- **`ExitInterrupted = 130`** ya existe y está documentado como "interrumpido desde la terminal antes de terminar".
- **[`0001`](../../../docs/decisions/0001-de-cero-en-go.md)** eligió `bubbletea` para las TUI (picker y tablero), y `0003` reusa el picker para `wt resume`.

## Goals / Non-Goals

**Goals:**
- Que el picker se sienta instantáneo: las filas aparecen con lo que cuesta un `wt list` sin estado, y el estado llega después.
- Toda la lógica del picker (filtro, cursor, scroll, recorte, dibujo) como funciones puras sobre un modelo, testeables sin terminal, en los tres OS.
- Una pieza que `wt resume` (M5) y el tablero (M6) puedan reusar sin depender de `wt cd`: el paquete no sabe de git ni de hooks.
- Elegir una fila termina en el mismo camino de código que `wt cd <target>`, para que hooks, `--dry-run` y errores no se dupliquen.

**Non-Goals:**
- Un framework de componentes propio, o `bubbles`/`lipgloss`: una lista con filtro no los necesita.
- Caché del estado entre invocaciones.

## Decisions

### D1. `charm.land/bubbletea/v2` v2.2.0

Es la biblioteca que fija `0001`, en su major actual. v2 trae el renderer nuevo (diferencial por celdas, que en Windows usa la API de consola para el teclado y habilita VT), lee teclas como eventos tipados (`tea.KeyPressMsg`), y acepta `WithInput`/`WithOutput`/`WithWindowSize`, que es lo que hace testeable un `tea.Program` entero sin terminal. Pide Go 1.26; el repo está en 1.27.

Dependencias que suma (todas de charmbracelet, o ya presentes): `charmbracelet/ultraviolet`, `charmbracelet/x/{ansi,term,termios,windows}`, `charmbracelet/colorprofile`, `muesli/cancelreader`, `lucasb-eyer/go-colorful`, `rivo/uniseg`, `xo/terminfo`, `clipperhouse/displaywidth`, `golang.org/x/sync`. Sube `clipperhouse/uax29/v2` y `golang.org/x/sys` a lo que pida. `go-runewidth` ya está (lo trajo `branch-state` pensando en esto).

Alternativas descartadas:
- `github.com/charmbracelet/bubbletea` v1.3: la línea anterior; v2 es la que se mantiene y la que tiene el input de Windows reescrito.
- Una TUI a mano sobre `golang.org/x/term` (ya dependencia): el modo raw es fácil en unix, pero el teclado de la consola de Windows (eventos de tecla, flechas, resize) es justo lo que no queremos mantener, y el tablero de M6 lo va a necesitar igual.
- `fzf` si está en el PATH (como sugería `0000`): una herramienta externa hardcodeada, y otro comportamiento según la máquina.

### D2. Paquete `internal/picker`: modelo puro, sin git

```go
// Row es una fila del picker: sus celdas, lo que el filtro mira, y la
// línea de estado. El picker no sabe qué es un worktree.
type Row struct {
	Cells  []Cell   // texto y estilo, como las celdas de wt list
	Search []string // REPO, NAME, BRANCH, MARK
	Status string   // ruta y asunto del último commit
}

type Cell struct{ Text, Style string }

// Update de una fila cuya parte de estado se leyó.
type RowUpdate struct {
	Index int
	Row   Row
}

type Model struct { /* header, rows, filtro, visibles, cursor, offset, ancho, alto, color, done, chosen */ }

func New(header []Cell, rows []Row, color bool) Model
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) // teclas, resize, RowUpdate
func (m Model) View() tea.View                          // AltScreen: true
func (m Model) Chosen() (index int, ok bool)            // ok=false: canceló

// Run abre el programa y devuelve el índice elegido. updates trae las
// filas a medida que se lee su estado; se cierra cuando no hay más.
func Run(ctx context.Context, in io.Reader, out io.Writer, m Model, updates <-chan RowUpdate) (int, bool, error)
```

La parte pura (`filter`, `moveCursor`, `scroll`, `render`) son funciones sobre el modelo, sin `tea.Program`. `Update` solo traduce mensajes a esas funciones. El índice devuelto es el de `rows` original, no el de las visibles.

`Cell` duplica a `cli.cell` a propósito: el picker no importa `internal/cli`. `cli` convierte (`[]cell` → `[]picker.Cell`) en un solo lugar, y los estilos SGR (`styleBold`, `styleCurrent`, …) pasan como texto.

Alternativa descartada: el modelo dentro de `internal/cli`. `wt resume` y el tablero lo reusarían importando todo `cli`, y los tests del modelo arrastrarían el harness de git.

### D3. Cuándo se abre, y el orden de los chequeos

En `cdCommand`, `Args` pasa de `exactArgs("target")` a `rangeArgs(0, 1)` con el mensaje de "missing `<target>`" de hoy. Sin target:

1. `--all-repos` con target → error de uso (exit 2), antes de todo.
2. Sin target y (`!a.env.StdinTTY || !a.env.IsTTY || a.json`) → el mismo error de "missing `<target>`" que da hoy cobra (exit 2). Se arma a mano con `usageError` para que el texto no cambie.
3. Sin la integración → exit 1, como hoy antes de resolver.
4. Leer las filas (D4); los errores de "Rows" (exit 3 / exit 1) salen acá, antes de abrir.
5. Abrir el picker; cancelar → `&exitStatus{code: ExitInterrupted}` sin mensaje (el mecanismo que ya usa `Run` para un exit sin error impreso).
6. Elegir → `cdTarget{dest: w.Path, cfg, w: &w, repo}` y desde ahí el mismo código que con target: `mustExist`, `planCD`, `--dry-run`, `runBlocking(pre)`, directiva, `background(post)`. Se extrae ese tramo de `RunE` a `a.cdTo(ctx, t, noHooks)`.

`IsTTY` exige además que la terminal acepte ANSI en Windows (lo calcula `main.go`); es la misma condición que necesita el picker para dibujar.

### D4. Filas en dos tiempos: lo barato ya, el estado en paralelo

- **Al abrir**: los worktrees (`loadRepository` o `workspaceWorktrees`, lo mismo que `wt list`), el `cfg` de cada repo y los marcadores (`loadState` sobre el `session.Store`: archivos chicos, sin git). Hoy `readStates` lee el registro dentro de cada job; se separa para que el marcador esté en el primer dibujo y el job async solo corra git. Con eso `listRows` arma filas con markers, `REPO`, `NAME`, `BRANCH` y `MARK`, y el estado vacío. La base de cada repo (`readBase`) también se lee antes de abrir, porque es un `rev-parse` por repo y no por worktree.
- **Después**: una goroutine corre los `stateJob` con el mismo pool que `readStates`, y por cada worktree terminado manda un `picker.RowUpdate` con la fila recalculada. Para eso `readStates` se parte en `readStatesEach(ctx, jobs, ..., func(i int, s worktree.State, warn string))`, que `readStates` (de `wt list`) sigue usando para juntar todo en orden.
- **Cancelación**: al cerrar el picker se cancela el `ctx` de la goroutine; los procesos de git en vuelo mueren con él (`exec.CommandContext`, que ya usa `git.Exec`). `wt cd` no espera a que terminen las lecturas para mover la shell.
- **Warnings**: las de esta etapa se juntan en un slice y se escriben a stderr cuando el picker cerró (spec "Reading the state"). Las de antes de abrir (repo ilegible, sin base) se escriben antes, como en `wt list`.

`listRows` no cambia de firma: con `states` de ceros ya deja vacías las columnas de estado. Lo que cambia es qué columnas pide el picker: una función `pickerColumns(row []cell, allRepos bool) []cell` saca `HEAD` y `PATH` de la fila de `wt list` (y `DIFF`/`SUBJECT`, que sin `--full` no están). El asunto del commit sale de `State.LastCommit` para la línea de estado.

Alternativa descartada: esperar todo el estado antes de abrir. En un workspace con `--all-repos` y decenas de worktrees son segundos frente a una pantalla vacía, y lo más común es elegir por nombre sin mirar el estado.

### D5. Filtro por palabras, sin reordenar

`match(row, words) bool`: cada palabra (`strings.Fields` del filtro, en minúsculas con `strings.ToLower`) es substring de alguno de los textos de `Search` en minúsculas. Las visibles mantienen el orden de `wt list`. Se recalcula entero en cada tecla (son decenas o cientos de filas).

Alternativas descartadas:
- Fuzzy por subsecuencia con puntaje (fzf, `sahilm/fuzzy`): reordena las filas en cada tecla, y `feat` matchea `fix-eslint-and-tests`. Con pocas filas y nombres elegidos por la persona, la substring es más predecible. Si hiciera falta, se cambia `match` sin tocar teclas ni dibujo.
- Filtrar también por `PATH`: con `--all-repos` todas comparten el prefijo de la raíz y una palabra como `src` matchea todo.
- `ToLower` vs. `strings.EqualFold` con plegado Unicode completo: `ToLower` alcanza para nombres de ramas y repos, y es lo que ya usa la resolución de repos "ignoring letter case".

### D6. Teclas

| Tecla | Acción |
|---|---|
| texto imprimible (incluye espacio) | agrega al filtro |
| `Backspace` | borra el último carácter (runa) del filtro |
| `Ctrl-U` | vacía el filtro |
| `↓`, `Ctrl-N` / `↑`, `Ctrl-P` | siguiente / anterior |
| `PgDn` / `PgUp` | una pantalla de filas |
| `Enter` | elige (si hay alguna fila visible) |
| `Esc`, `Ctrl-C` | cancela |

No hay `j`/`k` ni `q`: toda letra va al filtro. Se usa `tea.KeyPressMsg.String()` (`"ctrl+n"`, `"pgdown"`, …) y `Key.Text` para lo imprimible. `WithoutSignalHandler` no hace falta: en modo raw `Ctrl-C` llega como tecla.

### D7. Pantalla alternativa, y dónde se dibuja

`View()` devuelve `AltScreen: true`: el picker usa la pantalla alternativa, y al cerrar la terminal vuelve exactamente a como estaba, con el scrollback intacto. Se dibuja en `a.env.Stdout` y lee de `a.env.Stdin` (en producción, `os.Stdout`/`os.Stdin`, que ya se sabe que son terminales).

Diseño de la pantalla (alto `H`): línea 1 el prompt (`cd> <filtro>` y `N/M` a la derecha), línea 2 el header, líneas 3..`H-1` las filas, línea `H` el estado. Cada línea se recorta a `width` con `textWidth` (el de `table.go`, movido a un paquete chico `internal/textwidth` para que lo usen `cli` y `picker`; corta por grafemas con `clipperhouse/uax29/v2/graphemes`, que ya venía con runewidth y pasa a dependencia directa) y `…` al final si se cortó. Las columnas se alinean con los anchos de **todas** las filas, no solo de las visibles, para que filtrar no haga saltar las columnas; se recalculan cuando llega un `RowUpdate`.

Color: sin color (`a.color()` falso) se dibuja sin SGR. Con color, celdas con su estilo y la fila elegida en video inverso (`\x1b[7m`), recortando antes de aplicar estilos, como hace `renderTable`.

Alternativa descartada: dibujar en línea, debajo del prompt (como `fzf --height`). Deja menos huella visual con pocas filas, pero al cerrar hay que borrar a mano lo dibujado, y un resize en mitad lo rompe, más en la consola de Windows. Se puede revisar más adelante sin cambiar el contrato (la spec pide no dejar nada, no la pantalla alternativa).

### D8. Exit 130 al cancelar

Cancelar no es un error para imprimir, pero `wt cd && make` no debe seguir. 130 ya significa "interrumpido desde la terminal antes de terminar", que es lo que pasó, y es lo que devuelve `fzf` con `Esc` y `Ctrl-C`. Se devuelve sin mensaje en stderr.

Alternativas descartadas: exit 0 (el `&&` seguiría en el directorio equivocado); exit 1 con un mensaje "cancelled" (ensucia la terminal por una acción voluntaria).

### D9. Tests

- **Modelo** (`internal/picker`, sin terminal): tests de tabla sobre `filter`, `moveCursor`, `scroll` y `render` con ancho y alto fijos: cada escenario de "Filter", "Moving the cursor" y "Layout" (recorte a 40 columnas, 50 filas en 20 de alto, emoji alineado), y `render` sin color sin ninguna secuencia ESC.
- **Programa entero**: `picker.Run` con `WithInput` de un `io.Pipe` (se escriben las teclas como bytes: `"bil"`, `"\r"`, `"\x1b"`, `"\x03"`, `"\x1b[B"`) y `WithOutput` a un buffer, con `WithWindowSize(80, 24)`. Verifica elegir, cancelar, y que un `RowUpdate` llega al dibujo.
- **`wt cd` in-process** (`internal/cli/cd_picker_test.go`): el harness con `IsTTY`/`StdinTTY` en true, `Stdin` como pipe con las teclas, y repos reales. Cubre cada escenario de "Opening the picker", "Rows", "Choosing a row", "Cancelling", y los de `navigate` con `--all-repos`. "Choosing before the state is read" usa el `gitRunner` envolvente que ya tienen los tests para bloquear `git status` hasta que el test elige.
- **Sin terminal real** en CI: los tres OS corren lo mismo. Lo único que no cubre un pipe es el teclado real de la consola de Windows y el de una terminal unix en modo raw; queda como verificación manual diferida (ver `tasks.md`).

## Risks / Trade-offs

- [bubbletea v2 con un `io.Reader` que no es terminal se comporta distinto que con la consola real (secuencias de escape vs. eventos de consola en Windows)] → los tests de programa entero validan el modelo y el ciclo; la verificación en consola real de Windows queda marcada **[Windows]**, diferida al pase manual final.
- [Muchas dependencias nuevas de un solo vendor] → son las de la TUI que ya eligió `0001`; se fijan por `go.sum` y el binario sigue siendo uno solo. Se revisa el tamaño del binario en la tarea de la dependencia.
- [El picker cierra antes de que terminen las lecturas de estado, y quedan `git` en vuelo] → se cancela el contexto; `git.Exec` usa `CommandContext`, así que mueren con él antes de que `wt cd` salga.
- [Un `pre-cd` lento después de elegir parece colgado] → igual que `wt cd <target>` hoy: el hook escribe en la terminal normal, porque la pantalla alternativa ya se cerró.
- [`Esc` en algunas terminales llega con demora (se confunde con el inicio de una secuencia)] → bubbletea v2 lo resuelve con su timeout de secuencias; `Ctrl-C` es inmediato.
- [Pantalla alternativa en una terminal sin soporte] → todas las terminales objetivo (Terminal.app, iTerm2, Warp, Windows Terminal, conhost moderno) la soportan; `IsTTY` ya excluye una consola de Windows sin VT.
