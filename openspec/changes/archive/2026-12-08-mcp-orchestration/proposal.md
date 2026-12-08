# Proposal: mcp-orchestration

## Why

Con `mcp-server`, un agente lee las sesiones y lleva su propia memoria, pero no puede repartir trabajo. Si un agente líder quiere que otro agente arregle un bug en paralelo, hoy tiene que armar `wt create fix-x --in warp --agent=codex` en su shell, y no tiene cómo decirle al agente nuevo qué hacer: la sesión arranca vacía y alguien tiene que escribirle la tarea. Después, para seguirla, rebasarla o cerrarla, vuelve a la CLI y a parsear texto.

`mcp-orchestration` es la segunda fase de `0003` §9: el agente líder crea, lanza, sincroniza y cierra sesiones de otros agentes con herramientas tipadas, y la sesión nueva arranca con su tarea. Es también lo de más riesgo para el usuario, porque un agente inducido por el contenido de un repo podría usarlas. Por eso cada herramienta es exactamente un comando de `wt` que el usuario ya puede correr, con los mismos límites, y nada más.

## What Changes

**Se agrega**

- **Cinco herramientas**, en un grupo nuevo, `orchestration`:
  - `create_worktree`: crea un worktree, como `wt create <name> --no-cd --no-launch --no-agent`. Con `branch`, `base` y `dry_run`. Devuelve `wt.create.v1`.
  - `create_session`: crea un worktree y abre su sesión en otra terminal, con un agente y, si se le da, una tarea, como `wt create <name> --no-cd --in=<launcher> --agent=<agent> --prompt=<prompt>`. Con `branch`, `base`, `agent`, `profile`, `launcher`, `prompt` y `dry_run`. Devuelve `wt.create.v1` más `launch`.
  - `launch_session`: abre una sesión existente en otra terminal, como `wt resume <target> --in=<launcher>`. Con `agent`, `fresh`, `prompt`, `profile` y `launcher`. Devuelve `wt.session.v1` más `launch`.
  - `sync_worktrees`: rebasa worktrees sobre su base, como `wt sync`. Con `names`, `all`, `base` y `dry_run`. Devuelve `wt.sync.v1`.
  - `close_session`: borra un worktree y su rama si está mergeada, como `wt remove <target>`. Por defecto es un dry run, y borra solo con `confirm: true`. Con `keep_branch`. Devuelve `wt.remove.v1`.
  - Todos, salvo `launch_session`, suman `dry_run` a su documento, para que el agente sepa si algo cambió.
- **El campo `prompt` de `[agents.<nombre>]`**: los argumentos que `wt` agrega para que el agente arranque con una tarea, con la variable `{prompt}`. Los cinco presets lo traen:

  | Agente | `prompt` |
  |---|---|
  | `claude` | `["{prompt}"]` |
  | `codex` | `["{prompt}"]` |
  | `gemini` | `["--prompt-interactive", "{prompt}"]` |
  | `opencode` | `["--prompt", "{prompt}"]` |
  | `copilot` | `["--interactive", "{prompt}"]` |

- **`--prompt=<texto>`** en `wt create` y `wt resume`: arranca el agente en una conversación nueva con esa tarea, en esta terminal o en la de `--in`.
- **`--prompt-file=<ruta>`** en `wt session run`: es como la terminal nueva recibe la tarea. `wt` escribe el texto en un archivo y lo pasa en el argv de la sesión, porque una tarea con comillas o saltos de línea no sobrevive intacta a cada terminal. `wt session run` lo lee y lo borra.
- **Los logs de los hooks bloqueantes en el recurso `logs`**: las herramientas corren los hooks como `--json`, y su salida va a un log (`pre-create`, `post-create`, `pre-cd`, `pre-remove`). `wt://session/{repo}/{name}/logs/{event}` ahora también los sirve.

**Se modifica**

- **`mcp.tools`** acepta el grupo `orchestration`. El valor por defecto sigue siendo `["read", "sessions"]`.
- **El entorno de un launch**: un launcher ya no recibe `WT_SESSION`, `WT_SESSION_DIR` ni `WT_CONTEXT_FILE` del `wt` que lo lanza. Sin esto, la terminal que un agente líder abre heredaría la sesión del líder, y los hooks de `agent-integrations` del agente nuevo marcarían la sesión equivocada. Pasa lo mismo hoy con `wt resume --in` desde la shell de una sesión.
- **El argv de la sesión** suma `--prompt-file=<ruta>` cuando hay tarea.
- `docs/design/product.md`: la fila de `mcp-orchestration` en "M6, desglosado en changes".
- **README**: la sección del servidor MCP suma el grupo `orchestration`, y la de agentes, `prompt` y `--prompt`.

