# Tasks

**Cómo se prueba.**

- **Lo puro, con tests de tabla, sin git ni filesystem:** `session.ReplaceSection`, la traducción de errores, el filtro de claves por tabla, el texto de `handoff` y el `resume` de `resume_session`.
- **`internal/mcp`, con un cliente del SDK en memoria** (`mcp.NewInMemoryTransports`) contra un `Backend` falso: los grupos, la lista de herramientas, los schemas, los errores, los recursos y el prompt.
- **El adaptador, in-process,** con repos git reales en directorios temporales (`harness_test.go`) y el cliente en memoria contra el `mcpBackend` real. `HOME` y `USERPROFILE` apuntan a un directorio temporal. No corre ningún agente real.
- **De punta a punta, en `cmd/git-wt`,** el binario como proceso con `mcp.CommandTransport`, con un cliente de `2025-11-25` y otro de `2026-07-28`.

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

## 2. Servidor (`internal/mcp`)

- [x] 2.1 Agregar la dependencia `github.com/modelcontextprotocol/go-sdk` v1.9.0 y armar `internal/mcp`: `New(Backend, Options)`, los grupos, las anotaciones, las descripciones y las instrucciones, según D1 y D2. Verificar con el cliente en memoria:
  - "Default groups", "Read only" y "No groups".
  - Las herramientas ordenadas por nombre (el SDK las lista así).
  - Las anotaciones `readOnlyHint` e `idempotentHint`.
  - Cada herramienta declara su schema de entrada con `additionalProperties: false` y su schema de salida.
- [x] 2.2 Implementar los resultados y los errores según D4 y D5. Verificar con el `Backend` falso:
  - El `structuredContent` y el texto con el mismo JSON.
  - Un `ToolError` con hints: `isError`, `wt.error.v1` y las líneas `wt:` y `hint:`.
  - Un error que no es `ToolError`: código 1.
  - "Missing argument", un argumento desconocido y uno de otro tipo.
  - La llamada siguiente a un error responde.
- [x] 2.3 Implementar los recursos según D9. Verificar con el `Backend` falso:
  - Las tres plantillas.
  - La lista recalculada entre dos `resources/list`, cuando aparece un archivo.
  - "not found" con la codificación de cada revisión.
  - Un `{event}` que no es de fondo ni `launch`.
- [x] 2.4 Implementar el prompt `handoff` según D10. Verificar con un test de tabla del armado del texto: "Handoff of a session" con 25 notas y "Handoff without memory".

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

  Anotar en el PR el tamaño del binario antes y después del SDK.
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
