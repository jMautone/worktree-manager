# Tasks

Las decisiones puras (`profile.OfSession`, `Select`, `Launches`, `StartsAgent`, `SessionAgent`, `config.ProfileLayer` y `Resolve` con la capa `profile`) se prueban con tests de tabla, sin git ni filesystem, en cualquier OS. Los comandos se prueban in-process con repos git reales en directorios temporales (los helpers de `harness_test.go`, `create_test.go` y `export_test.go`), con los agentes y launchers de prueba que ya usan los tests de `agents` y `launchers` (programas del propio test que graban sus argumentos o escriben un archivo), nunca una terminal real. Así corren igual en los tres OS del CI.

## 1. Config: la tabla `profiles` y la capa

- [x] 1.1 Sumar `Key.Unknown` y el tipo de valor "hook table" (validación por evento, formato de `config get`, `config list` y `--json`) según D3. Verificar con tests de `config` de "Hooks of a profile" (`config-layers`), "Command list that is a string" y "Event that does not exist in a profile" (`profiles`).
- [x] 1.2 Registrar `profiles.<name>.agent`, `.terminal`, `.editor` y `.hooks`, y `default_profile` con su `Check`, según D3. Verificar con tests de `config` de "Profile of two lines", "Profiles in the repository file", "Launcher of another machine", "Default profile that does not exist", "Default profile from the environment", "Default profile in the repository file", "Key of a profile" y "Profiles after launchers".
- [x] 1.3 Sumar el texto de la advertencia de `terminal` y `editor` en la raíz según D3. Verificar con un test de "Terminal at the root".
- [x] 1.4 Sumar `SourceProfile`, `ProfileLayer` y `Config.ProfileHooks`/`Config.Profile` a `Resolve` según D2, y partir `loadConfigQuiet` en leer capas y resolver. Verificar con tests de tabla de `Resolve`: el `agent` del perfil pisa al del usuario y al del repo y pierde con `WT_AGENT`; un agente no definido no entra a la capa ni hace fallar la carga; los hooks del perfil quedan en `ProfileHooks` y no en el valor efectivo; las advertencias se imprimen una vez.

## 2. El perfil como dato

- [x] 2.1 Crear `internal/profile` con `Profile`, `FromConfig`, `Select` y `OfSession` según D1. Verificar con tests de tabla: perfil guardado, guardado que no existe (aviso con perfil y worktree), sin guardar con y sin `default_profile`, y nombre desconocido para `--profile` (hint con la lista ordenada, y con `[profiles.<name>]` cuando no hay ninguno).
- [x] 2.2 Implementar `Launches`, `StartsAgent` y `SessionAgent` según D1 y D6. Verificar con tests de tabla de cada combinación de perfil con `--in`, `--editor`, `--no-launch`, `-x`, `--cd`, `--agent`, `--no-agent` y `--json`, y de `SessionAgent` con y sin `WT_AGENT`.
- [x] 2.3 Sumar `Profile` al registro (`Decode`, escritura, `Born`) según D4. Verificar con tests de `session`: un registro con `profile` se lee y se vuelve a escribir igual; uno sin `profile` no lo escribe; `profile = 3` es un registro ilegible con su motivo.

## 3. Aplicar el perfil en los comandos

- [x] 3.1 Implementar `sessionConfig` y aplicarlo en `cd`, `remove`, `merge` y `step` según D5, y sumar los hooks del perfil a `hookPlanner.commands` según D8. Verificar con tests in-process de "Hook of a profile on remove", "Hook of the default profile on a jump", "Session without a profile", "Recorded profile removed from the configuration" y de un `pre-commit` del perfil en `wt step commit`, y que los tests existentes de `cd`, `remove`, `merge`, `step` y `hooks` siguen pasando sin cambios.
- [x] 3.2 Aplicar el perfil en `session show` y `session run`, sumar la línea `profile` al brief y `profile` y el agente efectivo a `wt.session.v1` y `wt.list.v1` según D5 y D6. Verificar con tests in-process de "Worktree created before profiles", "Brief of a session with a profile", "Profile's agent edited later", "Profile as JSON" y "Worktree created before sessions" (`"profile": null`).

## 4. `wt create`

