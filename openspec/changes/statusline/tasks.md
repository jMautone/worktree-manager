# Tasks

Los tests de `internal/statusline` son de tabla, sin git. Los del comando son in-process con repos git reales en directorios temporales (los helpers de `list_test.go`, `list_state_test.go` y `export_test.go`), y para el presupuesto usan un `gitRunner` que bloquea `git status` hasta que se cancela el `context`, como los del picker. Así corren igual en los tres OS del CI. Lo que un test no cubre es un prompt real y la statusline de Claude Code; queda en 5.3, diferido al pase manual final.

## 1. Lecturas compartidas con `wt list`

- [x] 1.1 Partir `readState` (`internal/cli/state.go`) en `readChanges`, `readOperation`, `readCommit` y `readBaseState`, según D1, sin cambiar lo que `wt list` lee ni en qué orden. Verificar con todos los tests existentes de `wt list` y del picker en verde, sin tocarlos.
- [x] 1.2 Sumar `cmd.WaitDelay = 100 * time.Millisecond` en `git.Exec.Run`, según D2. Verificar con un test de `internal/git` que corre, con un `context` cancelado a los 50 ms, un `git` cuyo hijo hereda stdout y duerme 5 s (un alias `!sh -c 'sleep 5 &'`, o un helper equivalente en Windows), y que `Run` vuelve en menos de 1 s.

## 2. La línea como lógica pura (`internal/statusline`)

- [x] 2.1 Implementar `Parts`, `Default` y `Finish` según D3. Verificar con tests de tabla de "Default line" (worktree ocupado, `(detached)`, `(bare)`, `gone` y `rebasing` en orden, `=` omitido en base y upstream) y de `Finish` (espacios repetidos, espacios en los extremos, `partial` con y sin línea, solo `…`).
- [x] 2.2 Implementar `Vars` y `Values` según D3 y D4. Verificar con tests de tabla: cada variable del spec con su valor, `{var.ticket}` puesto y sin poner, `{base_counts}` y `{upstream_counts}` con `=`, `{nope}` y `{var.Ticket}` rechazados por `template.ParseVars`.
- [x] 2.3 Implementar `ParseTimeout`. Verificar con tests de tabla: `500ms`, `2s` y `1500ms` válidos; `2`, `0ms`, `-1s`, `1.5s`, `1m` y vacío rechazados.

## 3. `wt statusline` (`internal/cli/statusline.go`)

- [x] 3.1 Registrar el comando con `--format` y `--timeout`, validar ambos antes de leer nada (D4), y resolver repo, worktree actual y config en silencio (D5). Verificar con tests in-process de "Worktree described" (los cuatro escenarios), "Unknown variable", "Invalid template outside a repository", "Invalid timeout" e "Invalid configuration".
- [x] 3.2 Leer las partes en paralelo bajo el deadline, armar `Parts` y escribir la línea, según D1 y D3. Verificar con tests in-process de "Default line" ("Busy worktree", "Detached HEAD", "Upstream gone and merge stopped"), de "Template" ("Name and branch", "Empty variable leaves no gap", "Variable of the record") y de "Reading the state" ("No remote contacted", con un `origin` que no es alcanzable).
- [x] 3.3 Cortar por tiempo según D1 y D2. Verificar con tests in-process de "Time budget" ("Changes too slow" con el `gitRunner` que bloquea `status`, que la línea es `feat ↑3 …` y que vuelve en menos de 1 s; "Everything read in time") y, con el `git` real y un `--timeout 1ms`, que `<git-dir>/index.lock` no existe después y que no quedó ningún proceso hijo vivo.
- [x] 3.4 Silencio y color según D5. Verificar con tests in-process de "Quiet output" ("Unreadable record", "Base not found", "No color in a terminal" con `IsTTY` en true), con stderr vacío en todos.
- [x] 3.5 `--json` y `--dry-run` según D6. Verificar con tests in-process de "JSON output of statusline" (los tres escenarios) y "Dry run of statusline".
- [x] 3.6 Escribir el help de `wt statusline`: la línea por defecto, las variables de `--format`, la limpieza de espacios, `--timeout` y el `…`, y que fuera de un repo imprime una línea vacía. Verificar con el test de help existente y un test que el help menciona `{base_counts}`, `--timeout` y `…`.

## 4. Windows

- [x] 4.1 _(Escrito y compila con `GOOS=windows go vet`; corre en el CI de Windows con `release/v0.4.0`.)_ **[Windows]** Verificar con un test que corre solo en Windows (`statusline_windows_test.go`) el escenario "Budget run out (Windows)" con el `git` real: un repo cuyo `git status` se frena con un `core.fsmonitor` que duerme, `--timeout 200ms`, la línea termina en `…` y no queda ningún `git.exe` hijo vivo. Corre en el CI de Windows, que llega con `release/v0.4.0`; en los PR a `m4/session-state` solo lo cubre `cross-build`.

## 5. Docs e integración

- [x] 5.1 Actualizar `docs/design/product.md` §4 (la fila de `wt statusline` con `--timeout`) y el `README.md`: `wt statusline` en la lista de comandos y la sección "Prompt and status line" de D8. Verificar con `grep -n "statusline" docs/design/product.md README.md` y que cada snippet del README nombra `git-wt statusline`.
- [x] 5.2 _(Corrido en Linux: gofmt, vet (también con `GOOS=windows`), `go test -race`, validate 1.13.0 sin fallos y la cross-compilación de los 5 targets. macOS y Windows los cubre el CI.)_ Correr `gofmt -l .`, `go vet ./...` (también con `GOOS=windows`), `go test -race ./...`, `openspec validate --all --strict` (CLI 1.13.0) y la cross-compilación de los 5 targets de `.goreleaser.yaml`. Verificar que gofmt no imprime nada y que no hay fallos nuevos.
- [x] 5.3 _(Diferida al pase manual final, según la política de tests manuales del proyecto.)_ **[Windows]** **[manual]** Usar `git-wt statusline` en un prompt real (zsh en macOS, pwsh en Windows Terminal) y como `statusLine` de Claude Code: entrar y salir de worktrees, ensuciar uno, y salir de todo repo. Verificar que la línea cambia, que fuera de un repo no queda nada, y que el prompt no se traba. Diferida al pase manual final (ver la política de tests manuales del proyecto).
- [x] 5.4 _(El PR #43 ya tiene el título.)_ Integrar el change:
  - Sumar en `## [Unreleased]` de `CHANGELOG.md`, en *Added*: `wt statusline` con la línea por defecto, `--format` y sus variables, `--timeout` (500 ms por defecto, `…` cuando se agota), la salida vacía fuera de un repo y `wt.statusline.v1`.
  - Abrir el PR hacia `m4/session-state` titulado `feat(statusline): show the current worktree in one line`.

  Verificar el título con `git fetch origin && go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<título>"`.

## Workflow follow-up

- Archivar con `/opsx:archive statusline` en el mismo PR, sincronizando las specs, con todas las tareas tildadas y el CI en verde.
- Correr `openspec validate --all --strict` después del archive y commitear en la misma rama.
