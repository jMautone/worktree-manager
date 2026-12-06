# Tasks

Lo puro se prueba con tests de tabla, sin git ni filesystem: las filas de `integration` con el JSON de la documentación de cada agente, y `AgentEvent` con los eventos que esas filas arman. Los comandos se prueban in-process con repos git reales en directorios temporales, como en `agent-loose-ends`. El hook recibe un stdin falso con el JSON camelCase de Copilot. `HOME` y `USERPROFILE` apuntan a un directorio temporal. No corre ningún agente real.

## 1. La tabla por integración

- [ ] 1.1 Sumar `integration.Input`, sus helpers y `LooseEnds` con las filas de `claude` y `copilot` según D1, y `errorOccurred` en el archivo de `copilot`. Verificar con tests de tabla:
  - `claude`: el mensaje de `Stop`, y el texto de `StopFailure` con y sin mensaje.
  - `copilot`, `Failure`: cada `errorContext`, `recoverable` en `true`, `false`, ausente y como string; texto con `error.message`, solo con `error.name`, y sin `error`.
  - `copilot`, `EndCut`: cada `reason`, ausente y de otro tipo.
  - `copilot`, `Message`: nil.
  - `codex`, `gemini` y `opencode`: `LooseEnds` nil.
  - El archivo de `copilot` tiene `errorOccurred`, y `Status` de uno sin `errorOccurred` da `Outdated`.
- [ ] 1.2 Cambiar `session.Event` y `AgentEvent` según D2, y quitar `LooseEndAgent`. Verificar con los tests de `agent-loose-ends` adaptados y con casos nuevos:
  - `stop` sin mensaje que conserva un `interrupted` del mismo agente y pone `✂️`.
  - `stop` sin mensaje sin cabo suelto previo: `💬`.
  - `failure` que no es corte: sin cambios y `false`.
  - `end` con `Cut` después de `stop`: `✂️` sin texto.
  - `end` sin `Cut` después de `stop`: sin marcador.
  - Un agente sin cabos sueltos ignora `Cut` y el mensaje.

## 2. El hook

- [ ] 2.1 Armar el `Event` en `git-wt agent hook` según D3. Verificar con tests in-process con stdin falso:
  - Los escenarios de Copilot de "Agent events" y "Loose-end sources".
  - "Copilot error entry" y "Copilot integration of an earlier version".
  - Los escenarios de Claude de `agent-loose-ends`, que tienen que seguir pasando sin cambios.
- [ ] 2.2 **[Windows]** Sumar a `cmd/git-wt/agent_hook_test.go` un caso de `copilot failure` que corre el hook como proceso real y deja `✂️`. Corre en el job de Windows del PR de release; en el PR al milestone lo cubre `cross-build`.

## 3. Docs e integración

- [ ] 3.1 Actualizar `wt agent --help`: la tabla de archivos suma `errorOccurred` en `copilot`, y el párrafo de cabos sueltos dice que Copilot deja solo ✂️ y por qué. Verificar con un test in-process que el help nombra `errorOccurred`.
- [ ] 3.2 Actualizar `README.md` y `docs/design/product.md`:
  - README: Copilot en la sección de cabos sueltos.
  - `product.md`: la fila de `copilot-loose-ends` en "M6, desglosado en changes", con "Al implementarlo se fijó: …", y el orden del milestone.

  Verificar con `grep -n "copilot-loose-ends\|errorOccurred" README.md docs/design/product.md`.
- [ ] 3.3 Correr las verificaciones. `gofmt` no tiene que imprimir nada, y el resto no tiene que fallar:
  - `gofmt -l .`
  - `go vet ./...`, también con `GOOS=windows` y `GOOS=darwin`
  - `go test -race ./...`
  - `openspec validate --all --strict` (CLI 1.13.0)
  - La cross-compilación de los 5 targets de `.goreleaser.yaml`
- [ ] 3.4 **[macOS]** **[Windows]** **[manual]** Con Copilot CLI real y `wt agent install copilot`:
  - Forzar un error de modelo y ver ✂️ con su frase.
  - Cerrar una sesión limpia y ver que no queda marcador.
  - Confirmar los nombres de campos de `errorOccurred` y `sessionEnd` contra lo que el hook recibe.

  Esta tarea queda diferida al pase manual final, según la política de tests manuales del proyecto.
- [ ] 3.5 Integrar el change:
  - Sumar en `## [Unreleased]` de `CHANGELOG.md`, en *Added*: los cortes (✂️) de Copilot con `errorOccurred` y `sessionEnd`, y `errorOccurred` en `wt agent install copilot`.
  - Usar el PR de la propuesta hacia `m6/orchestration`, con el título `feat(copilot-loose-ends): mark Copilot sessions cut by an error`.

  Verificar el título con `git fetch origin && go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<título>"`.

## Workflow follow-up

- Archivar con `/opsx:archive copilot-loose-ends` en el mismo PR, sincronizando las specs, con todas las tareas tildadas y el CI en verde.
- Correr `openspec validate --all --strict` después del archive y commitear en la misma rama.
