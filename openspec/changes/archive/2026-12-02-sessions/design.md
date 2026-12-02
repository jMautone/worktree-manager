# Design: sessions

## Context

El por qué está en `proposal.md`, y el comportamiento en `specs/sessions/spec.md` y en los deltas de `branch-state`, `config-layers`, `create-worktree` y `list-worktrees`. Lo que ya existe y moldea el diseño:

- **`internal/session`** ya es dueño del registro: `Decode`/`Record.With`/`Encode` (puros) conservan toda clave que no conocen, y `Store` hace `Load`, `Update` (lock, temporal y rename, con reintento en Windows), `Archive` e `IDs`. `State` tiene `Marker` y `Vars`; `Record.With` decide si el registro quedó vacío.
- **El archivado** vive en `internal/cli/state_record.go`: `recordOf`/`archive` para `remove` y `merge`, `archiveOrphans` para `prune`, `archiveLeftover` para `create`. Todos terminan en `Store.Archive`, y un error es un warning.
- **`wt cd`** (`internal/cli/cd.go`) separa resolver (`cdDestination`, `pickSet` y `pick`) de moverse (`cdTo`: `mustExist`, `planCD`, `runBlocking(pre)`, `shell.WriteDirective`, `background(post)`). `planCD` ya encuentra el worktree que contiene el destino, pero solo cuando hay hooks de `cd` configurados.
- **El estado de `wt list`** sale de `readState`/`readStatesEach` (`state.go`) como `worktree.State`, y las celdas de la tabla (`CHANGES`, `BASE`, `UPSTREAM`, `AGE`, `STATE`) se formatean en `list.go`/`table.go` a partir de él. `readRecord` lee el registro de un `stateJob`.
- **`internal/agent`** ya resuelve la elección (`Select`, con `*UsageError`), el argv (`Agent.Argv` con los valores de una plantilla) y el entorno (`Environ`); `create` corre el agente con `runCommand(plan.Path, process.ArgvLine(…), env, …)` y su `exitStatus`.
- **`--agent` con valor opcional** ya está resuelto en `create` (`NoOptDefVal` con un centinela, y el hint de `--agent codex`).
- **`config.Registry`** aplana tablas por prefijo (`[hooks]`); la variable de entorno de una clave es `WT_` más el nombre en mayúsculas, y las claves de `hooks` y de las tablas con nombre usan `NoEnv`.

## Goals / Non-Goals

**Goals:**
- Que `wt resume` sea `wt cd` más tres pasos (sello, brief, agente), reusando el mismo camino de `cd` y el mismo camino de `create -x`/`--agent`, sin reimplementar ninguno.
- Decisión pura y testeable sin git ni filesystem: qué agente y qué argv corre `resume`, qué dice el brief, en qué orden van las filas del picker, y cómo cambia el registro.
- Un solo almacén: los campos nuevos viven en el mismo `session.toml` de `branch-state`, con el mismo esquema.

**Non-Goals:**
- `context.md`, `journal.md`, "Siguiente paso", `run.toml`, `[agent_state]` (M6).
- `--in`, `wt session run` (`launchers`) y `profile` en el registro (`profiles`).
- Una capa de operaciones separada de cobra: llega con `mcp-server` (M6), como fija `0003` §9.

## Decisions

### D1. Los campos nuevos de `session.State`

```go
type State struct {
    Marker   *Marker
    Vars     map[string]string
    Agent    string    // "" sin agente
    Created  time.Time // cero sin valor
    LastUsed time.Time // cero sin valor
}
```

`Decode` lee `agent` (string), `created` y `last_used` (fecha-hora con zona; TOML las decodifica como `time.Time`) y rechaza un tipo distinto como ya hace con `marker.time`. `Record.With` los escribe solo cuando no son cero, los borra cuando lo son, y el registro está vacío solo si, además de no tener marcador ni variables, no le queda otra clave que `schema` (la regla de hoy, que ya cuenta estas claves porque no las conoce). `Clone` copia los tres.

Dos funciones puras para los cambios que hacen los comandos:

```go
func Touch(s State, now time.Time) State                   // LastUsed = now, truncado al segundo, en UTC
func Born(s State, now time.Time, agent string) State      // Created = LastUsed = now; Agent = agent
```

`resume --agent` es `Touch` más `s.Agent = name`. Las tres se aplican con `Store.Update`, que ya da lock, escritura atómica y conservación de claves.

Alternativa descartada: un archivo aparte (`meta.toml`) para lo de `sessions`. Dos archivos por sesión, dos locks, y `0003` §2 fija un solo almacén.

### D2. `Store.Discard` y `session.archive`

`Store.Discard(id)` borra `sessions/<id>` con `os.RemoveAll`, bajo el mismo lock que usa `Archive` para que una escritura concurrente no lo recree a medias. `app.archive(p)` pasa a decidir entre `Archive` y `Discard` según `cfg.Bool("session.archive")`; los cuatro llamadores (`remove`, `merge`, `prune`, `create`) ya tienen la config cargada y la pasan en `pendingArchive`. El warning nombra el verbo que falló ("archive" o "delete").

`session.archive` es una `Key` simple (`bool`, `true`, `InRepo: false`, `FromEnv: parseBoolEnv`). Que esté dentro de `[session]` sale del aplanado por prefijo que ya usa `[hooks]`. El nombre de su variable cambia la regla general a "`WT_` más la clave en mayúsculas con `.` → `_`" (`WT_SESSION_ARCHIVE`); hoy ninguna clave con `.` tiene variable, así que el cambio no mueve ninguna existente.

Alternativa descartada: `session_archive` en la raíz. `0003` §7 y `product.md` §4 ya nombran `session.archive`, y `[session]` es donde van a vivir las claves de sesión de M6.

### D3. Quién sella `last_used`

| Comando | Cuándo | Si falla |
|---|---|---|
| `wt create` | después de `archiveLeftover`, antes de `post-create` (`Born`) | warning, mismo exit code |
| `wt cd` | después de `WriteDirective` (`Touch`) | warning, mismo exit code |
| `wt resume` | después de `WriteDirective` (`Touch`, y `Agent` con `--agent`) | warning, sigue |

En `cd`, el worktree a sellar es `t.w` cuando la resolución ya lo encontró (worktree, `^`, `@`, picker, `repo` → su worktree principal). Para `wt cd -` y un destino que la resolución no leyó, `cdTo` usa el mismo camino que `planCD` (`loadRepository(dest)` y `r.current`), que hoy solo corre con hooks configurados; se extrae a `containingWorktree(ctx, t)` y se llama una vez para los dos usos. Un destino fuera de todo worktree no sella nada.

`wt cd` usa un `Store` con `LockWait` de 250 ms en vez de 2 s: un salto no debe trabarse esperando a otro `wt`, y perder un sello es inocuo. `create` y `resume` usan el de siempre.

Alternativa descartada: que solo `create` y `resume` sellen. El picker de `resume` ordenaría mal a quien salta con `wt cd` y arranca el agente a mano, que es el uso de hoy.

### D4. `resume`: decisión pura en `internal/agent`

```go
type ResumeFlags struct {
    Name    string // --agent=<name>; "" con --agent solo o sin él
    Agent   bool   // vino --agent
    Bare    bool   // --agent sin nombre
    Fresh   bool
    NoAgent bool
}

type ResumePlan struct {
    Agent  *Agent   // nil: no corre nada
    Argv   []string // plantillas, sin renderizar: resume, o command
    Record bool     // escribir el agente en el registro (--agent)
}

func PlanResume(f ResumeFlags, recorded string, agents map[string]Agent, def string) (ResumePlan, error)
```

- `--no-agent` → plan vacío. `--agent` → `Select` (sus `*UsageError`, exit 2) y `Record: true`. Sin flag, `recorded` → el agente definido, o `*UndefinedError{Name, Defined}` (exit 1, con los hints de la spec). Sin nada → plan vacío.
- `Argv` es `Resume`, salvo `Fresh` o `len(Resume) == 0`, que dan `Command`.
- Los errores de uso de la línea de comandos (`--no-agent` con `--agent`/`--fresh`, `--json` sin `--no-agent`, `--all-repos` con target, `-`) se validan en `resume.go` antes de leer nada, como `create.validate`.

