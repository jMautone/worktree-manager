# Tasks

**Cómo se prueba.**

- **Lo puro, con tests de tabla, sin terminal ni git:**
  - El `Model` de `internal/dash`: cada modo y sus teclas, el filtro, el cursor que sigue a su clave al aplicar un `Snapshot`, el scroll, el dibujo con y sin color, y el ancho.
  - `dash.Activity`, con todas las combinaciones de `agent_state`, `run` y vivo.
  - La pregunta de cerrar a partir de un `RemovePlan`.
  - `LoadRun` sobre bytes válidos, inválidos y vacíos.
- **Los efectos chicos, con tests de paquete:** `WriteRun`/`ClearRun` en un directorio temporal, y `process.Alive` con el pid propio, el de un hijo que ya terminó y `0`.
- **El comando, in-process,** con el harness de `internal/cli`: `wt dash` manejado por `dash.Run` con un `In` de teclas y un `Out` que no es terminal (como los tests del picker), repos git temporales, launchers de comando que graban su argv y agentes falsos. Los intervalos de refresco se inyectan cortos en los tests.
- **De punta a punta, en `cmd/git-wt`,** el binario con un agente falso que espera un archivo, para ver `run.toml` aparecer, desaparecer y salir en `wt list --json`.
- **Manual (diferido al pase final):** el tablero en Terminal, Warp y pwsh; lanzar con cada preset; un agente real en 🤖/💬; cerrar la terminal de un agente y ver `stopped`.

## 1. `run.toml`

- [x] 1.1 Implementar `process.Alive(pid)` en `alive_unix.go` y `alive_windows.go` (D4). Verificar con tests de `internal/process`: el pid propio está vivo; el de un hijo que ya terminó y fue esperado, no; `0` y `-1`, no. Correr también con `GOOS=windows go vet`.
- [x] 1.2 Sumar a `process.Run` el aviso del pid que arrancó (D4), sin cambiar a quienes ya lo llaman. Verificar con un test de `internal/process` que el pid avisado es el del proceso que termina con el exit code devuelto, y con los tests de `-x` sin cambios.
- [x] 1.3 Implementar `session.Run`, `WriteRun`, `ClearRun` y `LoadRun` (D4). Verificar con tests de `internal/session`:
  - Escribir y leer: `schema` `wt.run.v1`, `started` en UTC truncado al segundo.
  - `ClearRun` con otro pid no borra.
  - Un archivo que no parsea es `nil`.
  - Un registro que queda vacío se borra y el directorio queda con `run.toml`; con `Archive` y `Discard`, `run.toml` se va con el registro.
- [x] 1.4 Escribir y borrar `run.toml` en `runExec` cuando corre un agente, sin `--dry-run` y nunca con `-x` (D4). Verificar con tests in-process y en `cmd/git-wt`:
  - "Run file while the agent runs" y "Run file removed at the end", con `wt create --agent`, `wt resume` y `wt session run`.
  - "Another run took over".
  - "Command without a run file".
  - "Run file that cannot be written": stderr vacío, exit 0.
- [x] 1.5 Sumar `run` a `wt.list.v1` y `wt.session.v1` (D4), leído con el registro. Verificar con tests in-process:
  - "Running agent in the list" y "Running agent as JSON".
  - "Process gone (macOS, Linux)", con un `run.toml` escrito a mano con un pid que no existe.
  - Los tests que cuentan campos de `wt.list.v1` pasan de 26 a 27.
  - Los tests de MCP que validan `list_sessions` y `get_session` contra su `outputSchema`, sin cambios.
- [x] 1.6 **[Windows]** Verificar "Process gone (Windows)" y que el pid de `cmd.exe` está vivo mientras corre un agente `.cmd`. Lo cubre el job de Windows del PR de release. (Marcada: corre en el CI de Windows del PR de release.)

## 2. El modelo del tablero

- [x] 2.1 Exportar de `internal/picker` la regla del filtro (`Matches`) y el recorte de una línea al ancho (D6). Verificar con los tests del picker sin cambios.
- [x] 2.2 Crear `internal/dash` con `Model`, `Row`, `Snapshot` y el modo `normal`: dibujo (título con el conteo, encabezado, filas, línea de estado y línea de teclas), movimiento (`↑`/`↓`/`j`/`k`/`Ctrl-N`/`Ctrl-P`/`PgUp`/`PgDn`/`Home`/`End`), scroll, color, y aplicar un `Snapshot` conservando el cursor por clave (D1, D5). Verificar con tests de tabla:
  - "Header", "Header of every repository", "Narrow terminal", "More rows than fit", "Down and up" y "Dashboard without color".
  - "Cursor follows its session", y la fila del cursor que desaparece: el cursor queda en su posición o en la última.
  - Menos de 6 líneas de alto.
- [x] 2.3 Implementar `dash.Activity` y la columna `AGENT`, con sus colores (D4). Verificar con una tabla de todas las combinaciones de `agent_state` (nulo, `working`, `waiting`, cerrado), `run` (nulo, vivo, muerto) y el agente de la sesión, incluidos "Agent waiting", "Agent running without hooks", "Terminal closed while working" y "Agent at rest".
- [x] 2.4 Implementar los modos `filter`, `choose`, `note`, `confirm` y `busy` del `Model` (D1), con la interfaz `Actions` y un falso. Verificar con tests de tabla:
  - "Filter by agent", "Letters in the filter" y "Escape clears".
  - En `note`, un carácter de control no entra; `Enter` vacío no llama a `Note`.
  - En `confirm`, solo `y` llama a `Close`.
  - En `busy`, las teclas de acción se ignoran y `Ctrl-C` sale con `Interrupted` después del resultado.
  - El mensaje de una acción queda hasta la próxima tecla.
