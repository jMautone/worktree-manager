# Proposal: agent-integrations

## Why

Con cinco worktrees abiertos y un agente en cada uno, hoy no hay forma de saber desde `wt list` cuál está trabajando y cuál te está esperando: hay que pasar por cada terminal. `wt` sabe qué agente tiene cada sesión, pero no qué está haciendo, porque el agente no le avisa. Por eso a veces una sesión queda horas esperando una respuesta tuya.

`agent-integrations` hace que el agente avise. `wt agent install <agente>` agrega a la config del agente unos hooks que llaman a `git-wt` en cada cambio de turno. Cuando mandás un prompt, el marcador de la sesión pasa a 🤖. Cuando el agente termina su turno y te espera, pasa a 💬. `list`, `statusline` y el brief lo muestran sin nada nuevo, porque ya muestran el marcador. Es la señal en vivo que `0003` eligió en vez de un daemon. La leen los changes que siguen: `agent-loose-ends` la extiende con ⏸ y ✂, y `mcp-server` y `dash` la muestran.

## What Changes

**Se agrega**

- **`wt agent install <agente>...`** y **`wt agent uninstall <agente>...`**, para `claude`, `codex`, `copilot`, `gemini` y `opencode`. Escriben solo en la config de usuario del agente (nunca en la de un proyecto) y solo las entradas de `wt`:

  | Agente | Archivo | Eventos |
  |---|---|---|
  | `claude` | `~/.claude/settings.json`, clave `hooks` | `SessionStart`, `UserPromptSubmit`, `Stop`, `SessionEnd` |
  | `codex` | `$CODEX_HOME/hooks.json` (`~/.codex/hooks.json`) | `SessionStart`, `UserPromptSubmit`, `Stop`, `SessionEnd` |
  | `copilot` | `$COPILOT_HOME/hooks/wt.json` (`~/.copilot/hooks/wt.json`), archivo propio | `sessionStart`, `userPromptSubmitted`, `agentStop`, `sessionEnd` |
  | `gemini` | `~/.gemini/settings.json`, clave `hooks` | `SessionStart`, `BeforeAgent`, `AfterAgent`, `SessionEnd` |
  | `opencode` | `~/.config/opencode/plugins/wt.js`, archivo propio | `session.created`, `chat.message`, `session.idle` |

  Los cinco tienen un mecanismo documentado, verificado el 2026-12-06 contra la documentación de cada uno (fuentes en `design.md`). Ningún agente queda afuera. `--dry-run` muestra qué archivo cambiaría y con qué entradas. Instalar de nuevo reemplaza las entradas de `wt`; desinstalar las quita y deja todo lo demás como estaba. Un archivo que no es JSON válido hace fallar el comando sin tocarlo.
- **`git-wt agent hook <agente> <evento>`**, oculto en el help: es lo que llaman los hooks. Lee el JSON del agente por stdin y encuentra la sesión por `WT_SESSION_DIR` (lo que `session-context` le da a un agente que arrancó `wt`) o, si no está, por el `cwd` del JSON. Nunca rompe la sesión del agente: ante cualquier error, o fuera de un worktree, no escribe nada y sale con 0.
- **Cuatro eventos de `wt`**, en los que se traducen los del agente:
  - `start`: guarda el id de conversación.
  - `prompt`: pasa a 🤖, trabajando.
  - `stop`: pasa a 💬, esperando.
  - `end`: limpia el marcador del agente.
- **El marcador del agente** es solo el glifo, `🤖` o `💬`, con `marker.source` igual al nombre del agente. El hook nunca pisa ni limpia un marcador con otro `source`, en especial el `user` de `wt mark`.
- **`[agent_state]` en el registro**: `agent`, `state` (`working` o `waiting`), `time` y `resume_ref`, el id de conversación del agente.
- **Variable de plantilla `{agent_state.resume_ref}`** en el `resume` de los agentes. Vale solo si el registro es del mismo agente que se retoma.
- **`agent_state` en `wt.session.v1` y `wt.list.v1`**: un objeto con `agent`, `state` en palabras (`working`, `waiting` o null), `time` y `resume_ref`, o null. No cambia la versión.
- **Sección `integrations` en `wt doctor`**: una línea por agente en uso que tiene integración. Dice si está instalada, si está al día y si `git-wt` se encuentra en el `PATH`.

