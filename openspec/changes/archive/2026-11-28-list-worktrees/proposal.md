# Proposal: list-worktrees

## Why

`wt list` hoy dice dónde está cada worktree y en qué rama, pero no en qué estado. Para saber qué está pasando hay que entrar a cada uno: `git status` para ver si quedó algo sin commitear, `git log origin/main..` para ver cuánto le falta mergear, `git status -sb` para saber si está pusheado. Con cinco worktrees abiertos (dos tareas, un agente trabajando en otra, una rama de review), eso son quince comandos para contestar "¿qué puedo cerrar y qué tiene trabajo colgado?".

Y hay un caso que `wt` contesta mal: una rama que se mergeó con squash en GitHub. Sus commits no están en `main` (el squash hizo uno nuevo), así que `wt remove` la ve como "no mergeada" y la deja, y el usuario tiene que borrarla a mano con `-D`, sin que nada le confirme que el contenido ya está en `main`. Con el flujo de PRs con squash, es casi siempre.

Es el objetivo de M4 ("una sola vista dice todo"), y los tres changes que siguen (`branch-state`, `picker`, `statusline`) leen el estado que este calcula.

## What Changes

**Se agrega**

- **El estado de cada worktree en `wt list`**, en columnas nuevas de la tabla, en este orden: marcadores, `NAME`, `BRANCH`, `CHANGES`, `BASE`, `UPSTREAM`, `HEAD`, `AGE`, `STATE`, `PATH`.
  - `CHANGES`: los cambios sin commitear, contados: `+N` en el index, `~N` modificados sin stagear, `?N` sin versionar, `!N` con conflicto. Vacío si está limpio.
  - `BASE`: commits propios y commits que le faltan respecto de la base (la de `wt remove` y `wt create`: `default_base` o la rama por defecto), como `↑3 ↓1`; `=` si está al día.
  - `UPSTREAM`: lo mismo respecto del upstream de la rama, como `⇡1 ⇣2`; `=` si está al día; `gone` si el upstream está configurado pero ya no existe; vacío si no tiene.
  - `AGE`: la antigüedad del último commit (`5m`, `3h`, `2d`, `3w`, `4mo`, `1y`).
  - `STATE` suma, a `locked` y `prunable`, la operación en curso (`rebasing`, `merging`, `cherry-picking`, `reverting`) y si la rama ya está en la base: `merged` (sus commits están en la base) o `integrated` (su contenido está en la base, aunque sus commits no: un squash, un rebase o un cherry-pick).
- **`wt list --full`**: dos columnas más, `DIFF` (líneas agregadas y borradas por los commits propios de la rama respecto de la base, `+120 -30`) después de `UPSTREAM`, y `SUBJECT` (el asunto del último commit) al final.
- **`--json`**: `wt.list.v1` suma, por worktree, `changes`, `base`, `upstream`, `last_commit`, `operation` e `integrated`; y con `--full`, `diff` y el asunto del último commit. Agregar campos no cambia la versión del esquema (`cli-contract`).
- **La detección de ramas integradas**: una rama está integrada cuando mergearla en la base no cambiaría nada. Es lo que reconoce un squash merge hecho fuera de `wt`. No hace falta red: se juzga contra las refs que ya hay, como hoy.

**Se modifica**

- **`wt remove` borra la rama integrada**, además de la mergeada (git-worktrees, "Merged branch"). Una rama squash-mergeada en GitHub, después de un `git fetch`, se borra con `wt remove` sin `-D`. **Cambio de comportamiento** respecto de `v0.4.0-alpha.1`: antes la dejaba con `kept branch feat: not merged into origin/main`. `--keep-branch` la sigue dejando.
- **`wt list --all-repos`** tiene las mismas columnas nuevas, con `REPO` después de los marcadores, y acepta `--full`.
- `docs/design/product.md` §4: la fila de `wt list`.

**Se quita**

- Nada. Ningún exit code nuevo, ninguna clave de config nueva.

## Capabilities

### New Capabilities

Ninguna.

### Modified Capabilities

- `list-worktrees`: las columnas de estado, `--full`, los campos nuevos de `wt.list.v1`, qué pasa cuando el estado de un worktree no se puede leer, y que `wt list` no usa la red.
- `git-worktrees`: "Merged branch" cuenta también la rama integrada por contenido.

## Non-goals

- **Fetch**: `wt list` nunca va a la red. Lo que dice del upstream y de la base es contra las refs locales; para refrescarlas, `git fetch` o `wt sync`. Es lo que lo mantiene rápido y lo que permite que `statusline` lo reuse.
- **El estado del PR o del CI** en la forja: es de `forge`, en M7.
- **Marcas y variables por worktree** (`wt mark`, `wt var`): son de `branch-state`, el change que sigue.
- **Columnas configurables** o plantillas de fila: las columnas son fijas en este change; `statusline` trae su `--format`.
- **Render progresivo** (pintar la tabla mientras se calcula): se calcula todo y se imprime de una vez. Si la tabla resulta lenta en el uso, se revisa con números.
- **Un `wt status`** aparte: `wt list` es la vista de estado, como dice §4 del diseño.
- **Detectar una rama integrada solo en parte**: si mergearla todavía cambiaría algo, no está integrada, aunque casi todo ya esté en la base.

## Milestone

M4, segundo corte (`merge-steps` → **`list-worktrees`** → `branch-state` → `picker` → `statusline`). Ver la tabla "M4, desglosado en changes" en `docs/design/product.md` §7.

Rama: `v0.4/list-worktrees`. Publica `v0.4.0-alpha.2`.

## Diferencias por OS

Ninguna en el comportamiento. Las flechas de `BASE` y `UPSTREAM` (`↑↓⇡⇣`) son caracteres de un solo ancho que Windows Terminal, Terminal.app e iTerm muestran con sus fuentes por defecto; la tabla se alinea igual en los tres OS. `--json` no usa flechas.

## Impact

- **Código**:
  - `internal/worktree` suma la decisión pura: el estado de una fila a partir de lo leído, el texto de cada columna, la antigüedad relativa y cuándo una rama está integrada;
  - `internal/git` suma las lecturas: el status contado, ahead/behind, el último commit, el diffstat y el merge de prueba (`git merge-tree --write-tree`, git 2.38 o más nuevo);
  - `internal/cli` lee el estado de los worktrees en paralelo, y `wt remove` usa la integración en su decisión sobre la rama.
- **Dependencias nuevas**: ninguna.
- **Contrato público**: un flag (`--full`), columnas nuevas en la tabla de `wt list`, campos nuevos en `wt.list.v1`, y un caso más en que `wt remove` borra la rama. Ningún exit code nuevo.
- **Requisito de git**: `git merge-tree --write-tree` necesita git 2.38 (octubre de 2022). Con un git más viejo, la integración por contenido no se detecta y `wt` lo avisa una vez por comando; lo demás funciona igual.
- **CI**: sin jobs nuevos.
- **Documentación**: `docs/design/product.md` §4, el help de `wt list`, `README.md` y `CHANGELOG.md`.
