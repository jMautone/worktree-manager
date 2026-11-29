# Design: list-worktrees

## Context

El por qué está en `proposal.md`, y el comportamiento en `specs/`. Lo que ya existe y moldea el diseño:

- **`wt list`** (`internal/cli/list.go`) arma la tabla con `listRows` desde `[]worktree.Worktree`, que sale de `git worktree list --porcelain` (`worktree.Build`). `listAll` hace lo mismo por repo descubierto. No lee nada más de cada worktree.
- **La tabla** (`internal/cli/table.go`): `renderTable` mide el ancho en runas y pinta después de alinear. Las flechas `↑↓⇡⇣` son una runa de un ancho cada una, así que alinean sin tocar el renderer.
- **La base**: `a.readMerged` (`internal/cli/remove.go`) resuelve `default_base` o la rama por defecto (`a.readDefaultBranch`), avisa si no se puede usar y llena `worktree.Merged{Base, InBase, InUpstream}`. `worktree.BranchOutcome` decide con eso.
- **Lecturas de git que ya están**: `git.Status` (porcelain v1, para `wt remove`), `git.Upstream`, `git.IsAncestor`, `git.ResolveCommit`, `git.InProgress` (rebase, merge, cherry-pick, revert por `--git-path`).
- **`Env`** no tiene un reloj: hoy ningún comando muestra tiempos.
- **git**: no hay un mínimo declarado; el código evita lo que pide más de 2.31. El CI usa el git de cada runner (todos 2.4x).

## Goals / Non-Goals

**Goals:**
- Una sola lectura del estado de un worktree (`worktree.State`), que usen `list`, y después `picker` y `statusline`, sin volver a hablar con git por su cuenta.
- Que la tabla de un repo con diez worktrees no se sienta más lenta que hoy: las lecturas de cada worktree van en paralelo.
- Que `wt remove` y `wt list` digan lo mismo de una rama: la misma función decide "mergeada" e "integrada".

**Non-Goals:**
- Render progresivo, caché del estado entre corridas, o un daemon.
- Medir con exactitud: los conteos son los de git, sin heurísticas propias.

## Decisions

### D1. El estado puro

En `internal/worktree/state.go`, sin git ni filesystem:

```go
type Changes struct{ Staged, Modified, Untracked, Conflicted int }

type Counts struct{ Ahead, Behind int }

type Upstream struct {
	Name   string
	Gone   bool
	Counts Counts // cero si Gone
}

type Integration int // NotIntegrated, CommitsMerged, ContentIntegrated

type State struct {
	Changes     *Changes  // nil: no se pudo leer o no aplica
	Base        string    // "" sin base usable
	BaseCounts  *Counts
	Upstream    *Upstream // nil sin upstream
	CommitTime  time.Time // cero: bare
	Subject     string
	Operation   string    // "rebase", "merge", "cherry-pick", "revert", ""
	Integration Integration
	Diff        *Diff     // solo con --full: líneas agregadas y borradas
}

func ChangesText(c *Changes) string             // "+1 ~2 ?3", "" si limpio
func CountsText(c *Counts, up, down string) string // "↑3 ↓1", "=", ""
func UpstreamText(u *Upstream) string           // "⇡1", "=", "gone", ""
func Age(now, t time.Time) string               // "now", "3h", "2w", "4mo", "1y"
func StateWords(w Worktree, s State) []string   // locked, prunable, rebasing, merged...
func DiffText(d *Diff) string                   // "+12 -3", ""
```

`listRows` pasa a recibir `[]State` junto a `[]Worktree` y solo arma celdas. Los textos y `Age` son tests de tabla puros. `Age` recibe `now` para que los tests no dependan del reloj.

### D2. La lectura: pocas llamadas a git por worktree

En `internal/git/state.go`, una función por lectura, cada una con su test sobre repos reales:

1. **`StatusV2(dir)`**: `git status --porcelain=v2 --branch -z`. De una sola llamada salen los cuatro conteos (líneas `1`/`2` con XY: X≠`.` es stageado, Y≠`.` es modificado; `u` es conflicto; `?` es sin versionar) y el upstream: `# branch.upstream` da el nombre, y `# branch.ab +A -B` los conteos; si hay `branch.upstream` sin `branch.ab`, el upstream está configurado pero no existe (`gone`). Respeta `status.showUntrackedFiles`, como pide la spec.
2. **`AheadBehind(dir, a, b)`**: `git rev-list --left-right --count a...b`.
3. **`LastCommit(dir, rev)`**: `git log -1 --format=%ct%x00%s rev`.
4. **`git.InProgress`**, que ya existe.
5. **La integración** (D3).
6. **Con `--full`, `DiffStat(dir, base, head)`**: `git diff --shortstat base...head` (los tres puntos comparan contra el merge-base).

Un worktree prunable (sin directorio) no corre 1 ni 4: las lecturas 2, 3 y 5 corren desde el worktree principal con el HEAD que dio `git worktree list`, así su fila igual muestra `BASE`, `AGE` y `merged`. Un repo bare no lee nada.

Las lecturas que fallan llenan `nil` en su campo y suman un aviso con el nombre del worktree y el mensaje de git; nunca cortan la tabla (spec "State that cannot be read").

### D3. Integrada: un merge de prueba sin worktree

```
merged     = IsAncestor(tip, base)                       // ya existe
integrated = !merged && tree(merge-tree --write-tree base tip) == tree(base)
```

