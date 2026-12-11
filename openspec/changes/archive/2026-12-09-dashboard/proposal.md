# Proposal: dashboard

## Why

Con tres o cuatro agentes trabajando en paralelo, cada uno en su worktree y su terminal, saber cuál te espera hoy es ir terminal por terminal, o correr `wt list --full` cada tanto y leer la columna `MARK`. Lo que M6 ya produce (el estado de cada agente, sus cabos sueltos, el siguiente paso del contexto, el último uso) está en los registros, pero ninguna vista lo junta ni se actualiza sola. Y para actuar sobre lo que ves (retomar una sesión, abrirla en otra terminal, anotar algo, cerrarla) hay que tipear otro comando con el nombre del worktree.

`dashboard` es la vista humana del milestone: `wt dash` muestra las sesiones del repo, o de todos, refrescadas releyendo el disco, y deja actuar sobre la fila marcada con una tecla. Las acciones son los mismos comandos de siempre (`wt resume`, `wt resume --in`, `wt session note`, `wt remove`), sobre las mismas operaciones que usa MCP. Además, `wt` empieza a dejar `run.toml` mientras corre un agente que lanzó él, para que el tablero distinga una sesión viva de una que quedó en 🤖 porque se cerró la terminal.

## What Changes

**Se agrega**

- **`wt dash`**: un tablero de sesiones a pantalla completa (TUI), con `--all-repos` y `--no-hooks`. Toma las sesiones de `wt list` (o de `wt list --all-repos`, también desde afuera de un repo con `repos_root`), como el picker.
  - **Columnas**: `NAME` (y `REPO` con varios repos), `AGENT` (el agente de la sesión y qué hace: `working`, `waiting`, `running` o `stopped`), `MARK` (el marcador con la frase del cabo suelto, como `wt list --full`), `NEXT` (la primera línea del siguiente paso), `USED` (hace cuánto se usó), y `CHANGES`, `BASE` y `STATE` de `wt list`.
  - **Teclas**:

    | Tecla | Acción | Equivale a |
    |---|---|---|
    | `Enter` | retomar: cierra el tablero y retoma la sesión acá | `wt resume <sesión>` |
    | `l` | lanzar en otra terminal, elegida de una lista | `wt resume <sesión> --in <launcher>` |
    | `n` | anotar una línea en el diario | `wt session note <sesión> <texto>` |
    | `x` | cerrar, con confirmación | `wt remove <sesión>` |
    | `/` | filtrar, como el picker | |
    | `r` | refrescar ya | |
    | `q`, `Esc` | salir (0); `Ctrl-C` sale con 130 | |

  - **Refresco**: relee los registros cada 2 segundos y el estado de git cada 10, sin daemon ni red.
- **`run.toml`**: mientras `wt` corre un agente en foreground (`wt create --agent`, `wt resume`, `wt session run`), escribe `<git-common-dir>/wt/sessions/<id>/run.toml` con el agente, el pid y la hora de inicio, y lo borra cuando el agente termina. Es una pista: si el proceso ya no existe, la sesión no está corriendo.
- **El campo `run`** en `wt.list.v1` y `wt.session.v1`: `agent`, `pid`, `started` y `alive`, o null. Llega solo, por esos documentos, a `list_sessions` y `get_session` de MCP.

**Se modifica**

- `docs/design/product.md`: la fila de `dashboard` en "M6, desglosado en changes", con lo que fije el apply.
- **README**: una sección de `wt dash`, y la fila de la tabla de comandos.

- **Claves de config**: ninguna nueva ni modificada.

**Se quita**

- Nada. Sin `wt dash`, `wt` hace lo de hoy, salvo que ahora escribe y borra `run.toml` alrededor de un agente.

## Diferencias con el desglose

La fila de `dashboard` en `docs/design/product.md` §7 fija el comando, `--all-repos`, qué se muestra, el refresco releyendo, `run.toml` como pista, las cuatro acciones y que sin terminal es error de uso. Al bajarlo a la spec aparecen cinco preguntas. Las cinco son **(decidir)**:

- **(decidir) Las acciones son letras, y se filtra con `/`.**
  - `Enter` retoma, `l` lanza, `n` anota, `x` cierra, `r` refresca y `q` sale. `/` abre el filtro, que filtra como el del picker; `Enter` o `Esc` lo cierran, dejando o borrando el texto.
  - El picker filtra con lo que tipeás porque solo tiene una acción. El tablero tiene cinco, y una letra es más fácil de recordar que un `Ctrl`.
  - La alternativa es que tipear filtre, como el picker, y las acciones vayan con `Ctrl-L`, `Ctrl-N`, `Ctrl-X`. `Ctrl-N` ya mueve el cursor en el picker.
- **(decidir) Lanzar abre solo una terminal, elegida de una lista, y el tablero sigue abierto.**
  - `l` muestra las terminales definidas (las que `wt resume --in` acepta), en orden alfabético, con el cursor en la del perfil de la sesión. `Enter` lanza, `Esc` vuelve.
  - Corre el agente de la sesión, como `wt resume --in`. No abre el editor del perfil, como `launch_session` de MCP: un tablero desde el que lanzás cinco sesiones no debería abrirte cinco editores.
  - El tablero no se cierra. La línea de estado dice `launched <título> in <launcher>`, y la fila pasa a `running` en el próximo refresco.
  - La alternativa es no mostrar lista: usar la terminal del perfil, o fallar si no tiene. Es una tecla menos, pero sin perfil no lanza nada.
- **(decidir) Cerrar pide `y`, nunca fuerza, y no cierra el worktree donde estás ni el principal.**
  - `x` muestra en la línea de estado qué va a pasar, con el plan de `wt remove --dry-run` (`remove feat and delete its merged branch feat? [y/N]`), y avisa si un agente está corriendo ahí. Solo `y` cierra.
  - Nunca `--force` ni `--force-delete-branch`: un worktree con cambios da el error de `wt remove` (código 5) en la línea de estado, y una rama sin mergear queda.
  - No cierra el worktree donde está parada tu shell: `wt remove` te movería, y el tablero sigue abierto en un directorio que ya no existe. Para eso está `wt remove @`.
  - La alternativa es permitir forzar con una segunda confirmación. Borrar cambios sin commitear con dos teclas es justo lo que el tablero no debería facilitar.
- **(decidir) `run.toml` es del proceso del agente, y entra al JSON.**
  - Lo escribe `wt` después de arrancar el agente, con su pid, y lo borra cuando termina, solo si el pid es el suyo (dos agentes en el mismo worktree no se pisan). Si no puede escribirlo, sigue sin avisar: es una pista.
  - Vivo es "existe un proceso con ese pid". No se compara la hora de inicio del proceso, así que un pid reusado puede dar un falso `running` hasta que ese proceso termine.
  - `wt.list.v1` y `wt.session.v1` suman `run`, sin cambiar de versión. Así un agente líder sabe por MCP si la sesión que lanzó sigue viva.
  - Con `run.toml` vivo y el agente en `waiting`, el tablero muestra `waiting`. Con `run.toml` de un proceso que ya no existe, muestra `stopped`, aunque `agent_state` diga `working`: la terminal se cerró sin que el agente avisara.
  - La alternativa es que solo lo lea el tablero, sin JSON. Es menos superficie, pero el agente líder queda sin la señal.
- **(decidir) Orden por último uso, y dos ritmos de refresco.**
  - Las filas van como en `wt resume` sin nombre: por `last_used`, la más reciente primero, y después las sin uso en el orden de `wt list`. El cursor se queda en la misma sesión aunque el orden cambie.
  - Los registros, `run.toml` y el contexto se releen cada 2 segundos, porque son archivos chicos. El estado de git (y la lista de worktrees, para ver los nuevos y los borrados) cada 10, porque con `--all-repos` son muchos `git status`. `r` relee todo en el momento, y cada acción relee su fila.
  - La alternativa es ordenar por estado (los que esperan primero). Es más útil de un vistazo, pero las filas saltan cada vez que un agente termina un turno.

Lo que sigue no tiene alternativa razonable o no cambia lo que ves, y queda fijado en la spec y el design:

