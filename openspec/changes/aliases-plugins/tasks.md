# Tasks

Las decisiones puras (filtros y `RenderLists` de `template`, `validateAliases`, `extend.Resolve`, `ValidName`, `Suggest`, `Externals`, `AliasLine`, `doctor.Aliases` y `doctor.External`) se prueban con tests de tabla, sin git ni filesystem, en cualquier OS. Los comandos se prueban in-process con repos git reales en directorios temporales (los helpers de `harness_test.go` y `export_test.go`), con un `PATH` armado por el test que tiene externos de prueba (`wt-args`, `wt-fail`, `wt-hi`, y en Windows `wt-hi.cmd`) y el programa que imprime sus argumentos que ya usan los tests de `wt each`. Así corren igual en los tres OS del CI.

## 1. Plantillas

- [x] 1.1 Sumar filtros con argumento al parser según D1 (`nombre(arg)`, espacios adentro, entero decimal, rango por filtro, error que nombra el filtro como se escribió, lista de filtros desde el mapa). Verificar con tests de `template` de "Argument of a filter", "Argument to a filter that takes none", `codename(9)`, `codename(x)`, `codename()` y un paréntesis sin cerrar, y que los tests existentes de sintaxis siguen verdes.
- [x] 1.2 Implementar `hash_port` según D1. Verificar con la tabla de la spec (`feat` → `15681`, `main` → `13592`, `feature/x` → `12842`, vacío → `16261`) y con los escenarios "Port of a branch" y "Same port on every OS" in-process.
- [x] 1.3 Implementar `codename(n)` y `words.go` según D1, con las listas de la spec. Verificar con la tabla de la spec (`codename(1..3)` de `feat`, `main` y `feature/x`), un test de las listas (256 únicas, `[a-z]+`, ordenadas, sin palabras en común) y los escenarios "Codename of a branch", "Default number of words" y "Number of words out of range".
- [x] 1.4 Sumar `RenderLists`, `Uses` y `UsesAny` a `Template` según D3. Verificar con tests de tabla: filtros aplicados a cada elemento, lista vacía, variable de lista usada dos veces, y que `Render` sin listas no cambia.

## 2. Configuración

- [x] 2.1 Registrar `aliases` y `config.AliasVars()` según D2. Verificar con tests de `config` de "Alias of the user file", "Invalid name", "Unknown variable", un valor vacío o solo espacios, un valor que no es string, "Aliases" y "Repository sets aliases" de `config-layers`, "No environment variable for aliases", y que `wt config list` muestra `aliases` después de `session.archive`.

## 3. Resolver y correr

- [x] 3.1 Crear `internal/extend` con `Resolve`, `ValidName`, `Suggest` y `AliasLine` según D3. Verificar con tests de tabla de la precedencia (comando > alias > externo; alias con nombre de comando; `launch-x`; nombre con mayúsculas; desconocido), de `Suggest` (distancia 1 y 2, nada a 3) y de `AliasLine` en `darwin` y `windows` (con y sin `{args}`, sin argumentos, argumentos con espacios, comillas, `%` y operadores de `cmd.exe`).
- [x] 3.2 Implementar `Externals` según D3. Verificar con tests de tabla: primero por nombre en el orden de `PATH`, `wt-launch-*` afuera, nombres inválidos afuera, y en `windows` la extensión de `PATHEXT` (sin distinguir mayúsculas) quitada y los archivos sin extensión válida afuera.
- [x] 3.3 Despachar en `cli.Run` según D4 (`splitGlobal`, `FlagSet` de los flags globales, carga de config solo para nombres que no son comandos, error de comando desconocido con sugerencias de aliases). Verificar con tests in-process de "Alias with the name of a command", "Alias before an external command", "Launcher plugin is not a command", "Name with upper case", "Unknown name with an invalid configuration", "Command with an invalid configuration", "Not found", "Unknown command close to an alias" de `cli-contract`, y que `wt lsit` y `wt --bogus x` siguen dando los errores de hoy.
- [x] 3.4 Correr un alias según D4. Verificar con tests in-process de "Arguments kept whole (macOS, Linux)", "Arguments appended", "Filter on the arguments", "No arguments", "Variables of the worktree", "Working directory", "Working directory of -C", "Exit code (macOS, Linux)", "Outside a repository without worktree variables", "Outside a repository with worktree variables", "Protocol variables not passed", "Global flag after an alias" y "Exit code of an alias" de `cli-contract`, y "Aliases of a repository are ignored"; con la función de shell real, "Shell stays where it is".
- [x] 3.5 Correr un externo según D4. Verificar con tests in-process de "Arguments of an external command", "Exit code of an external command" y que un externo no recibe `WT_DIRECTIVE_CD_FILE` ni `WT_PREVIOUS_DIR`.
- [x] 3.6 Flags globales antes del nombre según D4. Verificar con tests in-process de "Dry run of an alias (macOS, Linux)", "Dry run of an external command", "JSON requested" y "No color".
- [x] 3.7 `wt help <nombre>` según D5. Verificar con tests in-process de "Help of an alias", "Help of an external command", "Help flag of an external command" y "Unknown help topic".
- [x] 3.8 **[Windows]** Verificar con tests in-process con `GOOS` real de Windows: "Arguments kept whole (Windows)", "Exit code (Windows)" y "Batch file (Windows)". Corren en el job de Windows del PR de release; en el PR al milestone los cubre `cross-build`.

