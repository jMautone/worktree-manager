# Design: statusline

## Context

El por qué está en `proposal.md`, y el comportamiento en `specs/statusline/spec.md`. Lo que ya existe y moldea el diseño:

- **`wt list`** (`internal/cli/list.go`, `state.go`) ya calcula todo lo que la línea muestra. `loadRepository` corre un `git worktree list --porcelain -z` y marca el worktree actual (`git-worktrees`, "Current worktree"). `readBase` (`remove.go`) resuelve la base, `stateStore` + `assignIDs` + `loadState` (`state_record.go`) leen el registro, y `readState` lee el resto **en serie**: `git status --porcelain=v2` (cambios y upstream), `git.InProgress` (operación), `git.LastCommit` (edad y asunto), `git.AheadBehind` contra la base y, si hace falta, `git.Integrated`.
- **Los textos de las columnas** ya son funciones puras en `internal/worktree`: `ChangesText`, `BaseText`, `UpstreamText`, `StateWords`, `Age`. La línea los reusa tal cual, sin estilos.
- **`stateJobs` y `canTellIntegrated` escriben warnings** con `a.warn`, y `loadConfig` escribe las de la config. La statusline no puede usarlos tal cual. `loadConfigQuiet` ya existe (lo usan las completions) y devuelve los mismos errores sin imprimir warnings.
- **`git.Exec.Run`** usa `exec.CommandContext`: cancelar el `context` mata el proceso de git (`Process.Kill`: `SIGKILL` en unix, `TerminateProcess` en Windows). No fija `WaitDelay`, así que si un nieto de git heredó el pipe de stdout, `Wait` espera a que lo cierre.
- **`internal/template`** ya tiene `ParseVars` con familias por prefijo (`{var.<key>}`, con `hook.VarPrefix` y `session.ValidKey`), y `Render` no falla.
- **`worktreeJSON`** (`toWorktreeJSON` en `list.go`) ya arma el elemento de `wt.list.v1` con `null` donde el estado es `nil`.

## Goals / Non-Goals

**Goals:**
- Que la statusline cueste un proceso de git en serie (`worktree list`) más una tanda en paralelo, y nunca más que el presupuesto.
- Una sola definición de cómo se lee cada parte del estado: `wt list` y `wt statusline` llaman a las mismas funciones; la statusline solo las corre en paralelo y bajo un deadline.
- La línea (por defecto y con plantilla), la limpieza de espacios, el `…` y el parseo de `--timeout` como funciones puras, testeables sin git.

**Non-Goals:**
- Evitar el `git worktree list` (con `rev-parse --show-toplevel --git-dir` se podría): es un proceso rápido, y reusar `loadRepository` da gratis el actual, el principal, `locked` y el `NAME` con las mismas reglas que `list` y `cd`.
- Optimizar `git status` en repos enormes (`--untracked-files=no`, fsmonitor): el presupuesto es la respuesta; la línea dice `…` y el resto se ve.

## Decisions

### D1. Partes leídas en paralelo bajo un deadline

`wt statusline` arma un `context.WithTimeout(ctx, budget)` al empezar `RunE`, y con él:

1. **En serie**: `loadRepository(dir)`; si no hay repo o no hay actual, línea vacía. Después `loadConfigQuiet(repo.root())`, que no corre git (un error acá sí sale con exit 1).
2. **En paralelo**, cada parte en su goroutine, con el `context` del deadline:

| Parte | Lecturas | Llena |
|---|---|---|
| `changes` | `git.StatusV2` | `Changes`, `Upstream` |
| `operation` | `git.InProgress` | `Operation` |
| `commit` | `git.LastCommit` | `CommitTime`, `Subject` |
| `base` | `readBase` → `git.AheadBehind` → (`gitVersion.Get`, `git.Integrated`) | `Base`, `BaseCounts`, `Integration` |
| `record` | `stateStore` → `assignIDs` → `loadState` | `Session` |

3. El hilo principal espera a que terminen todas **o** a que venza el deadline. Si vence, cancela el `context`, espera a que las goroutines vuelvan (el kill las destraba enseguida) y descarta lo que llegó después del vencimiento.

