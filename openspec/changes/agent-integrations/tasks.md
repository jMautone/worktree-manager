# Tasks

Las decisiones puras se prueban con tests de tabla, sin git ni filesystem: entradas por agente, edición de JSON con orden, `Status`, `AgentEvent` y la elección de `resume`. Los comandos se prueban in-process con repos git reales en directorios temporales (helpers de `harness_test.go` y `export_test.go`). `HOME` y `USERPROFILE` apuntan a un directorio temporal, y el hook recibe un stdin falso. Ningún agente real corre. Así los tests corren igual en los tres OS del CI.

## 1. Estado del agente en el registro

- [x] 1.1 Sumar `AgentState` a `session.State`, y su codificación y decodificación en `record.go`, según D3. Verificar con tests de `session`:
  - Ida y vuelta de `[agent_state]` con y sin `state` y `resume_ref`.
  - Tipo equivocado en una clave: el registro es ilegible.
  - "Unknown keys kept" con `[extra]`.
  - "Agent state keeps the record": `wt mark --clear` no borra un registro que solo tiene `agent_state`.
- [x] 1.2 Implementar `session.AgentEvent` según D3 y "Agent events". Verificar con un test de tabla:
  - `start` con otro agente (reemplaza la tabla) y con el mismo (conserva `state`).
  - `prompt` y `stop` con y sin id.
  - `end` del mismo agente y de otro.
  - Un marcador `user` que nunca cambia, y un marcador de otro agente.
  - Un registro vacío.
  - `false` cuando nada cambia.

## 2. Integraciones

- [x] 2.1 Implementar el árbol JSON que conserva el orden según D2. Verificar con tests de tabla:
  - Ida y vuelta del orden de claves, de números (`1.0`, `1e3`) y de strings con escapes y Unicode.
  - Sangría de dos espacios y salto final.
  - Un archivo vacío, uno que no es objeto, uno truncado y `hooks` que no es objeto: error.
- [x] 2.2 Implementar `internal/integration` (`All`, `Lookup`, `Line`, `Install`, `Uninstall` y `Status`) con las entradas de los cinco agentes según D1. Verificar con tests de tabla por agente:
  - Instalar en un archivo inexistente, en uno con otras claves y otros hooks del mismo evento (quedan antes y en su orden), y en uno con entradas de `wt` de otra versión (`updated`).
  - Instalar dos veces (`unchanged`).
  - Desinstalar dejando `{"model": "opus"}`, o con el archivo propio borrado (`nil`).
  - `Status` en sus cuatro valores.
  - El `commandWindows` de Codex, y el `SessionEnd` de Codex con 3 s.
  - El JSON exacto de Copilot.
  - El `wt.js` embebido, que nombra los tres eventos.
- [x] 2.3 Sumar `wt agent install|uninstall` según D5. Verificar con tests in-process con `HOME`/`USERPROFILE` temporales:
  - "Install one agent", "Agent without integration", "No agent named".
  - "Codex home" y "Files of the user, not of the project".
  - "Claude entries", "Copilot file", "OpenCode plugin".
  - "Other settings kept", "Install twice", "Entries of an older version", "Settings that are not JSON".
  - "Codex asks for approval".
  - "Uninstall keeps the rest", "Owned file deleted", "Nothing to uninstall".
  - "Preview an install", "Install as JSON".
  - Un nombre repetido, y un fallo en el segundo agente: el primero queda y el exit es 1.
  - `wt agent` sin subcomando (help, exit 0).

## 3. El hook

- [x] 3.1 Sumar `git-wt agent hook` según D4. Verificar con tests in-process con stdin falso:
  - "Prompt in a worktree", "Session from the environment", "Corrupt input", "Outside a repository", "Unknown event", "Record locked" (vuelve en menos de un segundo).
  - Los escenarios de "Agent events" de punta a punta.
  - `sessionId` en camelCase (Copilot).
  - Un `WT_SESSION_DIR` que no está bajo `wt/sessions` (se ignora y se usa `cwd`).
  - Que no aparece en `wt --help`, `wt agent --help` ni en las completions.
  - Que stdout y stderr quedan vacíos en todos los casos.
