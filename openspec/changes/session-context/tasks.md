# Tasks

Las decisiones puras (`session.Blank`, `NextStep`, `FirstLine`, `Note`, `agent.WithContext`, `sessionEnv`) se prueban con tests de tabla, sin git ni filesystem. Los efectos de `Store` se prueban sobre directorios temporales. Los comandos se prueban in-process con repos git reales en directorios temporales (los helpers de `harness_test.go` y `export_test.go`), con editores y agentes de prueba (programas que registran sus argumentos y su entorno, o que reescriben el archivo que reciben), nunca un editor o un agente real. Las horas del diario se fijan con `a.now()` y `TZ`. Así corren igual en los tres OS del CI.

## 1. Contexto y diario en el registro

- [ ] 1.1 Implementar `session.Template`, `Blank`, `NextStep`, `FirstLine` y `Note` según D1. Verificar con tests de tabla: la plantilla, la plantilla con CRLF y con espacios y líneas en blanco al final (`Blank`), contenido vacío, `## Next step` con mayúsculas distintas y espacios finales, sección al final del archivo, sección cortada por `# ` y por `## `, sección vacía, sin sección, cada viñeta (`- `, `* `, `+ `, `1. `, `2) `) y una línea sin viñeta en `FirstLine`, y una nota con offset negativo, positivo y `Z` (`TZ=UTC`).
- [ ] 1.2 Implementar `Store.ContextPath`, `JournalPath`, `ReadContext`, `WriteContext` y `AppendNote` según D1, generalizando `replace` con el patrón del temporal. Verificar con tests de `session` sobre un directorio temporal: escribir (`Updated`), reescribir igual (`Unchanged`), dejar la plantilla (`Deleted`, y el directorio borrado si no queda nada; conservado si hay `session.toml`), sin contexto previo y plantilla (`Unchanged`, sin archivo), lock tomado por otro (`*LockedError`, nada cambia), dos `AppendNote` concurrentes (dos líneas enteras), y que `Archive` y `Discard` mueven y borran `context.md` y `journal.md` con el resto.

## 2. Comandos

- [ ] 2.1 Sumar `wt session note` según D3. Verificar con tests in-process de "Add a note", "Two notes", "Note with a line break", un texto vacío y un tercer argumento (exit 2), "Note in a worktree of another repository", leer el diario sin texto (y sin diario: stdout vacío), "Preview a note" y "Note as JSON", y que `session.toml` no cambia.
- [ ] 2.2 Sumar `wt session edit` según D2, en macOS y Linux. Verificar con tests in-process con `h.stdinTTY = true` y un `GIT_EDITOR` que es una función de shell (`f() { ...; }; f`, como en los tests de `merge-steps`): "Write a context", "Context left as the template", "Editor that fails", "Edit without a terminal", "Editor from git's configuration" (con `core.editor` y sin `GIT_EDITOR`, `VISUAL` ni `EDITOR`), un contexto borrado (`deleted context`), uno sin cambios (`context unchanged`), un `session.toml` ilegible que no frena, `--dry-run` (`would edit context`, el editor no corre) y `--json`; y que el directorio temporal no queda.
- [ ] 2.3 **[Windows]** El editor por `cmd.exe` según D2. Verificar con tests in-process con un editor `.cmd` que reescribe el archivo, con una ruta temporal con espacios (`TMP` apuntando a un directorio con espacio). Corren en el job de Windows del PR de release; en el PR al milestone los cubre `cross-build`.

## 3. Brief y documento

- [ ] 3.1 Leer el contexto en `readSession` y sumar `next`, `context` y `journal` al brief, y `context_file`, `journal_file` y `next_step` a `wt.session.v1`, según D4. Verificar con tests in-process de "Brief with a next step", "Brief without context", "Show a session" (las dos rutas nuevas), "Next step as JSON", "Context without a next step", un `context.md` ilegible (warning, sin `next`, exit 0), "Worktree created before sessions" (los tres campos), y que los golden tests existentes del brief solo cambian donde hay contexto.

