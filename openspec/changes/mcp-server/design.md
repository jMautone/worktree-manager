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
- **SDK.** `github.com/modelcontextprotocol/go-sdk` v1.9.0 (requiere Go ≥ 1.25; el repo usa 1.27). Desde v1.7.0 atiende `2026-07-28` y conserva la compatibilidad con `2025-11-25` y anteriores. `mcp.AddTool[In, Out]` deriva los schemas de los tipos, valida la entrada y pone `Out` como `structuredContent` con un bloque de texto con el mismo JSON. Un error del handler sale como resultado con `isError`. Un `*jsonrpc.Error` sale como error de protocolo.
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

### D1. SDK oficial, `github.com/modelcontextprotocol/go-sdk` v1.9.0 (decidir)

El servidor se arma con `mcp.NewServer(&mcp.Implementation{Name: "wt", Version: <versión>}, &mcp.ServerOptions{Instructions: ...})` y corre con `server.Run(ctx, &mcp.StdioTransport{})`. Las herramientas se registran con `mcp.AddTool`, los recursos con `AddResourceTemplate` y el prompt con `AddPrompt`.

Dependencias nuevas, registradas acá como pide `config.yaml`: el SDK y su grafo (`google/jsonschema-go`, `yosida95/uritemplate/v3`, `segmentio/encoding`, `golang.org/x/oauth2`, `golang-jwt/jwt/v5`, `golang.org/x/time`, `golang.org/x/tools`). El paquete `mcp` del SDK trae también su transporte HTTP, así que con stdio solo se enlazan igual `net/http`, `crypto/tls`, `golang.org/x/oauth2` y `golang.org/x/time` además del SDK, `jsonschema-go`, `uritemplate` y `segmentio/encoding` (Go no puede dejar afuera un transporte del mismo paquete). Medido al aplicar, con `-s -w` en `linux/amd64`: 8,8 MB antes y 15,0 MB después (+6,2 MB, +70 %). Es el costo de la decisión del SDK; una implementación propia de stdio lo evitaría a cambio de seguir el protocolo a mano.

Alternativas descartadas:

- **JSON-RPC propio por stdio**: sin dependencias, pero habría que implementar dos revisiones del protocolo (con y sin `initialize`, `server/discover`, `_meta` por request, `resultType`) y seguirlas.
- **`mark3labs/mcp-go`**: no es el oficial, y su soporte de `2026-07-28` va detrás.

### D2. Paquetes: `internal/mcp` (protocolo) y `internal/cli/mcpcmd.go` (adaptador)

