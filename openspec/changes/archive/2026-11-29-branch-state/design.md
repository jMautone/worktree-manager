# Design: branch-state

## Context

El por qué está en `proposal.md`, y el comportamiento en `specs/`. Lo que ya existe y moldea el diseño:

- **`0003`** fija el lugar (`<git-common-dir>/wt/sessions/<id>/session.toml`, esquema `wt.session.v1`), que `<id>` es el id administrativo de git (`main` para el principal), la lectura tolerante, las escrituras atómicas (temporal más rename) y que al cerrar el worktree el estado se archiva en `<git-common-dir>/wt/archive/`.
- **`worktree.Worktree`** (`internal/worktree/worktree.go`) sale de `git worktree list --porcelain` y no tiene el id: git no lo imprime en ningún formato.
- **`git.CommonDir`** (`internal/git/runner.go`) ya existe y lo usan los logs de los hooks (`hook.LogPath`, `<common>/wt/logs/`).
- **Los valores de los hooks** salen de `worktree.HookVars(main, w, base, goos)`, que se llama en `cd`, `create`, `merge`, `remove` y `step` al empezar cada comando. Las variables válidas por evento son `hook.Vars(e)`, y la config las valida al cargar (`config/keys.go`) con `template.Parse(src, vars)`, que solo conoce nombres exactos.
- **`wt lock`** (`internal/cli/lock.go`) es el molde de un comando que resuelve un target con `a.resolve(..., modeWorktree)`, chequea, escribe, e imprime texto o `wt.lock.v1`, con `--dry-run`.
- **La tabla** (`internal/cli/table.go`) mide el ancho con `utf8.RuneCountInString`: un emoji cuenta como 1 y desalinea.
- **`Env.Now`** ya existe (`list-worktrees`, D5): los tests tienen un reloj fijo.
- **go-toml/v2** ya es dependencia (la config).

## Goals / Non-Goals

**Goals:**
- Un solo paquete dueño del registro (`internal/session`), que `sessions` (M5) y `agent-integrations` (M6) extiendan sin migrar ni cambiar de lugar.
- Que un `wt` de esta versión nunca borre lo que escriba uno más nuevo en el mismo archivo.
- Que dos hooks de agente que escriben a la vez no pierdan un cambio.
- Que `wt list` no se sienta más lento: leer los registros es leer archivos chicos, sin procesos nuevos.

**Non-Goals:**
- El resto del registro de sesión (`context.md`, `journal.md`, `run.toml`, perfil, agente).
- Un índice global o una caché de los registros.

## Decisions

### D1. El id administrativo, leído de `worktrees/*/gitdir`

`git worktree list --porcelain` no da el id. Cada `<common>/worktrees/<id>/gitdir` tiene la ruta al `.git` del worktree (absoluta; relativa al directorio del id cuando el repo usa `worktree.useRelativePaths`, git 2.48+). Es parte del layout documentado de git (`gitrepository-layout`), y es lo mismo que git lee para decidir que un worktree es prunable.

- **Efecto** (`internal/git/worktree.go`): `AdminEntries(common string) ([]AdminEntry, error)`, con `AdminEntry{ID, GitFile string}`: lista `<common>/worktrees/`, lee cada `gitdir`, resuelve la relativa, saca el `/.git` final y resuelve symlinks cuando el destino existe (como `Build` espera rutas reales).
- **Decisión pura** (`internal/worktree`): `AssignIDs(ws []Worktree, entries []AdminEntry, goos string)` llena el campo nuevo `Worktree.ID`: `main` para el principal, y para cada vinculado el id cuya ruta es la suya, comparando por componentes y sin mayúsculas en `darwin` y `windows`, con la misma función que ya usa `Build` para `Current`. Un worktree sin entrada queda con `ID == ""` y no tiene registro (no pasa con git sano; con un `.git/worktrees` roto se trata como "sin estado").