Cada goroutine escribe su parte en un `worktree.State` compartido bajo un `sync.Mutex`, de una vez y solo si terminó sin error, y marca su bit en `read`. Así una parte nunca queda a medias. Lo que falló queda en cero y no cuenta como "no leído": el `…` y `complete: false` dicen solo que se acabó el tiempo.

Para no duplicar lógica, `readState` (`state.go`) se parte en las mismas funciones (`readChanges`, `readOperation`, `readCommit`, `readBaseState`), que `wt list` sigue llamando en serie con el mismo resultado de hoy, y la statusline en paralelo. La regla de `merged`/`integrated` (D de `list-worktrees`) queda en `readBaseState`, en un solo lugar.

Alternativas descartadas:
- Llamar a `readState` entero con el deadline: un `git status` lento se llevaría también la base y la edad, que el spec exige mostrar (`Changes too slow`).
- Un deadline por parte en vez de uno global: el presupuesto es lo que el usuario siente en el prompt, no lo que tarda cada lectura.
- `golang.org/x/sync/errgroup`: un error de una parte no debe cancelar las otras; un `sync.WaitGroup` y un canal `done` alcanzan.

### D2. Cortar git de verdad: `WaitDelay`

`git.Exec.Run` suma `cmd.WaitDelay = 100 * time.Millisecond`. Con eso, cuando el `context` se cancela y git muere, `Wait` no queda colgado si un proceso hijo de git (un `fsmonitor`, un `credential helper`) heredó el pipe: Go cierra los pipes a los 100 ms y vuelve. El cambio aplica a todos los comandos; para ellos no cambia nada, porque no cancelan el `context` salvo con Ctrl-C, donde volver antes es lo correcto.

En Windows, `Process.Kill` es `TerminateProcess` sobre `git.exe`. git para Windows corre los builtins (`status`, `rev-list`, `rev-parse`) en el mismo proceso, así que no deja hijos; el escenario "Budget run out (Windows)" lo prueba en el CI de Windows, que corre en `release/v0.4.0`.

Alternativa descartada: un grupo de procesos (`Setpgid` en unix, un Job Object en Windows) para matar también a los nietos. Más código por OS para un caso que los builtins no tienen, y `WaitDelay` ya evita colgarse.

### D3. Paquete `internal/statusline`: la línea como lógica pura

```go
// Parts es lo que la línea muestra, ya en texto: lo que no se leyó o
// no aplica está vacío.
type Parts struct {
	Repo, Name, Branch, Head, Path string
	BranchColumn                   string // BRANCH de wt list: rama, (detached), (bare)
	Marker                         string
	Vars                           map[string]string
	Changes, Base, BaseCounts      string
	Upstream, UpstreamCounts       string
	Age, State, Subject            string
}

// Default es la línea sin --format (spec: "Default line").
func Default(p Parts) string

// Values son las variables de --format, para template.Render.
func Values(p Parts) map[string]string

// Vars son las variables que acepta --format, para template.ParseVars.
var Vars template.Vars

// Clean junta los espacios repetidos y recorta los extremos de una línea
// dibujada con --format.
func Clean(line string) string

// Finish agrega " …" cuando partial (o deja "…" si la línea está vacía).
func Finish(line string, partial bool) string

// ParseTimeout lee --timeout: un entero positivo seguido de ms o s.
func ParseTimeout(s string) (time.Duration, error)
```

`internal/cli/statusline.go` hace el efecto: arma `Parts` desde el `worktree.Worktree`, el `worktree.State` y el `session.State` con `worktree.ChangesText`, `BaseText`, `UpstreamText`, `StateWords` y `Age` (los de `list`, sin estilos), y escribe. Los tests del paquete son de tabla, sin git; los del comando, in-process con repos reales.

`Default` omite `BaseCounts` y `UpstreamCounts` cuando son `=`; `Values` no (spec: "Template").

### D4. `--format` se valida antes de leer nada

La plantilla se parsea con `template.ParseVars(format, statusline.Vars)` en `RunE`, antes del repo, para que una plantilla rota falle con exit 2 también fuera de un repo y sin gastar el presupuesto. El `*template.SyntaxError` se convierte en `&Error{Code: ExitUsage, Msg: "invalid --format: " + err.Msg}`. `statusline.Vars` tiene las variables del spec más el prefijo `hook.VarPrefix` validado con `session.ValidKey`, como los hooks.