## 4. Completions y doctor

- [x] 4.1 Completions según D6, empezando por confirmar que cobra llama al `ValidArgsFunction` de la raíz (si no, el plan B de D6). Verificar con tests in-process de `__complete` de "Aliases and external commands" y "Arguments of an alias", y que una config inválida deja afuera los aliases sin escribir nada en la terminal.
- [x] 4.2 Las secciones `aliases` y `external` de `doctor` según D7. Verificar con tests de tabla de `doctor.Aliases` y `doctor.External`, y tests in-process de "Alias that works", "Alias hidden by a command", "No aliases", "External command found", "External command hidden by an alias" y "Launcher plugins are not listed", y que los escenarios existentes de `doctor` siguen verdes con un `PATH` de test sin `wt-*`.

## 5. Docs e integración

- [ ] 5.1 Escribir el help según D8: el párrafo de `wt --help` y `aliases` y los filtros en `wt config --help`. Verificar con el test de help existente y un test que `wt --help` menciona `wt help` para aliases y externos.
- [ ] 5.2 Actualizar `README.md` y `docs/design/product.md` según D8: §4, §5 y la fila de `aliases-plugins` en "M5, desglosado en changes" (las diferencias de `proposal.md`). Verificar con `grep -n "alias\|hash_port\|codename" README.md docs/design/product.md`.
- [ ] 5.3 Correr `gofmt -l .`, `go vet ./...` (también con `GOOS=windows`), `go test -race ./...`, `openspec validate --all --strict` (CLI 1.13.0) y la cross-compilación de los 5 targets de `.goreleaser.yaml`. Verificar que gofmt no imprime nada y que no hay fallos.
- [ ] 5.4 **[macOS]** **[Windows]** **[manual]** Con un alias `dev` que usa `{branch|hash_port}` y un `wt-hello` en el `PATH` (script en macOS, `.cmd` en Windows), correr en zsh y en pwsh `wt dev`, `wt hello a b`, `wt help dev`, `wt doctor` y completar `wt d<TAB>`: el alias corre en el directorio actual con el puerto de la rama, el externo recibe los argumentos, y la shell no se mueve. Diferida al pase manual final, según la política de tests manuales del proyecto.
- [ ] 5.5 Integrar el change:
  - Sumar en `## [Unreleased]` de `CHANGELOG.md`, en *Added*: aliases en `[aliases]` (`wt <alias>`, `{args}`), subcomandos externos `wt-<x>`, `wt help` de los dos, sus completions y las secciones `aliases` y `external` de `wt doctor`, y los filtros `hash_port` y `codename(n)`.
  - Usar el PR de la propuesta hacia `m5/sessions`, titulado `feat(aliases-plugins): extend wt with aliases and wt-<x> commands`.

  Verificar el título con `git fetch origin && go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<título>"`.

## Workflow follow-up

- Archivar con `/opsx:archive aliases-plugins` en el mismo PR, sincronizando las specs, con todas las tareas tildadas y el CI en verde.
- Correr `openspec validate --all --strict` después del archive y commitear en la misma rama.