Alternativas descartadas:
- `git -C <wt> rev-parse --absolute-git-dir` por worktree: un proceso más por fila, y falla en un worktree prunable, que también tiene estado.
- Usar el `NAME` como id: no es estable si el worktree se mueve, y dos repos de nombres iguales ya lo hacen ambiguo; `0003` fija el id de git.

### D2. El registro: un mapa genérico, con una vista tipada

En `internal/session`:

```go
type Marker struct {
	Text   string
	Source string    // "user" para wt mark
	Time   time.Time // UTC
}

type State struct {
	Marker *Marker
	Vars   map[string]string
}

// Record es el documento entero. raw guarda todas las claves, también las
// que esta versión no conoce, para escribirlas de vuelta sin tocarlas.
type Record struct {
	raw map[string]any
}

func Decode(data []byte) (Record, State, error)  // UnreadableError si no es wt.session.v1
func (r Record) With(s State) (Record, bool)       // bool: quedó vacío (solo schema)
func (r Record) Encode() ([]byte, error)

func ValidKey(k string) error   // ^[a-z][a-z0-9_-]{0,63}$
func ValidText(s string) error  // sin controles C0, DEL ni C1
```

Todo esto es puro y se prueba con tablas: decodificar, preservar claves desconocidas (incluidas tablas anidadas como `[agent_state]`), tipos equivocados, `schema` ausente o `v2`, y la regla de "vacío". `go-toml/v2` decodifica a `map[string]any` y codifica mapas en orden de clave; se pierden comentarios y el orden original, que nadie edita a mano. `marker.time` se escribe como fecha TOML con offset (`2026-11-29T22:30:00Z`), que go-toml/v2 decodifica como `time.Time`.

Alternativa descartada: un struct con `toml:",inline"` para lo desconocido; go-toml/v2 no lo soporta, y un struct fijo borraría los campos de `sessions` al reescribir.

### D3. Leer, escribir y archivar: el borde

`session.Store{Common, GOOS string; Now func() time.Time}` con:

- `Load(id) (State, error)`: lee `<common>/wt/sessions/<id>/session.toml`. Archivo ausente: estado vacío, sin error. Ilegible: `*UnreadableError{Path, Reason}`. No toma el lock: un lector ve el archivo viejo o el nuevo, nunca uno a medias, por el rename.
- `Update(id, func(State) (State, error)) (State, error)`: crea el directorio, toma el lock, lee, aplica, y escribe un temporal en el mismo directorio (`session.toml.tmp-<random>`) con `fsync`, que renombra sobre `session.toml`. Si quedó vacío, borra el archivo y, después de soltar el lock, intenta borrar el directorio (`os.Remove`, que falla en silencio si no está vacío).
- `Archive(id) error`: toma el lock, cierra su handle, renombra `sessions/<id>` a `archive/<id>-<YYYYMMDDTHHMMSSZ>` (con `-2`, `-3` si existe) y borra el lock que viajó con el directorio. Sin directorio, no hace nada.

**El lock** es `session.toml.lock`, creado con `O_CREATE|O_EXCL` (lleva el pid, como pista), reintentado cada 20 ms hasta 2 s; después, `LockedError{Path}` (exit 1, con un hint para borrarlo si no corre otro `wt`). No hay detección de locks viejos: un `wt` tiene el lock unos milisegundos, y adivinar que otro murió es peor que pedir que se borre, como hace git con `index.lock`. Si el directorio desaparece entre el `MkdirAll` y el `O_EXCL` (otro `wt` lo vació), se reintenta igual.

**macOS y Windows**:

| | macOS / Linux | Windows |
|---|---|---|
| Reemplazo | `rename(2)` es atómico sobre un archivo existente | `os.Rename` usa `MoveFileEx` con `MOVEFILE_REPLACE_EXISTING`; falla con `ERROR_ACCESS_DENIED` o `ERROR_SHARING_VIOLATION` si un lector lo tiene abierto en ese instante: se reintenta dentro del mismo plazo de 2 s |
| Archivar | `rename(2)` del directorio | `MoveFileEx` del directorio; falla si algo adentro está abierto: el handle del lock se cierra antes, y un fallo es un aviso, no un error (spec) |
| Comparar rutas (D1) | exacta en Linux, sin mayúsculas en macOS | sin mayúsculas |

