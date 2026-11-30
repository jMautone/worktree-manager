# Tasks

Los tests del modelo corren sin terminal; los de programa entero y los in-process de `wt cd` le pasan las teclas por un `io.Pipe` y dibujan en un buffer, con `IsTTY`/`StdinTTY` en true y repos git reales en directorios temporales (helpers de `cd_test.go`, `list_test.go` y `export_test.go`). Así corren igual en los tres OS del CI. Lo único que un pipe no cubre es el teclado de una terminal real; queda en 6.3, diferido al pase manual final.

## 1. Dependencia y piezas compartidas

- [x] 1.1 _(El binario de linux/amd64 pasa de 9,5 MB a 11,8 MB.)_ Sumar `charm.land/bubbletea/v2` v2.2.0 con `go get` según D1 y anotar en el PR el tamaño del binario antes y después. Verificar con `go mod tidy` sin cambios pendientes, `go build ./...` y `GOOS=windows go build ./...`.
- [x] 1.2 Mover `textWidth` y la condición de runewidth de `internal/cli/table.go` a `internal/textwidth` (con una función `Truncate(s string, w int) string` que corta por ancho visible y agrega `…`), según D7. Verificar con los tests existentes de alineación de `wt list` en verde y tests de tabla de `Truncate` con ASCII, emoji, `⏸️` y un ancho menor que el primer carácter.

## 2. Modelo del picker (`internal/picker`)

- [x] 2.1 Implementar `Row`, `Cell`, `New`, el filtro (`match`, visibles, cursor al primero en cada cambio) según D2 y D5. Verificar con tests de tabla de los escenarios de "Filter": por nombre, por rama, por marcador, dos palabras, nada coincide, `Ctrl-U`, `Backspace` sobre una runa multibyte, y que el orden se mantiene.
- [x] 2.2 Implementar el cursor y el scroll según D6. Verificar con tests de tabla de "Moving the cursor" (abajo y arriba con tope, `Ctrl-N`/`Ctrl-P`, `PgDn`/`PgUp`, tecla ignorada) y "More rows than fit" (50 filas, 20 de alto, la fila 30 visible).
- [x] 2.3 Implementar `render` según D7: prompt con `N/M`, header, filas con la columna de cursor `>`, línea de estado, anchos de todas las filas, recorte al ancho, video inverso solo con color. Verificar con tests de tabla de "Layout" (header sin `REPO`/`HEAD`/`PATH`, con `REPO` en todos los repos, emoji alineado, ruta y asunto en el estado, 40 columnas) y "Picker without color" (ninguna secuencia ESC).
- [x] 2.4 Implementar `Update` (teclas, `tea.WindowSizeMsg`, `RowUpdate`, `Enter` con y sin filas visibles, `Esc`, `Ctrl-C`) y `Run` según D2. Verificar con tests de programa entero por `io.Pipe` y `WithWindowSize(80, 24)`: elegir devuelve el índice original con un filtro activo; `Esc` y `Ctrl-C` devuelven `ok=false`; `Enter` sin filas no cierra; un `RowUpdate` cambia lo dibujado; la salida termina saliendo de la pantalla alternativa.

## 3. Filas para el picker (`internal/cli`)

- [x] 3.1 Separar de `readStates` la lectura del registro y agregar `readStatesEach` con un callback por worktree, según D4. Verificar con los tests existentes de `wt list` (incluidos "Unreadable record in the table" y los de estado) en verde, y un test de `readStatesEach` que recibe un callback por job con su índice.
- [x] 3.2 Implementar el armado de filas del picker (`pickerColumns`, conversión de `cell` a `picker.Cell`, `Search` y `Status`) y la goroutine que manda `RowUpdate` y junta warnings, según D4. Verificar con tests in-process de "Rows": repo actual, todos los repos desde afuera, `--all-repos` desde adentro, `-C`, y que un repo ilegible se omite con warning.

## 4. `wt cd` sin target (`navigate`, `picker`)