**Se modifica**

- **`branch-state`**: "Record format" suma la tabla `agent_state`.
- **`sessions`**: "Session document" suma `agent_state`.
- **`list-worktrees`**: "JSON state" suma `agent_state`.
- **`agents`**: el `resume` acepta `{agent_state.resume_ref}`. Si la sesión no tiene ese id, `wt` arranca una conversación nueva con `command`, con un aviso.
- **`doctor`**: la sección `integrations`.
- `docs/design/product.md`: la fila de `agent-integrations` en "M6, desglosado en changes" (ver "Diferencias con el desglose") y la fila de §4 de `wt agent install`.

**Se quita**

- Nada. Sin `wt agent install`, ningún comando hace algo distinto de lo de hoy.

## Diferencias con el desglose

La fila de `agent-integrations` en `docs/design/product.md` §7 dice qué entra, pero no cómo. Las marcadas con **(decidir)** son las que más conviene que mires:

- **(decidir) Los hooks llaman a `git-wt` por nombre, no por ruta.** La línea que se instala es `git-wt agent hook claude stop`, sin ruta absoluta. Así sobrevive a una actualización (Homebrew cambia la ruta en cada versión) y no tiene comillas que cada shell lea distinto. `claude` y `codex` usan `sh` o Git Bash, `copilot` usa `bash` o `powershell`, y `gemini` no documenta su shell en Windows. La integración del shell ya pide `git-wt` en el `PATH`, y `wt doctor` avisa si no está. La alternativa es la ruta absoluta de `git-wt` al momento de instalar, que se rompe al actualizar o mover el binario.
- **(decidir) Solo el turno: 🤖 al mandar un prompt, 💬 al terminar el turno.** Si el agente se frena a mitad de turno para pedir un permiso, el marcador sigue en 🤖. Reflejarlo pediría un hook en cada herramienta para volver a 🤖 después del permiso, en cinco agentes que lo nombran distinto. La alternativa es sumar el evento de permiso donde existe (`Notification` de Claude, `PermissionRequest` de Codex, `notification` de Copilot), sin vuelta a 🤖 hasta el siguiente turno.
- **(decidir) Al cerrar el agente, el marcador se limpia.** En `end`, el hook borra el marcador si es de ese agente, deja `[agent_state]` sin `state` y conserva `resume_ref`. Hasta `agent-loose-ends`, una sesión cerrada no muestra nada. OpenCode no tiene evento de cierre, así que su sesión queda en 💬 hasta el próximo prompt o un `wt mark --clear`. Si la terminal muere sin `end`, el marcador también queda como estaba. La alternativa es dejar 💬 al cerrar, que confunde "te espera" con "terminó".
- **(decidir) Los presets no cambian su `resume`.** `claude --continue` retoma la última conversación del directorio, que casi siempre es la de la sesión. `{agent_state.resume_ref}` queda para quien la quiera, por ejemplo `resume = ["claude", "--resume", "{agent_state.resume_ref}"]`. Cambiar los presets haría que `wt resume` dependa de que la integración esté instalada. La alternativa es cambiar `resume` en los presets que acepten un id.
- **(decidir) `run.toml` pasa a `dashboard`.** El desglose lo ponía acá: el pid y la hora de inicio de un agente que lanzó `wt`. En este change nadie lo lee: el estado vivo sale de los hooks, y un pid solo sirve para un agente que arrancó `wt`. Lo lee `dash`, que puede marcar una sesión en 🤖 cuyo proceso ya no existe. La alternativa es escribirlo ya, sin lector.
- **Los archivos ajenos se reescriben conservando lo demás.** En `settings.json` de Claude y Gemini y en `hooks.json` de Codex, `wt` cambia solo las entradas de `hooks` cuyo comando empieza con `git-wt agent hook`. Las otras claves quedan en su orden, con sangría de dos espacios. La escritura es atómica. Copilot y OpenCode tienen un archivo propio de `wt`, que se crea y se borra entero.
- **Codex pide confiar en los hooks.** Codex no corre un hook nuevo hasta que lo revisás con `/hooks`. `wt agent install codex` lo dice en un `hint:`, y `doctor` no puede verlo.
- **Gemini y Codex en Windows**: `codex` usa `commandWindows` con la misma línea; `gemini` se prueba en el CI de Windows del release.
- **El estado vive en el registro, no en un archivo aparte.** Así un `wt list` lee el marcador y `[agent_state]` del mismo `session.toml`, bajo el mismo lock. El hook espera el lock 250 ms, como `wt cd`, para entrar holgado en el segundo de presupuesto de `SessionEnd`.

