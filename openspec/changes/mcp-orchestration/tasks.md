# Tasks

**Cómo se prueba.**

- **Lo puro, con tests de tabla, sin git ni filesystem:**
  - `agent.CheckTask`, `agent.WithTask` y `agent.TaskForGOOS`.
  - `launch.SessionArgv` con la ruta de la tarea.
  - La elección de la terminal y el modo de `close_session`.
  - `checkArgs` con `[]string`.
- **Las operaciones, con los tests de `internal/cli` que ya existen**, que no cambian. Son la red de la extracción.
- **La CLI nueva (`--prompt`, `--prompt-file`, el entorno de un launch)**, in-process, con el harness de `internal/cli`, launchers de comando que graban su argv y su entorno, y agentes falsos (`echo`, un script que escribe sus argumentos).
- **Las herramientas, in-process,** con el cliente del SDK (solo de tests) contra el `mcpBackend` real, repos git temporales y la validación de `outputSchema` de `mcp-server`.
- **De punta a punta, en `cmd/git-wt`,** el binario con `CommandTransport`: un `create_session` con un launcher que graba su argv y un `close_session` con `confirm`.
- **Manual (diferido al pase final):** cada preset de terminal (`terminal`, `warp`, `pwsh`) con una tarea con comillas y dos líneas, y cada agente real arrancando con su tarea.

## 1. La tarea de un agente

- [x] 1.1 Volver a verificar en la documentación de `codex` y `copilot` cómo arrancan el modo interactivo con un prompt inicial (`codex [PROMPT]`, `copilot -i <prompt>`). Si alguno no lo permite, su preset queda con `prompt = []` y se anota en el design. Verificar dejando el enlace y la fecha en el design.
- [x] 1.2 Sumar `agents.<n>.prompt` en `config/keys.go` y en los presets (D4), y la variable `{prompt}`, válida solo en `prompt`. Verificar con tests de `config`:
  - `wt config get agents.gemini.prompt` en los presets.
  - Un `prompt` de la persona.
  - `{prompt}` en `command`, `resume`, `context` o `detect`: falla con exit 1 y nombra la clave.
  - Un elemento vacío de `prompt`: exit 1.
  - El escenario "Unknown field", ahora con `message`.
- [x] 1.3 Implementar `agent.CheckTask`, `agent.WithTask` y `agent.TaskForGOOS` (D4). Verificar con tests de tabla:
  - Vacía, solo espacios, 4000 y 4001 bytes.
  - Un control (`\x1b`), tab y `\r\n`.
  - Una tarea que empieza con `-`.
  - Un agente sin `prompt`: el error nombra `agents.<n>.prompt`.
  - El orden `command`, `context`, `prompt`.
  - Saltos de línea a espacio solo con `goos == "windows"`.
- [x] 1.4 Sumar `--prompt` a `wt create` (sin `--in`) y a `wt resume` (sin `--in`), con sus errores de uso. Verificar con tests in-process:
  - "Agent with a task" y "Task starts a new conversation".
  - "Task arguments after the context (macOS, Linux)".
  - "Agent that takes no task", "Task that looks like an option", "Task without an agent" y "Task with a command".
  - `--prompt` con `--no-agent`, en `create` y en `resume`.
  - "Task variable in command".
- [x] 1.5 Sumar `--prompt-file` a `wt session run` (D4): lee, borra y valida. Verificar con tests in-process:
  - "Run with a task": el archivo ya no existe.
  - "Missing task file".
  - "Run a task without an agent": el archivo sigue.
  - Un archivo con una tarea inválida: exit 2, y el archivo se borra.
  - Un `--prompt-file=` vacío.
- [x] 1.6 Escribir el archivo de la tarea con `--in` y sumar `--prompt-file` a `launch.SessionArgv` (D4). Borrar el archivo si el launch falla, y no escribirlo con `--dry-run`. Verificar:
  - Con un test de tabla de `SessionArgv`.
  - Con tests in-process: "Create in another terminal with a task", "Resume in another terminal with a task", un plugin que sale con 3 (el archivo ya no está) y `--dry-run` (no hay archivo).
- [x] 1.7 **[Windows]** Verificar "Task on two lines (Windows)" con un agente `.cmd` que escribe sus argumentos, y una tarea con comillas y `&`. Lo cubre el job de Windows del PR de release. (Marcada: corre en el CI de Windows del PR de release.)
- [x] 1.8 Sacar `WT_SESSION`, `WT_SESSION_DIR` y `WT_CONTEXT_FILE` del entorno de todo launch (D8). Verificar con tests in-process:
  - "Launch from inside a session".
  - "Agent of the launched session (macOS, Linux)".
  - En el test de `launchEnviron`, los nombres en minúsculas con `goos == "windows"`.

## 2. Operaciones