- **Retomar** cierra el tablero y hace lo que haría `wt resume <sesión>`, con `--no-hooks` si se le dio a `wt dash`: te deja parado, imprime el brief y corre el agente, y `wt dash` sale con su código. Sin la shell integration, y sin una terminal del perfil, el tablero no se cierra y la línea de estado lo dice.
- **Los hooks de las acciones** corren como con `--json`: la salida de los bloqueantes va a su log, porque el tablero ocupa la pantalla. Un hook que falla, o uno del repo sin aprobar, se ve en la línea de estado, con la ruta del log o el hint de `wt hook approve`.
- **Anotar** abre una línea `note> ` al pie. `Enter` agrega la nota, `Esc` o una línea vacía cancela. Los caracteres de control no se escriben.
- **Con `--dry-run`**, las acciones dicen en la línea de estado lo que harían (`would launch …`, `would note …`, `would remove …`) sin escribir nada, y retomar imprime lo que imprime `wt resume --dry-run`.
- **Sin terminal, o con `--json`**, es error de uso (exit 2). Afuera de un repo y sin raíces, o sin repos bajo las raíces, falla como el picker.
- **Los warnings** que `wt list` escribiría (un registro ilegible, un estado que no se pudo leer) se escriben a stderr al salir, como en el picker.

## Capabilities

### New Capabilities

- `dashboard`: `wt dash`, sus filas, columnas, teclas, refresco y acciones.

### Modified Capabilities

- `sessions`: requirement nuevo "Run file" (`run.toml`); "Session document" suma `run`.
- `list-worktrees`: "JSON state" suma `run`.

## Impact

- **Código nuevo:**
  - `internal/dash`: el modelo del tablero (filas, filtro, cursor, modos de las acciones) y su `Run`, como `internal/picker`.
  - `internal/cli/dash.go`: el comando, las filas a partir de `pickSet`, el refresco y las acciones sobre `planResumeRun`/`resumeRun`, `noteOp` y `removeOp`.
  - `internal/session`: leer, escribir y borrar `run.toml`.
  - `internal/process`: si un pid está vivo, en Unix y en Windows.
- **Código que cambia:**
  - `process.Run` avisa el pid del proceso que arrancó, y `runExec` escribe y borra `run.toml` alrededor del agente.
  - `wt.list.v1` y `wt.session.v1` suman `run`, y con eso los `outputSchema` de MCP.
- **Sin dependencias nuevas:** `bubbletea` ya está por el picker, y `golang.org/x/sys` por Windows.
- **Diferencias entre OS:** saber si un pid vive es distinto en Unix (una señal 0) y en Windows (abrir el proceso y leer su código de salida); lo que se ve es igual. En Windows, el pid es el de `cmd.exe`, que vive mientras vive el agente. Las pruebas con terminales y agentes reales quedan para el pase manual final; las automáticas manejan el tablero sin terminal, como las del picker.

## Non-goals

- **Ver la salida de un agente** o su transcripción desde el tablero.
- **Mandarle un mensaje a un agente** que espera: se retoma la sesión y se le contesta ahí.
- **Crear sesiones o sincronizar** desde el tablero: `wt create` y `wt sync` ya existen, y MCP las tiene para un agente.
- **Editar el contexto** desde el tablero: `wt session edit` abre un editor, que necesita la terminal.
- **Un daemon, notificaciones o un watch del filesystem**: el tablero relee mientras está abierto, y nada más.
- **Configurar el tablero** (columnas, teclas, intervalos): no hay claves nuevas.

## Milestone

M6, sexto y último corte (`session-context` → `agent-integrations` → `agent-loose-ends` → capa de operaciones → `mcp-server` → `mcp-orchestration` → **`dashboard`**). Ver la tabla "M6, desglosado en changes" en `docs/design/product.md` §7.

Rama del change: `v1.1/dashboard`, desde `m6/orchestration`, con su pull request a `m6/orchestration`. El change no publica versión: llega a `main` con `release/v1.1.0` (`docs/decisions/0004-rama-de-milestone.md`).
