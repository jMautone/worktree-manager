# Proposal: launchers

## Why

Con `sessions`, retomar un worktree con su agente ya es un comando, pero siempre en la terminal donde lo tipeás. El flujo de todos los días tiene más de una sesión a la vez: creás `auth-fix` con Claude y querés que arranque en una pestaña nueva de Warp mientras tu terminal sigue en lo que estabas; a la tarde retomás `api:feat` en otra ventana; y casi siempre querés el worktree abierto en el editor. Hoy eso es abrir la terminal a mano, `wt cd`, arrancar el agente, y aparte `code .`. v0.9 lo hacía con un `open` hardcodeado a Warp, que 0003 descartó: abrir algo afuera es opt-in y la herramienta es un dato.

`launchers` suma eso sin romper "terminal-first": un launcher es un dato de config que sabe abrir una terminal (o un editor) en un directorio y, si es una terminal, correr un argv. Ese argv siempre es `git-wt … session run`, que vuelve a entrar por `wt` y arranca el agente en foreground ahí. Nada se abre sin `--in` o `--editor`.

## What Changes

**Se agrega**

- **La tabla con nombre `[launchers.<nombre>]`**, en la config del usuario y nunca en `.wt.toml`, con tres formas excluyentes (cada entrada usa exactamente una):
  - `preset = "<p>"`: una terminal que `wt` sabe abrir. Presets de 1.0: `terminal` (macOS, Terminal.app), `warp` (macOS y Windows) y `pwsh` (Windows, una ventana de consola nueva).
  - `command = [...]`: una plantilla argv con las variables de los hooks de `cd`, más `{title}` (`<repo>:<name>`) y `{argv}`, que tiene que ser un elemento entero y se reemplaza por los argumentos del argv. Con `{argv}` es una terminal; sin `{argv}`, un editor, que abre la carpeta y no corre nada (`command = ["code", "{path}"]`).
  - `plugin = "<x>"`: un ejecutable `wt-launch-<x>` en el `PATH`, que recibe el documento `wt.launch.v1` por stdin (`launcher`, `path`, `title`, `argv`, `env`, `session`) y dice con su exit code si abrió.
- **Entradas por defecto**: `terminal` y `warp` en macOS, `warp` y `pwsh` en Windows, como `{ preset = "<mismo nombre>" }`, igual que los presets de `agents`. En Linux no hay ninguna.
- **`--in <launcher>` en `wt create` y `wt resume`**: hace todo lo de siempre menos mover tu shell y correr el agente en tu terminal; en su lugar abre el launcher, que corre la sesión en la terminal nueva. Tu terminal queda donde estaba. `wt resume --in` no necesita la shell integration.
- **`--editor=<launcher>` en `wt create` y `wt resume`**: además de lo de siempre, abre la carpeta del worktree con un launcher `command` o `plugin`. Va con `=` porque el valor va a ser opcional cuando `profiles` dé un editor por defecto; hasta entonces `--editor` sin valor es un error de uso con un hint.
- **`wt session run <target> [--agent=<a>] [--fresh] [--no-agent]`**: lo que corre la terminal nueva. Imprime el brief, corre el agente en foreground (su `resume`, o su `command` con `--fresh`) y, cuando termina, abre tu shell en el worktree para que la ventana no se cierre. No corre hooks, no mueve ninguna shell y no escribe el registro. El argv que reciben los launchers es `<ruta absoluta de git-wt> -C <worktree> session run @ …`, así que no depende de `repos_root`, no es ambiguo y nunca choca con el `wt.exe` de Windows Terminal.
- **Completions** de `--in` (los launchers que corren un argv) y de `--editor` (los `command` y `plugin`), y de `wt session run`.
- **Claves de config**: `launchers.<nombre>.preset`, `launchers.<nombre>.command` y `launchers.<nombre>.plugin`, sin variable `WT_*`.

**Se modifica**

