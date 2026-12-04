# Proposal: profiles

## Why

Con `agents`, `sessions` y `launchers` ya se puede crear un worktree con su agente en otra terminal y con el editor abierto, pero hay que tipearlo entero cada vez: `wt create auth-fix --agent=claude --in warp --editor=code`, y lo mismo al retomar. Y el que trabaja así casi siempre trabaja igual: los bugs con Claude en Warp y VS Code, los spikes con Codex en la terminal de al lado, los repos del trabajo con un `post-create` que levanta Docker. Hoy no hay dónde guardar esa combinación, y las claves `terminal` y `editor` en la raíz están prohibidas desde 0003, porque abrir algo afuera tiene que ser opt-in.

`profiles` le pone nombre a esa combinación: un perfil es una tabla `[profiles.<nombre>]` en la config del usuario que junta agente, terminal, editor y hooks, y se aplica como una capa de config entre la del repo y la del entorno. `wt create auth-fix --profile bugfix` hace lo de arriba; `default_profile = "bugfix"` lo hace sin el flag. El registro guarda el nombre del perfil, así que `wt resume auth-fix` vuelve a abrir lo mismo, y si editás el perfil las sesiones viejas lo heredan. Sin `default_profile` ni `--profile`, `wt` hace exactamente lo de hoy.

## What Changes

**Se agrega**

- **La tabla con nombre `[profiles.<nombre>]`**, en la config del usuario y nunca en `.wt.toml`, con cuatro campos, todos opcionales (un perfil vacío es válido):
  - `agent`: el agente de las sesiones del perfil. Pisa la clave `agent` con la fuente `profile` y, en `wt create`, arranca ese agente sin `--agent`.
  - `terminal`: un launcher que corre un argv. `wt create` y `wt resume` abren la sesión ahí, como con `--in <terminal>`.
  - `editor`: un launcher `command` o `plugin` sin `{argv}`. `wt create` y `wt resume` abren la carpeta ahí, como con `--editor=<editor>`.
  - `hooks`: una tabla de eventos a listas de comandos, como `[hooks]`. Se suman después de los del usuario y del repo, sin aprobación.
- **`default_profile`**: el perfil de las sesiones que no guardaron uno. Su variable es `WT_DEFAULT_PROFILE`; un valor que no nombra un perfil hace fallar la carga de la config con exit 1, como `agent`.
- **`--profile <p>` en `wt create` y `wt resume`**: usa el perfil `<p>` y lo guarda en el registro de la sesión. En `resume` le da o le cambia el perfil a una sesión, igual que `--agent` con el agente.
- **`--no-launch` en `wt create` y `wt resume`**: no abre la terminal ni el editor del perfil; la sesión corre en tu terminal, como sin perfil. Es "el flag para no abrir nada" que pedía el desglose.
- **`--no-agent` en `wt create`**: no arranca el agente del perfil. `resume` y `session run` ya lo tienen.
- **`--profile <p>` en `wt config list` y `wt config get`**: resuelve la config como la vería una sesión del perfil `<p>`, con la fuente `profile` en lo que el perfil pisa.
- **El campo `profile`** en el registro (`session.toml`), en `wt.session.v1` y en `wt.list.v1`, sin cambiar de versión, y la línea `profile` en el brief.
- **Completions** de `--profile` en `create`, `resume`, `config list` y `config get`.
- **Claves de config**: `default_profile`, `profiles.<nombre>.agent`, `.terminal`, `.editor` y `.hooks`. Las de la tabla no tienen variable `WT_*`.

**Se modifica**

- **La capa de perfil en la precedencia**: `defaults → usuario → repo → perfil → WT_* → flags`. `wt config list` muestra `profile` como fuente.
- **El perfil se aplica a todo comando que actúa sobre una sesión**: `wt create` (el de `--profile`, o `default_profile`), y `wt cd`, `wt resume`, `wt session run`, `wt session show`, `wt remove`, `wt merge` y `wt step` (el de la sesión). Para hooks, eso quiere decir que el `post-remove` de un perfil corre al borrar un worktree de ese perfil.
- **El agente de una sesión**: `wt resume` y `wt session run` eligen `--no-agent`, `--agent`, el agente guardado, **el del perfil**, o ninguno, en ese orden. `wt create` guarda el agente solo cuando lo nombraste con `--agent`; el que viene del perfil no se guarda, así que editar el perfil cambia el agente de sus sesiones.
- **`agent` en `wt.session.v1`, `wt.list.v1` y el brief** pasa a ser el agente efectivo de la sesión (el guardado, o el de su perfil), no solo el guardado. M5 no está publicado, así que no rompe nada.
- **`wt resume` sin la shell integration**: alcanza con que la sesión se abra en otra terminal, por `--in` o por la `terminal` de su perfil.
- **`terminal` o `editor` en la raíz de la config**: la advertencia de clave desconocida suma un hint que dice que van dentro de un perfil.
- `docs/design/product.md`: §4 (las filas de `wt create`, `wt resume` y `wt config`), §5 (el ejemplo de `[profiles.bugfix]` con `hooks`) y la fila de `profiles` en "M5, desglosado en changes" (ver "Diferencias con el desglose").