Alternativa descartada: validar contra el mismo set de variables de los hooks. Son contextos distintos (`{target}` no tiene sentido acá, `{changes}` no lo tiene en un hook); el motor ya admite un set por uso.

### D5. Silencio: qué se ignora y qué no

- `loadConfigQuiet` en vez de `loadConfig`: las warnings de la config no se imprimen, los errores sí (exit 1).
- `readBase` con `why != ""` (sin base): `Base` vacío, sin warning. Un error de git en `readBase` deja la parte vacía.
- `gitVersion.Get` directo en vez de `canTellIntegrated`, que avisa cuando git es viejo: sin 2.38 no hay `integrated`, en silencio.
- `stateStore`/`assignIDs`/`loadState` que fallan: sin marcador ni variables.
- `loadRepository` que falla con `NotRepoError`, o sin `current`: línea vacía, exit 0. Con `git.ErrNotInstalled`: `gitError` (exit 1), como todo comando. Con otro error de git: línea vacía, exit 0.
- Color: la statusline nunca llama a `a.color()`.
- Como red de seguridad, `a.env.Stderr` es `io.Discard` mientras se lee, y vuelve antes de devolver un error: una warning que quede en un camino compartido (`readBase`, `loadRepository`) nunca llega al prompt, y los errores de exit 1 y 2 sí.

### D6. `wt.statusline.v1`

```go
type statuslineJSON struct {
	Schema   string        `json:"schema"`   // wt.statusline.v1
	Line     string        `json:"line"`
	Complete bool          `json:"complete"`
	Worktree *worktreeJSON `json:"worktree"` // toWorktreeJSON(w, s, false)
}
```

Reusar `toWorktreeJSON` garantiza que el elemento es el de `wt.list.v1` sin `--full`; lo no leído es `nil` en `State` y sale `null`. Sin `repo` ni `repo_path`: esos son de `--all-repos`.

### D7. Presupuesto por defecto: 500 ms

Es lo que tolera un prompt sin sentirse trabado y lo que usa starship como `command_timeout` por defecto. En macOS y Linux un repo chico entra en 30–60 ms; en Windows, donde cada proceso cuesta 20–40 ms, la tanda en paralelo entra en ~150 ms. `--timeout` lo cambia por invocación; no hay clave de config (ver Non-goals del proposal).

### D8. Documentación del prompt

El `README.md` suma una sección "Prompt and status line" con un ejemplo por shell (zsh `precmd`/`PROMPT`, bash `PS1`/`PROMPT_COMMAND`, fish `fish_right_prompt`, PowerShell `function prompt`, con `[Console]::OutputEncoding = [Text.Encoding]::UTF8`) y el `statusLine` de Claude Code en `~/.claude/settings.json`. Todos llaman a `git-wt statusline`: no necesita la función de shell, que en `settings.json` no existe.

## Risks / Trade-offs

- [El `…` aparece seguido en un repo grande] → `--timeout 1s` lo resuelve por invocación; el README lo dice. Es mejor que un prompt trabado.
- [Matar un `git status` a mitad de camino deja `index.lock` y traba el próximo `git` del usuario] → `git status` solo toma ese lock para refrescar el índice, y `git.StatusV2` ya corre con `--no-optional-locks`, así que no lo toma. Las otras lecturas (`rev-parse`, `rev-list`, `log`, `merge-tree --write-tree`) no toman locks (`merge-tree` escribe objetos sueltos, que un corte deja como basura inofensiva para `git gc`). Un test lo fija: después de un corte por tiempo, `<git-dir>/index.lock` no existe.
- [Claude Code corre el comando en otro directorio que el de la sesión] → el README documenta el caso simple (Claude Code arrancado dentro del worktree). Leer `workspace.current_dir` del stdin es de `agent-integrations` (M6). Lo cubre la verificación manual 5.3.
- [Partir `readState` cambia `wt list`] → los tests de estado de `list` existentes quedan en verde sin tocarlos; es la condición de la tarea.
- [Flechas y emojis en PowerShell con una codificación que no es UTF-8] → documentado en el README; el binario siempre escribe UTF-8.

## Migration Plan

Nada que migrar: comando nuevo, sin config ni estado nuevos.
