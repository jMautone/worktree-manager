# Tasks

**Cómo se prueba.**

- **Lo puro, con tests de tabla, sin git ni filesystem:** `session.ReplaceSection`, la traducción de errores, el filtro de claves por tabla, el texto de `handoff` y el `resume` de `resume_session`.
- **`internal/mcp`, con el cliente del SDK (solo de tests) sobre `io.Pipe`** contra un `Backend` falso: las tres revisiones, los grupos, la lista de herramientas, los schemas, la validación, los errores, los recursos y el prompt. Lo puro del protocolo (schemas, validación, negociación, anotaciones) con tests de tabla, y el framing con JSON crudo.
- **El adaptador, in-process,** con repos git reales en directorios temporales (`harness_test.go`) y el cliente en memoria contra el `mcpBackend` real. `HOME` y `USERPROFILE` apuntan a un directorio temporal. No corre ningún agente real.
- **De punta a punta, en `cmd/git-wt`,** el binario como proceso con el `CommandTransport` del SDK (solo de tests), con clientes de `2025-06-18`, `2025-11-25` y `2026-07-28`.

## 1. Piezas puras y operaciones nuevas

- [x] 1.1 Sumar la clave `mcp.tools` según D11. Verificar con tests de `config`:
  - El default.
  - `WT_MCP_TOOLS=read, sessions` con espacios y elementos vacíos.
  - `tools = ["read", "admin"]` falla con exit 1, nombrando la clave, el elemento, los grupos y el archivo.
  - `.wt.toml` no la acepta.
  - La lista de grupos de `keys.go` es igual a `mcp.Groups`.

  Verificar también con el escenario "Groups of the MCP server" de `config-layers`.
- [x] 1.2 Implementar `session.ReplaceSection` según D7. Verificar con un test de tabla:
  - Plantilla vacía y contenido "".
  - Una sección en el medio y otra al final.
  - Un heading con mayúsculas y espacios finales.
  - Un cuerpo con `### ` adentro, que se reemplaza entero.
  - Un corte en `# `.
  - Un `text` con saltos de línea finales.
  - Un `text` vacío.
  - Una sección que no existe, que se agrega al final.
- [x] 1.3 Sumar `Source` a `session.MarkOp` y `session.SourceMCP` según D6, con `markOp` recibiendo el `source`. Verificar con tests de `session` (`Apply` con `SourceMCP`, y `ParseMark` sigue en `user`) y con los tests de `wt mark` sin cambios.
- [x] 1.4 Implementar `contextOp` en `internal/cli` según D7. Verificar con tests in-process sobre el `mcpBackend`:
  - "Next step of a new context" y "Other sections kept".
  - `text` igual a la plantilla, que borra `context.md`.
  - Una sección desconocida y un `text` con un carácter de control: código 2.
  - Un worktree sin id: el error de `wt session note`.
- [x] 1.5 Implementar `configTableOp` según D8, y que `wt config list` arme sus filas con la misma conversión. Verificar con tests in-process de "Agents", de `list_profiles` con `default_profile` y de `list_launchers`, y con los tests de `wt config list` sin cambios.

## 2. Servidor propio (`internal/mcp`)

- [x] 2.0 Primera versión sobre el SDK, aplicada y medida: 8,8 → 15,0 MB. Nacho eligió reemplazarla, y queda como referencia de los tests (D1).
- [x] 2.1 Sacar el SDK de `internal/mcp` y de `internal/cli`. Dejarlo solo en archivos `_test.go`. Verificar con `go list -deps ./cmd/git-wt`: ni el SDK ni `net/http` aparecen.
- [x] 2.2 Implementar `schema.go` según D1b: el schema desde un tipo Go y la validación de los argumentos. Verificar con tests de tabla:
  - un struct con campos `omitempty` y sin;
  - un campo embebido;
  - un puntero, un slice, un map y `any`;
  - la descripción del tag;
  - `additionalProperties: false` en la entrada;
  - los schemas de los documentos reales (`sessionJSON`, `listSessionsJSON`, `markJSON`, `configListJSON`, `reposJSON`) son `object`;
  - la validación: el que falta, el que sobra, el de otro tipo y `null` para un `*string`, cada uno nombrando el argumento.
- [x] 2.3 Implementar `jsonrpc.go` y `protocol.go` según D1b. Verificar con tests de tabla de la negociación y las anotaciones, y con JSON crudo:
  - una línea que no es JSON es `-32700`;
  - un batch es `-32600`;
  - un pedido antes de `initialize` es `-32600`, y `ping` sí se contesta;
  - `initialize` con `2025-06-18` y con `2025-11-25` contesta esa versión;
  - una versión desconocida en `initialize` contesta `2025-11-25`;
  - `server/discover` sin `_meta` es `-32601`;
  - un pedido con `_meta` de `2026-07-28` contesta con `resultType` y `serverInfo` sin `initialize`, y las listas llevan `ttlMs` y `cacheScope`;
  - una versión desconocida en `_meta` es `-32022`, con `supported`;
  - `2026-07-28` sin `clientCapabilities` es `-32602`;
  - `ping` con `_meta` de `2026-07-28` es `-32601`;
  - un método desconocido es `-32601`;
  - `notifications/cancelled` deja sin respuesta al pedido que cancela;
  - al EOF se contestan los pedidos en curso.
