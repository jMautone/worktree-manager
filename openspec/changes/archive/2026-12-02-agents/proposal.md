# Proposal: agents

## Why

Hoy un agente se arranca en un worktree nuevo con `wt create feat -x claude`: un comando crudo, escrito a mano cada vez, con las comillas de cada shell (en PowerShell, `-x 'claude "fix it"'`). `wt` no sabe que eso es un agente, ni cuál, ni cómo se retoma su conversación al día siguiente. Para retomar una sesión (`sessions`), abrirla en otra terminal (`launchers`) o elegir el agente de un perfil (`profiles`), `wt` necesita que el agente sea un dato con nombre: qué comando lo arranca, cuál lo retoma y con qué entorno. Sin eso, cada uno de esos changes inventaría su propia forma de nombrarlo.

Es el primer corte de M5 y el único que no depende de nada del milestone. También es donde la config aprende un tipo de clave nuevo, la tabla con nombre (`[agents.<nombre>]`), que después usan `launchers` (`[launchers.<nombre>]`) y `profiles` (`[profiles.<nombre>]`).

## What Changes

**Se agrega**

- **Agentes como datos**: la tabla `[agents.<nombre>]` en la config del usuario, con:
  - `command`: el argv que arranca el agente, como lista de strings (`["claude"]`). Obligatorio.
  - `resume`: el argv que retoma su última conversación (`["claude", "--continue"]`). Opcional; lo usa `wt resume` en `sessions`. Sin él, retomar es arrancar de nuevo.
  - `env`: una tabla de variables de entorno que se suman a las del agente (`{ EDITOR = "code --wait" }`), con sus valores tal cual se escriben. Opcional.

  Cada elemento de `command` y `resume` es una plantilla con las variables de los hooks de `create` (`{repo}`, `{name}`, `{branch}`, `{path}`, …). El nombre de un agente son minúsculas, dígitos y `-`, y empieza con una letra.
- **Presets embebidos** para `claude`, `codex`, `gemini`, `opencode` y `copilot`, los cinco agentes de `wt agent install` (M6). Un preset es un valor por defecto: `[agents.claude]` en la config del usuario pisa solo los campos que declara. Los argv exactos de cada preset se verifican contra la documentación de cada agente al implementar.
- **La clave `agent`**: el nombre del agente por defecto, `""` por defecto (ninguno). Tiene que nombrar un agente definido.
- **`wt create <name> --agent[=<nombre>]`** (`-a`): después de crear el worktree, del `post-create` y de la directiva, corre el `command` del agente en el worktree nuevo, en foreground, en tu terminal, y `wt` sale con su exit code, exactamente como `-x`. `--agent` sin nombre usa la clave `agent`. Con `--dry-run`, imprime `would run <línea>`.
- **Errores de uso (exit 2)**, antes de crear nada: `--agent` junto con `-x` o con `--json`; `--agent` sin nombre y sin `agent` configurado; un nombre que no es un agente definido (con la lista de los que hay); y `wt create feat --agent codex`, que es un segundo argumento posicional, con la pista `--agent=codex`.
- **Completions**: los nombres de los agentes definidos para el valor de `--agent`.
- **`wt config get|list`** muestran `agent` y cada `agents.<nombre>.command|resume|env`, presets incluidos con fuente `default`. `wt config get` de una tabla de entorno imprime `CLAVE=valor` por línea.

**Se modifica**

- `config-layers`: la tabla de claves suma `agent` y las claves de una tabla con nombre (`agents.<nombre>.<campo>`), sin variable `WT_*`, y la nueva forma de valor "tabla de strings" (`env`).
- `create-worktree`: los flags, los errores de uso, el `--dry-run` y las completions de `wt create` suman `--agent`.
- `docs/design/product.md`: §4 (la fila de `wt create`), §5 (el ejemplo de `[agents.claude]`) y la fila de `agents` en "M5, desglosado en changes" (ver "Diferencias con el desglose").

**Se quita**

- Nada. `-x <cmd>` sigue exactamente igual. Ningún exit code nuevo y ningún esquema JSON nuevo.

## Diferencias con el desglose

La fila de `agents` en `docs/design/product.md` §7 y [`0003`](../../../docs/decisions/0003-orquestacion-de-sesiones.md) §3 piden dos cosas que este change no hace:

