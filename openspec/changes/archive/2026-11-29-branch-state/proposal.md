# Proposal: branch-state

## Why

Con varios worktrees abiertos a la vez (dos tareas propias, un agente refactorizando en otro, una rama de review), `wt list` ya dice en qué estado está cada uno para git, pero no qué está pasando ahí para la persona: quién o qué está trabajando, qué ticket es, qué falta. Hoy eso vive en la cabeza o en un archivo aparte, y se pierde al cerrar la terminal. La respuesta a "¿en qué worktree está trabajando quién/qué?" tiene que estar en la misma tabla, y en un lugar donde un script o el hook de un agente la pueda escribir.

Es el tercer corte de M4 ("una sola vista dice todo"), y la semilla del registro de sesión de [`0003`](../../../docs/decisions/0003-orquestacion-de-sesiones.md): `sessions` (M5) le suma campos y `agent-integrations` (M6) escribe en el mismo archivo, sin migrar nada. Por eso, aunque el change se llama `branch-state`, el estado es **por worktree**, no por rama.

## What Changes

**Se agrega**

- **`wt mark <target> [<text>]`**: pone un marcador de texto libre en un worktree (`wt mark auth "🤖 refactor"`). Sin `<text>`, imprime el marcador actual. `--clear` lo saca. El texto es una sola línea, no vacía.
- **`wt var <target> [<key>[=<value>]...]`**: variables `clave=valor` por worktree (`wt var auth ticket=ABC-123`). Sin argumentos, las lista (`clave=valor`, una por línea, ordenadas). Con una sola `<key>`, imprime su valor (exit 3 si no está). Con `<key>=<value>`, las fija. `--unset <key>` (repetible) las saca. Las claves son minúsculas, dígitos, `_` y `-`, empezando por una letra.
- **El registro por worktree**: `<git-common-dir>/wt/sessions/<id>/session.toml`, con esquema `wt.session.v1`, donde `<id>` es el id administrativo de git del worktree (`main` para el principal). Guarda el marcador (texto, quién lo puso y cuándo) y las variables. Se crea al primer `mark` o `var` y se borra cuando queda vacío. Preserva los campos que no conoce, para que un `wt` más viejo no borre lo que escriba uno más nuevo.
- **La columna `MARK` en `wt list`**, después de `BRANCH`, también con `--all-repos`. En `wt.list.v1`, los campos `marker` (objeto con `text`, `source` y `time`, o null) y `vars` (objeto, vacío si no hay).
- **Variables de plantilla en los hooks**: `{marker}` y `{var.<key>}`, en todos los eventos, vacías cuando no hay valor.
- **`--json`** en `wt mark` (`wt.mark.v1`) y `wt var` (`wt.var.v1`), y **`--dry-run`** en los dos.
- **Completions**: el `<target>` de los dos comandos, y las claves existentes del worktree para `wt var` y `--unset`.

**Se modifica**

- **`wt remove` y `wt merge`** (cuando borra el worktree) archivan el registro en `<git-common-dir>/wt/archive/`, como fija `0003` §7 para el contexto. El estado no se pierde, pero no pasa a otro worktree.
- **`wt prune`** archiva los registros de los worktrees que poda y los de ids que git ya no conoce.
- **`wt create`** archiva un registro que haya quedado para el id del worktree nuevo (de un worktree con el mismo id que se borró sin `wt`), así el worktree nuevo arranca limpio.
- `docs/design/product.md` §4: la fila de `wt mark` / `wt var` con la forma final de los comandos.

**Se quita**

- Nada. Ninguna clave de config nueva, ningún exit code nuevo.

## Capabilities

### New Capabilities

- `branch-state`: `wt mark` y `wt var`, el registro por worktree (`session.toml`, ubicación, formato, lectura tolerante, escritura atómica y concurrente), su ciclo de vida, y sus salidas `--json` y `--dry-run`.

### Modified Capabilities

- `list-worktrees`: la columna `MARK` y los campos `marker` y `vars` de `wt.list.v1`.
- `hooks`: las variables `{marker}` y `{var.<key>}`.
- `remove-worktree`: `wt remove` y `wt prune` archivan el registro.
- `create-worktree`: `wt create` archiva un registro sobrante del id nuevo.

`merge-worktree` no cambia: ya borra el worktree "as `wt remove` does".

## Non-goals

- **Sesiones** (`wt resume`, `context.md`, `journal.md`, perfiles, agente, launcher): son de `sessions` y siguientes, en M5. Este change crea solo `session.toml` con el marcador y las variables.
- **Distinguir el marcador del usuario del de un agente** más allá de guardarlo: el registro guarda quién lo puso (`source`), que hoy siempre es `user`. Cómo lo escribe y respeta un hook de agente lo decide `agent-integrations` (M6), sin migrar nada.
- **Variables en `worktree_path`**: el worktree no existe todavía cuando se arma la ruta.
- **Mostrar las variables en la tabla**: van en `--json` y en las plantillas. `statusline --format` las va a poder usar.
- **Una clave de config `session.archive`** para borrar en vez de archivar: llega con `sessions`, cuando hay contexto que archivar.
- **Estado por rama**: si dos worktrees pasan por la misma rama, cada uno tiene el suyo (`0003` §2).
- **Sincronizar el estado entre máquinas**: el registro vive en el `.git` local (non-goal de v1).

## Milestone

M4, tercer corte (`merge-steps` → `list-worktrees` → **`branch-state`** → `picker` → `statusline`). Ver la tabla "M4, desglosado en changes" en `docs/design/product.md` §7.

Rama: `v0.4/branch-state`. Publica `v0.4.0-alpha.3`.

## Diferencias por OS

Ninguna en el comportamiento. Lo que cambia es interno: el reemplazo atómico del archivo (rename sobre un archivo existente) y la comparación de rutas para encontrar el id del worktree, que no distingue mayúsculas en macOS y Windows, como ya hace `wt list` para el worktree actual. El ancho de un emoji en la tabla depende de la terminal; la tabla lo mide como dos columnas en los tres OS.

## Impact

- **Código**: un paquete nuevo para el registro (lectura tolerante, escritura atómica con lock, archivo), el id administrativo de cada worktree en `internal/git`, los comandos `mark` y `var` en `internal/cli`, la columna y los campos de `wt list`, las variables de los hooks, y el archivado en `remove`, `merge`, `prune` y `create`. El motor de plantillas suma variables con prefijo (`var.<key>`).
- **Dependencias nuevas**: `github.com/mattn/go-runewidth`, para medir el ancho visible de un emoji en la tabla (ver `design.md`). Es la que va a traer `bubbletea` en `picker`.
- **Contrato público**: dos comandos, dos esquemas JSON (`wt.mark.v1`, `wt.var.v1`), el formato `wt.session.v1` en disco, una columna en la tabla, dos campos en `wt.list.v1` (sin cambio de versión) y dos variables de hook. Ningún exit code nuevo.
- **Datos en disco**: `<git-common-dir>/wt/sessions/` y `<git-common-dir>/wt/archive/`, junto a los `wt/logs/` de los hooks.
- **CI**: sin jobs nuevos.
- **Documentación**: `docs/design/product.md` §4, el help de los comandos, `README.md` y `CHANGELOG.md`.
