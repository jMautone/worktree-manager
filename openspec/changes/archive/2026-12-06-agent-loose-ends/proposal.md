# Proposal: agent-loose-ends

## Why

Cerrás una sesión de Claude Code a la noche y al otro día no te acordás en qué quedó. Con `agent-integrations`, `wt list` muestra 🤖 mientras el agente trabaja y 💬 mientras te espera. Pero cuando cerrás el agente el marcador se borra, aunque la última respuesta dijera "queda pendiente el test de expiración", te hiciera una pregunta que nunca contestaste o se cortara por un límite de uso. Para enterarte hay que abrir cada conversación.

`agent-loose-ends` hace que el cierre deje rastro. Si la sesión termina con algo colgado, el worktree queda marcado:

- ⏸ si el agente cerró con una promesa o un TODO;
- 💬 si cerró con una pregunta sin responder;
- ✂ si el turno se cortó, por un error de API o porque cerraste a mitad de turno.

El brief y `wt list --full` muestran la frase, por ejemplo `⏸ "Queda pendiente el test de expiración del token."`. El marcador se limpia cuando el agente vuelve a trabajar en ese worktree, o a mano.

## What Changes

**Se agrega**

- **Detección de cabos sueltos**, determinística, sin LLM ni red, para Claude Code (D5):
  - Mira solo los últimos 500 caracteres del último mensaje del agente (D7), el `last_assistant_message` del hook `Stop`. No lee el transcript.
  - Ignora el código entre backticks.
  - Es una pregunta si el texto termina en `?` o tiene un `¿…?` en ese tramo.
  - Es una promesa o un TODO si tiene una frase de una tabla fija en español e inglés, como "queda pendiente", "lo dejo para después", "next step would be", `TODO` o `FIXME`. La frase no cuenta si la oración también tiene una negación de la tabla, como "nada pendiente" o "nothing left".
- **Un quinto evento de `wt`, `failure`**, que `claude` instala sobre `StopFailure`, el hook que Claude Code dispara cuando el turno termina por un error de API (`rate_limit`, `server_error`, `billing_error`, …).
- **`[agent_state.loose_end]` en el registro**: `kind` (`pending`, `question` o `interrupted`), `text` (la frase detectada, de hasta 200 caracteres) y `time`.
- **`loose_end` dentro de `agent_state`** en `wt.session.v1` y `wt.list.v1`: `{kind, text, time}` o null, con palabras y nunca emojis (D6). No cambia la versión.
- **La variable `{loose_end}`** en `wt statusline --format` y en los comandos de los hooks y en todo lo que usa sus variables (alias, launchers, `command` y `resume` de los agentes): la frase del cabo suelto, vacía cuando no hay.

**Se modifica**

- **`agent-integrations`**:
  - "Hook entries": `claude` suma `StopFailure` → `failure`.
  - "Hook command": lee `last_assistant_message` y `error`.
  - "Agent events": cómo cada evento de `claude` guarda, promueve y limpia el cabo suelto.
  - Los otros cuatro agentes no cambian.
- **`branch-state`**:
  - "Record format" suma `agent_state.loose_end`.
  - "Marking a worktree" y "Clearing a marker": `wt mark` sobre un marcador de agente también borra su cabo suelto (D8, "a mano").
- **`list-worktrees`**:
  - "JSON state" suma `loose_end`.
  - "Mark column": con `--full`, la frase después del glifo, recortada a 40 columnas.
- **`sessions`**: "Brief", donde la línea `marker` lleva la frase entera.
- **`statusline`**: "Template" suma `{loose_end}`.
- **`hooks`**: "Variables of the worktree's state" suma `{loose_end}`.
- **`aliases-plugins`**: "Alias definitions" nombra `{loose_end}` junto a `{marker}`.
- `docs/design/product.md`: la fila de `agent-loose-ends` en "M6, desglosado en changes" y la fila de §4 de `wt agent install`.

**Se quita**

- Nada. Sin `wt agent install claude`, ningún comando hace algo distinto de lo de hoy. Con la integración de `agent-integrations` ya instalada, `wt doctor` la muestra desactualizada (le falta `StopFailure`) hasta que corras `wt agent install claude` de nuevo.

## Diferencias con el desglose

La fila y el "punto de partida" de `agent-loose-ends` en `docs/design/product.md` §7 fijan el qué, y D5 a D8 ya están decididas. Lo que sigue es lo que el desglose no dice. Las marcadas con **(decidir)** son las que más conviene que mires.

- **(decidir) ✂ aparece apenas falla el turno, sin esperar al cierre.**
  - Con `Stop`, la clasificación se guarda y el marcador sigue en 💬 mientras la sesión vive, como dice el desglose.
  - Con `StopFailure`, el marcador pasa a ✂ en el momento. Un turno que se cortó por un límite de uso no está "esperándote" como uno que terminó bien, y suele ser justo la sesión que abandonás.
  - La alternativa es 💬 hasta el cierre y ✂ recién en `SessionEnd`.
- **(decidir) Si el final tiene una pregunta y una promesa, gana la pregunta.**
  - Ejemplo: "Queda pendiente el test. ¿Lo hago ahora?". El agente te está esperando a vos, y la promesa depende de tu respuesta.
  - Queda 💬 con la pregunta como frase.
  - La alternativa es ⏸, que prioriza lo que falta hacer.
