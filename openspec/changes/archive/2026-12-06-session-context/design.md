# Design: session-context

## Context

El por qué está en `proposal.md`, y el comportamiento en `specs/session-context/spec.md` y en los deltas de `sessions`, `agents`, `hooks` y `config-layers`. Lo que ya existe y moldea el diseño:

- **`session.Store`** (`internal/session/store.go`) es dueño del directorio `<common>/wt/sessions/<id>/`: `Dir(id)`, `Path(id)` (el `session.toml`), `lock(id)` (`session.toml.lock`, con espera de 2 s y `*LockedError`) y `replace(path, data)`, que escribe un temporal en el mismo directorio y lo renombra, reintentando en Windows mientras un lector lo tiene abierto. `Update` borra el `session.toml` vacío y después intenta `os.Remove` del directorio, que falla, y está bien, si queda algo adentro.
- **`Archive` y `Discard`** mueven o borran el directorio entero, y `IDs()` lista directorios, no archivos. Por eso `context.md` y `journal.md` se archivan, se borran con `session.archive = false` y cuentan para `wt prune` y `wt doctor` sin cambios.
- **`sessionView`** (`internal/cli/brief.go`) junta worktree, estado de git, registro y perfiles; `briefOf(v, now, full)` arma el brief y `sessionDocument(v)` el `wt.session.v1`. `recordPath()` ya resuelve la ruta del registro con el id administrativo (`v.w.ID`, asignado por `assignIDs`).
- **Los agentes** se arrancan por dos caminos: `(*app).runExec(dir, line, env, agentName)` (`create.go`), que usan `wt create` (agente y `-x`) y `wt resume`; y la corrida de `wt session run` (`sessioncmd.go`). Los dos arman el entorno con `agent.Environ(shell.ChildEnviron(...), env, goos)`. El argv del agente sale de `agent.PlanResume` (plantillas sin renderizar) y `agent.Argv(argv, values)`, con los valores de `agentValues(v, goos)` o los de `create`.
- **Las variables de plantilla** de hooks salen de `hook.Vars(e)` y sus valores de `worktree.HookVars(main, w, base, goos)`, más `marker` y `var.<k>`. Agentes y aliases reusan esas listas: `agent.vars = hook.TemplateVars(hook.PostCreate)`, y los aliases las de todos los eventos.
- **El editor de git** ya lo usa `wt merge`/`wt step` a través de `git commit`, que lo abre solo. Acá `wt` tiene que abrirlo él.

## Goals / Non-Goals

**Goals:**
- Que lo que se decide (plantilla, sección "Next step", si un contenido cuenta como vacío, el formato de una nota, el argv final de un agente con `context`) sean funciones puras de `internal/session` y `internal/agent`, testeables sin filesystem.
- Un solo lugar que escribe `context.md` y `journal.md`, bajo el mismo lock que `session.toml`, para que `wt session note`, `wt session edit` y, después, las herramientas de MCP no se pisen.
- Que el entorno de sesión se arme en un solo lugar y llegue igual a los tres caminos que arrancan un agente o `-x`.

**Non-Goals:**
- Plantilla configurable, copia en el worktree, `prompt` del agente, contexto en `wt list` (ver `proposal.md`).

## Decisions

### D1. Contexto y diario en `internal/session`

Funciones puras, en un archivo nuevo `internal/session/context.go`:

```go
const ContextFile = "context.md"
const JournalFile = "journal.md"

// Template is the context of a new session: four level-2 headings.
const Template = "## Goal\n\n## Decisions\n\n## Next step\n\n## Links\n"

// Blank reports whether content, trailing spaces and blank lines ignored,
// is empty or the template: a context that is not written.
func Blank(content string) bool

// NextStep is the text of the "## Next step" section, without leading and
// trailing blank lines; "" when there is none.
func NextStep(content string) string

// FirstLine is the first line of a next step, without leading spaces and
// one list marker (-, *, +, 1. or 1)).
func FirstLine(next string) string

// Note is a journal line: "- <RFC 3339 local, to the second> <text>\n".
func Note(t time.Time, text string) string
```

`ValidText` (la misma regla de `wt mark`) valida el texto de una nota. `Blank` normaliza fines de línea (`\r\n` a `\n`), quita espacios finales de cada línea y líneas en blanco al final antes de comparar, así un editor que agrega un salto de línea o usa CRLF en Windows no hace que la plantilla cuente como contenido.

Y los efectos, como métodos de `Store`:

```go
func (s Store) ContextPath(id string) string
func (s Store) JournalPath(id string) string

// ReadContext returns the context, "" with ok false when there is none.
func (s Store) ReadContext(id string) (content string, ok bool, err error)

// WriteContext replaces context.md under the lock, or deletes it (and the
// directory, when left empty) when content is Blank. It reports what it did.
func (s Store) WriteContext(id, content string) (ContextResult, error) // Updated, Deleted, Unchanged

// AppendNote adds one line to journal.md under the lock.
func (s Store) AppendNote(id, line string) error
```

