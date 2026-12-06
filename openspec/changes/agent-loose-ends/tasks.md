# Tasks

**Cómo se prueba.**

- **Lo puro, con tests de tabla, sin git ni filesystem:** la clasificación del mensaje, `AgentEvent` con los eventos nuevos, la regla "shown" y lo que `wt mark` hace con el cabo suelto.
- **Los comandos, in-process,** con repos git reales en directorios temporales (`harness_test.go`, `export_test.go`).
  - El hook recibe un stdin falso con el JSON de `Stop`, `StopFailure` y `SessionEnd` de la referencia de Claude Code, y mensajes inventados de "Mate & Co.".
  - `HOME` y `USERPROFILE` apuntan a un directorio temporal.
  - No corre ningún agente real.

## 1. Registro y clasificación

- [ ] 1.1 Implementar `session.Classify` y `session.Phrase` según D1 y "Loose ends". Verificar con un test de tabla:
  - Cada escenario de "Loose ends".
  - Un caso positivo por frase de la tabla, en español y en inglés.
  - Negativos: "todo listo", "follow-uping", "No queda nada pendiente", "nothing left to do".
  - Acentos y mayúsculas: "QUEDA PENDIENTE", "despues".
  - `’` en "I’ll leave".
  - Código entre backticks, cercado y en línea, y un cercado sin cierre.
  - El corte de 500 runas con texto multibyte.
  - `Phrase` con espacios repetidos y con más de 200 runas, terminando en `…`.
- [ ] 1.2 Sumar `LooseEnd` a `AgentState` y la subtabla `[agent_state.loose_end]` a `record.go` según D3. Verificar con tests de `session`:
  - Ida y vuelta con y sin `text`.
  - `loose_end` que no es tabla, o con un campo de otro tipo: el registro es ilegible.
  - Una clave desconocida dentro de `loose_end` se conserva.
- [ ] 1.3 Cambiar `AgentEvent` a `Event` y sumar `failure`, la promoción en `end`, `ShownLooseEnd` y los glifos según D2. Verificar con un test de tabla:
  - Cada escenario de "Agent events": promesa al cerrar y en vivo, pregunta, `rate_limit`, cierre limpio, cierre a mitad de turno, el agente vuelve a trabajar, marcador del usuario, otro agente.
  - `failure` sin mensaje (usa `error`) y sin ninguno de los dos (sin `text`).
  - `stop` de `codex` con `agent_state` de `claude`.
  - `false` cuando nada cambia.
  - `ShownLooseEnd` con marcador de otro `source`, con glifo distinto del tipo y sin `text`.
- [ ] 1.4 Sumar el borrado del cabo suelto a `wt mark` según D6. Verificar con un test de tabla de `DropLooseEnd` y con tests in-process de "Replace the marker of an agent", "Clear the loose end of an agent" y "Marker of the user over an agent state".

## 2. Hook e integración

- [ ] 2.1 Sumar `failure` a `integration.events` y `StopFailure` a `claude` según D5. Verificar con los tests de `integration`:
  - Las entradas de `claude` tienen `StopFailure`.
  - Las de los otros cuatro no cambian.
  - `Status` de una instalación sin `StopFailure` da `Outdated`.
  - Verificar también con tests in-process de "Claude entries" e "Integration of an earlier version".
- [ ] 2.2 Leer `last_assistant_message` y `error` en `git-wt agent hook` según D4. Verificar con tests in-process con stdin falso:
  - Los escenarios de "Agent events" de punta a punta.
  - `last_assistant_message` numérico o `null`: el evento se aplica sin mensaje.
  - `git-wt agent hook codex failure`: no cambia nada.
  - Un mensaje de 900 KiB se clasifica dentro de un segundo.
- [ ] 2.3 **[Windows]** Sumar a `cmd/git-wt/agent_hook_test.go` un caso de `failure` con `rate_limit` que corre el hook como proceso real y deja `✂️`. Corre en el job de Windows del PR de release; en el PR al milestone lo cubre `cross-build`.

