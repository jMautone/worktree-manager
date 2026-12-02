# Proposal: sessions

## Why

Retomar un worktree al día siguiente hoy son cuatro pasos a mano: acordarse de cuál era (`wt list`), saltar (`wt cd feat`), mirar en qué estado quedó (`git status`, `git log -1`, `wt mark feat`) y acordarse de qué agente era y cómo se continuaba su conversación (`claude --continue`, `codex resume --last`). `agents` ya hizo del agente un dato con nombre, con su `command` y su `resume`, pero nadie guarda qué agente usa cada worktree, ni cuándo se usó por última vez, así que `wt` no puede hacer esos cuatro pasos por vos.

`sessions` es el objetivo de M5: retomar cualquier worktree con su agente, en tu terminal y sin abrir nada. Suma al registro que `branch-state` ya escribe (`session.toml`) lo que falta para retomar, y un comando que hace los cuatro pasos de una.

## What Changes

**Se agrega**

- **El resto del registro** en `<git-common-dir>/wt/sessions/<id>/session.toml`, sin cambiar el esquema (`wt.session.v1`) ni la ubicación:
  - `agent`: el nombre del agente de la sesión. Lo escriben `wt create --agent[=<a>]` y `wt resume --agent[=<a>]`.
  - `created`: cuándo `wt create` creó el worktree.
  - `last_used`: la última vez que `wt create`, `wt cd` o `wt resume` te dejaron en el worktree.
- **`wt resume [<target>] [--agent[=<a>]] [--fresh] [--no-agent] [--no-hooks] [--all-repos]`**:
  1. Resuelve el target como `wt cd` (sin `-`). Sin target, en una terminal, abre el picker de `wt cd` con las filas ordenadas por último uso.
  2. Te deja parado en el worktree, con la directiva y los hooks `pre-cd`/`post-cd` de `wt cd`.
  3. Imprime el brief: ruta, rama, cambios, base, upstream, último commit, estado, marcador y agente.
  4. Corre en foreground, con la semántica de `agents`, el `resume` del agente de la sesión (su `command` si no tiene `resume`, o con `--fresh`), y sale con su exit code. Sin agente en la sesión ni `--agent`, o con `--no-agent`, no corre nada.

  `--agent[=<a>]` elige el agente como en `wt create` y lo guarda en la sesión: es la forma de darle un agente a un worktree que ya existía.
- **`wt session show <target> [--json]`**: el brief completo de una sesión, con las variables, `created`, `last_used` y la ruta del registro. Con `--json`, el documento `wt.session.v1`.
- **`wt resume --no-agent --json`** imprime el mismo `wt.session.v1` en vez del brief, para scripts.
- **`wt list --json`** (y `--all-repos`) suma `agent`, `created` y `last_used` a cada elemento de `wt.list.v1`, sin cambiar de versión.
- **La clave `session.archive`** (booleano, `true` por defecto, `WT_SESSION_ARCHIVE`, fuera de `.wt.toml`): con `false`, `wt remove`, `wt merge`, `wt prune` y `wt create` (con un registro sobrante) borran el registro en vez de archivarlo.
- **Completions** de `wt resume` (los targets de `wt cd` y los agentes de `--agent`) y de `wt session show` (los de `wt mark`).

**Se modifica**

- `wt create` escribe el registro del worktree nuevo (`created`, `last_used` y, con `--agent`, `agent`) antes de `post-create`. Su salida no cambia.
- `wt cd` actualiza `last_used` del worktree destino. Su salida no cambia, y un registro que no se puede escribir es un warning, nunca un error.
- `branch-state`: el formato del registro suma `agent`, `created` y `last_used`, y el archivado respeta `session.archive`.
- `docs/design/product.md`: §4 (las filas de `wt resume` y `wt session show`) y la fila de `sessions` en "M5, desglosado en changes" (ver "Diferencias con el desglose").

**Se quita**

- Nada. Ningún exit code nuevo. Esquemas JSON: `wt.session.v1` es nuevo como salida; `wt.list.v1` solo suma campos.

## Diferencias con el desglose

La fila de `sessions` en `docs/design/product.md` §7 difiere de este change en cuatro puntos:

- **`wt resume` suma `--agent[=<a>]`**, que el desglose no nombra. Sin él, un worktree creado antes de M5, o con `-x`, nunca tendría agente que retomar: `--agent` es lo que se lo asigna, y lo deja guardado.
- **`wt cd` también cuenta como uso.** El desglose dice "último uso" sin decir quién lo escribe. Si solo lo escribieran `create` y `resume`, el picker de `wt resume` ordenaría mal a quien salta con `wt cd` y arranca el agente a mano.
- **`wt prune` ya archiva** los registros de worktrees borrados a mano desde `branch-state` (M4). Lo único que suma este change es `session.archive = false`.
- **`--json` en `wt resume` solo va con `--no-agent`**, como `--agent` con `--json` en `wt create`: un agente en foreground y un documento JSON en el mismo stdout no se mezclan.

El change actualiza esa fila de §7.

## Capabilities

### New Capabilities

- `sessions`: qué es una sesión para el usuario (un worktree con su registro), qué guarda el registro para retomar, quién escribe `last_used`, `wt resume` (target, picker por último uso, brief, qué agente corre y con qué argv), `wt session show` y el documento `wt.session.v1`.

### Modified Capabilities

- `branch-state`: "Record format" (las claves nuevas, y un registro vacío ahora cuenta `agent`, `created` y `last_used`) y "Archiving a record" (`session.archive`).
- `config-layers`: "Configuration keys" (la clave `session.archive`) y "Layer precedence" (la variable de una clave con `.` reemplaza el `.` por `_`: `WT_SESSION_ARCHIVE`).
- `create-worktree`: "State of a new worktree" (el registro que escribe `create`).
- `list-worktrees`: "JSON state" (los campos `agent`, `created` y `last_used`).

## Non-goals

- **La memoria de trabajo**: `context.md`, `journal.md`, `wt session note`/`edit`, la sección "Siguiente paso" del brief y `WT_CONTEXT_FILE` son de `session-context` (M6). Hasta entonces, lo que falta hacer se anota con `wt mark`, que el brief muestra.
- **Abrir la sesión en otra terminal** (`--in <launcher>`) y `wt session run`: son de `launchers`.
- **Perfiles** (`profile` en el registro, `--profile`): son de `profiles`.
- **`run.toml`** (qué agente corre ahora) y **`[agent_state]`** (el id de conversación del agente): llegan con `agent-integrations` (M6). La plantilla de `resume` todavía no tiene `{agent_state.resume_ref}`.
- **Una columna nueva en `wt list`**: el agente y el último uso van en `--json` y en el brief; la tabla no cambia.
- **Sesiones sin worktree o varias sesiones por worktree**: fuera de v1 ([`0003`](../../../docs/decisions/0003-orquestacion-de-sesiones.md) §1).
- **Un índice global** de sesiones: el picker lee los registros de cada repo.

## Milestone

M5, segundo corte (`agents` → **`sessions`** → `launchers` → `profiles` → `doctor` → `aliases-plugins`). Ver la tabla "M5, desglosado en changes" en `docs/design/product.md` §7.

Rama del change: `v1.0/sessions`, desde la rama del milestone `m5/sessions`, y su PR va a `m5/sessions`. El change no publica versión: llega a `main` con `release/v1.0.0` ([`0004`](../../../docs/decisions/0004-rama-de-milestone.md)).

## Diferencias por OS

Ninguna nueva. El agente corre como especifica `agents` (`sh -c` en macOS y Linux, `cmd.exe` en Windows), el salto es el de `wt cd` y el registro se escribe como ya lo hace `branch-state` (temporal más rename, con reintento en Windows mientras un lector tiene el archivo abierto). Las rutas del brief y de `wt.session.v1` van en la forma nativa de cada OS.

## Impact

- **Código**: en `internal/session`, los campos nuevos del registro; en `internal/agent`, la decisión pura de qué agente y qué argv corre `resume`; en `internal/cli`, los comandos `resume` y `session show`, el brief, el orden del picker, el sello de `last_used` en `create` y `cd`, los campos de `wt list --json` y `session.archive` en el archivado; en `internal/config`, la clave `session.archive`. Ver `design.md`.
- **Dependencias nuevas**: ninguna.
- **Contrato público**: dos comandos (`wt resume`, `wt session show`), cuatro flags de `resume` (`--agent`, `--fresh`, `--no-agent`, más `--no-hooks` y `--all-repos` de `wt cd`), una clave (`session.archive`, con `WT_SESSION_ARCHIVE`), tres claves del registro y el documento `wt.session.v1`. Sin exit codes nuevos.
- **CI**: sin jobs nuevos.
- **Documentación**: help de `wt resume`, `wt session`, `wt create`, `wt cd` y `wt config`; `README.md`; `docs/design/product.md` (§4 y §7); `CHANGELOG.md`.