Vive en `internal/agent` y no en `internal/session`: `session` ya es dependencia de `config`, que `agent` importa, así que `session` no puede importar `agent` sin un ciclo. `PlanResume` solo necesita el nombre guardado, no el registro.

### D5. `resume.go`: `cd` partido en pasos

`cdTo` se parte en tres funciones que `cd` sigue llamando en el mismo orden y `resume` intercala:

```
cd:      prepareCD → enterCD →                         finishCD
resume:  prepareCD → enterCD → touch → brief → finishCD → runExec
```

- `prepareCD(ctx, t, noHooks)`: `mustExist` y `planCD`. Errores antes de todo efecto.
- `enterCD(pre, dest)`: `runBlocking(pre)` y `WriteDirective`.
- `finishCD(post)`: `background(post)`.

`resume` resuelve con `cdDestination` (modo `modeNavigate`) o con el picker; un destino que no es un worktree (`t.w == nil` después de `containingWorktree`, o el raíz de un repo bare) es exit 3. Lee el registro con `Store.Load` antes de `prepareCD`: un registro ilegible es exit 1 sin hooks (`stateError`). Con el plan de D4 armado, el agente corre con el mismo código que `create`: `agent.Argv` con los valores de `worktree.HookVars` del worktree (los mismos de `planCD`), `process.ArgvLine`, `agent.Environ(shell.ChildEnviron(…))`, `runCommand` y `exitStatus`. El tramo que corre la línea se extrae de `create.go` a `runExec(dir, line, env, agentName)`, que también corre `-x`, y lo usan los dos.

`--dry-run` recorre los mismos pasos imprimiendo en vez de actuar, en el orden de la spec. `--json` (solo con `--no-agent`) cambia el brief por el documento de D7.

Alternativa descartada: que `resume` llame a `cdTo` y después haga lo suyo. El brief tiene que salir antes de `post-cd` y el sello después de la directiva; con `cdTo` entero no hay dónde ponerlos, y duplicarlo divergiría.

### D6. El brief: datos de `wt list`, formato propio

```go
type Brief struct {
    Title string           // NAME o repo:NAME
    Lines []BriefLine      // {Label, Value}, ya en orden y sin las vacías
}

func briefOf(w worktree.Worktree, st worktree.State, rec session.State, base, upstream string, full bool) Brief
func (b Brief) Render() string // etiqueta a 10 columnas, sin color
```

Es puro y vive en `internal/cli/brief.go`, porque reusa lo que formatea las celdas de `list` (`worktree.ChangesText`, `worktree.BaseText`, `worktree.Age`, y el texto de `upstreamCell` y `stateCell`) en vez de reimplementarlo. `full` suma las líneas de `wt session show` (`vars`, `created`, `last used`, `record`). El estado se lee con `readState` sobre un solo `stateJob`, con los mismos warnings de `list`.

Alternativa descartada: brief con flechas en palabras ("3 ahead"). Dos notaciones para lo mismo; la de `list` ya está documentada y el usuario la lee todos los días.

### D7. `wt session show` y `wt.session.v1`

`wt session` es un comando padre de cobra sin `RunE` (imprime la ayuda); `show` es su único hijo en este change, y `run`, `note` y `edit` se le suman después. `show` resuelve con `modeWorktree`, como `wt mark` (que acepta worktrees con el directorio borrado) y no pide la shell integration.

El documento reusa los tipos de `list`:

```go
type sessionJSON struct {
    Schema   string  `json:"schema"`   // wt.session.v1
    Repo     string  `json:"repo"`
    RepoPath string  `json:"repo_path"`
    Name     string  `json:"name"`
    Path     string  `json:"path"`
    Branch   *string `json:"branch"`
    Main     bool    `json:"main"`
    Record   string  `json:"record"`
    sessionFields        // agent, created, last_used
    worktreeStateJSON    // changes, base, upstream, last_commit, operation, integration, marker, vars
}
```