El change actualiza esa fila de §7.

## Capabilities

### New Capabilities

- `agent-integrations`: `wt agent install` y `wt agent uninstall` (archivos, entradas y eventos de cada agente), `git-wt agent hook` (lectura del JSON, sesión, eventos, marcador y `[agent_state]`, y nunca fallar).

### Modified Capabilities

- `branch-state`: "Record format" suma `agent_state`.
- `sessions`: "Session document" suma `agent_state`.
- `list-worktrees`: "JSON state" suma `agent_state`.
- `agents`: `{agent_state.resume_ref}` en `resume`.
- `doctor`: la sección `integrations`.

## Impact

- Código nuevo: `internal/integration` (paquete puro: por agente, el archivo, las entradas y la traducción de eventos; edición de JSON que conserva el orden), `internal/cli/agentcmd.go` (`wt agent install|uninstall`, `agent hook`), y en `internal/session` las operaciones de estado del agente.
- Código que cambia: `internal/session/record.go` (`[agent_state]`), `internal/cli/brief.go` y la lista (`agent_state` en el JSON), `internal/agent` (`{agent_state.resume_ref}`), `internal/doctor` (sección `integrations`).
- Archivos del usuario que `wt` escribe, solo con `wt agent install|uninstall`: los cinco de la tabla.
- Sin dependencias nuevas. El plugin de OpenCode es un `.js` embebido que llama a `git-wt` con el `$` de Bun.
- Afecta a los tres OS. Las rutas usan el home del usuario en cada uno, y el hook corre con lo que el agente use como shell. Las pruebas manuales en macOS y Windows quedan diferidas al pase final.

## Non-goals

- **Cabos sueltos** (⏸, ✂, 💬 al cerrar): son de `agent-loose-ends`.
- **Leer el transcript o el texto del agente**: los hooks usan el evento y el id, nada más.
- **Instalar en la config de un proyecto** (`.claude/settings.json`, `.gemini/settings.json`, `.codex/hooks.json`): la integración es del usuario, como los agentes.
- **Agentes sin preset**: un `[agents.aider]` propio no tiene integración. `wt agent install aider` es un error de uso que nombra las cinco.
- **Estado de permisos a mitad de turno** (ver la decisión de arriba).
- **`run.toml`**: pasa a `dashboard`.
- **`.wt.toml`**: no aprende nada.

## Milestone

M6, segundo corte (`session-context` → **`agent-integrations`** → `agent-loose-ends` → `mcp-server` → `mcp-orchestration` → `dashboard`). Ver la tabla "M6, desglosado en changes" en `docs/design/product.md` §7.

Rama del change: `v1.1/agent-integrations`, desde `m6/orchestration`, con su pull request a `m6/orchestration`. El change no publica versión: llega a `main` con `release/v1.1.0` (`docs/decisions/0004-rama-de-milestone.md`).
