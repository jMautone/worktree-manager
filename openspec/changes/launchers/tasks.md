# Tasks

Las decisiones puras (`launch.Select`, `Plan`, `Preflight`, `SessionArgv`, el documento `wt.launch.v1` y los planes de los presets para `darwin` y `windows`) se prueban con tests de tabla, sin git ni filesystem, en cualquier OS. Los comandos se prueban in-process con repos git reales en directorios temporales (los helpers de `harness_test.go`, `create_test.go` y `export_test.go`), con launchers de prueba que son programas del propio test (un helper que escribe sus argumentos, su directorio o su stdin a un archivo, y sale con el código que se le pida), nunca una terminal real. La shell del final de `wt session run` se prueba con `SHELL` apuntando a ese helper y `a.env.StdinTTY`/`a.env.IsTTY` inyectados, como el picker. Así corren igual en los tres OS del CI.

## 1. La tabla `launchers`

- [x] 1.1 Sumar `config.TableRule` (`Whole` y `Check`) a `Resolve` según D2. Verificar con tests de `config` con un registro de prueba: una entrada del usuario descarta los campos de defaults de la misma entrada solo con `Whole`, y sin `Whole` (`agents`) se sigue pisando campo por campo; `Check` falla con exit 1 nombrando `<tabla>.<nombre>` y el archivo.
- [x] 1.2 Registrar `launchers.<name>.preset`, `.command` y `.plugin` en `config.Keys`, con sus validaciones y la regla "exactamente uno", según D2. Verificar con tests de `config` de los escenarios "Editor launcher", "Two forms in one entry", "Unknown preset", "Argv inside a longer argument" y "Launchers in the repository file" de `launchers`, y "Key of a launcher" de `config-layers`.
- [x] 1.3 Crear `internal/launch` con `Launcher`, `FromConfig`, `Presets(goos)` y `Select` según D1, y sumar `Presets(runtime.GOOS)` a la capa de defaults en `cli/repo.go`. Verificar con tests de tabla de `Select` (nombre desconocido con la lista ordenada, `--in` con un editor y su hint, `--editor` con un preset) y con tests de `config` de "Presets without configuration" (los tres OS como `goos`), "Replacing a preset entry" y "Launchers after agents".

## 2. Del launcher a una acción

- [x] 2.1 Implementar `SessionArgv` según D3 y los valores de un lanzamiento (`{title}` como `<repo>:<name>`). Verificar con tests de tabla de las tres formas del argv y de un título con repo de otro nombre.
- [x] 2.2 Implementar `Plan` y `Preflight` para `command` y `plugin` según D4 y D6: render de plantillas, `{argv}` reemplazado por los elementos (o por nada en modo editor), la línea del intérprete por OS, el documento `wt.launch.v1` y la búsqueda del programa con `lookPath` inyectado. Verificar con tests de tabla: argv con espacios y comillas en `darwin` y `windows`, editor sin `{argv}`, programa inexistente (exit 1 nombrando launcher y programa), plugin inexistente, y el JSON con `argv: []` y `env: {}`.
- [x] 2.3 Implementar los planes de los presets según D5: el `.command` de `terminal`, el YAML y la URI de `warp` en `darwin` y `windows`, y la consola de `pwsh`, más `Preflight` de un preset de otro OS. Verificar con tests de tabla (golden) del contenido de cada archivo y del `Opener`, con rutas y títulos que tienen espacios y `'`, y del error de "Preset of another operating system".
- [x] 2.4 Implementar `launch.Run` según D4: `Detached` con `process.StartDetached` y `launch.log`, `Plugin` con stdin y stderr, `Preset` con escritura atómica y el opener; y `process.StartConsole` en Windows. Verificar con tests de `launch` que corren el helper como `command` (no espera, log con su salida) y como plugin (recibe el documento, exit 3 falla nombrando el código), y con `GOOS=windows go vet ./...` para `StartConsole`.

## 3. `wt session run`

- [ ] 3.1 Implementar `wt session run <target> [--agent[=<a>]] [--fresh] [--no-agent]` según D9, sin la shell: flags y errores de uso, resolución como `session show`, brief, agente con `PlanResume` y `runExec`, sin hooks ni registro. Verificar con tests in-process de "Session run command line" y "Running a session" (todos sus escenarios), incluido `git-wt -C <path> session run @`.
- [ ] 3.2 Sumar la shell del final según D9: con stdin y stdout terminales, después del agente o de un error; `$SHELL -l` o `/bin/sh`; `pwsh -NoLogo` en Windows; exit code de la shell. Verificar con tests in-process de "Shell after the agent", "Shell after a failure" y "No terminal, no shell" con `SHELL` apuntando al helper, y que la shell no recibe `WT_DIRECTIVE_CD_FILE` ni `WT_PREVIOUS_DIR`.

## 4. `--in` y `--editor` en `wt create`