**Se quita**

- Nada. Ningún exit code nuevo. Esquemas JSON: `wt.session.v1` y `wt.list.v1` suman `profile`; `wt.config.list.v1` y `wt.config.get.v1` admiten la fuente `profile`; `wt.create.v1` no cambia.

## Diferencias con el desglose

La fila de `profiles` en `docs/design/product.md` §7 deja abiertas varias cosas y difiere en otras. Las marcadas con **(decidir)** son las que más conviene que mires:

- **(decidir) Un perfil declara solo `agent`, `terminal`, `editor` y `hooks`.** 0003 lo llama "overlay de config", que admitiría también `default_base`, `branch_prefix`, `worktree_path` y compañía. En 1.0 propongo no hacerlo: esas claves solo importan al crear, y el perfil también se aplica en `cd`, `remove` y `merge`, donde no significan nada. Una clave que el perfil no conoce da una advertencia, no un error, así que sumarlas después no rompe ninguna config. La alternativa es aceptar cualquier clave del usuario salvo `repos_root`, `repos_depth` y `default_profile`.
- **(decidir) Solo se fija lo que tipeaste.** `--profile` y `--agent` se guardan en el registro; el perfil que vino de `default_profile` y el agente que vino del perfil, no. Una sesión sin perfil guardado sigue a `default_profile`, también los worktrees de antes de M5, como dice 0003 ("un worktree sin registro es una sesión con el perfil por defecto"). La consecuencia es que cambiar `default_profile` cambia el perfil de todas esas sesiones. Para crear una sesión sin perfil cuando hay `default_profile`, alcanza con un perfil vacío (`[profiles.plain]`) y `--profile plain`, así que no hace falta un `--no-profile`. La alternativa es guardar también el perfil por defecto al crear, y que cada sesión quede con el perfil con el que nació.
- **(decidir) El flag para no abrir nada es `--no-launch`**, en `create` y `resume`: no abre ni la terminal ni el editor del perfil. Con `--in` o `--editor` es un error de uso, porque se contradicen. La alternativa es `--here` (que solo diría "la sesión corre acá" y dejaría al editor afuera) o dos flags, uno por cosa.
- **(decidir) `--editor` sigue pidiendo nombre.** El launcher dejó `--editor` sin valor por defecto "hasta `profiles`"; con perfiles, el editor del perfil ya se abre sin flag, así que un `--editor` pelado no agregaría nada. Sigue siendo el error de uso de hoy. La alternativa es que `--editor` sin nombre abra el editor del perfil.
- **(decidir) El perfil se aplica en todos los comandos que actúan sobre una sesión**, no solo al crear y retomar: sus hooks de `cd`, `remove`, `merge` y `commit` corren donde corren los del usuario. `wt config list` y `get` solo lo aplican con `--profile`, porque fuera de una sesión no hay de dónde sacarlo. La alternativa más chica es que el perfil solo cuente en `create`, `resume` y `session run`, y que sus hooks solo puedan ser de `create` y `cd`.
- **Un perfil con `agent` arranca el agente sin `--agent`.** En la raíz, `agent` solo es el agente por defecto de `--agent`; en un perfil, además es el agente de sus sesiones, porque el desglose pide "elegir agente, terminal y editor con un solo nombre", y una terminal abierta sin agente no cumple eso. `-x`, `--agent=<otro>` y el nuevo `--no-agent` de `create` lo reemplazan.
- **`wt resume --profile <p>`** no estaba en el desglose. Sin él, una sesión de antes de M5 solo puede tener perfil por `default_profile`. Hace con el perfil lo mismo que `--agent` con el agente: lo usa y lo guarda.
- **`-x` y `--cd` en `create` dejan la sesión acá.** Con `--in` son errores de uso; con la terminal de un perfil, en cambio, la terminal no se usa (el editor sí). Así un perfil con `terminal` no te obliga a sumar `--no-launch` para correr un comando.
- **Los hooks del perfil corren al final**: usuario, repo, perfil, en el orden de las capas. No piden aprobación, porque son tuyos.
- **Qué falla y cuándo.** `--profile` con un perfil que no existe es un error de uso (exit 2). `default_profile` con uno que no existe hace fallar la carga, como `agent` (exit 1). Un perfil guardado que ya no existe da una advertencia y la sesión sigue sin perfil, para no trabar un `wt remove`. Un `agent`, `terminal` o `editor` del perfil que no existe falla con exit 1 solo cuando se usa (al crear o retomar); `doctor` los va a reportar sin usarlos, porque un launcher de Windows no existe en macOS y la config se comparte entre máquinas.
- **`--in` y `--editor` no se guardan.** Son de esa corrida; lo que se repite al retomar es el perfil.

