# Tasks

Los tests in-process corren contra repos git reales en directorios temporales, con los helpers de `list_test.go`, `lock_test.go` y `remove_test.go`, y el reloj fijo del harness (`Env.Now`), así `marker.time` y los nombres del archivo son exactos. Ninguna tarea necesita verificación a mano: lo que cambia por OS (reemplazo atómico, rutas sin mayúsculas, ancho en la tabla) lo cubre el CI en los tres OS.

## 1. Decisión pura

- [x] 1.1 Implementar `session.ValidKey`, `session.ValidText`, `Decode`, `Record.With` y `Encode` en `internal/session` según D2. Verificar con tests de tabla: claves válidas e inválidas (mayúscula, dígito inicial, 65 caracteres, `.`); textos con salto de línea, tab, DEL y un C1; decodificar marcador y variables; `schema` ausente, `wt.session.v2`, TOML inválido y `marker.text` no string dan `UnreadableError`; una clave raíz y una tabla `[agent_state]` desconocidas sobreviven a `With` + `Encode`; "vacío" solo cuando no queda nada más que `schema`.
- [x] 1.2 Implementar `ParseMark` y `ParseVar` según D4, con el texto de las líneas de salida y su forma `would `. Verificar con tests de tabla: cada error de uso de las specs "Marking a worktree", "Clearing a marker", "Variable names and values", "Reading a variable" y "Setting and unsetting variables" (texto vacío, `--clear` con texto, tercer argumento, clave repetida en las dos formas, lectura mezclada), el corte en el primer `=` y el orden de las líneas.
- [x] 1.3 Implementar `worktree.AssignIDs` y el campo `Worktree.ID` según D1. Verificar con tests de tabla: `main` para el principal; el id por ruta; sin mayúsculas en `darwin` y `windows` y exacta en `linux`; una ruta sin entrada deja `ID` vacío.
- [x] 1.4 Implementar `template.Vars` y `ParseVars` según D5. Verificar con tests de tabla: `{var.ticket}` con y sin filtros; `{var.Ticket}` y `{var.}` inválidos nombrando la expresión; `{marker}`; que `Parse` de `worktree_path` sigue rechazando `{var.x}`.

## 2. Bordes

- [x] 2.1 Implementar `git.AdminEntries` según D1. Verificar con tests sobre repos reales: dos worktrees vinculados; uno movido con `git worktree move` conserva su id; uno cuyo directorio se borró sigue con su id; con `worktree.useRelativePaths=true` (saltear si el git del runner es anterior a 2.48); un repo sin `worktrees/` da lista vacía.
- [x] 2.2 Implementar `session.Store` (`Load`, `Update`, `Archive`) según D3. Verificar con tests en directorios temporales: el archivo se crea con sus directorios; `Update` que deja vacío borra el archivo y el directorio; `Archive` mueve a `archive/<id>-<hora>` y suma `-2` en una colisión; `Load` de un archivo ausente; un lock existente falla en 2 s con `LockedError` y no toca el archivo; 20 `Update` concurrentes sobre claves distintas dejan las 20 (con `-race`).

## 3. Comandos (`branch-state`)

- [x] 3.1 Implementar `wt mark` según D4, con su help. Verificar con tests in-process de cada escenario de "Worktree record", "Record format", "Reading a record", "Target of mark and var", "Marking a worktree", "Reading a marker" y "Clearing a marker".
- [x] 3.2 Implementar `wt var` según D4, con su help. Verificar con tests in-process de cada escenario de "Variable names and values", "Listing variables", "Reading a variable" y "Setting and unsetting variables", y "Concurrent writes" con dos invocaciones in-process en goroutines.
- [x] 3.3 Implementar `--json` y `--dry-run` de los dos. Verificar con tests in-process "Mark as JSON", "Variables as JSON", "Preview a marker", el dry-run de `wt var` sin escribir, y que `--dry-run` con un registro ilegible falla con exit 1.
- [x] 3.4 Implementar las completions según D4. Verificar con tests in-process "Keys of a worktree", "Main worktree offered", un worktree de otro repo con su descripción, y que un registro ilegible no escribe nada en la terminal.
- [x] 3.5 Verificar "Marking runs no hook" con un test in-process.

