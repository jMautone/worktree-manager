# Design: mcp-server

## Context

Lo que ya existe y este change usa:

- **La capa de operaciones** (PR 59, `internal/cli/ops.go`). Cada comando que necesita `mcp-server` tiene una operación `<comando>Op`: recibe el directorio y sus entradas, no lee cobra ni los flags globales, no escribe salvo avisos y devuelve el resultado del que sale el documento `wt.*.v1`. Son `reposOp`, `listOp`, `sessionShowOp`, `markOp`, `noteOp` y `resumeOp`/`resumePlan`, que solo planifica.
- **Los documentos.** `reposDocument`, `listResult.document()`, `sessionDocument(v)`, `markResult.document()` y el `wt.config.list.v1` de `configListCommand`. Las herramientas los devuelven tal cual.
- **Los errores.** `*cli.Error{Code, Msg, Hints}` y `printError`, que arma `wt.error.v1`. `gitError` y `stateError` ya traducen al contrato de exit codes.
- **La memoria.** `session.Store` tiene `ReadContext`, `WriteContext` (atómico, bajo lock, y borra si queda vacío o igual a la plantilla), `AppendNote`, `ContextPath` y `JournalPath`. `session.NextStep` ya sabe ubicar `## Next step` y cortar en `# ` y `## `.
- **Los logs de hooks.** `<common>/wt/logs/<name|sanitize>/<evento>.log` (spec `hooks`, "Background hooks"), y `launch.log` de los launchers.

Lo verificado el 2026-12-06:

- **Protocolo.** La revisión `2026-07-28` saca `initialize` y suma `server/discover`. La `2025-11-25` sigue en uso. Claude Code negocia la nueva desde su runtime v2 y cae a la vieja con el resto ([changelog](https://modelcontextprotocol.io/specification/2026-07-28/changelog), [Claude Code MCP](https://code.claude.com/docs/en/mcp)).
- **Lo que pide `2026-07-28` a un servidor stdio** ([changelog](https://modelcontextprotocol.io/specification/2026-07-28/changelog)):
  - **Sin handshake.** Cada pedido lleva en `_meta` `io.modelcontextprotocol/protocolVersion` y `io.modelcontextprotocol/clientCapabilities`, y opcionalmente `io.modelcontextprotocol/clientInfo`.
  - **`server/discover`**, obligatorio: `supportedVersions`, `capabilities` e `instructions`.
  - **Resultados.** Todos llevan `resultType: "complete"`, y en `_meta` `io.modelcontextprotocol/serverInfo`. Las listas y `resources/read` llevan `ttlMs` y `cacheScope`.
  - **Métodos que ya no existen:** `ping`, `logging/setLevel`, `initialize` y las suscripciones.
  - **Errores.** Una versión que el servidor no atiende es `-32022`. Un recurso que no existe pasa de `-32002` a `-32602`.
  - **Orden de las herramientas.** `tools/list` debería devolverlas en un orden determinista.
- **SDK.** `github.com/modelcontextprotocol/go-sdk` v1.9.0 atiende las tres revisiones. Se usa solo en tests, como cliente de referencia: `mcp.NewClient` con `IOTransport` y `CommandTransport`, y `ClientSessionOptions{ProtocolVersion}` para elegir la revisión.
- **Registro en cada agente.** Los cinco tienen un `mcp add` no interactivo: `claude mcp add --scope user` (escribe `~/.claude.json`), `codex mcp add` (`~/.codex/config.toml`), `copilot mcp add` (`~/.copilot/mcp-config.json`), `gemini mcp add --scope user` (`~/.gemini/settings.json`; sin `--scope` es por proyecto) y `opencode mcp add --global`.

## Goals / Non-Goals

**Goals:**

- Que cada herramienta sea un adaptador de pocas líneas sobre una operación, sin lógica propia, como pide `0003` §9.
- Que `internal/mcp` no conozca `wt`: registra herramientas, recursos y prompt sobre una interfaz, y se prueba con un cliente del SDK en memoria y una implementación falsa.
- Que el documento de una herramienta sea, byte a byte, el del comando con `--json` en el mismo estado, y que un test lo compare.
- Que stdout sea solo protocolo: ninguna operación escribe en `a.env.Stdout`, y el adaptador lo garantiza con un `Stdout` que falla.

**Non-Goals:**

- La segunda fase (`mcp-orchestration`) y sus operaciones (`create`, `remove`, `sync`, lanzar).
- HTTP, autenticación, notificaciones de cambios y suscripciones.
- Tocar la config de los agentes.

## Decisions

### D1. Implementación propia por stdio; el SDK solo en tests (decidido, revisado)

La primera versión de este change usó el SDK oficial (`go-sdk` v1.9.0). Al aplicarla se midió el costo. El paquete `mcp` del SDK trae su transporte HTTP, y Go no puede dejarlo afuera, así que con stdio se enlazaban igual `net/http`, `crypto/tls`, `golang.org/x/oauth2` y `golang.org/x/time`. Medido con `-s -w` en `linux/amd64`, `git-wt` pasaba de 8,8 MB a 15,0 MB (+70 %). Un binario de prueba con solo el SDK pesa 8,0 MB, y uno con solo `encoding/json` 2,6 MB.

Ahora el servidor es propio. Usa solo `encoding/json`, `reflect`, `bufio`, `sync` y `net/url`, que `wt` ya enlaza o pesan poco. Medido al aplicar con `-s -w`: 8.994.976 bytes en `linux/amd64` (9,0 MB, +0,18 MB, +2 %). Con el SDK eran 15,0 MB. `go version -m` confirma que ni el SDK ni `jsonschema-go` ni `oauth2` están en el binario.

El SDK queda como dependencia solo de los archivos `_test.go`. Figura en `go.mod`, pero no entra en `git-wt`. Su cliente es la referencia del protocolo en los tests de `internal/mcp`, de `internal/cli` y de `cmd/git-wt`, con las revisiones `2025-06-18`, `2025-11-25` y `2026-07-28`.

Alternativas descartadas:

- **El SDK en el binario**: protocolo al día sin escribirlo, pero suma 6,2 MB por un transporte que `wt` no usa.
- **`mark3labs/mcp-go`**: no es el oficial, su soporte de `2026-07-28` va detrás, y también trae HTTP.
- **Solo `2025-11-25`**: menos código, pero Claude Code ya negocia `2026-07-28`, y el SDK de los tests no podría probar esa revisión.

### D1b. El protocolo, en `internal/mcp`

**Framing.** Un mensaje JSON por línea en stdin y en stdout, separado por `\n`.
- Una línea que no es JSON responde `-32700` con `id: null`.
- Un arreglo (batch) responde `-32600`, porque ninguna de las tres revisiones lo admite.
- Las respuestas se escriben de a una, bajo un mutex.

**Concurrencia.**
- Cada pedido corre en su goroutine, con un `context` propio. Las notificaciones se atienden en orden.
- `notifications/cancelled` cancela el contexto del pedido que nombra, y ese pedido no se contesta.
- Al llegar EOF, el servidor espera las respuestas que faltan y sale con `nil`. Así lo pide "Serve and stop".

**Revisiones.** El servidor atiende `2025-06-18`, `2025-11-25` y `2026-07-28`.
- **Pedido de la revisión nueva.** Es el que lleva en `_meta` una `io.modelcontextprotocol/protocolVersion`.
  - Una versión que el servidor no atiende responde `-32022`, con `data: {supported, requested}`.
  - Con `2026-07-28`, sin `clientCapabilities` el pedido es `-32602`.
  - `initialize`, `ping` y `logging/setLevel` son `-32601`.
  - El resultado lleva `resultType: "complete"` y `_meta["io.modelcontextprotocol/serverInfo"]`.
  - Las listas y `resources/read` llevan `ttlMs: 0` y `cacheScope: "private"`: son datos locales del usuario y cambian en cualquier momento.
  - `server/discover` responde `supportedVersions`, `capabilities` e `instructions`.
- **Pedido sin esa clave.** Sigue el handshake.
  - `initialize` negocia la versión del cliente si es una de las dos viejas, y si no, `2025-11-25`. Responde `capabilities`, `serverInfo` e `instructions`.
  - Antes de `initialize`, solo `ping` se contesta. Cualquier otro pedido es `-32600`.
  - `server/discover` es `-32601`, como en un servidor viejo. El cliente nuevo lo usa como sonda.
- **Capacidades.** Siempre `tools: {}`. Con `read`, también `resources: {}` y `prompts: {}`. Nunca `listChanged` ni `subscribe`, porque el servidor no manda notificaciones.

**Métodos.**
- `tools/list`, `tools/call`, `resources/list`, `resources/templates/list`, `resources/read`, `prompts/list` y `prompts/get`.
  - Una lista no pagina: ignora `cursor` y nunca devuelve `nextCursor`.
  - Sin el grupo `read`, las listas de recursos y prompts responden vacías.
- Cualquier otro método es `-32601`.
- Una herramienta desconocida, o de un grupo apagado, es `-32602` ("unknown tool"), igual que un prompt desconocido.
- Un recurso que no existe es `-32002` en las revisiones viejas y `-32602` en `2026-07-28`, con `data: {uri}`.

**Schemas.** `schema.go` deriva el JSON Schema de un tipo Go con `reflect`:
- Un struct es `object`, con sus campos por el tag `json`. Un campo embebido aporta los suyos.
- `required` son los campos sin `omitempty`.
- Un puntero es `[T, "null"]`, un slice es `array` con `items`, un `map[string]T` es `object` con `additionalProperties: T`, y `any` es `{}`.
- La descripción sale del tag `jsonschema`.
- El de entrada agrega `additionalProperties: false`.
- Se calculan una vez, al armar el servidor.

**Validación de los argumentos.** Antes de decodificar, contra el struct de entrada:
- falta uno de `required`;
- sobra uno que el struct no tiene;
- un valor no es del tipo del campo (`string`, `boolean`, string o `null` para un `*string`).

Cada caso es un resultado con `isError`, un texto que nombra el argumento y `wt.error.v1` con código 2. Así es igual al de las combinaciones inválidas.

### D2. Paquetes: `internal/mcp` (protocolo) y `internal/cli/mcpcmd.go` (adaptador)

```
internal/mcp/
  server.go     // New(Backend, Options) *Server, Run(ctx, in, out): grupos, dispatch
  jsonrpc.go    // framing por líneas, mensajes, concurrencia, cancelación, EOF
  protocol.go   // revisiones, initialize, server/discover, _meta, anotaciones
  schema.go     // JSON Schema desde tipos Go, validación de argumentos
  tools.go      // tipos de entrada, anotaciones, descripción de cada herramienta
  resources.go  // plantillas de URI, lista dinámica, lectura
  prompt.go     // handoff
  errors.go     // *ToolError -> resultado con isError y wt.error.v1
internal/cli/
  mcpcmd.go     // wt mcp, wt mcp serve; type mcpBackend struct{ a *app; dir string }
  contextop.go  // contextOp
```

`internal/mcp` define la interfaz que necesita, con documentos como `any` o `json.RawMessage` y errores como `*mcp.ToolError{Code, Message, Hints}`:

```go
type Backend interface {
    ListRepos(ctx) (any, error)
    ListSessions(ctx, ListArgs) (any, error)
    GetSession(ctx, target string) (any, error)
    ResumeSession(ctx, ResumeArgs) (any, error)
    ConfigTable(ctx, table string) (any, error) // "profiles", "agents", "launchers"
    AppendNote(ctx, target, text string) (any, error)
    SetStatus(ctx, StatusArgs) (any, error)
    UpdateContext(ctx, ContextArgs) (any, error)
    Resources(ctx) ([]Resource, error)          // las que existen en el repo del servidor
    ReadResource(ctx, repo, name, kind, event string) (string, error)
    Handoff(ctx, target string) (string, error)
}
```

`internal/cli` la implementa con un `mcpBackend` que llama a las operaciones y traduce `*cli.Error` a `*mcp.ToolError`. Así `internal/mcp` se prueba sin git, y el `mcpBackend` se prueba con repos reales, como el resto de `internal/cli`.

Descartado: el servidor dentro de `internal/cli`. Mezcla el protocolo con cobra y obliga a probar el registro de herramientas con repos de git.

### D3. Un `app` por llamada

El servidor atiende llamadas en paralelo (D1b), y `app` tiene estado por corrida (`gitVersion`, `oldGit`, los flags globales). Cada llamada arma un `app` nuevo desde el `Env` del servidor, con `json = false` (para que los avisos salgan por stderr), `dryRun = false` y `dir = ""`. El directorio, ya resuelto con `-C` al arrancar, se pasa a cada operación. `Stdout` es un writer que devuelve error: si alguna operación escribiera a stdout fallaría en los tests, en vez de corromper el protocolo.

La configuración se lee una vez al arrancar, para fallar antes de servir y para leer `mcp.tools`. Cada operación la vuelve a leer, como hace hoy, porque el usuario puede editarla mientras el agente corre.

### D4. Documentos: el mismo valor que con `--json`

- **Tipos de salida.** El adaptador pasa, por herramienta, un valor del tipo Go del documento (`reposJSON`, `sessionJSON`, `markJSON`, `configListJSON`) en `Options.Documents`, y `schema.go` deriva de él el `outputSchema`.
- **`list_sessions`** puede devolver dos formas, `listJSON` y `listAllJSON`. Se declara con `listAllJSON`, cuyos campos `repo`, `repo_path` y `unreadable` no son obligatorios en el schema. Sin `all_repos`, el valor es `listJSON`, que cumple ese schema.
- **`resume_session`** devuelve `struct{ sessionJSON; Brief string; Resume resumeJSON }`, con `resumeJSON{Command string; Agent, AgentCommand *string}`. `Command` es `wt resume ` más `v.title` (`NAME` o `repo:NAME`), citado con `process.ArgvLine` si hace falta. `AgentCommand` es `resumePlanned.line`.
- **El test de igualdad** corre cada herramienta y su comando con `--json` sobre el mismo repo y compara el JSON normalizado.

### D5. Errores

El adaptador convierte el error de una operación así:

- `*cli.Error` → `*mcp.ToolError{Code, Message: oneLine(Msg), Hints}`.
- Cualquier otro error → código 1, como `action` hace con un error que no es `*Error`.

`internal/mcp` lo devuelve como `CallToolResult{IsError: true, StructuredContent: wt.error.v1, Content: [texto "wt: …\nhint: …"]}`.

Los argumentos inválidos (falta uno obligatorio, sobra uno o tiene otro tipo) los rechaza la validación de D1b, con `isError`, código 2 y un texto que nombra el argumento. El schema de entrada pone `additionalProperties: false`.

Las combinaciones inválidas que el schema no expresa (`repo` con `all_repos`, `text` con `clear`, una `section` desconocida) son `ToolError` con código 2.

### D6. `set_session_status`: `MarkOp` con `Source`

`session.MarkOp` gana el campo `Source string`. `ParseMark` lo deja en `SourceUser`, así que `wt mark` no cambia. `markOp` lo recibe del adaptador, y el MCP pasa `session.SourceMCP = "mcp"`. `Apply` usa `op.Source` en vez de la constante.

La regla de `DropLooseEnd` (un marcador que no es de `user` y cuyo `source` es el agente de `agent_state` arrastra el cabo suelto) no cambia: `mcp` nunca es un agente. Los hooks ya protegen todo `source` distinto del suyo.

### D7. `update_session_context`: una función pura y `contextOp`

`session.ReplaceSection(content, heading, text string) string`, pura y con tests de tabla:

- **Entrada.** Parte de `Template` si `content` es "", busca la línea de `heading` ignorando mayúsculas y espacios finales (la misma comparación que `NextStep`), y reemplaza las líneas hasta la próxima que empiece con `# ` o `## `.
- **Cuerpo nuevo.** Una línea vacía, `text` sin saltos de línea finales y una línea vacía. Con `text` vacío, solo una línea vacía.
- **Sin la sección.** Agrega el heading y el cuerpo al final.

`contextOp(ctx, dir, target, section, text)` resuelve con `resolveMemory`, lee con `ReadContext`, aplica `ReplaceSection` y escribe con `WriteContext`, que ya hace el reemplazo atómico, el lock y el borrado. Las cuatro secciones se mapean a `## Goal`, `## Decisions`, `## Next step` y `## Links`, las de `session.Template`.

### D8. `list_profiles`, `list_agents` y `list_launchers`: `configTableOp` (decidir)

`configTableOp(ctx, dir, table string)` carga la configuración como `wt config list` (con la capa del repositorio de `dir`) y devuelve `wt.config.list.v1` con:

- las claves `table + "."`, en el orden de `cfg.Values`;
- antes, la clave por defecto de la tabla: `agent` para `agents` y `default_profile` para `profiles`.

`configListCommand` pasa a usar la misma función para armar sus filas, así hay un solo lugar que convierte `cfg.Values`.

Alternativa descartada: documentos nuevos por tabla, sin un comando que los produzca.

### D9. Recursos

- **Plantillas.** Tres, en `resources/templates/list`. `ParseURI` resuelve `{repo}`, `{name}` y `{event}`, cada uno un segmento escapado como en una ruta.
- **Resolución de `{repo}`.** Si es el nombre (`filepath.Base` del main) del repositorio de `dir`, el target es `{name}` resuelto en `dir`. Si no, es `{repo}:{name}`, que exige `repos_root`. Así un agente lee su propia sesión aunque el usuario no tenga raíces.
- **Lista dinámica.** `resources/list` pide a `Backend.Resources` los del repositorio de `dir` en cada llamada: para cada worktree con id, `context.md`, `journal.md` y cada `<evento>.log` que existan.
- **Lectura.** `os.ReadFile`. Un archivo que no existe, o una sesión que no se resuelve, es "not found" con el código de la revisión del pedido (D1b).
- **Eventos válidos.** Los de fondo de `hook.Events` (`post-cd`, `post-remove`, `post-merge`, `post-commit`) y `launch`. Otro `{event}` es "not found". `post-create` no es de fondo y no deja log.

### D10. Prompt `handoff`

Arma un solo `PromptMessage` de rol `user`, con este texto:

- "Continue the work of the session <title> with wt. Its brief, context and latest notes follow.";
- el brief de `briefOf(v, now, true).render()`;
- `## Context` y el contenido, o `(no context)`;
- `## Journal` y las últimas 20 líneas que empiezan con `- `, o `(no notes)`.

### D11. `mcp.tools` en `config/keys.go`

Una `Key` nueva:

- `Name: "mcp.tools"`, `Type: "group list"`, `Default: []string{"read", "sessions"}`, `InRepo: false`.
- `Validate` con los grupos conocidos.
- `FromEnv` que divide en `,` y recorta espacios.

El nombre con punto la escribe como `[mcp] tools = [...]`, como `session.archive`. `internal/mcp` exporta `Groups = []string{"read", "sessions"}`, y `config` no lo importa: la lista se repite en `keys.go`, con un test que compara las dos.

### D12. `wt mcp` y `wt mcp serve`

- **`wt mcp`.** Muestra la ayuda: qué es, los grupos, y la tabla de comandos `mcp add` de la spec.
- **`wt mcp serve`.**
  - Rechaza argumentos, `--json` y `--dry-run` antes de leer nada.
  - Resuelve `-C` con `workdir()`, lee la configuración (con sus avisos a stderr) y arma el servidor con los grupos.
  - Corre `mcp.Run(ctx, srv, stdin, stdout)` con el contexto del comando, hasta que stdin termine y se contesten los pedidos leídos (`nil` → exit 0).
  - Un error del transporte sale por stderr con exit 1.
- **Señales.** `cmd/git-wt` no maneja señales hoy, y este change no lo cambia: un SIGINT termina el proceso como a cualquier comando. El cliente cierra stdin para pararlo.

### Decisión pura y efecto

- **Puro, sin git ni archivos:**
  - `session.ReplaceSection`;
  - la traducción de errores;
  - el filtro de claves de `configTableOp`, sobre un `*config.Config` ya resuelto;
  - el armado del texto de `handoff` y del `resume` de `resume_session`;
  - el cálculo de la lista de recursos sobre una lista de archivos.
- **Efecto, en el borde:**
  - las operaciones de `internal/cli`, que ya leen git y el registro;
  - `WriteContext` y `AppendNote`, que ya escriben bajo lock;
  - la lectura de stdin y la escritura de stdout en `jsonrpc.go`. El dispatch y las anotaciones por revisión son funciones puras sobre un mensaje ya leído.

### Windows y macOS

No hay diferencias de diseño:

- stdio es igual en los tres OS, y el servidor usa `\n` como separador en todos. Al leer, un `\r` final de línea se descarta.
- Las rutas en los documentos ya salen en forma nativa.
- En Windows, `WriteContext` ya reintenta el reemplazo hasta 2 s si un lector tiene el archivo abierto.
- Los tests de extremo a extremo (`cmd/git-wt`) arrancan el binario con `mcp.CommandTransport` y corren en los tres OS del CI de release.

## Risks / Trade-offs

- **[El protocolo cambia y hay que seguirlo a mano]** → El SDK de los tests, con versión fija en `go.mod`, es la referencia. Tests en proceso y de punta a punta con clientes de `2025-06-18`, `2025-11-25` y `2026-07-28`. Una revisión nueva del protocolo es un change, que sube el SDK de los tests y suma la revisión. Los clientes negocian hacia atrás, así que una revisión nueva no rompe a los que ya funcionan.
- **[Un bug propio de protocolo que el SDK tolera y un cliente real no]** → Los tests miran también el JSON crudo de stdout (una línea por mensaje, `jsonrpc: "2.0"`, el `id` de cada respuesta). La prueba manual con los cinco agentes queda en el pase final.
- **[Un agente inducido por el contenido de un repo escribe en la memoria de otra sesión]** → Las herramientas de `sessions` escriben solo memoria (diario, marcador, una sección del contexto), nunca archivos del worktree ni git. `mcp.tools = ["read"]` (o `WT_MCP_TOOLS=read` en el `mcp add` de un agente) las apaga. El marcador queda con `source = "mcp"`, así se ve quién lo puso.
- **[Los documentos son grandes (`list_sessions` con `all_repos` y `full`)]** → Es lo que pide el agente. El texto duplica el JSON porque así lo pide la spec de MCP para clientes que no leen `structuredContent`. Si molesta, una versión futura puede devolver solo `structuredContent` a los clientes de `2026-07-28`.
- **[`agent_command` puede contener el id de la conversación]** → Es el mismo dato que `agent_state.resume_ref` de `wt.session.v1`, que ya se expone.
- **[Las claves de `agents.*.env` pueden tener secretos]** → `list_agents` devuelve lo mismo que `wt config list --json`, que el agente ya puede correr en su shell. La descripción de la herramienta no lo esconde.