### D4. `wt mark` y `wt var`

En `internal/cli/mark.go` y `internal/cli/vars.go`, con la forma de `wt lock`: `a.resolve(ctx, dir, target, modeWorktree)`, sin chequeo de main ni de lock, y después `session.Store` sobre el `CommonDir` del repo del target.

Los argumentos se deciden puro, antes de leer nada:

```go
type MarkOp struct{ Read, Clear bool; Text string }
func ParseMark(args []string, clear bool) (MarkOp, error)        // errores de uso, exit 2

type VarOp struct {
	Get   string            // una sola clave a leer
	Set   []KV              // en el orden dado
	Unset []string          // en el orden dado
}
func ParseVar(args, unset []string) (VarOp, error)
```

`ParseVar` corta cada argumento en su primer `=`, valida claves y valores, y rechaza la clave repetida y la mezcla de lectura con escritura. El texto de cada línea de salida (`marked worktree`, `would set ... on worktree`) sale de una función pura por operación, así `--dry-run` imprime lo mismo con `would ` adelante por construcción. Con `--dry-run`, el comando hace el `Load` (para fallar igual con un registro ilegible) y no llama a `Update`.

`--json`: `wt.mark.v1` y `wt.var.v1`, con el estado después del cambio (o el que tendría, con `--dry-run`).

Completions: `a.completeTargets(modeWorktree, all)` para el target, con un filtro nuevo que acepta todos los worktrees; las claves salen de un `Load` silencioso del target ya resuelto, y cualquier error deja la lista vacía.

### D5. Plantillas: variables con prefijo

`template.Parse(src, vars []string)` sigue igual para `worktree_path`. Se suma una forma con familias:

```go
type Vars struct {
	Names    []string
	Prefixes map[string]func(key string) error // "var." → session.ValidKey
}
func ParseVars(src string, v Vars) (*Template, error)
```

Una expresión `{var.ticket}` vale si `var.` es un prefijo declarado y `ticket` pasa la regla; si no, el error nombra la expresión entera (`var.Ticket`), como pide la spec de hooks. `Render` no cambia: busca `values["var.ticket"]`, y una clave ausente es vacía. `hook.Vars(e)` pasa a devolver `template.Vars` con `marker` en `Names` y `var.` en `Prefixes` para todos los eventos, y `config/keys.go` valida con eso. `template` no importa `session`: la regla le llega como función.

### D6. Los valores en los hooks

`worktree.HookVars` no lee archivos. Cada comando que corre hooks ya llama a `HookVars` al empezar; ahí se suma `a.stateVars(common, w)`, que hace `Load(w.ID)` y agrega `marker` y `var.<k>` al mapa. Como el mapa se arma una vez, `post-remove` ve los valores de antes del archivo sin nada especial. Para `create`, el worktree es nuevo y no se lee nada. Un registro ilegible avisa por stderr (spec) y deja las dos vacías.

### D7. La columna `MARK` y el ancho visible

- `listRows` suma la celda después de `BRANCH`; `--all-repos` la hereda. Los registros se leen en el borde, después de `AssignIDs`, uno por worktree, en la misma goroutine que lee su estado en `a.readStates` (D4 de `list-worktrees`), así no suma latencia en serie. Los avisos de registro ilegible se ordenan con los demás.
- `worktreeJSON` suma `marker` (puntero) y `vars` (mapa; `nil` → `null` solo si el registro es ilegible, `{}` si no hay).
- `renderTable` mide con `runewidth.Condition{EastAsianWidth: false}.StringWidth`, una condición fija y no `runewidth.DefaultCondition`, que mira `LANG`/`LC_ALL` y en un locale CJK contaría las flechas `↑↓⇡⇣` (ancho ambiguo) como 2. El test de alineación existente con flechas sigue igual; se suma uno con emoji, ZWJ (`👩‍💻`) y selector de variación (`⏸️`).