- **(decidir) La frase se ve en el brief, en `list --full` y en `{loose_end}`, pero no en la línea por defecto de `statusline`.**
  - El desglose dice que `statusline` muestra la frase. Pero la línea por defecto va en un prompt o en la barra de tmux, y una frase de hasta 200 caracteres la rompe.
  - El glifo sigue ahí, y quien quiera la frase entera usa `--format "{marker} {loose_end}"`.
  - La alternativa es agregarla a la línea por defecto, recortada a 40 columnas.
- **(decidir) `wt mark` sobre el marcador de un agente borra su cabo suelto.** "A mano" (D8) es `wt mark <t> --clear`, o un marcador propio encima del ⏸. En los dos casos el usuario ya se hizo cargo, y la frase no tiene por qué seguir en `--json` ni en `{loose_end}`. Un `wt mark` sobre un marcador que ya era del usuario no toca `[agent_state]`. La alternativa es que la frase quede en el registro hasta el próximo prompt.
- **La frase se ve solo junto a su glifo.**
  - Con `Stop` y una promesa, el registro guarda el ⏸ pero el marcador es 💬 mientras la sesión vive. `list --full` no muestra "💬 queda pendiente…", que mezcla dos cosas.
  - Con una pregunta, el glifo ya es 💬 y la pregunta se ve en vivo.
  - En `--json`, `loose_end` está siempre que el registro lo tenga.
- **Cerrar a mitad de turno es ✂ sin frase.**
  - `Stop` no corre si interrumpís con Esc, así que el marcador sigue en 🤖.
  - Si después cerrás la sesión, `SessionEnd` lo encuentra en 🤖 y deja ✂ con `text` vacío.
  - Si interrumpís con Esc y seguís escribiendo, el próximo prompt lo vuelve a 🤖, como hoy.
- **Solo Claude Code.** La v1 es para Claude Code (D5). Para `codex`, `copilot`, `gemini` y `opencode`, `stop` y `end` hacen lo de `agent-integrations`, sin cabos sueltos, aunque Codex también mande `last_assistant_message`. Sumarlos es un change aparte, con sus fixtures.
- **Prueba sin el agente real.** Los escenarios de la spec y los tests usan mensajes inventados de "Mate & Co." como fixtures del JSON de `Stop`, `StopFailure` y `SessionEnd`, verificados el 2026-12-06 contra la [referencia de hooks](https://code.claude.com/docs/en/hooks).

El change actualiza esa fila de §7 y su "punto de partida".

## Capabilities

### New Capabilities

- Ninguna. Es un delta de `agent-integrations` (D5).

### Modified Capabilities

- `agent-integrations`:
  - "Hook entries", "Hook command" y "Agent events".
  - Un requirement nuevo, "Loose ends", con las reglas de detección y la tabla de frases.
- `branch-state`: "Record format", "Marking a worktree" y "Clearing a marker".
- `list-worktrees`: "JSON state" y "Mark column".
- `sessions`: "Brief".
- `statusline`: "Template".
- `hooks`: "Variables of the worktree's state".
- `aliases-plugins`: "Alias definitions".

## Impact

- **Código nuevo:** `internal/session/looseend.go`, la clasificación pura del texto y la tabla de frases, con tests de tabla en español e inglés.
- **Código que cambia:**
  - `internal/session/agentstate.go`: los eventos `failure` y `end` de `claude`, y `prompt` limpia.
  - `internal/session/record.go`: `[agent_state.loose_end]`.
  - `internal/integration`: `StopFailure` de `claude`.
  - `internal/cli/agentcmd.go`: lee `last_assistant_message` y `error`.
  - `internal/cli/mark.go`.
  - La lista, el brief y `statusline`: la frase.
  - Donde hoy se arma `{marker}` (hooks, alias, agentes y launchers): `{loose_end}`.
- **Sin dependencias nuevas.**
- **Afecta igual a los tres OS.** La detección es texto puro y el hook es el de `agent-integrations`. Las pruebas manuales con Claude Code real quedan diferidas al pase final.

## Non-goals

- **Otros agentes**: Codex, Copilot, Gemini y OpenCode siguen como en `agent-integrations`.
- **Leer el transcript, resumir con un LLM o mandar algo a la red.**
- **Escanear sesiones viejas** que no pasaron por el hook.
- **Un comando `wt loose-ends`**: alcanzan `list`, `statusline`, el brief y, más adelante, `dash`.
- **Estado de permisos a mitad de turno**, como en `agent-integrations`.
- **Idiomas fuera de español e inglés** en la tabla de frases. Una pregunta en cualquier idioma igual se detecta por el `?`.
- **Configurar la tabla de frases.** Es fija y está en la spec, para que sea testeable. Si hace falta configurarla, va en un change aparte.

## Milestone

M6, tercer corte (`session-context` → `agent-integrations` → **`agent-loose-ends`** → `mcp-server` → `mcp-orchestration` → `dashboard`). Ver la tabla "M6, desglosado en changes" en `docs/design/product.md` §7.

Rama del change: `v1.1/agent-loose-ends`, desde `m6/orchestration`, con su pull request a `m6/orchestration`. El change no publica versión: llega a `main` con `release/v1.1.0` (`docs/decisions/0004-rama-de-milestone.md`).
