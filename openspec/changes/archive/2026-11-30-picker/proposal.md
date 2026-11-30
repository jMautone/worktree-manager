# Proposal: picker

## Why

Para saltar a un worktree hoy hay que saber cómo se llama: `wt list` para mirar, y después `wt cd <nombre>`. Con varios worktrees abiertos (los propios, el de un agente, el de un review) el paso intermedio es justamente el que M4 quiere sacar: la tabla ya dice en qué estado está cada uno y qué marcador tiene, pero no se puede elegir desde ella. `wt cd` sin argumento hoy es un error de uso (exit 2), aunque `docs/design/product.md` §4 ya dice que abre el picker.

Es el cuarto corte de M4 y la primera TUI del proyecto. El mismo picker es el que va a abrir `wt resume` sin nombre en M5 ([`0003`](../../../docs/decisions/0003-orquestacion-de-sesiones.md)), así que se diseña como pieza propia y no como un detalle de `wt cd`.

## What Changes

**Se agrega**

- **El picker**: `wt cd` sin `<target>`, en una terminal, abre una lista interactiva con las filas de `wt list` (markers, `NAME`, `BRANCH`, `MARK`, `CHANGES`, `BASE`, `UPSTREAM`, `AGE`, `STATE`, y `REPO` cuando hay varios repos). Abajo muestra la ruta y el último commit de la fila elegida.
  - Las filas aparecen enseguida, con nombre, rama y marcador; las columnas de estado se completan a medida que se leen, sin bloquear la elección.
  - **Filtro**: lo que se tipea filtra las filas. Cada palabra tiene que aparecer, sin importar mayúsculas, en `REPO`, `NAME`, `BRANCH` o `MARK`. Las filas mantienen el orden de `wt list`.
  - **Teclas**: `↑`/`↓` (también `Ctrl-P`/`Ctrl-N`), `PgUp`/`PgDn`, `Enter` para ir, `Esc` o `Ctrl-C` para cancelar, `Backspace` y `Ctrl-U` para editar el filtro.
  - **Elegir** es lo mismo que `wt cd` con ese worktree: hooks `pre-cd` y `post-cd`, `--no-hooks`, `--dry-run`, el chequeo de que el directorio existe, y los mismos exit codes.
  - **Cancelar** no mueve la shell, no imprime nada y sale con 130, para que `wt cd && make` no siga.
- **`wt cd --all-repos`** (solo sin `<target>`): el picker muestra las filas de `wt list --all-repos`. Fuera de un repo, con `repos_root` configurado, el picker ya las muestra sin el flag.

**Se modifica**

- **`wt cd` sin `<target>`**: abre el picker cuando stdin y stdout son una terminal y no hay `--json`. Si no (un script, un pipe, `--json`), sigue siendo el error de uso de hoy, con exit 2. Sin la integración de shell falla con exit 1 antes de abrir el picker, como ya hace antes de resolver un target.
- El help de `wt cd` (`cd [<target>]`), `docs/design/product.md` §4 (la fila de `wt cd` con `--all-repos`) y el `README.md`.

**Se quita**

- Nada. Ninguna clave de config nueva, ningún exit code nuevo, ningún esquema JSON nuevo.

## Capabilities

### New Capabilities

- `picker`: la lista interactiva para elegir un worktree: cuándo se abre, qué filas y columnas muestra, el filtro, las teclas, la carga del estado sin bloquear, elegir y cancelar, y cómo deja la terminal al cerrarse.

### Modified Capabilities

- `navigate`: `<target>` pasa a ser opcional en una terminal, y `wt cd` suma `--all-repos`.

## Non-goals

- **`wt path` sin argumento**: sigue siendo un error de uso. Es el comando para scripts, y un picker en `$(wt path)` no tiene terminal para dibujarse sin trucos.
- **Un preview con `git log` o el diff** al costado, como el de worktrunk: la línea de abajo ya muestra ruta y último commit. Se puede sumar más adelante sin cambiar las teclas.
- **Búsqueda difusa** (estilo fzf, que reordena por puntaje): con decenas de filas, buscar por palabras y mantener el orden de `wt list` es más predecible. Ver `design.md`, D5.
- **Cambiar entre "este repo" y "todos los repos" desde adentro del picker**: se elige al abrirlo, con `--all-repos`.
- **Usar `fzf` u otra herramienta externa** si está instalada: contradice "nada hardcodeado a una herramienta".
- **Acciones sobre la fila** (borrar, mergear, marcar desde el picker): son del tablero (`dashboard`, M6).
- **El picker de `wt resume`** (por último uso): llega con `sessions` en M5, reusando esta pieza.
- **Mouse.**

## Milestone

M4, cuarto corte (`merge-steps` → `list-worktrees` → `branch-state` → **`picker`** → `statusline`). Ver la tabla "M4, desglosado en changes" en `docs/design/product.md` §7.

Rama del change: `v0.4/picker`, desde la rama del milestone `m4/session-state`, y su PR va a `m4/session-state`. El change no publica versión: llega a `main` con `release/v0.4.0` ([`0004`](../../../docs/decisions/0004-rama-de-milestone.md)).

## Diferencias por OS

Ninguna en el comportamiento: las mismas teclas, filas y exit codes en macOS, Windows y Linux. Lo que difiere es interno: cómo se lee el teclado (modo raw de la terminal en macOS y Linux, la API de la consola en Windows) y cómo se habilitan las secuencias ANSI en Windows, que resuelve la biblioteca de TUI. En PowerShell, la función `wt` no captura la salida de `git-wt`, así que el picker se dibuja en la consola igual que en zsh, bash y fish.

## Impact

- **Código**: un paquete nuevo `internal/picker` (el modelo de la TUI: filtro, cursor, scroll y dibujo, como lógica pura), y en `internal/cli` el armado de las filas a partir de lo que ya calcula `wt list`, la lectura del estado en paralelo que alimenta al picker, y el camino sin `<target>` de `wt cd`.
- **Dependencias nuevas**: `charm.land/bubbletea/v2` (la TUI que fija [`0001`](../../../docs/decisions/0001-de-cero-en-go.md)) y las que trae (ver `design.md`, D1).
- **Contrato público**: un flag (`wt cd --all-repos`), `<target>` opcional en una terminal, y el uso del exit 130 al cancelar. Sin exit codes, claves de config ni esquemas JSON nuevos.
- **CI**: sin jobs nuevos. Los tests del picker corren sin terminal real, en los tres OS.
- **Documentación**: help de `wt cd`, `docs/design/product.md` §4, `README.md` y `CHANGELOG.md`.