- [ ] 4.1 Sumar los flags, sus errores de uso y el `Preflight` antes del fetch según D7. Verificar con tests in-process de "Another terminal with a command", "Another terminal and moving the shell", "Unknown launcher", "Editor as a terminal", "Editor without a name", "Program that does not exist" y "Plugin not installed", comprobando que no queda rama ni worktree.
- [ ] 4.2 Lanzar después de crear según D7: no mover la shell con `--in`, líneas `launched`, editor antes que terminal, `-x`/agente solo sin `--in`, y exit 1 si un lanzamiento falla. Verificar con tests in-process de "Launching the worktree" (sus tres escenarios), "Another terminal leaves the shell where it was", "Argv of a create without an agent", "Plugin receives the document", "Editor opens the folder", "wt does not wait for the launcher", "Output of the launcher" y "Plugin that fails".
- [ ] 4.3 `--dry-run` y completions de `create` según D7 y D10. Verificar con tests in-process de "Preview in another terminal", "Preset in a dry run" (con `GOOS` del plan inyectado si el test no corre en macOS) y "Launchers (Windows)" de la misma forma, y que la dry run no escribe ningún archivo de preset.

## 5. `--in` y `--editor` en `wt resume`

- [ ] 5.1 Sumar los flags, sus errores y el `Preflight` antes de `pre-cd`, y mover el chequeo de shell integration a `enterCD`, según D8. Verificar con tests in-process de "Unknown launcher for resume", "Preset as an editor" y "Another terminal without the function", y que los tests existentes de `resume` y `cd` siguen pasando sin cambios.
- [ ] 5.2 Lanzar desde `resume` según D8: sin directiva con `--in`, sello del registro, `launched` en vez del brief, editor antes de `post-cd`, argv con el agente elegido. Verificar con tests in-process de "Resume in another terminal", "Resume with an editor", "Launch fails during a resume", "Argv of a resume", "Title of a session", "Session in the document" y "Plugin as an editor".
- [ ] 5.3 `--dry-run` y completions de `resume` y `session` según D8 y D10. Verificar con tests in-process de "Preview a resume", "Preview a resume in another terminal", "Launchers for resume", "Editors for resume" y de `wt session ` (ofrece `run` y `show`), y que pedir completions no corre ningún launcher.

## 6. Windows y verificación manual

- [ ] 6.1 **[Windows]** Verificar con un test que corre solo en Windows (`launch_windows_test.go`) que un launcher `command` cuyo programa es un `.cmd` en un directorio que el test pone primero en `PATH` arranca y escribe su log, y que un plugin `wt-launch-x.cmd` recibe el documento. Escribir y compilar con `GOOS=windows go vet ./...`; corre en el CI de Windows, que llega con `release/v1.0.0`. En los PR a `m5/sessions` solo lo cubre `cross-build`.
- [ ] 6.2 **[macOS]** **[manual]** Con Claude Code instalado, correr `wt create feat --in terminal -a` y `wt resume feat --in warp` desde zsh. Verificar que se abre Terminal.app (sin pedir el permiso de Automatización) y una pestaña de Warp, en el worktree y con el título `<repo>:feat`, que el brief queda arriba de Claude Code, que al salir del agente queda una sola shell en el worktree, que tu terminal no se movió, y que `--editor=code` con `[launchers.code]` abre VS Code en la carpeta. Diferida al pase manual final, según la política de tests manuales del proyecto.
- [ ] 6.3 **[Windows]** **[manual]** Lo mismo en pwsh con `--in pwsh` y `--in warp`: consola nueva con el título, `git-wt.exe` arrancado por ruta absoluta (no `wt.exe` de Windows Terminal), Ctrl-C le llega al agente, y al salir queda `pwsh`. Confirmar la carpeta de launch configurations de Warp en Windows y ajustar D5 si difiere. Diferida al pase manual final, según la política de tests manuales del proyecto.

## 7. Docs e integración

- [ ] 7.1 Escribir el help según D11: `wt create --help`, `wt resume --help`, `wt session --help`, `wt session run --help` y `[launchers.<name>]` en `wt config --help`. Verificar con el test de help existente y un test que `wt session run --help` menciona `--fresh`, `--no-agent` y la shell del final, y que `wt create --help` menciona `--in` y `--editor=<launcher>`.
- [ ] 7.2 Actualizar `README.md` y `docs/design/product.md` según D11: §4 (sin `--detach`; `wt resume` y `wt session run` con sus flags) y la fila de `launchers` en "M5, desglosado en changes" (las diferencias de `proposal.md`). Verificar con `grep -n "detach\|--in \|--editor\|session run" README.md docs/design/product.md`.
- [ ] 7.3 Correr `gofmt -l .`, `go vet ./...` (también con `GOOS=windows`), `go test -race ./...`, `openspec validate --all --strict` (CLI 1.13.0) y la cross-compilación de los 5 targets de `.goreleaser.yaml`. Verificar que gofmt no imprime nada y que no hay fallos.
- [ ] 7.4 Integrar el change:
  - Sumar en `## [Unreleased]` de `CHANGELOG.md`, en *Added*: launchers (`[launchers.<name>]` con `preset`, `command` y `plugin`, los presets `terminal`, `warp` y `pwsh`, y el protocolo `wt.launch.v1`), `--in` y `--editor` en `wt create` y `wt resume`, y `wt session run`.
  - Usar el PR de la propuesta hacia `m5/sessions`, titulado `feat(launchers): open a session in another terminal with --in`.

  Verificar el título con `git fetch origin && go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<título>"`.

## Workflow follow-up

- Archivar con `/opsx:archive launchers` en el mismo PR, sincronizando las specs, con todas las tareas tildadas y el CI en verde.
- Correr `openspec validate --all --strict` después del archive y commitear en la misma rama.
