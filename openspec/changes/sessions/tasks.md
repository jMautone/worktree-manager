# Tasks

Los tests de `internal/session` y de las funciones puras de `internal/cli` (brief, orden del picker) son de tabla, sin git. Los de los comandos son in-process con repos git reales en directorios temporales (los helpers de `harness_test.go`, `create_test.go` y `export_test.go`), con agentes de prueba que son programas del propio test (`git`, `echo` o un helper que escribe su entorno), nunca un agente real, y con un reloj inyectado (`app.now`) para los tiempos. Así corren igual en los tres OS del CI. El picker se prueba como ya lo hace `cd_picker_test.go`.

## 1. El registro de una sesión

- [x] 1.1 Sumar `Agent`, `Created` y `LastUsed` a `session.State` según D1: `Decode` (tipos y errores), `Record.With` (se escriben solo si no son cero; el registro con alguno no está vacío), `Clone`, y las funciones `Touch` y `Born`. Verificar con tests de tabla de `record_test.go`: ida y vuelta de los tres campos, `created = "ayer"` rechazado con el nombre de la clave, un registro con solo `last_used` que no se borra, y `Touch` truncando al segundo en UTC sin tocar marcador ni variables.
- [x] 1.2 Sumar `Store.Discard` según D2. Verificar con tests de `store_test.go`: borra el directorio con todo adentro, no falla sin registro, y espera el lock como `Archive`.

## 2. `session.archive`

- [x] 2.1 Registrar `session.archive` en `config.Keys` y cambiar el nombre de la variable de entorno a `.` → `_` según D2. Verificar con tests de `config` de los escenarios "Session archive", "Repository sets session.archive" y "Key of a table from the environment", y que `WT_HOOKS_POST_CREATE` sigue sin efecto.
- [x] 2.2 Hacer que `app.archive` borre en vez de archivar con `session.archive = false`, en `remove`, `merge`, `prune` y `create`. Verificar con tests in-process de "Delete instead of archiving" y del mismo caso con `wt prune` (registro de un worktree borrado con git) y con `wt merge`.

## 3. Crear y saltar sellan la sesión

- [x] 3.1 Escribir el registro en `wt create` con `Born` según D3, después de `archiveLeftover` y antes de `post-create`, con `--agent` guardado y un error como warning. Verificar con tests in-process de "Record of a new worktree", "Raw command records no agent", "Preview writes no record", "Session keys" y de un `post-create` con `wt session show @ --json` que ya ve `created`. Ajustar los tests de `branch-state` que asumían que `wt create` no deja registro (por ejemplo, "Empty record deleted" pasa a un worktree de `git worktree add`), sin cambiar lo que prueban, y sumar "Session keys keep the record".
- [x] 3.2 Sellar `last_used` en `wt cd` según D3: `containingWorktree` extraído de `planCD`, `Store` con `LockWait` de 250 ms, warning ante cualquier error, nada con `--dry-run`. Verificar con tests in-process de "Jump records the use", "Jump with an unreadable record", "Jump outside any worktree" y "Preview a jump" de `sessions`, más `wt cd -` y la elección del picker; y que los tests existentes de `navigate` y `picker` siguen pasando sin cambios.

## 4. El brief y `wt session show`

- [x] 4.1 Implementar `Brief`, `briefOf` y `Render` según D6. Verificar con tests de tabla sin git: el escenario "Brief of a session", "Clean worktree without agent", `(detached)`, upstream `gone`, worktree de otro repo con título `repo:NAME`, y las líneas extra con `full` (`vars` ordenadas, `created`, `last used`, `record`).
- [x] 4.2 Sumar `sessionFields` a `wt list --json` según D8. Verificar con tests in-process de "Session fields as JSON", con y sin `--all-repos`, y que un registro ilegible deja los tres en `null` con el warning de siempre.
- [x] 4.3 Implementar `wt session` y `wt session show [--json]` según D7. Verificar con tests in-process de "Showing a session" ("Show a session", "Missing target"), "Worktree created before sessions", "Session as JSON", un registro ilegible (exit 1), un worktree con el directorio borrado, `wt session` sin subcomando (help, exit 0) y un subcomando desconocido (exit 2).

## 5. `wt resume`