## 4. `wt list` (`list-worktrees`)

- [x] 4.1 Cambiar `renderTable` a `runewidth` con la condición fija de D7, registrando la dependencia en `go.mod`. Verificar con el test "Alignment with color" existente en verde, un test nuevo "Alignment with an emoji" con `🤖`, `👩‍💻` y `⏸️`, y uno que corre con `LANG=ja_JP.UTF-8` y las flechas siguen alineadas.
- [x] 4.2 Sumar la columna `MARK`, la lectura de los registros en `a.readStates` y los campos `marker` y `vars` de `wt.list.v1` según D7. Verificar con tests in-process "Header", "Marked worktree", "Marker in every repository", "Unreadable record in the table", "Branch state as JSON", y los tests existentes de `wt list` en verde.
- [x] 4.3 Actualizar el help de `wt list` (la columna `MARK`). Verificar con el test de help existente.

## 5. Hooks (`hooks`)

- [x] 5.1 Pasar `hook.Vars` a `template.Vars` y validar la config con `ParseVars` según D5. Verificar con un test in-process "Invalid variable name" y los tests existentes de config y hooks en verde.
- [x] 5.2 Sumar `a.stateVars` a los valores de los hooks en `cd`, `create`, `merge`, `remove` y `step` según D6. Verificar con tests in-process "Marker and variable in a hook", "Variable not set", "Values after the archive" y un registro ilegible que avisa y deja correr el hook.

## 6. Ciclo de vida (`remove-worktree`, `create-worktree`)

- [x] 6.1 Archivar en `wt remove` y en el camino de `wt merge` según D8. Verificar con tests in-process "Archive of a removed worktree", "Remove a marked worktree", "Same name again", "Merge that removes", "Preview a removal", y que un fallo de git al borrar deja el registro.
- [x] 6.2 Archivar en `wt prune` los podados y los huérfanos según D8. Verificar con tests in-process "Prune a marked worktree", "Record of a worktree removed by git", que `main` nunca se archiva y que `--dry-run` no archiva.
- [x] 6.3 Archivar en `wt create` el registro sobrante del id nuevo según D8. Verificar con un test in-process "Record left by git" y que `--dry-run` no archiva.

## 7. Docs e integración

- [x] 7.1 Actualizar `docs/design/product.md` §4 (la fila de `wt mark` / `wt var` con la forma final: `wt mark <name> [<text>] [--clear]`, `wt var <name> [<k>[=<v>]...] [--unset <k>]`) y la lista de comandos de `README.md`. Verificar con `grep -n "wt mark\|wt var" docs/design/product.md README.md`.
- [x] 7.2 _(Corrido en Linux: gofmt, vet (también con `GOOS=windows`), `go test -race`, validate 1.13.0 sin fallos y la cross-compilación. macOS y Windows los cubre el CI.)_ Correr `gofmt -l .`, `go vet ./...` (también con `GOOS=windows`), `go test -race ./...`, `openspec validate --all --strict` (CLI 1.13.0) y la cross-compilación de los 5 targets de `.goreleaser.yaml`. Verificar que gofmt no imprime nada y que no hay fallos nuevos.
- [x] 7.3 _(El PR #38 ya tiene el título.)_ Integrar el change:
  - Sumar en `## [Unreleased]` de `CHANGELOG.md`, en *Added*: `wt mark` y `wt var`, la columna `MARK` de `wt list`, los campos `marker` y `vars` de `wt.list.v1`, y las variables `{marker}` y `{var.<key>}` de los hooks; en *Changed*: que `wt remove`, `wt merge`, `wt prune` y `wt create` archivan el estado del worktree.
  - Abrir el PR titulado `feat(branch-state): add wt mark and wt var [v0.4.0-alpha.3]`.

  Verificar el título con `git fetch origin && go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<título>"`.

## Workflow follow-up

- Archivar con `/opsx:archive branch-state` en el mismo PR, sincronizando las specs, con todas las tareas tildadas y el CI en verde.
- Correr `openspec validate --all --strict` después del archive y commitear en la misma rama.