## 3. Lectores

- [ ] 3.1 Sumar `loose_end` al `agent_state` de `wt.list.v1` y `wt.session.v1` según D7. Verificar con tests in-process de "Loose end in the list" y del documento de `wt session show --json`.
- [ ] 3.2 Mostrar la frase en `wt list --full` y en el brief según D7. Verificar con tests in-process de "Loose end in the full table", "Loose end not shown" y "Brief with a loose end". Verificar también el ancho de la columna `MARK` con `⏸️` y `✂️`, con el mismo criterio que "Alignment with an emoji".
- [ ] 3.3 Sumar `{loose_end}` a `statusline` y a las variables de los hooks según D7. Verificar con tests in-process:
  - "Loose end in the line".
  - "Loose end in a hook".
  - Un alias `echo {loose_end}`.
  - `wt config list` aceptando `{loose_end}` en el `resume` de un agente.

## 4. Docs e integración

- [ ] 4.1 Escribir el help:
  - `wt agent --help` dice qué deja el cierre de una sesión de `claude` (⏸️, 💬, ✂️) y que hace falta `wt agent install claude` de nuevo si la integración es anterior.
  - `wt list --help` dice que `--full` suma la frase al `MARK`.
  - `wt statusline --help` y `wt config --help` nombran `{loose_end}`.

  Verificar con tests in-process que el help nombra `StopFailure`, `{loose_end}` y los tres glifos.
- [ ] 4.2 Actualizar `README.md` y `docs/design/product.md`:
  - README: la sección "See which agent waits for you" suma los cabos sueltos.
  - `product.md`, §4: la fila de `wt agent install`.
  - `product.md`, "M6, desglosado en changes": la fila de `agent-loose-ends`, con "Al implementarlo se fijó: …" y las diferencias de `proposal.md`.
  - `product.md`, "punto de partida": el ✂️ inmediato con `StopFailure`, la statusline por defecto sin frase y los glifos con U+FE0F.

  Verificar con `grep -n "loose_end\|StopFailure\|⏸" README.md docs/design/product.md`.
- [ ] 4.3 Correr las verificaciones. `gofmt` no tiene que imprimir nada, y el resto no tiene que fallar:
  - `gofmt -l .`
  - `go vet ./...`, también con `GOOS=windows` y `GOOS=darwin`
  - `go test -race ./...`
  - `openspec validate --all --strict` (CLI 1.13.0)
  - La cross-compilación de los 5 targets de `.goreleaser.yaml`
- [ ] 4.4 **[macOS]** **[Windows]** **[manual]** Con Claude Code real y `wt agent install claude`, cerrar sesiones con una promesa, con una pregunta, a mitad de turno y tras un error de API. Ver ⏸️, 💬 y ✂️ en `wt list --full`, en `statusline` y en el brief. Esta tarea queda diferida al pase manual final, según la política de tests manuales del proyecto.
- [ ] 4.5 Integrar el change:
  - Sumar en `## [Unreleased]` de `CHANGELOG.md`, en *Added*:
    - los cabos sueltos de Claude Code (⏸️, 💬, ✂️);
    - `StopFailure` en `wt agent install claude`;
    - `[agent_state.loose_end]` y `loose_end` en `wt.list.v1` y `wt.session.v1`;
    - la frase en `wt list --full` y en el brief;
    - `{loose_end}`;
    - el borrado con `wt mark`.
  - Usar el PR de la propuesta hacia `m6/orchestration`, con el título `feat(agent-loose-ends): mark what an agent session left open`.

  Verificar el título con `git fetch origin && go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<título>"`.

## Workflow follow-up

- Archivar con `/opsx:archive agent-loose-ends` en el mismo PR, sincronizando las specs, con todas las tareas tildadas y el CI en verde.
- Correr `openspec validate --all --strict` después del archive y commitear en la misma rama.