- [x] 5.1 Implementar `agent.PlanResume` según D4. Verificar con tests de tabla: `--no-agent`; `--agent` con nombre, sin nombre con `agent` puesto y sin `agent` (exit 2); agente guardado definido y no definido (`UndefinedError` con los nombres ordenados); sin agente; `resume` vacío; y `--fresh` con y sin agente.
- [x] 5.2 Partir `cdTo` en `prepareCD`, `enterCD` y `finishCD`, y extraer `runExec` de `create.go`, según D5, sin cambiar el comportamiento. Verificar con los tests existentes de `cd`, `create` y `agents`, sin tocarlos.
- [x] 5.3 Implementar `wt resume <target>` según D4 y D5: flags y errores de uso, resolución (`-` exit 2, repo → worktree principal, bare exit 3), shell integration, registro ilegible, hooks, directiva, sello, brief, `post-cd`, agente y exit code. Verificar con tests in-process de "Resume command line", "Resume target", "Resuming a session" y "Agent of a resume" (todos sus escenarios), con agentes de prueba definidos en la config del test.
- [x] 5.4 Implementar el picker de `wt resume` según D9: `orderByUse` puro y `pickSet` con orden. Verificar con un test de tabla de `orderByUse` (más reciente primero, ceros al final en el orden de `list`, registro ilegible como cero) y con tests del picker de "Most recent first", "Cancel" y "No terminal".
- [x] 5.5 `--dry-run` y `--json` de `wt resume` según D5. Verificar con tests in-process de "Preview a resume", "Resume as JSON" y de `--json --no-agent --dry-run`, comprobando que el registro no cambia.
- [x] 5.6 Completions de `wt resume` y `wt session show`. Verificar con tests del escenario "Agents for resume", de que `-` no se ofrece para `wt resume`, de `wt session ` (ofrece `show`), y de que pedir completions no cambia ningún registro.

## 6. Windows y verificación manual

- [x] 6.1 _(Escrito y compila con `GOOS=windows go vet`; corre en el CI de Windows con `release/v1.0.0`.)_ **[Windows]** Verificar con un test que corre solo en Windows (`resume_windows_test.go`) que `wt resume feat` corre el `resume` de un agente instalado como `fakeagent.cmd` en un directorio que el test pone primero en `PATH`, y devuelve su exit code. Escribir y compilar con `GOOS=windows go vet ./...`; corre en el CI de Windows, que llega con `release/v1.0.0`. En los PR a `m5/sessions` solo lo cubre `cross-build`.
- [x] 6.2 _(Diferida al pase manual final, según la política de tests manuales del proyecto.)_ **[macOS]** **[Windows]** **[manual]** Con `agent = "claude"` y Claude Code instalado, correr `wt create feat -a`, salir, y al rato `wt resume` desde otro directorio (en zsh en macOS y en pwsh en Windows). Verificar que el picker pone `feat` primero, que el brief queda visible arriba de Claude Code, que Claude Code retoma la conversación anterior, que Ctrl-C le llega a él y no corta `wt`, y que al salir la shell queda en el worktree. Diferida al pase manual final, según la política de tests manuales del proyecto.

## 7. Docs e integración

- [x] 7.1 Escribir el help según D11: `wt resume --help`, `wt session --help`, `wt session show --help`, la línea del registro en `wt create --help` y `wt cd --help`, y `session.archive` en `wt config --help`. Verificar con el test de help existente y un test que `wt resume --help` menciona `--fresh`, `--no-agent`, `--agent=<name>` y `wt session show`.
- [x] 7.2 Actualizar `README.md` y `docs/design/product.md` según D11: §4 (`wt resume` con `--agent`, `wt session show` con `--json`) y la fila de `sessions` en "M5, desglosado en changes" (las cuatro diferencias de `proposal.md`). Verificar con `grep -n "wt resume\|session show\|session.archive" README.md docs/design/product.md`.
- [x] 7.3 Correr `gofmt -l .`, `go vet ./...` (también con `GOOS=windows`), `go test -race ./...`, `openspec validate --all --strict` (CLI 1.13.0) y la cross-compilación de los 5 targets de `.goreleaser.yaml`. Verificar que gofmt no imprime nada y que no hay fallos.
- [x] 7.4 Integrar el change:
  - Sumar en `## [Unreleased]` de `CHANGELOG.md`, en *Added*: `wt resume` (picker por último uso, brief, retomar el agente, `--fresh`, `--no-agent`, `--agent`), `wt session show` con `wt.session.v1`, `agent`/`created`/`last_used` en el registro y en `wt list --json`, y `session.archive`; en *Changed*: `wt create` escribe el registro de la sesión y `wt cd` sella su último uso.
  - Usar el PR de la propuesta hacia `m5/sessions`, titulado `feat(sessions): resume a worktree and its agent with wt resume`.

  Verificar el título con `git fetch origin && go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<título>"`.

## Workflow follow-up

- Archivar con `/opsx:archive sessions` en el mismo PR, sincronizando las specs, con todas las tareas tildadas y el CI en verde.
- Correr `openspec validate --all --strict` después del archive y commitear en la misma rama.
