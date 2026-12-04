# Tasks

Las decisiones puras (`doctor.Git`, `Shell`, `Config`, `Roots`, `Agents`, `Launchers`, `Profiles`, `Repository`, `AgentsInUse`, `LaunchersInUse`, `Render`, `launch.Installed` y la validación de `detect`) se prueban con tests de tabla, sin git ni filesystem, en cualquier OS. El comando se prueba in-process con repos git reales en directorios temporales (los helpers de `harness_test.go` y `export_test.go`), con un `PATH` armado por el test que tiene programas de prueba (agentes, `detect`, plugins y un `git` falso que reporta otra versión), como en los tests de `agents` y `launchers`, nunca un agente o una terminal real. Así corren igual en los tres OS del CI.

## 1. `detect` en los agentes

- [x] 1.1 Registrar `agents.<name>.detect` (lista de argumentos, `NoEnv`, fuera de `.wt.toml`, default `[]`, sin plantillas) y sumar `Detect` a `agent.Agent` según D3. Verificar con tests de `config` de "Detect of a user agent", "Detect is not a template", "Empty element of detect" y "Detect of a preset", y que `wt config list` lo muestra después de `env`.
- [x] 1.2 Sumar `detect = ["<agente>", "--version"]` a los cinco presets según D3, después de confirmar el flag `--version` en la documentación de cada CLI (dejar el enlace en un comentario de `presets.go`). Verificar con los escenarios de "Presets" de `agents` (`detect` con fuente `default`, y que pisar `command` no toca `detect`).

## 2. Efectos nuevos

- [x] 2.1 Implementar `process.Probe` según D3: argv sin intérprete, stdin vacío, stdout y stderr capturados (64 KiB), límite de tiempo con `WaitDelay`, y en unix el grupo de procesos. Verificar con tests de `process`: exit 0 con salida, exit 3 con stderr, programa inexistente, y un programa que duerme cortado por el límite (con un límite corto inyectado) sin dejar el `Wait` colgado aunque un hijo herede los pipes (unix).
- [x] 2.2 Implementar `launch.Installed` e `InstallEnv` según D5, con `URIScheme` en un archivo `windows` que lee el registro con `golang.org/x/sys/windows/registry`. Verificar con tests de tabla por preset y OS (`InstallEnv` falso), y que `GOOS=windows go vet ./...` compila. **[Windows]** el `URIScheme` real se prueba en el job de Windows del PR de release.
- [x] 2.3 Mover la tabla de líneas de instalación a `internal/shell` (`shell.InstallLine`) y usarla en el help de `wt shell init` según D6. Verificar con el test existente de "Help shows the lines" sin cambios.
- [x] 2.4 Sumar `Reported` a `cli.Error` según D2. Verificar con un test de `Run`: con `--json` y `Reported`, stderr queda vacío y el exit code es el del error; sin `--json`, stderr es `wt: <msg>`.

## 3. Los chequeos

- [x] 3.1 Crear `internal/doctor` con `Check`, `Report`, `Counts` y las secciones `Git`, `Shell` y `Config` según D1. Verificar con tests de tabla de las versiones 2.30, 2.37 y 2.47 y de una salida que no se parsea, de `SHELL` (`zsh`, `fish`, `/bin/sh`, vacío) y Windows, y de config sin archivo, inválida y con advertencias.
- [x] 3.2 Implementar `Roots` según D1. Verificar con tests de tabla de una raíz que existe, una que no y una sin home.
- [x] 3.3 Implementar `AgentsInUse` y `Agents` según D1, D3 y D4. Verificar con tests de tabla: presets sin usar no entran; entran el de `agent`, el de un perfil, uno pisado en el archivo del usuario y uno guardado; un nombre no definido no entra; programa encontrado, no encontrado (hint con la clave), plantilla (`skipped`), `resume` con otro programa, y los cuatro resultados de `detect` (primera línea no vacía recortada a 80, `detected`, exit distinto de 0 con stderr, no terminó).
- [x] 3.4 Implementar `LaunchersInUse` y `Launchers` según D1 y D5. Verificar con tests de tabla de cada forma: preset de otro OS (`warning`), `terminal`, `warp` instalado y no, `pwsh`, `command` encontrado, no encontrado y plantilla, y plugin encontrado y no; y que una entrada por defecto sin usar no entra.
- [x] 3.5 Implementar `Profiles` según D1. Verificar con tests de tabla de "Profile that names an agent that does not exist", "Editor as the terminal of a profile", un `editor` que es un preset, "Profile of another machine", "Default profile of another machine" y "Profile that works" (mensaje con los campos, y "default" en el de `default_profile`).
- [x] 3.6 Implementar `Repository` según D1. Verificar con tests de tabla de hooks todos aprobados, alguno sin aprobar (mensaje con evento y comando, hints), sin hooks (sin línea), worktrees prunables, registros huérfanos, ilegibles y con perfil o agente no definido, y el caso sin nada.
- [x] 3.7 Implementar `doctor.Render` y el documento `wt.doctor.v1` según D6 y D7. Verificar con tests de golden output: columnas alineadas, hints bajo el sujeto, título de `repository` con la ruta, resumen (`no problems found`, `1 error, 2 warnings`, `3 warnings`), sin color sin TTY, y `hints` como `[]` en JSON.