`WriteContext` reusa `lock` y `replace`, este último generalizado para recibir el patrón del temporal (`context.md.tmp-*`). `AppendNote` abre con `O_APPEND|O_CREATE|O_WRONLY`, escribe la línea en una sola llamada y cierra, siempre con el lock tomado: el lock es lo que ordena dos notas simultáneas, y `O_APPEND` lo que garantiza que no se pisan con un lector. Después de borrar `context.md`, `WriteContext` intenta `os.Remove(Dir(id))`, como `Update`.

**Por qué en `session` y no en un paquete nuevo**: el lock, el directorio y el archivado son de `Store`; un paquete aparte tendría que exportarlos o duplicarlos.

### D2. `wt session edit`

En `internal/cli/sessioncmd.go`, `sessionEditCommand`:

1. Resuelve el target como `session show` (`a.resolve(..., modeWorktree)`), asigna el id y arma el `Store`. Un `session.toml` ilegible no frena: el edit no lo lee.
2. Sin terminal en stdin o stdout (`a.env.StdinTTY` y `a.env.IsTTY`, los mismos que usan `merge` sin `-m` y el color): `&Error{Code: ExitUsage, Hints: ["to add a note without an editor, run: wt session note <target> <text>"]}`.
3. `--dry-run`: imprime `would edit context <path>` y termina.
4. Lee `context.md` o usa `session.Template`; lo escribe en `os.MkdirTemp("", "wt-context-*")/context.md` (el nombre `context.md` es para que el editor lo reconozca como Markdown).
5. Pide el editor: `git var GIT_EDITOR` en el worktree, con el runner de git de siempre (`a.git`), que respeta `GIT_EDITOR`, `core.editor`, `VISUAL`, `EDITOR` y el `vi` por defecto de git.
6. Lo corre en foreground, con los streams de `wt`:
   - **macOS y Linux**: `sh -c '<editor> "$@"' <editor> <archivo>`, la misma forma con la que git corre su editor, así un `core.editor = "code --wait"` funciona igual que en `git commit`.
   - **Windows**: la línea `<editor> "<archivo>"` por el intérprete de `-x` (`cmd.exe /c`, con `runCommand`). Una ruta con espacios va entre comillas dobles; `cmd.exe` no expande nada dentro, y la ruta temporal no tiene `%` ni `"`.
7. Exit 0: lee el archivo editado y llama a `Store.WriteContext`, que decide `Updated`/`Deleted`/`Unchanged` comparando contra el contenido anterior. Otro exit code: `&Error{Code: ExitError, Msg: "editor <editor> exited with <n>; the context is unchanged"}`.
8. `defer os.RemoveAll(tmpdir)`.

**Por qué una copia y no el archivo en su lugar**: el editor puede escribir a medias, crear `.swp` o backups `context.md~` en el directorio del registro, y `wt` necesita decidir si el resultado es "vacío" antes de que exista. Con la copia, el `context.md` real solo cambia por `WriteContext`, atómico y bajo lock.

**Por qué no tomar el lock mientras el editor está abierto**: el editor puede quedar abierto horas, y el lock frenaría `wt mark`, `wt cd` (que estampa `last_used`) y las notas. El costo: si dos `wt session edit` corren a la vez, gana el último en guardar. Es el mismo trato que tiene editar un archivo en dos editores.

### D3. `wt session note`

`sessionNoteCommand` con los `Args` de `wt mark` (`exactArgs("target")` sobre el primero, y un tercero es error de uso). Con texto: `session.ValidText` (exit 2), `--dry-run` imprime `would note worktree <path>`, si no `Store.AppendNote(id, session.Note(a.now().Local(), text))` y `noted worktree <path>`. Sin texto: imprime `journal.md` tal cual, o nada. `a.now()` ya existe para los tests; la zona local sale de `time.Local`, que los tests fijan con `TZ`.

### D4. Brief y documento

`sessionView` suma `context string` y `contextErr error`, leídos en `readSession` con `Store.ReadContext`. Un error de lectura es un warning (`a.warn`) y el brief omite `next`, como omite las partes de git que no puede leer.

- `briefOf`: la línea `next` entre `marker` y `profile`, con `session.FirstLine(session.NextStep(v.context))`; con `full` (es decir, `session show`), `context` y `journal` después de `record`.
- `sessionJSON` suma `ContextFile`, `JournalFile string` y `NextStep *string`. Los campos nuevos se agregan al final del struct, así el orden de los existentes en la salida no cambia.

### D5. Entorno de sesión, en un solo lugar

```go
// sessionEnv are the variables of the session-context capability for the
// worktree w of the repository named repo; nil when w has no id.
func sessionEnv(repo string, w worktree.Worktree, st session.Store) map[string]string
```

`WT_SESSION` es `repo + ":" + name`, con el `NAME` de `wt list`; `WT_SESSION_DIR` es `st.Dir(id)` y `WT_CONTEXT_FILE` es `st.ContextPath(id)`. `runExec` cambia de firma para recibir dos mapas, el de sesión y el `env` del agente, y los aplica en ese orden con `agent.Environ`, así una variable del `env` del agente pisa a una de sesión (lo que pide la spec). `session run` hace lo mismo.