- [x] 2.4 Portar herramientas, resultados, errores, recursos y prompt al servidor propio, según D4, D5, D9 y D10. Verificar con el cliente del SDK sobre `io.Pipe`, en `2025-11-25` y en `2026-07-28`:
  - "Default groups", "Read only" y "No groups";
  - las herramientas ordenadas por nombre;
  - `readOnlyHint` e `idempotentHint`;
  - los schemas de entrada y salida;
  - el `structuredContent` y el texto con el mismo JSON;
  - `ToolError` con hints, y un error común con código 1;
  - "Missing argument", uno desconocido y uno de otro tipo;
  - la llamada siguiente a un error responde;
  - una herramienta desconocida;
  - las tres plantillas, la lista recalculada y "not found" con `-32002` y `-32602` según la revisión;
  - un `{event}` que no es de fondo ni `launch`;
  - el prompt `handoff`, y el texto de "Handoff of a session" (25 notas) y "Handoff without memory".

## 3. Adaptador y comando

- [x] 3.1 Implementar `wt mcp` y `wt mcp serve` en `internal/cli/mcpcmd.go` según D3 y D12, con el `mcpBackend` sobre las operaciones de `ops.go`. Verificar con tests in-process:
  - "Help with the commands".
  - "Serve with --dry-run", `--json` y un argumento: exit 2.
  - "Invalid configuration": exit 1 y stdout vacío.
  - "Working directory" con `-C`.
  - Un `Stdout` que falla no se usa en ninguna llamada.
- [x] 3.2 Conectar las herramientas de `read` según D4. Verificar con tests in-process sobre repos reales:
  - El documento de `list_repos`, `list_sessions` (con y sin `full`, y con `all_repos`), `get_session`, `list_profiles`, `list_agents` y `list_launchers` es igual al de su comando con `--json`, en el mismo estado.
  - "Sessions of another repository" y `repo` con `all_repos`: código 2.
  - "Resume a session without moving": `last_used` no cambia, no corre ningún hook y `agent_command` es la línea de `wt resume --dry-run`.
  - "Unknown worktree": código 3.
- [x] 3.3 Conectar las herramientas de `sessions`. Verificar con tests in-process:
  - "Note" y el documento igual al de `wt session note --json`.
  - "Status from an agent" y "Status kept by the agent's hooks", corriendo el hook de `claude` con stdin falso.
  - `text` con `clear`, y ninguno de los dos: código 2.
  - `clear` sobre un marcador de `claude` con cabo suelto: lo borra, como `wt mark --clear`.
- [x] 3.4 Conectar los recursos y el prompt. Verificar con tests in-process:
  - "Read a context", "Missing journal" y "Listed resources".
  - El log `post-cd` de una sesión (`post-create` no es de fondo y no deja log).
  - Un `{repo}` de otro repositorio bajo las raíces.
  - El mismo `{repo}` sin `repos_root`: "not found".
  - `handoff` de una sesión real.
- [x] 3.5 Escribir el test de punta a punta en `cmd/git-wt/mcp_test.go`: el binario como proceso, un cliente de `2025-11-25` y otro de `2026-07-28`. Cada uno pide las herramientas, llama `get_session` y `append_session_note`, lee un recurso y cierra stdin. Verificar "Serve and stop", "Revision 2025-11-25", "Revision 2026-07-28" y el exit 0.
- [x] 3.6 **[Windows]** El test de 3.5 corre también en Windows. Corre en el job de Windows del PR de release; en el PR al milestone lo cubre `cross-build` (verde en los 5 targets al aplicar).

## 4. Docs e integración

- [x] 4.1 Escribir el help de `wt mcp` y de `wt mcp serve`:
  - qué es el servidor;
  - los grupos y `mcp.tools`, también por `WT_MCP_TOOLS`;
  - las diez herramientas en una línea cada una;
  - los recursos y el prompt;
  - la tabla de comandos `mcp add`.

  `wt config --help` nombra `mcp.tools`. Verificar con tests in-process que el help tiene los cinco comandos y los dos grupos.
- [x] 4.2 Actualizar `README.md` y `docs/design/product.md`:
  - README: una sección "Let an agent read and note its sessions (MCP)", con el comando de registro de cada agente y las herramientas.
  - `product.md`, "M6, desglosado en changes": la fila de `mcp-server`, con "Al implementarlo se fijó: …" y las diferencias de `proposal.md`.

  Verificar con `grep -n "mcp serve\|mcp.tools" README.md docs/design/product.md`.
- [x] 4.3 Correr las verificaciones. `gofmt` no tiene que imprimir nada, y el resto no tiene que fallar:
  - `gofmt -l .`
  - `go vet ./...`, también con `GOOS=windows` y `GOOS=darwin`
  - `go test -race ./...`
  - `openspec validate --all --strict` (CLI 1.13.0)
  - La cross-compilación de los 5 targets de `.goreleaser.yaml`

  Anotar en el PR y en `design.md` el tamaño del binario: 8,8 MB antes, 15,0 MB con el SDK y el del servidor propio. Verificar con `go version -m` que el SDK no está en el binario.
- [x] 4.4 **[macOS]** **[Windows]** **[manual]** Registrar el servidor en Claude Code, Codex, Copilot, Gemini y OpenCode con los comandos de la spec, y desde cada uno:
  - listar sesiones;
  - leer el contexto como recurso;
  - anotar una nota;
  - cambiar el estado;
  - pedir el `handoff`.

  Esta tarea queda diferida al pase manual final, según la política de tests manuales del proyecto. Marcada como hecha por esa política, sin correrla.
- [x] 4.5 Integrar el change:
  - Sumar en `## [Unreleased]` de `CHANGELOG.md`, en *Added*: `wt mcp serve` con sus diez herramientas, los recursos de sesión, el prompt `handoff` y la clave `mcp.tools`.
  - Usar el PR de la propuesta hacia `m6/orchestration`, con el título `feat(mcp-server): let an agent read and note its sessions over MCP`.

  Verificar el título con `git fetch origin && go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<título>"`.