## 4. `wt doctor`

- [ ] 4.1 Sumar el comando con su help y juntar los hechos de `git`, `shell` y `config` según D2. Verificar con tests in-process de "Outside a repository", "Extra argument", "Report of a clean machine", "Git missing", "Git too old to tell integration" y "Git too old for wt" (con un `git` falso en el `PATH`), "Through the function", "Without the function (macOS, Linux)", "No configuration file", "Invalid configuration", "Warning of the configuration" y "Repository file".
- [ ] 4.2 Juntar los hechos de `repos_root`, agentes (con los `detect` en paralelo) y launchers según D2, D3 y D4. Verificar con tests in-process de "Missing root", "Presets that are not used", "Default agent not installed", "Agent of a profile", "Agent recorded in a session", "Program written as a template", "Version of an agent", "Agent that does not start", "Detect with the agent's environment", "Detect that does not finish (macOS, Linux)" (con el límite inyectado), "Default entries that are not used (macOS)" y "Preset of another operating system (macOS)" (con `GOOS` inyectado), "Editor not installed", "Plugin not installed" y "Warp of a profile not installed (macOS)" (con `HOME` temporal).
- [ ] 4.3 Juntar los hechos de perfiles y del repo según D2. Verificar con tests in-process de los escenarios de "Profiles check" y de "Hook not approved", "Record of a worktree removed by hand", "Worktree whose directory is gone", "Recorded profile that no longer exists" y "Nothing to report in a repository", y de "Nothing is written" (el registro sigue en el store, también con `--dry-run`).
- [ ] 4.4 Exit code, `--json` y el contrato según D2 y D7. Verificar con tests in-process de "One error", "Summary with warnings", "Clean diagnosis as JSON", "Broken configuration as JSON", y de los escenarios nuevos de `cli-contract` "Report of a diagnosis" y "JSON of a diagnosis with an error".
- [ ] 4.5 **[Windows]** Verificar con tests in-process con `GOOS` real de Windows: "Without the function (Windows)" y un agente cuyo programa solo existe con una extensión de `PATHEXT`. Corren en el job de Windows del PR de release; en el PR al milestone los cubre `cross-build`.

## 5. Docs e integración

- [ ] 5.1 Escribir el help según D8: `wt doctor --help` (secciones, "en uso", estados, exit code, `--json`) y `detect` en `wt config --help`. Verificar con el test de help existente y un test que `wt doctor --help` menciona `wt.doctor.v1` y `detect`.
- [ ] 5.2 Actualizar `README.md` y `docs/design/product.md` según D8: §4, §5, §6 (fila de `doctor` y conteo) y la fila de `doctor` en "M5, desglosado en changes" (las diferencias de `proposal.md`). Verificar con `grep -n "doctor\|detect" README.md docs/design/product.md`.
- [ ] 5.3 Correr `gofmt -l .`, `go vet ./...` (también con `GOOS=windows`), `go test -race ./...`, `openspec validate --all --strict` (CLI 1.13.0) y la cross-compilación de los 5 targets de `.goreleaser.yaml`. Verificar que gofmt no imprime nada y que no hay fallos.
- [ ] 5.4 **[macOS]** **[Windows]** **[manual]** Con la config real (perfil `bugfix` con Claude, Warp y VS Code), correr `wt doctor` en zsh y en pwsh, y `git-wt doctor` sin la función: el reporte refleja lo instalado, Warp se detecta en los dos OS, y el exit code es 0. Diferida al pase manual final, según la política de tests manuales del proyecto.
- [ ] 5.5 Integrar el change:
  - Sumar en `## [Unreleased]` de `CHANGELOG.md`, en *Added*: `wt doctor` (con `--json` y `wt.doctor.v1`) y `detect` en `[agents.<name>]`, con el `detect` de los presets.
  - Usar el PR de la propuesta hacia `m5/sessions`, titulado `feat(doctor): check the setup and what the config names with wt doctor`.

  Verificar el título con `git fetch origin && go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<título>"`.

## Workflow follow-up

- Archivar con `/opsx:archive doctor` en el mismo PR, sincronizando las specs, con todas las tareas tildadas y el CI en verde.
- Correr `openspec validate --all --strict` después del archive y commitear en la misma rama.