```
internal/mcp/
  server.go     // New(Backend, Options) *mcp.Server: registra según los grupos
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

El SDK puede atender llamadas en paralelo, y `app` tiene estado por corrida (`gitVersion`, `oldGit`, los flags globales). Cada llamada arma un `app` nuevo desde el `Env` del servidor, con `json = false` (para que los avisos salgan por stderr), `dryRun = false` y `dir = ""`. El directorio, ya resuelto con `-C` al arrancar, se pasa a cada operación. `Stdout` es un writer que devuelve error: si alguna operación escribiera a stdout fallaría en los tests, en vez de corromper el protocolo.

La configuración se lee una vez al arrancar, para fallar antes de servir y para leer `mcp.tools`. Cada operación la vuelve a leer, como hace hoy, porque el usuario puede editarla mientras el agente corre.

### D4. Documentos: el mismo valor que con `--json`

- **Tipos de salida.** Cada herramienta declara su `Out` con el tipo Go del documento (`reposJSON`, `sessionJSON`, `markJSON`, `configListJSON`), así el SDK deriva el `outputSchema`.
- **`list_sessions`** puede devolver dos formas, `listJSON` y `listAllJSON`. Se declara con `listAllJSON`, cuyos campos `repo`, `repo_path` y `unreadable` no son obligatorios en el schema. Sin `all_repos`, el valor es `listJSON`, que cumple ese schema.
- **`resume_session`** devuelve `struct{ sessionJSON; Brief string; Resume resumeJSON }`, con `resumeJSON{Command string; Agent, AgentCommand *string}`. `Command` es `wt resume ` más `v.title` (`NAME` o `repo:NAME`), citado con `process.ArgvLine` si hace falta. `AgentCommand` es `resumePlanned.line`.
- **El test de igualdad** corre cada herramienta y su comando con `--json` sobre el mismo repo y compara el JSON normalizado.

### D5. Errores

El adaptador convierte el error de una operación así:

- `*cli.Error` → `*mcp.ToolError{Code, Message: oneLine(Msg), Hints}`.
- Cualquier otro error → código 1, como `action` hace con un error que no es `*Error`.

`internal/mcp` lo devuelve como `CallToolResult{IsError: true, StructuredContent: wt.error.v1, Content: [texto "wt: …\nhint: …"]}`.

Los argumentos inválidos (falta uno obligatorio, sobra uno o tiene otro tipo) los rechaza el SDK al validar contra el schema, con `isError` y un texto que nombra el argumento. El schema de entrada pone `additionalProperties: false`.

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

- **Plantillas.** Tres, con el SDK resolviendo `{repo}`, `{name}` y `{event}`.
- **Resolución de `{repo}`.** Si es el nombre (`filepath.Base` del main) del repositorio de `dir`, el target es `{name}` resuelto en `dir`. Si no, es `{repo}:{name}`, que exige `repos_root`. Así un agente lee su propia sesión aunque el usuario no tenga raíces.
- **Lista dinámica.** El SDK lista los recursos agregados con `AddResource`. Un middleware de recepción, sobre `resources/list`, recalcula antes de cada lista los del repositorio de `dir`: para cada worktree con id, `context.md`, `journal.md` y cada `<evento>.log` que existan. Agrega los que faltan y saca los que ya no están, con `RemoveResources`.
- **Lectura.** `os.ReadFile`. Un archivo que no existe, o una sesión que no se resuelve, devuelve `mcp.ResourceNotFoundError(uri)`, que el SDK codifica según la revisión (`-32002` o `-32602`).
- **Eventos válidos.** Los de fondo de `hook.Events` y `launch`. Otro `{event}` es "not found".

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
  - Corre `server.Run` con el contexto del comando, hasta que stdin termine (EOF, `nil` → exit 0).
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
  - el transporte stdio del SDK.

### Windows y macOS

No hay diferencias de diseño:

- stdio es igual en los tres OS, y el SDK usa `\n` como separador en todos.
- Las rutas en los documentos ya salen en forma nativa.
- En Windows, `WriteContext` ya reintenta el reemplazo hasta 2 s si un lector tiene el archivo abierto.
- Los tests de extremo a extremo (`cmd/git-wt`) arrancan el binario con `mcp.CommandTransport` y corren en los tres OS del CI de release.

## Risks / Trade-offs

- **[El SDK cambia rápido: tres minors en seis meses]** → Versión fija en `go.mod`, y tests de extremo a extremo con un cliente de `2025-11-25` y otro de `2026-07-28` contra el binario. Subir de versión es un PR con esos tests en verde.
- **[Un agente inducido por el contenido de un repo escribe en la memoria de otra sesión]** → Las herramientas de `sessions` escriben solo memoria (diario, marcador, una sección del contexto), nunca archivos del worktree ni git. `mcp.tools = ["read"]` (o `WT_MCP_TOOLS=read` en el `mcp add` de un agente) las apaga. El marcador queda con `source = "mcp"`, así se ve quién lo puso.
- **[Los documentos son grandes (`list_sessions` con `all_repos` y `full`)]** → Es lo que pide el agente. El texto duplica el JSON porque así lo pide la spec de MCP para clientes que no leen `structuredContent`. Si molesta, una versión futura puede devolver solo `structuredContent` a los clientes de `2026-07-28`.
- **[`agent_command` puede contener el id de la conversación]** → Es el mismo dato que `agent_state.resume_ref` de `wt.session.v1`, que ya se expone.
- **[Las claves de `agents.*.env` pueden tener secretos]** → `list_agents` devuelve lo mismo que `wt config list --json`, que el agente ya puede correr en su shell. La descripción de la herramienta no lo esconde.
