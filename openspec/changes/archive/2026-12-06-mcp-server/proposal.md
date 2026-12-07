# Proposal: mcp-server

## Why

Hoy un agente que trabaja en un worktree ve a `wt` solo como una CLI. Para saber en qué sesión está, qué otras hay, cuál es el siguiente paso o qué dejó anotado, tiene que correr `wt list --json` o `wt session show --json` en su shell y parsear la salida. Para anotar algo en el diario o dejar un marcador tiene que armar la línea de comando. Con un servidor MCP, el agente usa herramientas con nombre y argumentos tipados, recibe el mismo documento `wt.*.v1` que la CLI y lleva su propia memoria de trabajo sin parsear texto.

`mcp-server` es la primera fase de `0003` §9, lectura y memoria: el agente lee las sesiones y escribe solo en la suya. La segunda fase, crear, lanzar y cerrar sesiones de otros agentes, es `mcp-orchestration`, sobre este servidor.

## What Changes

**Se agrega**

- **`wt mcp serve`**: un servidor MCP por stdio. Lo arranca el cliente del agente y muere con él. Trabaja desde el directorio donde arranca, o el de `-C`, como cualquier comando: `@` es el worktree de ese directorio.
- **`wt mcp`** sin subcomando: la ayuda, con el comando que registra el servidor en cada agente.
- **Diez herramientas**, en dos grupos:
  - `read`:
    - `list_repos`: devuelve `wt.repos.v1`, como `wt repos`.
    - `list_sessions`: `wt.list.v1`, como `wt list`, con `repo`, `all_repos` y `full`.
    - `get_session`: `wt.session.v1`, como `wt session show`.
    - `resume_session`: lo mismo que `get_session` más `brief` y `resume`, que dice cómo retomarla (`wt resume <sesión>` y la línea del agente), sin abrir ni mover nada.
    - `list_profiles`, `list_agents` y `list_launchers`: `wt.config.list.v1` con solo las claves de esa tabla, como `wt config list --json`.
  - `sessions`, la escritura acotada a una sesión:
    - `append_session_note`: como `wt session note <t> <texto>`.
    - `set_session_status`: como `wt mark`, con `text` o `clear`.
    - `update_session_context`: reemplaza una sección de `context.md` (`goal`, `decisions`, `next_step` o `links`).
- **Recursos**:
  - `wt://session/{repo}/{name}/context`: el `context.md`.
  - `wt://session/{repo}/{name}/journal`: el `journal.md`.
  - `wt://session/{repo}/{name}/logs/{event}`: el último log de un hook o del launcher de esa sesión.
- **El prompt `handoff`**: arma, para una sesión, el brief, el contexto y las últimas notas del diario, para que un agente la retome.
- **La clave `mcp.tools`** (solo del usuario, también `WT_MCP_TOOLS`): qué grupos expone el servidor. Por defecto `["read", "sessions"]`.
- **Errores con código**: una herramienta que falla devuelve un resultado de error con el documento `wt.error.v1` (el exit code que daría el comando, el mensaje y los hints).

**Se modifica**

- **`config-layers`**: "Configuration keys" suma `mcp.tools`.
- **`session-context`**: "Context file" deja que `update_session_context` cree `context.md`, además de `wt session edit`.
- **`branch-state`**: "Record format" suma `mcp` como `marker.source`.
- `docs/design/product.md`: la fila de `mcp-server` en "M6, desglosado en changes".
- **README**: una sección corta sobre el servidor MCP y cómo registrarlo.

**Se quita**

- Nada. El servidor corre solo si un cliente lo arranca. Sin registrarlo en un agente, `wt` hace lo de hoy.

## Diferencias con el desglose

La fila de `mcp-server` en `docs/design/product.md` §7 y `0003` §9 fijan las herramientas, los recursos, el prompt y `[mcp] tools`. Dejan abiertas dos preguntas, y al bajarlo a la spec aparecen tres más. Las cinco eran **(decidir)** y se aprobaron el 2026-12-06. La primera se revisó después de medir el binario.

