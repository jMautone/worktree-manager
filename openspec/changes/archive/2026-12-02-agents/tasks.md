# Tasks

Los tests de `internal/config`, `internal/agent` y `internal/process` son de tabla, sin git. Los del comando son in-process con repos git reales en directorios temporales (los helpers de `create_test.go` y `export_test.go`), con agentes de prueba que son programas del propio test (`git`, o un helper que escribe su entorno), nunca un agente real. Así corren igual en los tres OS del CI.

## 1. Agentes como datos

- [x] 1.1 Sumar a `internal/config` las tablas con nombre según D1: `Key.Table`, `Registry.Field`, el aplanado de `agents.<nombre>.<campo>` en `flattenTables` (tabla de tablas, regla de nombres), el warning único de la tabla en `.wt.toml`, el completado de entradas con sus `Default`, el error de la entrada sin `command`, `Registry.Checks` y `Config.Entries`, con el orden de `Config.Values` de la spec. Verificar con tests de tabla de `resolve_test.go` registrando una tabla de prueba: entrada del usuario, entrada de la capa default pisada en un solo campo (fuentes `user` y `default`), `agents = ["x"]`, `[agents.Bad]`, entrada sin `command`, campo desconocido (warning `agents.x.prompt`), tabla en la capa del repo (un warning, ninguna entrada), `WT_AGENTS_X_COMMAND` ignorada, y el orden de `Values`.
- [x] 1.2 Sumar `validateStringTable` y su presentación según D2. Verificar con tests de tabla: tabla vacía, valores string, valor entero (error), clave vacía y clave con `=` (error), y `displayValue` con claves ordenadas y `{}`.
- [x] 1.3 _(Verificado: `codex resume --last` (acotado al directorio actual, que es el worktree) y `gemini --resume` en su documentación oficial; de `copilot` la referencia lista `--continue` y `--resume` como opciones pero no se pudo leer su descripción, y `opencode --continue` sale de su ayuda. Los cinco quedan con `resume`.)_ Crear `internal/agent` con `Agent`, `Presets`, `ValidName` y `FromConfig` (D3, D6), y registrar en `config.Keys` los tres campos de `agents` y la clave `agent` con su chequeo entre claves. Antes de escribir los presets, verificar el `resume` de `codex`, `gemini`, `opencode` y `copilot` contra la documentación oficial de cada CLI; si alguno no tiene forma de retomar la última conversación, dejar su `resume` en `[]` y ajustar la tabla de "Presets" en la spec. Verificar con tests de tabla de `ValidName` (`claude`, `my-agent2` válidos; `My_Agent`, `2x`, `-x` y vacío inválidos) y con tests de `config` de "Presets" ("Preset without configuration", "Overriding one field of a preset") y de "Default agent" (`WT_AGENT=codex`, `agent = "cluade"` con exit 1, `agent` en `.wt.toml` ignorada).

## 2. Elegir y correr un agente

- [x] 2.1 Implementar `agent.Select` según D3. Verificar con tests de tabla: nombre definido, nombre desconocido (exit 2, hint con los nombres ordenados), `--agent` sin nombre con `agent` puesto, y sin nombre con `agent` vacío (exit 2, hint con `agent` y `--agent=<name>`).
- [x] 2.2 Implementar `Agent.Argv` y `agent.Environ` según D3. Verificar con tests de tabla: `{branch}` y `{name}` renderizados, `{{`/`}}` literales, `env` que reemplaza una variable existente, y en `goos == "windows"` el reemplazo de `Path` por `PATH` sin duplicarla.
- [x] 2.3 Implementar `process.ArgvLine` según D4 y hacer que `Line` la use para más de una palabra. Verificar con los tests existentes de `line_test.go` sin tocarlos, más casos de `ArgvLine`: una palabra con espacio citada en `sh` y en `windows`, `claude` sin citar, y la ida y vuelta de `msvcrtSplit` en Windows.

## 3. `wt create --agent`