**Se quita**

- Nada. Sin `orchestration` en `mcp.tools`, el servidor hace lo de hoy, y sin `--prompt`, `wt` también.

## Diferencias con el desglose

La fila de `mcp-orchestration` en `docs/design/product.md` §7 y `0003` §9 fijan las cinco herramientas, `dry_run`, el `confirm` de `close_session`, que se lanza solo por nombre, el campo `prompt` y lo que no existe. Dejan abiertas dos preguntas, y al bajarlo a la spec aparecen tres más. Las cinco son **(decidir)**:

- **(decidir) Las cinco herramientas van en un grupo propio, `orchestration`, apagado por defecto.**
  - Para usarlas, el usuario lo agrega: `[mcp] tools = ["read", "sessions", "orchestration"]`, o `WT_MCP_TOOLS=read,sessions,orchestration` en el registro de un solo agente.
  - `0003` usa `write` de ejemplo, pero `sessions` también escribe. `orchestration` dice lo que habilita: crear, lanzar y cerrar sesiones de otros.
  - Apagado por defecto porque es lo que abre terminales y borra worktrees. Registrar el servidor no debería bastar para eso.
  - La alternativa es prenderlo por defecto, y confiar en `dry_run` y `confirm`. Otra es partirlo en dos grupos, para separar `close_session`; suma una decisión al usuario sin un caso claro.
- **(decidir) La tarea es `prompt`, solo en una conversación nueva, y llega también a la CLI como `--prompt`.**
  - `prompt` en `[agents.<nombre>]` es una lista de argumentos con `{prompt}`, como `context` con `{context_file}`. Se agrega después de `command` y `context`, nunca después de `resume`: retomar una conversación con una tarea nueva no funciona igual en los cinco agentes. Por eso dar una tarea implica `--fresh`.
  - Un agente sin `prompt` no recibe tareas: pasarle una es error de uso (exit 2), antes de crear nada.
  - En la CLI, `wt create --prompt` y `wt resume --prompt`. Se justifica porque con `--in` no hay otra forma de darle una tarea al agente de la terminal nueva (`-x` no se combina con `--in`). Además, prueba desde la CLI el mismo camino que usa la herramienta.
  - La tarea viaja a la terminal nueva en un archivo, no en el argv. El preset `pwsh` pasa el argv por `cmd.exe`, que no puede llevar comillas en un argumento. `wt session run --prompt-file` lee el archivo y lo borra.
  - La alternativa es solo el campo para MCP, sin flag. El camino de la terminal nueva existe igual, pero queda sin una forma de probarlo a mano.
- **(decidir) `create_session` y `launch_session` abren solo la terminal, nunca el editor del perfil.**
  - La terminal es la del argumento `launcher` o, si no viene, la del perfil. Si no hay ninguna, es error de uso (exit 2): el servidor no tiene una terminal propia donde correr el agente.
  - El editor es para la persona. Un agente líder que lanza cinco sesiones no debería abrirle cinco ventanas del editor. Para eso está `wt resume <sesión> --editor`.
  - La alternativa es abrir lo mismo que abre `wt create --profile`, terminal y editor, idéntico a la CLI.
- **(decidir) Los hooks corren como en la CLI, y un agente no puede saltearlos.**
  - Corren los del usuario y los del repo aprobados, como con `--json`: la salida de los bloqueantes va a un log que el agente lee por el recurso `logs`. Un hook que falla es un error con código 7 y la ruta del log.
  - Un hook del repo sin aprobar es error 8, con el hint de `wt hook approve`, que corre la persona. No hay `approve_hooks` (`0003`), ni `no_hooks`.
  - La alternativa es un argumento `no_hooks`. Es más rápido para crear muchos worktrees, pero deja que un agente se saltee el `npm ci` o el chequeo que el repo pide.
- **(decidir) `close_session` borra solo con `confirm: true`, nunca fuerza y no cierra el worktree del servidor.**
  - Sin `confirm: true` es un dry run, aunque `dry_run` no venga. `dry_run: false` sin `confirm` es error de uso, con un hint que nombra `confirm`.
  - Nunca `--force` ni `--force-delete-branch`. Un worktree con cambios es error 5, como en la CLI, y una rama sin mergear queda. `keep_branch` guarda la rama aunque esté mergeada.
  - No cierra el worktree donde corre el servidor: es el del agente que lo llama. Es error de uso (exit 2).
  - La alternativa es permitir `force` con `confirm`. Borrar trabajo sin commitear de otra sesión es justo lo que un agente inducido haría.

Lo que sigue no tiene alternativa razonable o no cambia lo que ves, y queda fijado en la spec y el design:

- **`launch_session` no tiene `dry_run`**, como fija el desglose. No crea ni borra nada: abre una terminal, como `wt resume --in`. Corre `pre-cd` y `post-cd`, y anota `last_used`.
- **Qué agente corre**, como en la CLI. En `create_session`: `agent`, si no el del perfil, si no ninguno (la terminal abre solo la shell). En `launch_session`: `agent`, si no el de la sesión, si no el del perfil.
- **Qué acepta `prompt`**: texto no vacío, de hasta 4000 bytes, sin caracteres de control salvo saltos de línea y tabs, y que no empieza con `-`, porque `claude` y `codex` lo reciben como argumento posicional. En Windows, cada salto de línea llega como un espacio, porque `cmd.exe` no puede pasarlo en un argumento.
- **`sync_worktrees`** toma `names` (una lista de nombres, como los de `wt sync`), `all`, `base` y `dry_run`. Sin `names` ni `all`, sincroniza el worktree del servidor, como `wt sync` sin argumentos.
- **Las operaciones** `createOp`, `removeOp`, `syncOp` y `launchOp` salen de `internal/cli` como las de PR 59. La CLI las usa igual, y sus tests no cambian.

## Capabilities

### New Capabilities

Ninguna.

### Modified Capabilities

- `mcp-server`: "Serving over standard input and output" deja que las herramientas de `orchestration` corran hooks y cambien archivos; "Tool groups" suma el grupo `orchestration`; "Session resources" sirve también los logs de los hooks bloqueantes; requirement nuevo "Orchestration tools".
- `agents`: "Agent definitions" suma `prompt` (y su escenario de campo desconocido cambia de ejemplo); "Presets" suma la columna `prompt`; "Running an agent" agrega los argumentos de `prompt` cuando hay tarea; requirement nuevo "Task of an agent", con las reglas del texto y `{prompt}`.
- `create-worktree`: "Arguments and flags" suma `--prompt`; "Running an agent" y "Launching the worktree" pasan la tarea.
- `sessions`: "Resume command line" y "Agent of a resume" suman `--prompt`; "Session run command line" y "Running a session" suman `--prompt-file`.
- `launchers`: "Session argv" suma `--prompt-file`; "Command launchers" remite al requirement nuevo "Environment of a launch", que saca `WT_SESSION`, `WT_SESSION_DIR` y `WT_CONTEXT_FILE` del entorno de todo launch.

## Impact

- **Código nuevo:**
  - En `internal/cli/ops.go`: `createOp`, `removeOp`, `syncOp` y `launchOp`, que salen de `create.go`, `remove.go`, `sync.go` y `resume.go`.
  - En `internal/cli/mcpcmd.go`: las cinco herramientas del adaptador.
  - En `internal/mcp`: el grupo `orchestration`, los tipos de argumentos y la validación de listas de strings (`names`).
  - En `internal/agent` o `internal/launch`: los argumentos de `prompt` y el archivo de la tarea.
- **Código que cambia:**
  - `internal/config/keys.go`: el campo `prompt`, los presets y el grupo nuevo.
  - `create`, `resume` y `session run`: `--prompt` y `--prompt-file`.
  - `launch.SessionArgv`, el entorno de `runLaunches` y los eventos del recurso `logs`.
- **Sin dependencias nuevas.**
- **Diferencias entre OS:** en Windows, un salto de línea de la tarea llega al agente como espacio. Lo demás es igual en los tres. Las pruebas con terminales y agentes reales quedan para el pase manual final. Las automáticas usan launchers de comando que graban su argv, y agentes falsos.

## Non-goals

- **`approve_hooks`, `merge` y "correr un comando en el worktree"**, que `0003` excluye.
- **Un `command` en `launch_session`**: lanza solo launchers y agentes por nombre, de la config del usuario.
- **Esperar a la sesión lanzada** o leer su salida. El líder la sigue con `list_sessions`, `get_session` y el estado de `agent-integrations`.
- **Una tarea al retomar una conversación**: `prompt` siempre arranca una nueva.
- **`force` en `close_session`**, y cerrar varias sesiones en una llamada.
- **Abrir el editor desde MCP** (ver la decisión de arriba).
- **Un comando de la CLI para cada herramienta**: todas ya tienen el suyo.

## Milestone

M6, quinto corte (`session-context` → `agent-integrations` → `agent-loose-ends` → capa de operaciones → `mcp-server` → **`mcp-orchestration`** → `dashboard`). Ver la tabla "M6, desglosado en changes" en `docs/design/product.md` §7.

Rama del change: `v1.1/mcp-orchestration`, desde `m6/orchestration`, con su pull request a `m6/orchestration`. El change no publica versión: llega a `main` con `release/v1.1.0` (`docs/decisions/0004-rama-de-milestone.md`).