`git merge-tree --write-tree --no-messages <base> <tip>` hace el merge de tres vías en memoria y escribe solo objetos (el tree del resultado) en la base de objetos: no toca ramas, index ni archivos. Sale con 0 y el id del tree si no hay conflictos, y con 1 si los hay (no integrada). Si el tree es el de la base, mergear la rama no cambiaría nada: su contenido ya está. Eso reconoce el squash, el rebase y el cherry-pick aunque la base haya seguido, y da "no integrada" si la base revirtió el cambio o si falta una parte.

Atajos: si `ahead == 0`, la rama ya es ancestro y no hace falta el merge de prueba; si el tree del tip es el tree de la base, está integrada sin correrlo. En `wt list`, una rama parada en el commit mismo de la base no dice `merged`: puede ser una recién creada, y su `BASE` ya dice `=`.

`worktree.Merged` suma `Integrated bool`, y `BranchOutcome` la cuenta como mergeada. `a.readMerged` la llena con la misma función, así `wt remove` y `wt list` no pueden discrepar.

**git viejo**: `merge-tree --write-tree` es de git 2.38. `git.Versions.Get` corre `git version` una vez por corrida (con `sync.Once`, guardado en el `app`) y lo parsea (`git version 2.43.0`, `git version 2.45.1.windows.1`, `git version 2.39.3 (Apple Git-146)`). Con menos de 2.38, `Integrated` queda en falso y el comando avisa una vez: `cannot tell integrated branches: git 2.37.1 is older than 2.38`.

Alternativas descartadas:
- `git cherry` (patch-id): reconoce un cherry-pick commit por commit, pero no un squash de varios commits en uno.
- Crear un commit de squash sintético con `commit-tree` y pasarlo por `git cherry`: reconoce el squash, pero falla si la base siguió y tocó los mismos archivos, y escribe un commit por rama en cada `list`.
- Comparar solo el tree del tip con el de la base: no ve nada en cuanto la base avanza.

### D4. En paralelo, con un tope

En `internal/cli/state.go`, `a.readStates(ctx, jobs, full, integrated) ([]worktree.State, []string)` recibe un `stateJob` por worktree (el directorio del repo, el worktree y su base), así `--all-repos` lee los worktrees de todos los repos en el mismo lote; lanza una goroutine por worktree, con un semáforo de `min(8, runtime.NumCPU())` lecturas a la vez, y devuelve los estados en el orden de entrada y los avisos ordenados por worktree, para que la salida sea estable. Sin dependencias nuevas: un canal con buffer como semáforo y un `sync.WaitGroup`. `--all-repos` comparte el mismo semáforo entre repos, así veinte repos no lanzan ciento sesenta gits.

La base se resuelve una vez por repo, antes de lanzar las lecturas, con el código de `a.readMerged` extraído a `a.readBase(ctx, dir, cfg, main) (base string, ok bool)`, que hace el aviso.

### D5. El reloj

`Env` suma `Now func() time.Time`; `cmd/git-wt/main.go` pone `time.Now`, y el harness de tests un reloj fijo. Los commits de prueba fijan `GIT_COMMITTER_DATE`, así los escenarios de `AGE` son exactos.

### D6. La tabla y el JSON

- Las columnas nuevas se insertan en `listRows`; `--all-repos` reusa la misma función con `REPO` adelante, como hoy.
- Color: `CHANGES` en amarillo (`styleWarn`), `↑` en verde y `↓` en rojo dentro de `BASE` (son celdas de un solo estilo, así que el texto de `BASE` se pinta verde si solo está adelante, rojo si está atrás y amarillo si las dos cosas), `gone` en rojo, `merged` e `integrated` atenuados (`styleDim`). Sin color, el texto es el mismo.
- `worktreeJSON` suma los campos de la spec con punteros para los null. `wt.list.v1` no cambia de versión.

### D7. `--full` en Cobra

Un `BoolVar` más en `listCommand`. Sin `--full` no se corre `DiffStat`, que es la lectura más cara en un repo grande; el asunto del commit sale gratis de `LastCommit` y va siempre en el JSON.

## Risks / Trade-offs

- **[`git status` en un repo grande es lento, y ahora corre en cada worktree]** → Corre en paralelo, y es la misma llamada que haría el usuario a mano. Si el uso muestra que `wt list` tarda, la salida es medir y ver si conviene `--full` para el status; la spec no promete tiempos.
- **[`merge-tree --write-tree` deja objetos sueltos en `.git/objects`]** → Son trees sin referencia, chicos, y `git gc` los borra. No es un cambio que el usuario vea; la spec habla de ramas, index y archivos de los worktrees.
- **[`wt remove` ahora borra una rama que antes dejaba]** → Solo cuando su contenido ya está en la base, así que no se pierde trabajo; la rama sigue en el reflog. Va al CHANGELOG como cambio de comportamiento, y `--keep-branch` la deja.
- **[Las flechas en una consola vieja de Windows (conhost con fuente raster) salen como `?`]** → Windows Terminal es la terminal por defecto en Windows 11 y la que usa el autor; `--json` no las usa. Si molesta, un `--ascii` es barato después.
- **[git anterior a 2.38]** → Se avisa y se sigue sin la integración por contenido. Git for Windows y Homebrew traen 2.4x; macOS sin Homebrew trae el de Xcode (2.39 en Xcode 15).

## Migration Plan

Nada que migrar: no hay config ni datos guardados nuevos. Quien parsea la tabla de `wt list` (en vez de `--json`) ve columnas nuevas en el medio; el contrato estable es el JSON, que solo suma campos.
