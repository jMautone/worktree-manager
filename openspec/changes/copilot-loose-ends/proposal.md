# Proposal: copilot-loose-ends

## Why

`agent-loose-ends` dejó marcado lo que una sesión de Claude Code deja abierto: ⏸️ una promesa, 💬 una pregunta, ✂️ un corte. Con GitHub Copilot CLI, en cambio, una sesión cortada por un error del modelo o por un timeout se cierra sin rastro. Al otro día no hay cómo distinguirla de una que terminó bien sin abrirla.

Nacho pidió sumar Copilot y dejar el diseño listo para más agentes. Mergeó `agent-loose-ends` solo con Claude Code y dejó Copilot para un change propio. Este es ese change.

Los hooks de Copilot CLI no entregan lo mismo que los de Claude Code ([referencia de hooks](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-hooks-reference), verificada el 2026-12-06):

| Lo que hace falta | Claude Code | Copilot CLI |
|---|---|---|
| Último mensaje del turno (para ⏸️ y la frase de 💬) | `Stop.last_assistant_message` | **No está.** `agentStop` trae `transcriptPath` y `stopReason`, nada más. |
| Turno cortado por un error | `StopFailure`, con `error` | `errorOccurred`, con `error.message`, `error.name`, `errorContext` (`model_call`, `tool_execution`, `system`, `user_input`) y `recoverable` |
| Motivo del cierre | `SessionEnd.reason` (`clear`, `logout`, `other`, …) | `sessionEnd.reason` (`complete`, `error`, `abort`, `timeout`, `user_exit`) |