- [x] 4.1 Cambiar `Args` a cero o un argumento, sumar `--all-repos` y el orden de chequeos de D3, extrayendo `a.cdTo`. Verificar con tests in-process de "Targets" (los cuatro escenarios), "Every repository in the picker", "Not a terminal", "Output to a pipe", "JSON without a target", "Without the function", y los errores de "Rows" (sin roots fuera de un repo, `--all-repos` sin roots, ningún repo bajo las raíces); y todos los tests existentes de `wt cd` en verde.
- [x] 4.2 Conectar el picker: elegir pasa por `a.cdTo` con el worktree de la fila, cancelar devuelve 130 sin mensaje, y las warnings de la lectura se escriben después de cerrar. Verificar con tests in-process de "Choosing a row" (elegir, hooks, `--dry-run`, directorio borrado, mismo nombre en dos lugares), "Cancelling" (`Esc`, `Ctrl-C` sin hooks), "Warning after closing", "Choosing before the state is read" (con el `gitRunner` que bloquea `git status` hasta que el test elige) y "State filled in".
- [x] 4.3 Actualizar el help de `wt cd` (`cd [<target>]`, el párrafo del picker, sus teclas y `--all-repos`). Verificar con el test de help existente y un test que el help menciona `--all-repos` y `Esc`.

## 5. Shells

- [x] 5.1 _(En este runner solo hay bash; zsh, fish y pwsh los corre el CI.)_ Verificar que la función de cada shell deja el picker usable: un test por shell real (zsh, bash, fish, pwsh, los que el runner tenga, como los de `shell_test.go`) que corre `wt cd --dry-run < /dev/null` a través de la función y obtiene exit 2, y que el script no redirige stdout ni stdin de `git-wt`. Verificar con esos tests en verde.

## 6. Docs e integración

- [x] 6.1 Actualizar `docs/design/product.md` §4 (la fila de `wt cd` con `--all-repos`) y el `README.md` (el picker en la lista de comandos). Verificar con `grep -n "all-repos" docs/design/product.md README.md`.
- [x] 6.2 _(Corrido en Linux: gofmt, vet (también con `GOOS=windows`), `go test -race`, validate 1.13.0 sin fallos y la cross-compilación. macOS y Windows los cubre el CI.)_ Correr `gofmt -l .`, `go vet ./...` (también con `GOOS=windows`), `go test -race ./...`, `openspec validate --all --strict` (CLI 1.13.0) y la cross-compilación de los 5 targets de `.goreleaser.yaml`. Verificar que gofmt no imprime nada y que no hay fallos nuevos.
- [x] 6.3 _(Diferida al pase manual final, según la política de tests manuales del proyecto.)_ **[Windows]** **[manual]** Abrir el picker en una terminal real en macOS (Terminal.app o Warp) y en Windows (Windows Terminal con pwsh): filtrar, moverse, elegir, cancelar con `Esc` y `Ctrl-C`, y achicar la ventana con el picker abierto. Verificar que la shell queda en el worktree elegido y que la terminal queda limpia. Diferida al pase manual final (ver la política de tests manuales del proyecto).
- [x] 6.4 _(El PR #42 ya tiene el título.)_ Integrar el change:
  - Sumar en `## [Unreleased]` de `CHANGELOG.md`, en *Added*: el picker de `wt cd` sin argumento (filtro, teclas, estado en vivo) y `wt cd --all-repos`; en *Changed*: que `wt cd` sin argumento en una terminal ya no es un error de uso.
  - Abrir el PR hacia `m4/session-state` titulado `feat(picker): pick a worktree with wt cd`.

  Verificar el título con `git fetch origin && go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<título>"`.

## Workflow follow-up

- Archivar con `/opsx:archive picker` en el mismo PR, sincronizando las specs, con todas las tareas tildadas y el CI en verde.
- Correr `openspec validate --all --strict` después del archive y commitear en la misma rama.