- [x] 2.1 Extraer `createOp` y `planCreateOf` de `create.go` (D2), con `createInput` en lugar de cobra. `wt create` pasa a usarlas. Verificar con los tests de `wt create` sin cambios, y con `go vet` y `GOOS=windows go vet`.
- [x] 2.2 Extraer `removeOp` de `remove.go` (D2). Verificar con los tests de `wt remove` sin cambios.
- [x] 2.3 Extraer `syncOp` de `sync.go` (D2), con el reporte en el comando. Verificar con los tests de `wt sync` sin cambios, también el de la interrupción.
- [x] 2.4 Extraer `launchOp` de `resume.go` (D2), y que `wt resume --in` la use. Verificar con los tests de `wt resume` sin cambios.

## 3. Herramientas

- [x] 3.1 Sumar el grupo `orchestration` a `internal/mcp` y a `validateGroups` (D1), con sus anotaciones, y `[]string` a `checkArgs`. Verificar:
  - Con tests de `internal/mcp`: el grupo con un `Backend` falso; `names` con un número adentro da `isError` código 2 y nombra el argumento.
  - Con tests in-process: "Default groups", "Orchestration on" y "Unknown group".
- [x] 3.2 Implementar `create_worktree` (D3). Verificar con tests in-process:
  - "Create a worktree", "Preview a worktree" y "Hook not approved".
  - Un `<repo>:<name>` con `repos_root`.
  - Una rama que ya existe: código 5.
  - Un `default_profile` con agente y terminal: no corre ni lanza nada.
  - El documento igual al de `wt create <name> --no-cd --no-launch --no-agent --json`, más `dry_run`.
- [x] 3.3 Implementar `create_session` (D3, D5). Verificar con tests in-process:
  - "Create a session with a task", "Session without a terminal" y "A command instead of a launcher".
  - La terminal del perfil cuando no viene `launcher`, sin abrir el editor del perfil.
  - El agente del perfil cuando no viene `agent`.
  - Un `launcher` que es un editor: código 2.
  - Con `dry_run`, ni el archivo de la tarea ni el launcher.
- [x] 3.4 Implementar `launch_session` (D3, D5). Verificar con tests in-process:
  - "Launch a session".
  - `prompt` implica `--fresh`.
  - Un hook `pre-cd` que falla: código 7, con el log en los hints, y nada lanzado.
- [x] 3.5 Implementar `sync_worktrees` (D3). Verificar con tests in-process:
  - "Sync worktrees" y "Sync with a conflict".
  - `all` con `names`: código 2.
  - `dry_run` con `would_rebase`.
- [x] 3.6 Implementar `close_session` (D3, D7). Verificar con tests in-process:
  - "Close without confirm", "Close with confirm", "Close a worktree with changes", "Not a dry run without confirm" y "Close the server's own worktree" (por `@`, por nombre y por rama).
  - `keep_branch`.
  - El hook `post-remove` en su log.
- [x] 3.7 Servir los logs de todos los eventos en el recurso `logs` (D6). Verificar con tests in-process de "Log of a blocking hook" y "Unknown event", y con "Listed resources" sin cambios.
- [x] 3.8 Probar de punta a punta en `cmd/git-wt`, con el binario y `CommandTransport` (revisión `2025-11-25`): `create_session` con un launcher de comando que graba su argv, y `close_session` con `confirm`. Verificar que stdout del servidor tiene solo mensajes del protocolo.

## 4. Documentación e integración

- [x] 4.1 Actualizar la ayuda:
  - `wt mcp --help`: el grupo `orchestration` y sus herramientas.
  - `wt create --help` y `wt resume --help`: `--prompt`.
  - `wt session run --help`: `--prompt-file`.
  - `wt config --help`: `prompt` y `{prompt}`.
  - Las instrucciones del servidor.

  Verificar con los tests de ayuda.
- [x] 4.2 README: en la sección MCP, cómo prender `orchestration` y qué hace cada herramienta; en la de agentes, `prompt` y `--prompt`. Verificar leyendo la sección y con los enlaces del README.
- [x] 4.3 `docs/design/product.md`: la fila de `mcp-orchestration`, con "Al implementarlo se fijó…" y las decisiones tomadas. Verificar con `openspec validate --all --strict`.
- [x] 4.4 Pruebas manuales con los tres presets de terminal y los cinco agentes, con una tarea con comillas y dos líneas. Diferidas al pase manual final. (Marcada según la política de pruebas manuales: se hacen cuando todo lo planeado esté lanzado.)
- [x] 4.5 Medir el binario (`-s -w`, `linux/amd64`) y anotarlo en el PR. No debería crecer más de unos KB. (9.134.343 bytes contra 9.048.327 en `d948f5c` con el mismo Go: +86 KB.)
- [x] 4.6 Correr `gofmt -l .`, `go vet ./...` (también con `GOOS=windows` y `GOOS=darwin`), `go test -race ./...`, `openspec validate --all --strict` y el cross-build de los cinco targets. Sumar las líneas bajo `[Unreleased]` en `CHANGELOG.md`. Actualizar el PR a `m6/orchestration` con el título `feat(mcp-orchestration): let an agent create, launch and close sessions` y pasarlo a ready. Verificar con `relcheck pr` y el CI verde.