- **`-x` sin argumento no corre el agente por defecto.** `-x` toma su comando como valor; hacerlo opcional obligaría a escribir `-x=claude`, y `wt create feat -x claude` (lo que la gente usa hoy) dejaría de funcionar. Lo cubre `-a`.
- **`detect` llega con `doctor`**, que es el único que lo lee. Hasta entonces, una clave `detect` en `[agents.<nombre>]` es una clave desconocida (warning), como `prompt` y `context`, que llegan con `session-context` (M6).

El change actualiza esa fila de §7.

## Capabilities

### New Capabilities

- `agents`: qué es un agente (`[agents.<nombre>]`, sus campos y su nombre), los presets y cómo se pisan, la clave `agent`, cómo se elige un agente desde un flag, y cómo corre (argv, plantillas, entorno, intérprete, exit code), para que `create` hoy y `resume`, `session run` y `launchers` después lo usen igual.

### Modified Capabilities

- `config-layers`: "Configuration keys" (las claves nuevas), y un requirement nuevo para las tablas con nombre y los valores "tabla de strings".
- `create-worktree`: "Arguments and flags", "Dry run" y "Completions" suman `--agent`, y un requirement nuevo, "Running an agent".

## Non-goals

- **Registrar qué agente usa un worktree**, retomarlo (`wt resume`) o mostrarlo en `wt list`: es `sessions`, el change que sigue.
- **Abrir el agente en otra terminal** (`--in`): es `launchers`.
- **`prompt` y `context`** (pasarle al agente un prompt inicial o la memoria de la sesión): llegan con `session-context` (M6).
- **Saber si un agente está instalado** (`detect`): llega con `doctor`.
- **Instalar integraciones** (`wt agent install`) o detectar si un agente trabaja o espera: es `agent-integrations` (M6).
- **Agentes en `.wt.toml`**: `agent` y `agents` quedan fuera de la lista blanca ([`0003`](../../../docs/decisions/0003-orquestacion-de-sesiones.md) §5). Un repo que los declara recibe el warning de siempre.
- **Variables `WT_*` para un agente**: una tabla con nombre se escribe en un archivo. `agent` sí tiene `WT_AGENT`, como cualquier clave simple.
- **Un comando `wt agent list`**: `wt config list` ya muestra los agentes.

## Milestone

M5, primer corte (**`agents`** → `sessions` → `launchers` → `profiles` → `doctor` → `aliases-plugins`). Ver la tabla "M5, desglosado en changes" en `docs/design/product.md` §7.

Rama del change: `v1.0/agents`, desde la rama del milestone `m5/sessions`, y su PR va a `m5/sessions`. El change no publica versión: llega a `main` con `release/v1.0.0` ([`0004`](../../../docs/decisions/0004-rama-de-milestone.md)).

## Diferencias por OS

El comportamiento visible es el mismo en los tres OS: el agente corre en el worktree, en foreground, y `wt` sale con su exit code. Lo que difiere es cómo se arma la línea, que es la de `-x`: en macOS y Linux, `sh -c` con cada palabra del argv entre comillas simples; en Windows, una línea de `cmd.exe` con las comillas del runtime de C y los operadores de `cmd.exe` escapados. Pasar por `cmd.exe` en Windows es lo que hace que los agentes instalados con npm (`claude.cmd`, `codex.cmd`) arranquen por su nombre, como desde la terminal. En Windows, los nombres de las variables de `env` no distinguen mayúsculas, como las del sistema.

## Impact

- **Código**: un paquete nuevo `internal/agent` (los agentes como datos, los presets, la elección y el argv); en `internal/config`, el tipo de clave nuevo para tablas con nombre y el valor "tabla de strings"; en `internal/process`, una línea que cita cada palabra aunque sea una sola; y `--agent` en `internal/cli/create.go` y `configcmd.go`. Ver `design.md`.
- **Dependencias nuevas**: ninguna.
- **Contrato público**: una clave simple (`agent`, con `WT_AGENT`), una tabla con nombre (`agents.<nombre>` con `command`, `resume` y `env`) y un flag (`--agent`, `-a`). Sin exit codes ni esquemas JSON nuevos: `wt.config.list.v1` y `wt.config.get.v1` suman entradas, y `env` es un objeto en su `value`.
- **CI**: sin jobs nuevos.
- **Documentación**: help de `wt create` y `wt config`, `README.md`, `docs/design/product.md` (§4, §5 y §7) y `CHANGELOG.md`.