- [x] 4.1 Sumar `--profile`, `--no-agent` y `--no-launch` con sus errores de uso según D6 y D7. Verificar con tests in-process de "Unknown profile", "No agent and a command" y "Nothing and something" (en `create`), comprobando que no queda rama ni worktree.
- [x] 4.2 Elegir el perfil, aplicar la capa y grabar `profile` solo con `--profile` según D4 y D5. Verificar con tests in-process de "Recorded profile wins", "Default profile is not recorded", "Record of a profile" y "Hooks of a profile run last" y "A failing repository command stops the profile's" (con `.wt.toml` aprobado).
- [x] 4.3 Correr el agente del perfil sin grabarlo según D6. Verificar con tests in-process de "Create starts the profile's agent", "Explicit agent wins", "Profile's agent not defined" y "Profile's agent not needed".
- [x] 4.4 Abrir la terminal y el editor del perfil según D7. Verificar con tests in-process de "Create opens the profile's terminal and editor", "A flag replaces the profile's terminal", "A command keeps the session here", "Profile's terminal is an editor" y "Create without opening anything", y que `--dry-run` imprime los `would launch` del perfil sin correr nada.

## 5. `wt resume`

- [x] 5.1 Sumar `--profile` y `--no-launch` con sus errores, grabar `profile` con `--profile` y aplicar la capa según D4, D5 y D7. Verificar con tests in-process de "Change the profile of a session", "Nothing and something" y "Agent of the session's profile".
- [x] 5.2 Abrir la terminal y el editor del perfil y mover el chequeo de shell integration según D7. Verificar con tests in-process de "Resume opens the session's terminal" (sin `WT_DIRECTIVE_CD_FILE`), "Preview of a profile's launches", "Preset of another operating system in a profile" (con `GOOS` inyectado) y que "Without the function" sigue dando su error antes de cualquier hook, también con un perfil con `terminal` y `--no-launch`.

## 6. `wt config` y completions

- [x] 6.1 Sumar `--profile` a `wt config list` y `wt config get` según D9. Verificar con tests in-process de "Agent from a profile", "Environment beats the profile" y "Profile beats the user file", y con `--json` (la fuente `profile`).
- [x] 6.2 Sumar `completeProfiles` a `--profile` de `create`, `resume`, `config list` y `config get` según D10. Verificar con tests de "Profiles offered" en los cuatro comandos, y que pedir completions no escribe en la terminal ni con una config rota.

## 7. Docs e integración

- [x] 7.1 Escribir el help según D10: `wt create --help`, `wt resume --help`, `wt config --help` (`[profiles.<name>]`, `default_profile`, la capa y los hooks del perfil) y los flags de `wt config list`/`get`. Verificar con el test de help existente y un test que `wt config --help` menciona `[profiles.<name>]`, `default_profile` y `--no-launch`.
- [x] 7.2 Actualizar `README.md` y `docs/design/product.md` según D11: §4, §5 y la fila de `profiles` en "M5, desglosado en changes" (las diferencias de `proposal.md`). Verificar con `grep -n "profile" README.md docs/design/product.md`.
- [x] 7.3 Correr `gofmt -l .`, `go vet ./...` (también con `GOOS=windows`), `go test -race ./...`, `openspec validate --all --strict` (CLI 1.13.0) y la cross-compilación de los 5 targets de `.goreleaser.yaml`. Verificar que gofmt no imprime nada y que no hay fallos.
- [x] 7.4 **[macOS]** **[Windows]** **[manual]** Con un perfil `bugfix` (`agent = "claude"`, `terminal = "warp"`, `editor = "code"`), correr `wt create x --profile bugfix` y `wt resume x` en zsh y en pwsh: se abren Warp con Claude y VS Code, tu terminal no se mueve, y `wt resume x --no-launch` queda en tu terminal. Diferida al pase manual final, según la política de tests manuales del proyecto.
- [x] 7.5 Integrar el change:
  - Sumar en `## [Unreleased]` de `CHANGELOG.md`, en *Added*: perfiles (`[profiles.<name>]` con `agent`, `terminal`, `editor` y `hooks`, y `default_profile`), `--profile` y `--no-launch` en `wt create` y `wt resume`, `--no-agent` en `wt create`, y `--profile` en `wt config list` y `get`, y `profile` en `wt.session.v1` y `wt.list.v1`. Como M5 no está publicado, ajustar la línea de `sessions` en vez de sumar un *Changed*: el `agent` de los documentos y del brief es el efectivo.
  - Usar el PR de la propuesta hacia `m5/sessions`, titulado `feat(profiles): name an agent, a terminal and an editor with --profile`.

  Verificar el título con `git fetch origin && go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<título>"`.

## Workflow follow-up

- Archivar con `/opsx:archive profiles` en el mismo PR, sincronizando las specs, con todas las tareas tildadas y el CI en verde.
- Correr `openspec validate --all --strict` después del archive y commitear en la misma rama.