- `wt create`: `--in` y `--editor`; `--in` con `--cd`, `-x` o un launcher sin `{argv}` es un error de uso. `--dry-run` suma la línea `would launch <title> in <launcher>`.
- `wt resume`: `--in` y `--editor`, con las mismas reglas; con `--in` imprime `launched <title> in <launcher>` en vez del brief (el brief lo imprime la terminal nueva), y `--dry-run` suma la misma línea que `create`.
- `config-layers`: "Configuration keys" (las tres claves) y "Named tables" (`launchers` es la segunda tabla con nombre).
- `docs/design/product.md`: §4 (las filas de `wt create`, `wt resume` y `wt session run`, sin `--detach`) y la fila de `launchers` en "M5, desglosado en changes" (ver "Diferencias con el desglose").

**Se quita**

- `--detach`, que la fila de `wt create` en `product.md` §4 reservaba y nunca se implementó: lo reemplaza `--in`. Ningún exit code nuevo. Esquemas JSON: `wt.launch.v1` es nuevo; `wt.create.v1` y `wt.session.v1` no cambian.

## Diferencias con el desglose

La fila de `launchers` en `docs/design/product.md` §7 difiere de este change en estos puntos. Los marcados con **(decidir)** son los que más conviene que mires:

- **Los presets ya son entradas, como los de `agents`.** `--in warp` anda sin config; `preset = "warp"` sirve para darle otro nombre. El ejemplo `[launchers.warp] preset = "warp"` de §5 sigue siendo válido, pero sobra. Como las tres formas son excluyentes, si el usuario pone `command` o `plugin` en la tabla de un preset, la entrada es la del usuario entera (en `agents` se pisa campo por campo).
- **El argv es `<git-wt> -C <worktree> session run @`, no `wt session run <name>`.** Con el nombre, la terminal nueva tendría que volver a resolverlo: dependería de `repos_root` (un repo fuera de las raíces no se encontraría) y podría ser ambiguo. Con la ruta absoluta del binario tampoco depende del `PATH` de la terminal nueva ni de la función `wt`.
- **`wt session run` suma `--agent=<a>`, `--fresh` y `--no-agent`.** `create --in --agent` necesita el `command` del agente, no su `resume`, y pasar el agente explícito hace que no dependa de que el registro se haya podido escribir.
- **(decidir) `wt session run` siempre abre tu shell al final**, también después de un error (así la ventana no se cierra antes de que lo leas), y solo si stdin y stdout son una terminal. En macOS el preset reemplaza su shell con `exec`, y `pwsh` arranca `session run` sin shell en el medio, así que hay una sola; en Warp de Windows queda una shell adentro de otra (salís dos veces), porque PowerShell no tiene `exec`. La alternativa es que cada launcher declare si deja su propia shell, que es un campo más.
- **(decidir) `--editor` lleva `=` y no tiene valor por defecto hasta `profiles`.** La alternativa es usar `$VISUAL`, pero suele ser un editor de terminal (`vim`, `code --wait`) y sería una fuente de config fuera de las capas.
- **(decidir) Los plugins se declaran: `[launchers.x] plugin = "x"`.** No se descubre un `wt-launch-x` del `PATH` solo por existir. Es una línea más, pero `--in` y el futuro `launch_session` de MCP solo aceptan nombres de la config del usuario, y `doctor` sabe qué chequear.
- **Sin presets de editor.** `command = ["code", "{path}"]` es una línea, y un preset fijaría flags que cada uno cambia.
- **El preset `terminal` no usa AppleScript**: escribe un `.command` temporal y lo abre con `open -a Terminal`, que no pide el permiso de Automatización de macOS. Warp usa una launch configuration en YAML y su URI `warp://launch/…`. Los comandos exactos se verifican al implementar, como dice 0003.
- **Un launcher `command` arranca desacoplado y `wt` no lo espera** (una terminal como `kitty` no vuelve hasta que cerrás la ventana). Antes de crear nada, `wt` chequea que el programa esté en el `PATH`; lo que el programa escriba va a `<git-common-dir>/wt/logs/<name>/launch.log`. Los presets y los plugins sí se esperan, porque vuelven enseguida y su exit code dice si abrió.
- **`--editor` solo en `create` y `resume`**, no en `wt cd`.

El change actualiza esa fila de §7.

## Capabilities

### New Capabilities

- `launchers`: qué es un launcher (las tres formas y sus validaciones), los presets por OS, cómo se elige uno para `--in` o `--editor`, cómo se lanza cada forma (plantilla, `{argv}`, desacople, logs), el protocolo `wt.launch.v1` de los plugins, los errores antes de hacer nada y los fallos al lanzar.