- [x] 3.2 **[Windows]** Probar que el hook corre como proceso real (`cmd /c git-wt agent hook claude stop` con el binario de test en el `PATH`) y marca la sesión. Corre en el job de Windows del PR de release; en el PR al milestone lo cubre `cross-build`.

## 4. Lectores

- [ ] 4.1 Sumar `agent_state` a `wt.session.v1` y a `wt.list.v1` según D7. Verificar con tests in-process de "Agent state as JSON", "Session without agent state" y "Agent state in the list". Además, `MARK`, `statusline` y el brief deben mostrar `💬` sin cambios en su código, con un test por vista.
- [ ] 4.2 Sumar `{agent_state.resume_ref}` al `resume` de los agentes según D6. Verificar con tests de `agent` y de `config`, y con tests in-process de:
  - "Resume by the conversation's id", "No conversation recorded" (aviso; sin aviso con `--json`), "Conversation of another agent", "Variable in command" (también en `context`).
  - Que los presets no usan la variable.
- [ ] 4.3 Sumar la sección `integrations` a `doctor` según D7. Verificar con tests de `doctor` (puros) y con tests in-process de:
  - "Integration installed", "Integration not installed", "Integration out of date", "git-wt not on the PATH", "Agent without integration".
  - Un `settings.json` ilegible (`warning`).
  - El hint de `/hooks` en el `ok` de `codex`.
  - El orden de secciones, con `integrations` después de `agents`.

## 5. Docs e integración

- [ ] 5.1 Escribir el help:
  - `wt agent --help`, `wt agent install --help` y `wt agent uninstall --help`: archivos por agente, eventos, `git-wt` en el `PATH`, la aprobación de Codex con `/hooks`, y que OpenCode no tiene cierre.
  - `{agent_state.resume_ref}` en `wt config --help`.
  - Las completions de `wt agent` (subcomandos y los cinco nombres).

  Verificar con un test de help y uno de completions.
- [ ] 5.2 Actualizar `README.md` y `docs/design/product.md`:
  - §4: la fila de `wt agent install` con `uninstall`, el marcador y lo que no hace.
  - §5: un ejemplo de `resume` con `{agent_state.resume_ref}`.
  - La fila de `agent-integrations` en "M6, desglosado en changes", con las diferencias de `proposal.md` y `run.toml` pasado a `dashboard`.

  Verificar con `grep -n "agent install\|resume_ref\|run.toml" README.md docs/design/product.md`.
- [ ] 5.3 Correr las verificaciones. Que `gofmt` no imprima nada y que no haya fallos:
  - `gofmt -l .`
  - `go vet ./...`, también con `GOOS=windows` y `GOOS=darwin`
  - `go test -race ./...`
  - `openspec validate --all --strict` (CLI 1.13.0)
  - La cross-compilación de los 5 targets de `.goreleaser.yaml`
- [ ] 5.4 **[macOS]** **[Windows]** **[manual]** Con la config real, instalar las cinco integraciones. Trabajar con Claude Code, Codex (aprobando con `/hooks`), Copilot, Gemini y OpenCode en un worktree, y ver 🤖 y 💬 en `wt list` y en `statusline`. Verificar que `wt agent uninstall` deja cada config como estaba. Esta tarea queda diferida al pase manual final, según la política de tests manuales del proyecto.
- [ ] 5.5 Integrar el change:
  - Sumar en `## [Unreleased]` de `CHANGELOG.md`, en *Added*: `wt agent install|uninstall` y sus cinco agentes, el marcador 🤖/💬 del agente, `[agent_state]`, `agent_state` en `wt.session.v1` y `wt.list.v1`, `{agent_state.resume_ref}`, y la sección `integrations` de `doctor`.
  - Usar el PR de la propuesta hacia `m6/orchestration`, titulado `feat(agent-integrations): show whether each agent works or waits`.

  Verificar el título con `git fetch origin && go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<título>"`.

## Workflow follow-up

- Archivar con `/opsx:archive agent-integrations` en el mismo PR, sincronizando las specs, con todas las tareas tildadas y el CI en verde.
- Correr `openspec validate --all --strict` después del archive y commitear en la misma rama.
