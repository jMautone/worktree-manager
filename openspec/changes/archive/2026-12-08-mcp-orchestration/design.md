# Design: mcp-orchestration

## Context

Lo que ya existe y este change usa:

- **El servidor de `mcp-server`** (PR 60). `internal/mcp` registra herramientas por grupo sobre la interfaz `Backend`, valida los argumentos contra el schema de su tipo (`checkArgs`) y traduce `*mcp.ToolError` a un resultado de error con `wt.error.v1`. `internal/cli/mcpcmd.go` implementa `Backend` con un `app` nuevo por llamada (`mcpBackend.app()`), cuyo stdout es un `refusingWriter`.
- **La capa de operaciones** (PR 59, `internal/cli/ops.go`): `<cmd>Op(ctx, dir, …)`, sin cobra y sin escribir en stdout. Faltan las de `create`, `remove`, `sync` y lanzar, que `0003` §9 dejaba para cuando hubiera un segundo adaptador. Este change es ese adaptador.
- **Los comandos**, tal como están hoy:
  - `create.go`: `createFlags.validate(cmd, …)` y `planCreate(cmd, name, f)` leen cobra. `create(ctx, plan, dir)` ejecuta. `createDocument(plan)` arma `wt.create.v1`.
  - `remove.go`: `planRemove(ctx, target, f)` y `remove(ctx, plan, main, report)` ya no leen cobra. `removeDocument(plan)` arma `wt.remove.v1`.
  - `sync.go`: `sync(ctx, names, f, interrupts)` mezcla el plan, el fetch, los rebases y el reporte. `syncDocument(results, dryRun)` arma `wt.sync.v1`.
  - `resume.go`: `resumeOp`/`resumePlan` solo planifican (PR 59). La ejecución (hooks, `last_used`, lanzar) vive en `resume(ctx, f, args)`.
  - `launchcmd.go`: `selectLaunches`, `planLaunches` (con `launch.SessionArgv`) y `runLaunches`, que usa `shell.ChildEnviron`.
- **Hooks con `--json`**: con `a.json`, `runBlocking` manda la salida de los hooks bloqueantes a `openLog(r.Log)` (`<common>/wt/logs/<name>/<event>.log`), con stdin vacío. Un hook que falla da código 7 con la ruta del log en los hints. Las herramientas corren con `a.json = true`, así que ningún hook toca el stdout del protocolo.
- **Agentes**: `agent.Agent{Command, Resume, Env, Context}`, `agent.WithContext`, `agent.Argv` (render de plantillas) y las variables de `agent.ResumeVars()`. `{agent_state.resume_ref}` es el antecedente de una variable válida en un solo campo.

Lo verificado el 2026-12-07, en la documentación de cada agente:

- **`claude "query"`** arranca la sesión interactiva con un prompt inicial ([CLI reference](https://code.claude.com/docs/en/cli-reference)).
- **`gemini -i, --prompt-interactive`**: "Execute prompt and continue in interactive mode".
- **`opencode --prompt`**: el prompt inicial del TUI.
- **`copilot -i, --interactive <prompt>`**: arranca el modo interactivo y ejecuta el prompt. La página de referencia estaba cortada en la copia leída, así que el apply lo vuelve a verificar.
- **`codex [PROMPT]`**: el TUI toma un prompt posicional opcional. La referencia nueva (`learn.chatgpt.com`) no lo muestra, así que el apply lo vuelve a verificar.

Vuelto a verificar en el apply, el 2026-12-08 (tarea 1.1):

- **`codex`**: el [README del repositorio](https://raw.githubusercontent.com/openai/codex/ed5e848f3e5fffeaba7c0e4046e08928da50849c/README.md) tiene, en su tabla de la CLI, `codex "..."` como "Initial prompt for interactive REPL" (`codex "fix lint errors"`). La referencia nueva sigue sin mostrar el posicional del comando sin subcomando. El preset queda `["{prompt}"]`.
- **`copilot`**: la [referencia programática](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-programmatic-reference) dice, en la fila de `--fleet`, "`-p` for non-interactive automation, `-i` for an interactive session". La tabla de opciones de la [referencia de comandos](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-command-reference) sigue cortada en la copia leída. El preset queda `["--interactive", "{prompt}"]`, y la prueba manual 4.4 lo confirma con el agente real.

## Goals / Non-Goals

**Goals:**

- Que cada herramienta de `orchestration` sea, como las de `mcp-server`, un adaptador de pocas líneas sobre una operación que la CLI también usa, sin lógica propia.
- Que un agente no pueda hacer por MCP nada que la persona no pueda hacer con un comando de `wt`, y que todo lo que haga pase por los mismos chequeos.
- Que la tarea llegue al agente nuevo intacta, por cualquier launcher.
- Que las pruebas de `internal/cli` de `create`, `remove`, `sync` y `resume` no cambien con la extracción.

**Non-Goals:**

- Esperar o vigilar la sesión lanzada.
- `approve_hooks`, `merge`, `force`, comandos o rutas en los argumentos.
- Cambiar los presets de launchers o su forma de abrir la terminal.

## Decisions

### D1. Un grupo `orchestration`, apagado por defecto (decidir)

`internal/mcp` suma `GroupOrchestration = "orchestration"` a sus grupos, y `config.validateGroups` lo acepta. El valor por defecto de `mcp.tools` queda `["read", "sessions"]`.

Anotaciones:
- Las cinco llevan `readOnlyHint: false` y `openWorldHint: true`, porque abren terminales y hacen fetch.
- `close_session` y `sync_worktrees` llevan `destructiveHint: true`: borran un worktree o reescriben commits.
- `create_worktree`, `create_session` y `launch_session` llevan `destructiveHint: false`.
- Ninguna es `idempotentHint`.

Alternativas descartadas:
- **`write`**, el ejemplo de `0003`: `sessions` también escribe, así que el nombre no distingue nada.
- **Prendido por defecto**: registrar el servidor alcanzaría para que un agente abra terminales y borre worktrees.
- **Dos grupos** (`orchestration` y `close`): una decisión más para la persona, sin un caso claro que lo pida.

### D2. Operaciones nuevas en `ops.go`

Siguen la convención de PR 59: métodos de `app`, sin cobra, que no escriben en stdout. La CLI pasa a llamarlas, y sus tests son la red.

- **`createOp(ctx, dir, name string, in createInput) (createDone, error)`.**
  - `createInput` tiene `branch`, `base`, `agent` (nombre, `""` o el marcador de "por defecto"), `noAgent`, `profile`, `in`, `editor`, `noLaunch`, `noHooks`, `cd` (tri-estado) y `prompt`.
  - Lo que hoy hacen `createFlags.validate` y `planCreate` sin leer cobra pasa a `planCreateOf(ctx, dir, name, in)`. El adaptador de cobra arma `createInput` desde los flags y sigue haciendo los errores que dependen de cobra (`Changed("-x")`, el nombre del agente separado).
  - `createDone` tiene el plan, la decisión de lanzar y el documento.
  - `-x`, el agente en esta terminal y el directive quedan en el comando: la operación crea, corre hooks, escribe el registro y lanza. El comando, después, corre `-x` o el agente.
- **`removeOp(ctx, dir, target string, in removeInput) (worktree.RemovePlan, error)`**: `planRemove` más `remove`, sin el directive (lo pone el comando cuando la shell está adentro). `removeInput` tiene `keepBranch`, `force`, `forceDeleteBranch` y `noHooks`. MCP nunca pone `force` ni `forceDeleteBranch`.
- **`syncOp(ctx, dir string, names []string, in syncInput, interrupts) ([]syncResult, error)`**: `syncTargets`, `syncBase` y `syncOne`, sin escribir líneas. El reporte (`syncReport`) queda en el comando, y la herramienta usa el mismo `syncReport` para el error.
- **`launchOp(ctx, dir, target string, in resumeFlags) (launchDone, error)`**: la parte de `resume` que corre `pre-cd`, anota `last_used` y el agente, lanza y arranca `post-cd`, sin directive, sin brief y sin correr el agente. `wt resume --in` pasa a usarla.

Alternativa descartada: **que las herramientas armen un argv y llamen a `Run`**. Es menos código, pero deja la validación de argumentos en el parser de flags y obliga a capturar stdout. `0003` §9 pide operaciones.

### D3. Las herramientas, sobre las operaciones

`mcpBackend` suma `CreateWorktree`, `CreateSession`, `LaunchSession`, `SyncWorktrees` y `CloseSession`. Cada una arma un `app` con `json = true`, y `dryRun` según el argumento, y llama a su operación con `b.dir`. Ninguna pone `cd`, `-x` ni `--agent` en esta terminal.

- **`create_worktree`**: `createInput{noAgent: true, noLaunch: true, cd: false}`. Documento: `createJSON` más `dry_run`.
- **`create_session`**: `createInput{in: <terminal>, editor: none, agent, profile, prompt}`.
  - La terminal sale de `launcher`, o de `profile.Terminal` del perfil que aplica (`profile` o `default_profile`). Sin ninguna, `ToolError{Code: 2, Message: "create_session needs a terminal: name a launcher or a profile with one", Hints: ["launchers: list_launchers"]}`.
  - El editor del perfil se ignora: `createInput.noEditor` saca solo el editor del perfil, a diferencia de `--no-launch`, que saca los dos.
  - Documento: `createJSON` más `launch{launcher, title, agent}` y `dry_run`.
- **`launch_session`**: `launchOp` con la terminal elegida igual. Documento: `sessionDocument(v)` del registro ya escrito, más `launch`.
- **`sync_worktrees`**: `syncOp`. Con éxito, `syncDocument(results, dryRun)` más `dry_run`. Si algo no se sincronizó, el `*Error` de `syncReport`, traducido por `toolError`.
- **`close_session`**:
  - `confirm && !dry_run` ejecuta. Si no, corre con `a.dryRun = true`.
  - `dry_run: false` sin `confirm` es `ToolError{Code: 2, Message: "close_session removes a worktree only with confirm: true", Hints: ["to see what it would remove, leave out dry_run", "to remove it, add confirm: true"]}`.
  - Antes de planificar, resuelve el target. Si su `Path` es el worktree que contiene `b.dir`, es código 2 (`"close_session cannot close the worktree the MCP server runs in"`).
  - Documento: `removeJSON` más `dry_run`.

Los documentos con `dry_run` son structs que embeben el JSON del comando (`createJSON`, `removeJSON`, `syncJSON`, `sessionJSON`) más el campo. El schema de salida sale del tipo, como en `mcp-server`. La versión del documento no cambia, porque solo suma campos.

**Argumentos.**
- `internal/mcp` suma los tipos `CreateArgs`, `SessionArgs`, `LaunchArgs`, `SyncArgs` y `CloseArgs`.
- `checkArgs` hoy acepta strings y booleanos. Suma `[]string` (`names`), con el error `argument %q must be an array of strings`.
- Los opcionales son punteros, así que null y ausente son lo mismo.

### D4. La tarea: `prompt`, `{prompt}` y el archivo (decidir)

**Config.**
- `keys.go` suma `agents.<n>.prompt` (`argument list`, `[]` por defecto), validado con `validateArgv(true, agent.PromptVar)`.
- `{prompt}` pasa a ser inválido en `command`, `resume`, `context` y `detect`, como hoy `{agent_state.resume_ref}` fuera de `resume`.
- `presets.go` suma el `prompt` de los cinco presets.
- `agent.Agent` suma `Prompt []string`.

**Decisión pura (`internal/agent`).**
- `CheckTask(task string) error` aplica las reglas del texto: vacío, más de 4000 bytes, controles salvo `\n`, `\r\n` y `\t`, y que empiece con `-`.
- `WithTask(argv []string, a Agent, task string) ([]string, error)` agrega `a.Prompt` a `command` más `context`. Falla si `a.Prompt` está vacío.
- `TaskForGOOS(task, goos string) string` cambia cada salto de línea por un espacio en Windows.
- El valor de `{prompt}` entra en el `map[string]string` de valores de `agent.Argv`.

**Efecto.**
- **En esta terminal** (`wt create --agent --prompt`, `wt resume --prompt`), el argv va directo a `runExec`, con la tarea como un argumento más.
- **Con `--in`**, `planLaunches` escribe la tarea en `<common>/wt/prompts/<random>.txt`, con modo `0600` en macOS y Linux, y `launch.SessionArgv` suma `--prompt-file=<ruta>`. Si el launch falla, el comando borra el archivo. Con `--dry-run` no se escribe, y el argv muestra la ruta que tendría.
- **`wt session run --prompt-file`** lee el archivo, lo borra y valida el texto con `CheckTask`. Después corre `command` más `context` más `prompt`.

**Por qué un archivo y no `--prompt=<texto>` en el argv:**
- El argv pasa por cada launcher. `terminal` (macOS) lo escribe en un script de sh. `warp` lo pone en un launch config o en una URI. `pwsh` lo pasa por `start` de `cmd.exe`, que no puede llevar comillas dentro de un argumento (lo vimos en v1.0.0 con las rutas).
- Un archivo solo pone una ruta en el argv, y las rutas ya funcionan en los tres presets.

**`--prompt` implica `--fresh`.** El argv es `--agent=<n> --fresh --prompt-file=…`, y `session run` rechaza `--prompt-file` con `--no-agent`.

Alternativas descartadas:
- **La tarea en el registro de la sesión**, leída por `session run`: es estado escondido. Un launch fallido la dejaría para el próximo `session run --fresh`.
- **La tarea en una variable de entorno** del launcher: `open -a Terminal` y Warp no pasan el entorno de `wt`.
- **La tarea en `context.md`** (sección Goal): mezcla la memoria de la sesión con la orden de arranque, y no todos los agentes leen el contexto.
- **Agregar `prompt` también después de `resume`**: `claude --continue "x"` funciona, pero en `codex resume --last` y otros no está documentado igual.

### D5. Lanzar abre solo la terminal (decidir)

- `create_session` y `launch_session` arman los pasos de lanzamiento con `selectLaunches` y un `launchFlags{in: <terminal>}`, sin editor, ni el de la persona ni el del perfil.
- `profileTerminals()` se reusa para la terminal del perfil.
- Un `launcher` que es un editor falla con el error de `--in` (código 2), que ya existe en `launch.Select`.

### D6. Hooks como en la CLI, con los bloqueantes en el recurso `logs` (decidir)

- Las operaciones corren con `a.json = true`. `runBlocking` ya manda la salida al log. Un hook sin aprobar sale de `checkApprovals` con código 8 antes de crear nada.
- No hay argumento `no_hooks`: `createInput.noHooks` existe para la CLI, y MCP lo deja en false.
- `logEvents()` en `mcpcmd.go` pasa de "eventos de fondo más `launch`" a "todos los eventos más `launch`". La descripción del template `KindLogs` cambia igual.
- La lista de recursos ya filtra por archivo existente, así que un evento bloqueante aparece solo si corrió con `--json` o desde una herramienta.

### D7. `close_session` (decidir)

Ver D3. "El worktree del servidor" es el `Path` del worktree que contiene `b.dir` (`a.loadRepository(ctx, b.dir).current`). Se compara con el del target después de `filepath.Clean` y `EvalSymlinks` en los dos, para que `@`, el nombre y la rama den lo mismo aunque haya symlinks (macOS `/var`). Fuera de un repo no hay worktree del servidor, y no se rechaza nada por esto.

### D8. El entorno de un launch

- `runLaunches` arma el entorno con `shell.ChildEnviron` y además saca `WT_SESSION`, `WT_SESSION_DIR` y `WT_CONTEXT_FILE` (helper `launchEnviron` en `launchcmd.go`, comparando sin mayúsculas en Windows). Aplica a presets, comandos y plugins por igual.
- La sesión lanzada recibe las suyas de `wt session run` (`session-context`, "Session environment").
- Hoy, sin esto, `wt resume --in` desde la shell de una sesión (o desde un agente con MCP) le pasa al launcher el `WT_SESSION` del que lanza. Los hooks de `agent-integrations` buscan la sesión primero por `WT_SESSION`, así que el agente nuevo marcaría la sesión equivocada desde su shell.

### Decisión pura y efecto

| Pura (sin git ni filesystem) | Efecto |
|---|---|
| `agent.CheckTask`, `agent.WithTask`, `agent.TaskForGOOS` | escribir y leer y borrar el archivo de la tarea |
| `launch.SessionArgv` con la ruta | `launch.Run` con el entorno filtrado |
| elegir la terminal (argumento, perfil, error) | las operaciones de `create`, `remove`, `sync`, `resume` |
| `close_session`: `confirm`/`dry_run` a modo | resolver el worktree del servidor |
| `checkArgs` con `[]string` | — |

### Windows y macOS

- **La tarea.** En macOS y Linux llega como está: `sh -c` con comillas simples la pasa entera, saltos de línea incluidos. En Windows:
  - Cada salto de línea se vuelve un espacio antes de armar la línea de `cmd.exe`, porque `cmd.exe` corta la línea en el primer salto.
  - `%NAME%` se expande si `NAME` existe, igual que en cualquier argumento de un agente hoy (`process.cmdEscape` no lo escapa, porque `cmd.exe` lo expande igual).
  - Las comillas y los operadores pasan bien, como ya prueba `agents`.
- **El archivo de la tarea.** `0600` en macOS y Linux. En Windows, con los permisos por defecto de `.git`. La ruta va en forma nativa en el argv.
- **El entorno.** En Windows, `WT_SESSION` y compañía se comparan sin mayúsculas, como `WT_DIRECTIVE_CD_FILE` hoy.

## Risks / Trade-offs

- **[Un agente inducido crea o lanza sesiones]** → El grupo está apagado por defecto (D1). Solo hay nombres de la config de la persona, nunca comandos. Los hooks del repo necesitan aprobación, y `close_session` necesita `confirm` y nunca fuerza. Queda el riesgo de que un agente con el grupo prendido abra muchas terminales: la persona lo ve y puede apagar el grupo.
- **[La tarea como argumento posicional]** → Una tarea que empieza con `-` se rechaza. Una tarea que el agente interpreta como un comando suyo (`/clear` en Claude) es responsabilidad del agente que la escribe, igual que si la tipeara.
- **[`%NAME%` en Windows]** → Una tarea con `%PATH%` llega expandida. Se documenta. Escaparlo bien en `cmd.exe` no es posible en general.
- **[Flags de `codex` y `copilot` sin verificar del todo]** → El apply los vuelve a verificar en la documentación. Si alguno no toma un prompt inicial, su preset queda con `prompt = []`, y la persona puede definirlo.
- **[Archivos de tarea huérfanos]** → Si la terminal nunca corre `wt session run` (se cerró antes de arrancar), el archivo queda en `<common>/wt/prompts/`. Es texto chico. `wt prune` podría limpiarlo; queda para después.
- **[La extracción de `create` es grande]** → `planCreate` tiene ~250 líneas atadas a cobra. Se separa en pasos, sin cambiar el comportamiento, con los tests de `internal/cli` como red, antes de sumar las herramientas.
- **[`sync_worktrees` reescribe la rama de otra sesión mientras su agente trabaja]** → Igual que `wt sync --all` hoy. `wt sync` saltea un worktree con cambios sin commitear, así que no pisa trabajo en curso.

## Al aplicar

- **Sin `launchOp` aparte.** `launch_session` usa `planResumeRun` y `resumeRun`, las dos mitades de `wt resume` que ya no leen cobra; `wt resume` las usa igual. `createOp` recibe el plan de `planCreateOf`, y `createInput` es `createFlags` con los campos que cobra sabía (`execGiven`, `branchGiven`, `promptGiven`, `agentsJSON`).
- **La terminal obligatoria vive en `selectLaunches`.** `launchFlags` suma `noEditor` (saca solo el editor del perfil, vía `profile.LaunchFlags.NoEditor`) y `terminalFor` (el nombre de la herramienta): sin terminal, código 2 con "<herramienta> needs a terminal: name a launcher or a profile with one", antes de cualquier fetch.
- **`agents.<n>.prompt` como argumento de MCP.** Un `agent`, `profile`, `launcher`, `branch` o `base` vacío es código 2 ("argument … is empty"); un `agent` que no es un nombre válido (`(default)` incluido) también.
- **`close_session`** resuelve el target antes de planificar y compara con el worktree del servidor con `filepath.EvalSymlinks`; usa `removeFlags.stay` para no mover ninguna shell. El servidor pone `Env.Chdir` en nil: ninguna llamada mueve el proceso.
- **Los hooks en segundo plano** (`post-remove`) no corren in-process en los tests de `internal/cli` (re-ejecutan el binario), así que su log se prueba de punta a punta en `cmd/git-wt`.