**Dependencia nueva**: `github.com/mattn/go-runewidth` v0.0.31 (y su dependencia `github.com/clipperhouse/uax29/v2`, para clusters de grafemas). Es de la familia que trae `bubbletea`/`lipgloss` en `picker`. runewidth cuenta como 1 un carácter de presentación texto seguido de `U+FE0F` (`⏸️`, `✂️`), que las terminales muestran como emoji: `textWidth` le suma esa columna.

Alternativa descartada: una tabla propia de rangos de emoji; es una fuente de bugs de Unicode que esa librería ya resuelve y mantiene.

### D8. El ciclo de vida: remove, merge, prune y create

- **`wt remove`** (y `wt merge`, que usa el mismo camino): después de que git borra el worktree y antes de lanzar `post-remove`, `Store.Archive(w.ID)`. Un error es un aviso por stderr.
- **`wt prune`**: después de `git worktree prune`, vuelve a leer `AdminEntries` y archiva todo `sessions/<id>` cuyo id no es `main` ni está entre los vivos. Eso cubre los podados y los huérfanos de un `git worktree remove` hecho a mano.
- **`wt create`**: después de `git.AddWorktree`, lee `AdminEntries`, encuentra el id del worktree nuevo por su ruta, y si hay `sessions/<id>`, lo archiva antes de `post-create`.

Queda un hueco: un worktree borrado con `git worktree remove` y otro creado con `git worktree add` con el mismo id, sin pasar por `wt` en el medio, hereda el estado. Se acepta: cerrarlo exige escribir una marca dentro de `.git/worktrees/<id>/`, que es de git (ver Risks).

### D9. Quién puso el marcador

`marker.source` se guarda desde hoy y `wt mark` siempre escribe `user`. Es lo que pide `agent-loose-ends` (§7 de `product.md`: "el hook solo pisa o limpia un marcador que puso un agente"). Cómo escribe un agente (un `--source` en `wt mark`, o el comando interno de `agent-integrations`) y la regla de no pisar el del usuario se deciden en M6, sobre este mismo campo y sin migrar.

Alternativa descartada: que el agente escriba solo en `[agent_state]` y `MARK` muestre "el del usuario o, si no hay, el del agente". Mezcla dos fuentes en una columna, y `0003` ya dice que el marcador del agente va por `wt mark`.

## Risks / Trade-offs

- **[El hueco de D8: `git worktree remove` + `git worktree add` con el mismo id, sin `wt`, hereda el estado]** → Es raro (hay que borrar y crear con git a mano, y que git reuse el id), y el estado heredado es visible en `wt list`, que lo muestra. Si pasa en el uso real, la salida es un archivo propio en `.git/worktrees/<id>/` (git lo borra con el worktree), que hoy no se justifica.
- **[Un lock que queda por un `wt` matado justo al escribir]** → El comando siguiente falla en 2 s con el nombre del archivo y un hint; es lo que hace git con `index.lock`.
- **[El ancho de un emoji depende de la terminal y la fuente]** → La tabla cuenta 2, que es lo que muestran Windows Terminal, Terminal.app, iTerm2 y Warp para los emoji de presentación (🤖, 💬). Los de ancho 1 sin selector (`⏸` U+23F8, `✂` U+2702) son de presentación texto; con `U+FE0F` se cuentan 2. Si una terminal discrepa, desalinea solo esa fila.
- **[go-toml/v2 reescribe el archivo sin comentarios y en otro orden]** → El archivo es de `wt`, no de la persona; la spec solo promete los valores.
- **[Leer un registro por worktree en `wt list`]** → Son lecturas de archivos de unos cientos de bytes, en paralelo con el estado de git, que es mucho más caro.

## Migration Plan

Nada que migrar: es el primer dato que `wt` guarda en `sessions/`. Quien parsea la tabla de `wt list` ve una columna nueva después de `BRANCH`; el contrato estable es `wt.list.v1`, que solo suma campos. Un binario anterior ignora `sessions/` y `archive/`.