- [x] 2.5 Implementar `dash.Run` sobre `bubbletea` con pantalla alternativa, el canal de `Snapshot` y las acciones en `tea.Cmd` (D6). Verificar con tests como los de `picker.Run`: teclas por `In`, `q` da `Quit`, `Esc` sin filtro da `Quit`, `Ctrl-C` da `Interrupted`, `Enter` da `Resume` con la clave, y un `Snapshot` enviado se dibuja.

## 3. El comando

- [x] 3.1 Sumar `wt dash` con `--all-repos` y `--no-hooks`, sus errores de uso y las filas de `pickSet` ordenadas con `orderByUse` (D5, D8). Verificar con tests in-process:
  - "Not a terminal", "Output to a pipe", "JSON", "An argument" y "Without the function".
  - "Most recent first", "Every repository from outside" y "Outside a repository without roots".
  - "Next step and last use" y "Loose end in the row".
- [x] 3.2 Implementar el refresco de D5: liviano cada 2 s, pesado cada 10 s, `r` y la relectura después de una acción, sin pisar una lectura pesada en curso, y los warnings al salir, una vez cada uno. Verificar con tests in-process con intervalos cortos:
  - "Marker appears", "New worktree" y "Refresh at once".
  - "Warning after closing": el warning sale una sola vez aunque el registro se lea muchas veces.
  - Ningún archivo cambia por refrescar (`mtime` de los registros).
- [x] 3.3 Implementar retomar: `CanResume` antes de cerrar y, al salir con `Resume`, el camino de `wt resume` con el `cdTarget` de la fila y `--no-hooks` (D6). Verificar con tests in-process:
  - "Resume a session", "Exit code of the agent" y "Resume without the function".
  - Con `--dry-run`, la salida de `wt resume --dry-run`.
- [x] 3.4 Implementar lanzar sobre `planResumeRun`/`resumeRun` con `a.json`, `noEditor` y el launcher elegido, y la lista de terminales con el del perfil primero (D2). Verificar con tests in-process:
  - "Launch a session", "Terminal of the profile first", "No editor from the dashboard" y "Launch fails".
  - Sin terminales definidas (con `GOOS` falso sin presets): el mensaje con `[launchers]`.
  - "Hook output in its log".
  - Con `--dry-run`: `would launch …`, y `rec` no corre.
- [x] 3.5 Implementar anotar sobre `noteOp` (D6). Verificar con tests in-process: "Note a session", "Cancel a note" y, con `--dry-run`, `would note feat` sin diario.
- [x] 3.6 Implementar cerrar sobre `removeOp` con `stay`, la pregunta del plan, el aviso de `run` vivo y el rechazo del propio worktree (D3, D7). Verificar con tests in-process:
  - "Close a merged session", "Cancel the close", "Close with changes", "Agent running" y "Own worktree" (también con `-C`).
  - El principal: el mensaje de `wt remove`, sin preguntar.
  - "Hook fails during a close" y un hook del repo sin aprobar (mensaje con `wt hook approve`).
  - "Preview a close".
- [x] 3.7 Implementar salir: "Quit" y "Ctrl-C", y que una acción en curso termina antes de salir. Verificar con tests in-process.
- [x] 3.8 Probar de punta a punta en `cmd/git-wt`: `wt dash` con stdin y stdout que no son terminal sale con 2; y `run.toml` con el binario y un agente que espera un archivo, visto por `wt list --json`.

## 4. Documentación e integración

- [x] 4.1 Actualizar la ayuda: `wt dash --help` con las teclas, y `wt list --help` y `wt session show --help` con `run`. Verificar con los tests de ayuda.
- [x] 4.2 README: una sección de `wt dash` (qué muestra, las teclas, `run.toml` como pista) y su fila en la tabla de comandos. Verificar leyendo la sección y con los enlaces del README.
- [x] 4.3 `docs/design/product.md`: la fila de `dashboard`, con "Al implementarlo se fijó…" y las decisiones tomadas; y la fila de `wt dash` en la tabla de comandos con las teclas. Verificar con `openspec validate --all --strict`.
- [x] 4.4 Pruebas manuales del tablero en Terminal, Warp y pwsh, con agentes reales. Diferidas al pase manual final, según la política de pruebas manuales. (Marcada: diferida al pase manual final.)
- [x] 4.5 Medir el binario (`-s -w`, `linux/amd64`) y anotarlo en el PR. No debería crecer más que unas decenas de KB: `bubbletea` ya está.
- [x] 4.6 Correr `gofmt -l .`, `go vet ./...` (también con `GOOS=windows` y `GOOS=darwin`), `go test -race ./...`, `openspec validate --all --strict` y el cross-build de los cinco targets. Sumar las líneas bajo `[Unreleased]` en `CHANGELOG.md`. Actualizar el PR a `m6/orchestration` con el título `feat(dashboard): watch and act on every session from one view` y pasarlo a ready. Verificar con `relcheck pr` y el CI verde.