- [x] 3.1 Registrar `-a`/`--agent` con valor opcional y validar los errores de uso según D5, antes de leer config y antes de hacer fetch. Verificar con tests in-process de "Arguments and flags" ("Agent with a command", "Agent with JSON", "Agent name as a separate word") y de "Selecting an agent" ("Unknown agent", "No default agent"), comprobando en cada uno que no se creó nada.
- [x] 3.2 Correr el agente después de `post-create` y la directiva, por el mismo camino de `-x`, según D5. Verificar con tests in-process de "Running an agent" de `agents` ("Arguments with spaces", "Template in an argument", "Environment of the agent", "Exit code of the agent", "Agent that cannot start (macOS, Linux)") y de `create-worktree` ("Default agent runs in the worktree", "Agent not run when a hook fails", "Unknown agent creates nothing").
- [x] 3.3 `--dry-run` y completions de `--agent` según D5. Verificar con tests in-process de "Preview with an agent (macOS, Linux)" y del escenario "Agents" de "Completions", y que pedir completions con una config rota no escribe nada.

## 4. `wt config` con agentes

- [x] 4.1 Mostrar las tablas con nombre en `wt config list|get` según D1 y D2: el orden, `CLAVE=valor` en `get` de una tabla, el objeto en `--json`, y el error de clave desconocida con las entradas en el hint. Verificar con tests in-process de "Named tables" ("Fields of every entry", "Table that is not a table of tables", "Entry that does not exist"), de "Table values" (los tres escenarios), de "Agent definitions" (los seis escenarios) y del escenario "No environment variable for an agent".

## 5. Windows

- [x] 5.1 _(Escrito y compila con `GOOS=windows go vet`; corre en el CI de Windows con `release/v1.0.0`.)_ **[Windows]** Verificar con un test que corre solo en Windows (`create_agent_windows_test.go`) el escenario "Program installed as a batch file (Windows)": un `fakeagent.cmd` en un directorio que el test pone primero en `PATH`, que imprime `started` y recibe un argumento con espacios y un `&` como uno solo. Escrito y compilado con `GOOS=windows go vet ./...`; corre en el CI de Windows, que llega con `release/v1.0.0`. En los PR a `m5/sessions` solo lo cubre `cross-build`.
- [x] 5.2 _(Diferida al pase manual final, según la política de tests manuales del proyecto.)_ **[Windows]** **[manual]** Correr `wt create feat -a` en pwsh con `agent = "claude"` y Claude Code instalado con npm. Verificar que Claude Code arranca en el worktree, que Ctrl-C le llega a él y no corta `wt`, y que al salir `wt` devuelve su exit code. Diferida al pase manual final, según la política de tests manuales del proyecto.

## 6. Docs e integración

- [x] 6.1 Escribir el help según D7: `--agent` en `wt create --help` y la sección "Agents" en `wt config --help`. Verificar con el test de help existente y un test que `wt config --help` menciona `[agents.<name>]`, `command`, `resume`, `env` y `agent`, y que `wt create --help` menciona `--agent=<name>`.
- [x] 6.2 Actualizar `README.md` y `docs/design/product.md` según D7: §4 (la fila de `wt create`), §5 (el ejemplo de `[agents.claude]`) y la fila de `agents` en "M5, desglosado en changes" (sin `-x` sin argumento, con `detect` en `doctor`). Verificar con `grep -n "agents\|--agent" README.md docs/design/product.md`.
- [x] 6.3 _(Corrido en Linux: gofmt, vet (también con `GOOS=windows`), `go test -race`, validate 1.13.0 sin fallos y la cross-compilación de los 5 targets. macOS y Windows los cubre el CI.)_ Correr `gofmt -l .`, `go vet ./...` (también con `GOOS=windows`), `go test -race ./...`, `openspec validate --all --strict` (CLI 1.13.0) y la cross-compilación de los 5 targets de `.goreleaser.yaml`. Verificar que gofmt no imprime nada y que no hay fallos.
- [x] 6.4 _(El PR #46 ya tiene el título.)_ Integrar el change:
  - Sumar en `## [Unreleased]` de `CHANGELOG.md`, en *Added*: los agentes como datos (`[agents.<name>]` con `command`, `resume` y `env`), los presets `claude`, `codex`, `gemini`, `opencode` y `copilot`, la clave `agent` y `wt create --agent` (`-a`).
  - Abrir el PR hacia `m5/sessions` titulado `feat(agents): start an agent by name with wt create --agent`.

  Verificar el título con `git fetch origin && go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<título>"`.

## Workflow follow-up

- Archivar con `/opsx:archive agents` en el mismo PR, sincronizando las specs, con todas las tareas tildadas y el CI en verde.
- Correr `openspec validate --all --strict` después del archive y commitear en la misma rama.