El change actualiza esa fila de §7.

## Capabilities

### New Capabilities

- `profiles`: qué es un perfil (campos, validaciones, la config del repo), `default_profile`, cuál es el perfil de una sesión y qué pasa si ya no existe, `--profile`, la capa de perfil (el agente y los hooks) y en qué comandos se aplica, el agente de un perfil, abrir la terminal y el editor del perfil sin flags, `--no-launch`, inspeccionar un perfil con `wt config` y las completions.

### Modified Capabilities

- `config-layers`: "Configuration keys" (`default_profile` y los campos de `profiles.<name>`), "Layer precedence" (la capa de perfil), "Inspecting configuration" (la fuente `profile` y `--profile`) y "Named tables" (`profiles` es la tercera tabla con nombre).
- `hooks`: "Hook configuration" (los comandos del perfil, después de los del repo).
- `create-worktree`: "Arguments and flags" (`--profile`, `--no-agent`, `--no-launch` y sus errores), "State of a new worktree" (el registro guarda `profile` con `--profile`, y `agent` solo con `--agent`) y "Completions" (`--profile`).
- `sessions`: "Sessions" (la clave `profile` del registro), "Resume command line" (`--profile`, `--no-launch`), "Resume target" (la shell integration con la terminal de un perfil), "Agent of a resume" (el agente del perfil), "Brief" (la línea `profile`), "Session document" (`profile` y el agente efectivo) y "Completions of resume and session" (`--profile`).
- `list-worktrees`: "JSON state" (`profile` y el agente efectivo).

## Non-goals

- **Otras claves en un perfil** (`default_base`, `branch_prefix`, `worktree_path`, `create_cd`, `session.archive`): ver "Diferencias con el desglose".
- **Perfiles sugeridos por `.wt.toml`**: 0003 los deja fuera de 1.0. `.wt.toml` no aprende nada en M5.
- **La plantilla de `context.md` de un perfil**: llega con `session-context` (M6).
- **Chequear perfiles en `doctor`** (agentes o launchers que no existen, `default_profile`): son de `doctor`, el próximo change.
- **`{profile}` como variable de plantilla y `WT_PROFILE` en el entorno del agente**: llegan, si hacen falta, con las variables de sesión de M6.
- **Mostrar los hooks del perfil en `wt hook list`**: ese comando es de los hooks del repo, que piden aprobación; los del perfil se ven con `wt config get profiles.<p>.hooks`.
- **Herencia entre perfiles** (`extends = "base"`) y perfiles por repo.

## Milestone

M5, cuarto corte (`agents` → `sessions` → `launchers` → **`profiles`** → `doctor` → `aliases-plugins`). Ver la tabla "M5, desglosado en changes" en `docs/design/product.md` §7.

Rama del change: `v1.0/profiles`, desde la rama del milestone `m5/sessions`, y su PR va a `m5/sessions`. El change no publica versión: llega a `main` con `release/v1.0.0` ([`0004`](../../../docs/decisions/0004-rama-de-milestone.md)).

## Diferencias por OS

Ninguna propia. Las que hay vienen de `launchers`: los presets dependen del OS, así que un perfil con `terminal = "pwsh"` funciona en Windows y en macOS falla con exit 1 al usarlo (no al cargar la config), con un hint que nombra `--no-launch`. Los hooks del perfil corren con el intérprete de siempre (`sh -c` o `cmd.exe`).

## Impact

- **Código**: `internal/profile` nuevo (el perfil como dato, la elección del perfil de una sesión y la decisión pura de qué agente, terminal y editor salen de perfil más flags); en `internal/config`, la capa `SourceProfile`, la tabla `profiles`, el tipo de campo "tabla de hooks" y `default_profile`; en `internal/session`, la clave `profile` del registro; en `internal/cli`, `--profile`, `--no-launch` y `--no-agent`, aplicar el perfil en `create`, `cd`, `resume`, `session`, `remove`, `merge`, `step`, `list` y `config`, y los hooks del perfil en `hookPlanner`. Ver `design.md`.
- **Dependencias nuevas**: ninguna.
- **Contrato público**: tres flags en `create` (`--profile`, `--no-launch`, `--no-agent`), dos en `resume` (`--profile`, `--no-launch`), uno en `config list` y `config get` (`--profile`), cinco claves, la fuente `profile` y el campo `profile` en dos documentos. Sin exit codes nuevos.
- **CI**: sin jobs nuevos. Todo se prueba in-process con launchers y agentes de prueba, como en `launchers`.
- **Documentación**: help de `wt create`, `wt resume`, `wt config` y `wt config list`/`get`; `README.md`; `docs/design/product.md` (§4, §5 y §7); `CHANGELOG.md`.