`sessionFields` es el mismo struct embebido que suma `agent`, `created` y `last_used` a `worktreeJSON` en `wt list --json` (D8), así los dos documentos no pueden divergir.

### D8. `wt list --json`

`worktreeJSON` embebe `sessionFields`. `worktree.State.Session` ya trae el `session.State` de cada fila (lo llena `readRecord`); los tres campos salen de ahí, `null` cuando no están o el registro es ilegible. La tabla no cambia.

### D9. El picker por último uso

`pickSet` gana un `order func([]pickEntry)`. Para `resume`, antes de abrir el picker se leen los registros de todas las filas (`Store.Load` por worktree: un archivo chico, sin git) y se ordena con `slices.SortStableFunc` por `LastUsed` descendente, con los ceros al final en el orden de `list`. Lo puro es `orderByUse(entries, lastUsed func(pickEntry) time.Time)`, testeable sin filesystem. El estado de git sigue llenándose en vivo como hoy. `wt cd` no cambia su orden.

### D10. Diferencias por OS

Ninguna propia de este change. El agente corre como en `agents`:

| | macOS y Linux | Windows |
|---|---|---|
| `resume = ["claude", "--continue"]` | `/bin/sh -c "claude --continue"` | `cmd.exe /d /s /c "claude --continue"` |
| Escritura del registro | temporal + `rename` | temporal + `MoveFileEx` con reintento mientras un lector lo tiene abierto (ya en `Store.replace`) |
| Rutas del brief y del JSON | `/src/api.worktrees/feat` | `C:\src\api.worktrees\feat` |

`Store.Discard` usa `os.RemoveAll`, que en Windows falla si otro proceso tiene un archivo abierto adentro: es el mismo caso que `Archive` (rename del directorio) y termina en el mismo warning.

### D11. Docs

- `wt resume --help`: los pasos, el orden del picker, qué agente corre, `--fresh`, `--no-agent`, `--agent`, y que `--json` va con `--no-agent`.
- `wt session --help` y `wt session show --help`: el brief completo y `wt.session.v1`.
- `wt create --help` y `wt cd --help`: una línea sobre el registro y el último uso.
- `wt config --help`: `session.archive`.
- `README.md`: una sección "Resume a session" con `wt create feat -a`, `wt resume feat` y `wt resume`.
- `docs/design/product.md`: §4 (`wt resume` con `--agent`, `wt session show` con `--json`) y la fila de `sessions` en §7.

## Risks / Trade-offs

- **`wt cd` ahora escribe en `.git/wt/sessions/` en cada salto** → es un archivo chico con lock corto (D3) y un error solo es warning. A cambio, cada worktree al que saltaste tiene registro, y `wt mark --clear` ya no lo borra porque le queda `last_used`. Es lo esperado: el worktree es una sesión.
- **Tests de `branch-state` que asumen que no hay registro después de `wt create`** (por ejemplo, "Empty record deleted") → la spec ya cambia ese escenario a un worktree de `git worktree add`; el apply ajusta los tests que fallen por lo mismo, sin cambiar lo que prueban.
- **Un agente TUI limpia la pantalla y tapa el brief** → Claude Code y Codex dibujan debajo de lo que había; si alguno limpia, el brief sigue en `wt session show`. Se verifica a mano en macOS en la tarea de verificación.
- **`--agent` en `resume` usa `resume`, no `command`, aunque el agente sea nuevo para el worktree** → `claude --continue` y los demás retoman la última conversación del directorio, que puede existir aunque `wt` no lo supiera; si no existe, el agente lo dice y `--fresh` lo arranca de cero. Una sola regla es más fácil de predecir.
- **Un `agent` guardado que ya no existe en la config** → falla con exit 1 antes de moverse, con los dos caminos en los hints (`--agent=<name>` y `--no-agent`). Seguir sin agente taparía un error de config.
- **Leer todos los registros antes de abrir el picker con `--all-repos`** → un `ReadFile` por worktree, sin git; con cientos de worktrees son milisegundos.