## 4. El agente ve la sesión

- [ ] 4.1 Implementar `sessionEnv` y pasarlo a `runExec` y a la corrida de `session run` según D5. Verificar con tests in-process de "Environment of an agent", "Environment of a command", "No session variables in hooks", una variable de sesión pisada por el `env` del agente, `wt resume` y `wt session run` con un agente que registra su entorno, y un test de `config` que fija que `WT_SESSION`, `WT_SESSION_DIR` y `WT_CONTEXT_FILE` no resuelven a ninguna clave.
- [ ] 4.2 Sumar `{context_file}` a `hook.Vars` (salvo `pre-create`) y a los valores de hooks, agentes y aliases según D6. Verificar con tests de "Context file in a hook", "Context file before create", un alias que usa `{context_file}` y un `resume` de agente que lo usa.
- [ ] 4.3 Sumar el campo `context` (clave `agents.<name>.context`, lista de argumentos, `NoEnv`, fuera de `.wt.toml`, plantillas) y `agent.WithContext`, con el preset de `claude`, según D7. Verificar con tests de `config` y de `agent` de "Agent with context arguments", "Preset without configuration" (las dos líneas nuevas), un elemento vacío de `context` (exit 1, nombra el campo), y con tests in-process de "Context arguments with a context" y "Context arguments without a context" en `wt resume`, `wt create --agent` y `wt session run`.

## 5. Docs e integración

- [ ] 5.1 Escribir el help según D8: `wt session --help`, `wt session note --help` y `wt session edit --help` (plantilla, editor, diario, y el aviso de `--continue` del preset `claude`), y `context` en `wt config --help`. Sumar las completions de "Subcommands of session". Verificar con el test de help existente y con el escenario de completions.
- [ ] 5.2 Actualizar `README.md` y `docs/design/product.md`: §4 (filas de `wt session note`/`edit` y el brief), §5 (`context` en el ejemplo de `[agents.claude]` y `{context_file}` en la tabla de variables) y la fila de `session-context` en "M6, desglosado en changes" (las diferencias de `proposal.md`). Verificar con `grep -n "context_file\|session note\|session edit" README.md docs/design/product.md`.
- [ ] 5.3 Correr `gofmt -l .`, `go vet ./...` (también con `GOOS=windows`), `go test -race ./...`, `openspec validate --all --strict` (CLI 1.13.0) y la cross-compilación de los 5 targets de `.goreleaser.yaml`. Verificar que gofmt no imprime nada y que no hay fallos.
- [ ] 5.4 **[macOS]** **[Windows]** **[manual]** Con la config real, escribir el contexto de una sesión con `wt session edit` (VS Code con `--wait` en los dos OS), agregar notas, y retomarla con `wt resume` y con `wt resume --in warp`: el brief muestra `next`, y Claude Code arranca con el contexto en su prompt. Diferida al pase manual final, según la política de tests manuales del proyecto.
- [ ] 5.5 Integrar el change:
  - Sumar en `## [Unreleased]` de `CHANGELOG.md`, en *Added*: `context.md` y `journal.md` por sesión, `wt session edit` y `wt session note`, `next` en el brief y los campos nuevos de `wt.session.v1`, `WT_SESSION`/`WT_SESSION_DIR`/`WT_CONTEXT_FILE`, `{context_file}`, y `context` en `[agents.<name>]` con el preset de `claude`.
  - Usar el PR de la propuesta hacia `m6/orchestration`, titulado `feat(session-context): keep a session's goal and next step`.

  Verificar el título con `git fetch origin && go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<título>"`.

## Workflow follow-up

- Archivar con `/opsx:archive session-context` en el mismo PR, sincronizando las specs, con todas las tareas tildadas y el CI en verde.
- Correr `openspec validate --all --strict` después del archive y commitear en la misma rama.