### Modified Capabilities

- `sessions`: "Resume command line" (`--in`, `--editor`), "Resuming a session" (qué cambia con `--in` y `--editor`), "Dry run of resume" y "Completions of resume and session"; y `wt session run`, nuevo.
- `create-worktree`: "Arguments and flags" (`--in`, `--editor` y sus errores), "Dry run" y "Completions"; y "Launching the worktree", nuevo.
- `config-layers`: "Configuration keys" (`launchers.<name>.preset`, `.command`, `.plugin`) y "Named tables" (`launchers`).

## Non-goals

- **Perfiles**: `terminal` y `editor` dentro de un perfil, abrir sin flags, `default_profile` y el editor por defecto de `--editor` son de `profiles`.
- **Más presets** (iTerm2, Windows Terminal como host propio, WezTerm, tmux, kitty): son un PR de datos o un plugin.
- **Chequeos de launchers en `doctor`** (programas, plugins, presets de otro OS): son de `doctor`.
- **Variables de sesión en la terminal nueva** (`WT_SESSION`, `WT_CONTEXT_FILE`) y en el `env` de `wt.launch.v1`: llegan con `session-context` (M6). En 1.0, `env` va vacío.
- **`launch_session` de MCP**: es de `mcp-server` (M6), sobre este mismo mecanismo.
- **Elegir la shell que abre `wt session run`**: usa `$SHELL` o `pwsh`.
- **Cerrar la terminal o el editor** al hacer `wt remove`: `wt` no rastrea lo que abrió.

## Milestone

M5, tercer corte (`agents` → `sessions` → **`launchers`** → `profiles` → `doctor` → `aliases-plugins`). Ver la tabla "M5, desglosado en changes" en `docs/design/product.md` §7.

Rama del change: `v1.0/launchers`, desde la rama del milestone `m5/sessions`, y su PR va a `m5/sessions`. El change no publica versión: llega a `main` con `release/v1.0.0` ([`0004`](../../../docs/decisions/0004-rama-de-milestone.md)).

## Diferencias por OS

Sí, explícitas:

- **Presets**: `terminal` solo en macOS, `pwsh` solo en Windows, `warp` en macOS y Windows; Linux no tiene. Una entrada del usuario con un preset de otro OS no rompe la carga de la config (la misma config se comparte entre máquinas): falla con exit 1 al usarla.
- **Cómo abre cada preset**: macOS usa `open` (un `.command` para Terminal.app, una URI para Warp); Windows abre una consola nueva para `pwsh` y la URI de Warp con el manejador de protocolos del sistema.
- **La shell al final de `wt session run`**: `$SHELL` como login shell en macOS y Linux (`/bin/sh` si no está), `pwsh -NoLogo` en Windows.
- **Launchers `command` y plugins**: corren con el intérprete de los agentes (`sh -c` en macOS y Linux, `cmd.exe` en Windows), así que un `code.cmd` o un `wt-launch-x.cmd` arrancan por su nombre en Windows.

## Impact

- **Código**: `internal/launch` nuevo (entradas, validación, la decisión pura de qué se lanza y con qué argv, los presets por OS y el documento `wt.launch.v1`); en `internal/config`, la tabla `launchers`; en `internal/cli`, `--in`/`--editor` en `create` y `resume`, `wt session run` y las completions; en `internal/process`, arrancar una línea desacoplada y correr un argv sin intérprete (la shell del final). Ver `design.md`.
- **Dependencias nuevas**: ninguna.
- **Contrato público**: un comando (`wt session run`), dos flags en `create` y `resume` (`--in`, `--editor`), tres claves por launcher, tres presets y el documento `wt.launch.v1`. Sin exit codes nuevos.
- **CI**: sin jobs nuevos. Abrir una terminal de verdad no se prueba en CI: los presets se prueban como plan (qué archivo escriben y qué corren) y con verificación manual **[macOS]** y **[Windows]**.
- **Documentación**: help de `wt create`, `wt resume`, `wt session run` y `wt config`; `README.md`; `docs/design/product.md` (§4 y §7); `CHANGELOG.md`.