**Un caso borde**: en `wt create`, el agente y `-x` arrancan después de `git worktree add`, así que el id ya existe; `create` ya lo tiene cuando estampa `created` (`writeBorn`, con el `w.ID` que asigna `assignIDs`), y el entorno sale de ese mismo worktree. Ningún camino arranca un agente antes de tener el id.

Las tres variables no tienen clave de config: `config.EnvVar` mapea `session.archive` a `WT_SESSION_ARCHIVE`, y `WT_SESSION_DIR` correspondería a `session.dir`, que no existe. Un test de `config` fija que ninguna de las tres resuelve a una clave, para que una clave futura (`session.dir`) no las capture sin que nadie lo note.

### D6. `{context_file}` en las plantillas

`hook.Vars(e)` suma `context_file` en todos los eventos salvo `pre-create`: antes de `git worktree add`, git no eligió el id del registro (puede sumar un número si el nombre ya está tomado en `.git/worktrees/`). El valor lo agrega quien arma los valores, junto a `marker` y `var.<k>`: `agentValues`, los valores de los hooks de cada comando y `aliasValues`. Como `agent.vars` es `hook.TemplateVars(hook.PostCreate)`, los agentes la ven sin más cambios.

### D7. El campo `context` de un agente

`agent.Agent` suma `Context []string`, leído en `FromConfig` como `Detect`, validado como `command` (plantillas, elementos no vacíos), y su clave `agents.<name>.context` en el registro de claves (`config.Registry`), con el valor del preset para `claude`. Una función pura arma el argv:

```go
// WithContext is argv followed by the agent's context arguments when the
// session has a context.
func WithContext(argv []string, a Agent, hasContext bool) []string
```

Se llama antes de `Argv(...)` en los tres caminos (create con `--agent`, resume, session run). `-x` no tiene `context`: es un comando crudo.

**El preset `claude`**: `["--append-system-prompt-file", "{context_file}"]`, verificado contra la [referencia de la CLI de Claude Code](https://code.claude.com/docs/en/cli-reference) el 2026-12-06: el flag funciona en modo interactivo y agrega el archivo al prompt por defecto. La misma referencia dice que una conversación retomada reusa el prompt con el que empezó, salvo `--system-prompt-snapshot off`; no lo agregamos al preset porque depende de la versión de Claude Code (2.1.257 o posterior) y cambia el costo de cada request. Queda documentado en el help de `wt session edit`.

### D8. Help y completions

`sessionLong` nombra `note` y `edit`, y `context.md`/`journal.md`; los `Long` de `note` y `edit` describen la plantilla, el editor y el formato del diario. `ValidArgsFunction` de los dos usa `a.completeTargets(modeWorktree, anyWorktree)`, como `show`.

## Risks / Trade-offs

- **El editor en Windows**: git corre su editor con su propio `sh`, y `wt` usa `cmd.exe`. Un `core.editor` escrito para el `sh` de git (por ejemplo, con comillas simples) puede no andar igual. Mitigación: las formas comunes (`code --wait`, `notepad`, `"C:/Program Files/.../notepad++.exe" -multiInst -nosession`) se prueban en CI de Windows; si falla, el mensaje nombra el editor y `context.md` no cambia. Alternativa descartada por ahora: buscar el `sh.exe` de Git for Windows, que depende de dónde y cómo se instaló git.
- **Dos ediciones a la vez**: gana la última en guardar (D2). Aceptado: es el mismo caso que dos editores sobre un archivo.
- **`context.md` grande**: el preset `claude` lo pasa entero al prompt de sistema. Es texto que el usuario escribe a mano, y `wt` no lo recorta; si crece, es una señal de que es otra cosa que un contexto.
- **Tres variables de entorno nuevas en todo agente y `-x`**: un programa que ya usara `WT_SESSION` para otra cosa la ve pisada. Es un prefijo que `wt` ya reserva para sí (`WT_*` de la config).

## Alternativas descartadas

- **Crear `context.md` en `wt create`**: plantillas vacías en cada worktree, y el preset `claude` pasándolas al agente.
- **Editar `context.md` en su lugar**: archivos auxiliares del editor en el registro y un archivo a medias si el editor muere.
- **Notas multilínea con encabezado por nota**: más difíciles de agregar sin parsear y de leer con `grep`.
- **Hora UTC en el diario**: el diario lo lee una persona; el registro, que lee `wt`, sigue en UTC.
- **`VISUAL`/`EDITOR` en vez del editor de git**: dos editores distintos según el comando.
- **Variables de entorno también para los hooks**: cambia lo que ve un `npm ci` sin que nadie lo pida; los hooks tienen `{context_file}`.
- **`{context_file}` también en `pre-create`**: obliga a predecir el id que git elegirá.
- **`context` en todos los presets**: solo `claude` tiene un flag verificado; inventar los otros es peor que dejarlos vacíos.