Con lo documentado, Copilot puede marcar ✂️, pero no ⏸️ ni la frase de una pregunta. El texto del último mensaje solo está en el transcript (`events.jsonl`), cuyo formato GitHub no documenta: hay un [pedido abierto](https://github.com/github/copilot-cli/issues/3551) para que lo formalice.

## What Changes

**Se agrega**

- **✂️ para Copilot**, con la frase del error:
  - Con `errorOccurred`, cuando el error es del modelo o del sistema (`errorContext` `model_call` o `system`) y no es recuperable (`recoverable: false`). La frase es `error.message`, o `error.name` si no hay mensaje.
  - Con `sessionEnd`, cuando `reason` es `error`, `abort` o `timeout`, o cuando la sesión se cierra a mitad de turno, como en Claude Code.
- **El evento `failure` en `copilot`**, sobre `errorOccurred`, en su archivo propio `~/.copilot/hooks/wt.json`.
- **Una tabla de fuentes de cabos sueltos por integración** ("Loose-end sources"). Cada fila dice:
  - de qué campo de `stop` sale el último mensaje, si hay;
  - cuándo un `failure` cuenta como corte y de qué campos sale su texto;
  - qué motivos de `end` son un corte.

  `claude` y `copilot` son las dos primeras filas. Sumar otro agente es sumar una fila, sus fixtures y sus escenarios, sin tocar la lógica de los eventos.

**Se modifica**

- **`agent-integrations`**:
  - "Hook entries": `copilot` suma `errorOccurred` → `failure`.
  - "Hook command": lee los campos de la tabla, no solo los de Claude Code.
  - "Agent events": "para `claude`" pasa a "para una integración con cabos sueltos". Además, un `stop` sin mensaje conserva el ✂️ del mismo turno.
  - "Loose ends": se aplica a cualquier integración cuya fila tenga mensaje de `stop`.
- **`wt agent --help`**, README, `docs/design/product.md` y CHANGELOG.

**Se quita**

- Nada. Sin `wt agent install copilot`, nada cambia. Con la integración de `copilot` ya instalada, `wt doctor` la muestra desactualizada hasta que corras `wt agent install copilot` de nuevo, porque su archivo suma `errorOccurred`.

## Diferencias con el desglose

`copilot-loose-ends` no estaba en el desglose de M6. Sale del pedido de Nacho al revisar el PR 56, y va justo después de `agent-loose-ends`, antes del refactor de la capa de operaciones. El change suma su fila a "M6, desglosado en changes". Las marcadas con **(decidir)** son las que más conviene que mires.

- **(decidir) Copilot marca solo ✂️, sin leer el transcript.**
  - Se queda afuera ⏸️, y también la frase de un 💬. El 💬 sigue igual que hoy: "te espera", y se borra al cerrar.
  - Leer `events.jsonl` daría las dos cosas, pero ese formato no tiene contrato. Una versión de Copilot puede cambiarlo y el marcador dejaría de aparecer sin ningún aviso.
  - Cuando GitHub documente el mensaje en `agentStop`, sumarlo es llenar la columna "último mensaje" de su fila.
  - La alternativa es leer el transcript en `agentStop`, buscando la última línea `assistant.message`.
- **(decidir) Solo cuentan los errores del modelo o del sistema que no se recuperan.**
  - Un error de herramienta (`tool_execution`) no corta el turno: el agente lo ve y sigue.
  - Un error recuperable, por ejemplo un reintento, tampoco lo corta.
  - La alternativa es contar cualquier error no recuperable, incluidos los de herramienta.
- **(decidir) `sessionEnd` con `error`, `abort` o `timeout` es ✂️, aunque el turno ya hubiera terminado.** Son cierres que el usuario no pidió (`user_exit` y `complete` sí lo son). La alternativa es marcar ✂️ solo si la sesión se cerró a mitad de turno, como en Claude Code.
- **(decidir) Un `agentStop` después de un `errorOccurred` deja el ✂️.**
  - La doc no dice si Copilot llama a `agentStop` después de un error que corta el turno. Si lo hace, sin esta regla el 💬 taparía el ✂️.
  - La regla es que un `stop` sin mensaje conserva un cabo suelto `interrupted` del mismo turno. Es del mismo turno porque `prompt` siempre lo borra.
  - La alternativa es que `stop` siempre gane.
- **La tabla es de la spec, no de la config.** Las filas son contratos verificados contra la documentación de cada agente, con sus fixtures. Un usuario no puede sumar una, como tampoco puede sumar una integración.

## Capabilities

### New Capabilities

- Ninguna. Es un delta de `agent-integrations`.

### Modified Capabilities

- `agent-integrations`:
  - "Hook entries", "Hook command", "Agent events" y "Loose ends".
  - Un requirement nuevo, "Loose-end sources", con la tabla por integración.

## Impact

- **Código que cambia:**
  - `internal/integration`: la fila de cabos sueltos de cada integración, como dato junto a sus eventos; `errorOccurred` en el archivo de `copilot`.
  - `internal/session/agentstate.go`: `AgentEvent` deja de mirar `LooseEndAgent` y lee lo que trae el `Event`; un `stop` sin mensaje conserva ✂️.
  - `internal/cli/agentcmd.go`: lee los campos según la fila.
- **Sin dependencias nuevas.**
- **Afecta igual a los tres OS.** El archivo de Copilot ya tiene `bash` y `powershell`. Las pruebas manuales con Copilot real quedan diferidas al pase final.

## Non-goals

- **⏸️ y la frase de la pregunta para Copilot**, salvo que se decida leer el transcript (ver arriba).
- **Codex, Gemini y OpenCode**: quedan como están, pero sumarlos es una fila de la tabla.
- **`subagentStop`**: trae la respuesta de un subagente, no la del turno del usuario.
- **Hooks de Copilot en `.github/hooks/`** del repositorio: la integración sigue siendo del usuario.

## Milestone

M6, entre `agent-loose-ends` y el refactor de la capa de operaciones (`session-context` → `agent-integrations` → `agent-loose-ends` → **`copilot-loose-ends`** → `mcp-server` → `mcp-orchestration` → `dashboard`). Ver la tabla "M6, desglosado en changes" en `docs/design/product.md` §7, que este change actualiza.

Rama del change: `v1.1/copilot-loose-ends`, desde `m6/orchestration`, con su pull request a `m6/orchestration`. El change no publica versión: llega a `main` con `release/v1.1.0` (`docs/decisions/0004-rama-de-milestone.md`).