- **(decidido el 2026-12-06, revisado) Una implementación propia de MCP por stdio, sin dependencias, y el SDK oficial de Go (`github.com/modelcontextprotocol/go-sdk` v1.9.0) solo en los tests.**
  - Hoy conviven tres revisiones del protocolo que el servidor atiende:
    - `2026-07-28`, sin `initialize`: cada pedido lleva su versión y las capacidades del cliente en `_meta`, y existe `server/discover`. Claude Code la negocia desde su runtime v2.
    - `2025-11-25` y `2025-06-18`, con el handshake de siempre. La usan el resto de los clientes y el runtime v1 de Claude Code.
  - La propuesta original era el SDK. Se aplicó con él y se midió: su paquete `mcp` trae el transporte HTTP, y aunque `wt` solo usa stdio enlaza igual `net/http`, TLS y OAuth. El binario pasaba de 8,8 MB a 15,0 MB (+70 %) en `linux/amd64`.
  - Con una implementación propia, el servidor usa solo `encoding/json` y `reflect`, que `wt` ya enlaza. La estimación es unos 9,0 MB, y el apply la mide.
  - El costo es escribir a mano unas 800 líneas:
    - el framing JSON-RPC;
    - `initialize`, más el `_meta` por pedido y `server/discover` de `2026-07-28`;
    - las anotaciones de los resultados;
    - los schemas derivados de los tipos y la validación de los argumentos.

    Además, hay que seguir las revisiones nuevas del protocolo.
  - El SDK queda como dependencia de los tests, que no entra al binario. Su cliente habla con el servidor en proceso y contra el binario, con las tres revisiones, y avisa si nos desviamos del protocolo.

- **(decidir) El servidor se registra con el comando de cada agente, documentado, y `wt agent install` no lo escribe.**
  - Los cinco agentes tienen un `mcp add` no interactivo. `wt mcp --help` y el README los listan tal cual:
    - `claude mcp add --scope user wt -- git-wt mcp serve`
    - `codex mcp add wt -- git-wt mcp serve`
    - `copilot mcp add wt -- git-wt mcp serve`
    - `gemini mcp add --scope user wt git-wt mcp serve`
    - `opencode mcp add wt --global -- git-wt mcp serve`
  - Escribirlo desde `wt` significaría editar `~/.claude.json`, que es el archivo de estado de Claude Code, y el TOML de Codex con sus comentarios. Además, el alcance (usuario o proyecto) es decisión de cada uno.
  - La alternativa es que `wt agent install <agente>` también registre el servidor, con `--no-mcp` para no hacerlo.
- **(decidir) `update_session_context` reemplaza una sección, no el archivo entero.**
  - Recibe `section` (`goal`, `decisions`, `next_step` o `links`) y `text`, y reemplaza solo el cuerpo de esa sección. Las otras quedan como estaban, también lo que el usuario escribió a mano.
  - Si la sesión no tiene `context.md`, nace de la plantilla, como con `wt session edit`.
  - La alternativa es recibir el archivo entero, que es más flexible pero deja que un agente pise de un golpe lo que escribió el usuario.
- **(decidir) El marcador que pone `set_session_status` tiene `source = "mcp"`.**
  - Para los hooks de `agent-integrations` cuenta como ajeno, igual que el del usuario: no lo pisan ni lo limpian. `wt mark` lo reemplaza como a cualquiera.
  - `--json` muestra que lo puso un agente por MCP y no el usuario.
  - La alternativa es `source = "user"`, que lo hace indistinguible de un `wt mark`.
- **(decidir) `list_profiles`, `list_agents` y `list_launchers` devuelven `wt.config.list.v1` filtrado, sin documento nuevo.**
  - No hay comando que liste perfiles, agentes o launchers: hoy se ven con `wt config list`. La herramienta devuelve ese mismo documento con solo las claves `profiles.*`, `agents.*` o `launchers.*`, más `default_profile` o `agent` donde corresponda.
  - El agente arma los nombres de las claves. `mcp-orchestration` lanza "por nombre" con esos mismos nombres.
  - La alternativa es un documento por tabla (`wt.agents.v1`, …), más cómodo de leer, pero sin un comando de la CLI que lo produzca.

Lo que sigue no tiene alternativa razonable o no cambia lo que ves, y queda fijado en la spec y el design:

- **`resume_session` devuelve `wt.session.v1`** con dos campos más, `brief` (el texto del brief) y `resume` (`command`, `agent` y `agent_command`). `wt session show --json` no los tiene. El documento no cambia de versión, porque solo suma campos.
- **Los grupos son `read` y `sessions`**, con los nombres que `0003` usa de ejemplo. `mcp-orchestration` suma `write` y decide si entra por defecto. Los recursos y el prompt son de `read`.
- **`{repo}` en los recursos** es el nombre del repositorio (el `repo` de `wt.session.v1`). Si es el del repositorio del directorio del servidor, la sesión se busca ahí, aunque no haya `repos_root`. Si no, se resuelve como `<repo>:<name>`.
- **Los avisos van a stderr**, que en stdio es el log del servidor, y nunca al resultado. Un error de configuración al arrancar sale por stderr con exit 1, antes de atender al cliente.
- **`--json` y `--dry-run` no aplican a `wt mcp serve`**: son error de uso (exit 2). Las herramientas tampoco tienen `dry_run` en esta fase: escriben solo en la sesión, igual que la CLI. `dry_run` llega con `mcp-orchestration`.

## Capabilities

### New Capabilities

- `mcp-server`: `wt mcp serve`, sus herramientas, recursos y prompt, los grupos de `mcp.tools`, los errores y cómo se registra en cada agente.

### Modified Capabilities

- `config-layers`: "Configuration keys" suma `mcp.tools`.
- `session-context`: "Context file" suma `update_session_context` a quien puede crear `context.md`.
- `branch-state`: "Record format" suma `mcp` como `marker.source`.

## Impact

- **Código nuevo:**
  - `internal/mcp`: el servidor MCP propio por stdio (JSON-RPC, las tres revisiones, schemas y validación). Registra las herramientas, los recursos y el prompt según los grupos, y traduce errores. No conoce `wt`: recibe una interfaz con las operaciones.
  - `internal/cli/mcpcmd.go`: `wt mcp` y `wt mcp serve`, y el adaptador que implementa esa interfaz con las operaciones de `ops.go` (PR 59).
  - Operaciones nuevas en `internal/cli`: `contextOp` (una sección de `context.md`), `configTableOp` (las claves de una tabla) y `logOp` (el log de un evento). En `internal/session`, la función pura que reemplaza una sección.
- **Código que cambia:** `internal/config/keys.go` (`mcp.tools`) y `markOp`, que toma el `source` del marcador.
- **Dependencia nueva, solo de tests:** `github.com/modelcontextprotocol/go-sdk` v1.9.0. La importan solo archivos `_test.go`: figura en `go.mod`, pero no se enlaza en `git-wt`.
- **Afecta igual a los tres OS.** stdio es igual en todos. En Windows, los recursos devuelven las rutas en forma nativa, como `--json`. Las pruebas con clientes reales (Claude Code, Codex, Copilot, Gemini, OpenCode) quedan diferidas al pase manual final. Las automáticas hablan MCP con un cliente del SDK, en proceso y contra el binario.

## Non-goals

- **La orquestación**: `create_worktree`, `create_session`, `launch_session`, `sync_worktrees` y `close_session` son `mcp-orchestration`.
- **`approve_hooks`, `merge` y "correr un comando en el worktree"**, que `0003` excluye.
- **Transporte HTTP**, autenticación y servidores remotos. Solo stdio, local.
- **Escribir la config de los agentes** para registrar el servidor (ver la decisión de arriba).
- **Notificaciones de cambios** (`list_changed`, suscripciones a recursos). Un cliente relee cuando lo necesita.
- **Comandos de CLI nuevos** para lo que solo existe en MCP (`update_session_context`, listas por tabla).
- **Una sección de `doctor`** para el servidor MCP.

## Milestone

M6, cuarto corte (`session-context` → `agent-integrations` → `agent-loose-ends` → capa de operaciones → **`mcp-server`** → `mcp-orchestration` → `dashboard`). Ver la tabla "M6, desglosado en changes" en `docs/design/product.md` §7.

Rama del change: `v1.1/mcp-server`, desde `m6/orchestration`, con su pull request a `m6/orchestration`. El change no publica versión: llega a `main` con `release/v1.1.0` (`docs/decisions/0004-rama-de-milestone.md`).
