# Proposal: doctor

## Why

Con los cuatro changes anteriores de M5, la config de `wt` pasó de unas pocas claves a cuatro tablas que se nombran entre sí: un perfil nombra un agente y dos launchers, un launcher nombra un programa o un plugin, un agente nombra un programa que puede no estar instalado, y la misma config se comparte entre la Mac y la máquina con Windows. Hoy todo eso se descubre recién al usarlo: `wt create auth-fix --profile bugfix` falla con exit 1 porque `warp` no está instalado, porque `pwsh` no existe en macOS o porque `codex` no está en el `PATH`, y `wt resume` falla con el mismo mensaje un día después. Lo que no falla también se esconde: hooks del repo que nadie aprobó y que van a frenar el próximo `wt create` con exit 8, registros de sesión de worktrees que se borraron a mano, o una función `wt` que no está cargada en esta shell.

`doctor` responde de una vez "¿está todo listo para trabajar acá?": `wt doctor` revisa git, la shell integration, la config y todo lo que la config nombra, y sale con 1 si algo está roto. Es lo que pide la definición de "listo" de cada milestone (`wt doctor` no reporta nada roto), así que 1.0 no cierra sin él. Siguiendo el principio de §4 de `product.md`, no chequea nada que no esté configurado: con una config vacía, el diagnóstico es git, la shell y el archivo de config, y nada más.

## What Changes

**Se agrega**

- **`wt doctor`**: un diagnóstico de solo lectura, dentro o fuera de un repo, sin argumentos. Imprime un reporte por secciones, en este orden, y omite la sección que no tiene nada configurado:
  - `git`: que está en el `PATH`, y su versión: menor a 2.36 es un error (`wt` lista los worktrees con `git worktree list --porcelain -z`); menor a 2.38 es una advertencia (sin `merge-tree --write-tree` no se detectan ramas integradas).
  - `shell`: si esta corrida pasó por la función `wt` (`WT_DIRECTIVE_CD_FILE`). Si no, una advertencia con la línea de instalación de la shell.
  - `config`: el archivo del usuario y, dentro de un repo, `.wt.toml`. Una config inválida es un error, y las secciones que dependen de la config se marcan `skipped`. Las advertencias de la config (claves desconocidas, `terminal` en la raíz) pasan a ser chequeos `warning` del reporte, en vez de líneas `wt: warning:`.
  - `repos_root`: cada raíz, si existe y es un directorio.
  - `agents`: los agentes **en uso**: el de `agent`, los que nombran los perfiles, los que el archivo del usuario define o pisa, y los que guardan los registros de sesión del repo actual. Por cada uno, que el programa de `command` (y el de `resume`, si es otro) se encuentra, y su `detect`, si tiene.
  - `launchers`: los launchers **en uso**: los que define el archivo del usuario y los que nombran los perfiles. Un preset de otro OS es una advertencia; un preset de este OS, que su terminal esté instalada; un `command`, que su programa se encuentra; un plugin, que `wt-launch-<x>` está en el `PATH`.
  - `profiles`: cada perfil, si su `agent`, `terminal` y `editor` existen y son del tipo correcto (una terminal en `terminal`, un editor en `editor`).
  - `repository`: dentro de un repo, los hooks de `.wt.toml` sin aprobar, los worktrees que `wt prune` olvidaría, y los registros de sesión huérfanos, ilegibles, o que nombran un perfil o un agente que ya no existe.
- **Cada chequeo** tiene un estado (`ok`, `warning`, `error` o `skipped`), un sujeto, un mensaje y, si hace falta, `hint:`s con el comando que lo arregla (`wt hook approve`, `wt prune`, la línea de la shell, la clave de la config).
- **Exit code**: 1 si hay al menos un `error`; 0 si solo hay `ok`, `warning` y `skipped`. Ningún exit code nuevo.
- **`wt doctor --json`**: el documento `wt.doctor.v1`, con `errors`, `warnings` y `checks` (`section`, `subject`, `status`, `message`, `hints`).
- **El campo `detect` en `[agents.<nombre>]`**: un argv opcional que `doctor` corre para saber si el agente anda en esta máquina, con un límite de 10 segundos. Exit 0 es `ok`, y la primera línea de su salida es el mensaje (la versión, típicamente). Sin `detect`, `doctor` solo busca el programa. Los cinco presets traen `detect = ["<agente>", "--version"]`. Es lo que en v0.9 era el chequeo de Node para Copilot, ahora como dato: si `copilot --version` falla porque Node es viejo, `doctor` lo dice sin saber qué es Node.
- **Clave de config**: `agents.<nombre>.detect`, sin variable `WT_*` y fuera de `.wt.toml`.

**Se modifica**

- **`cli-contract`**: `wt doctor` es una excepción a "un comando que falla no escribe en stdout", como ya lo es `wt each`: con algún `error`, el reporte (o el documento `wt.doctor.v1` con `--json`) va igual a stdout, y el exit code es 1. Sin `--json`, la última línea de stderr es `wt: <n> error(s) found`; con `--json`, stderr queda vacío.
- **`agents`**: el campo `detect` en "Agent definitions" y en la tabla de "Presets".
- **`config-layers`**: la fila de `agents.<name>.detect` en "Configuration keys".
- `docs/design/product.md`: §4 (la fila de `wt doctor`), §5 (`detect` en el ejemplo de `[agents.claude]`), §6 (la capability `doctor`, que falta en la tabla) y la fila de `doctor` en "M5, desglosado en changes" (ver "Diferencias con el desglose").

**Se quita**

- Nada. Esquemas JSON: `wt.doctor.v1` es nuevo; ningún otro cambia.

## Diferencias con el desglose

La fila de `doctor` en `docs/design/product.md` §7 enumera qué chequear pero no cómo. Las marcadas con **(decidir)** son las que más conviene que mires:

- **(decidir) "Configurado" quiere decir "en uso".** Los presets de agentes y de launchers existen sin config, así que chequearlos todos violaría "no chequea nada que no esté configurado": un `wt doctor` recién instalado reportaría cuatro agentes faltantes y Warp sin instalar. Propongo chequear solo lo que se usa: el agente de `agent`, los de los perfiles, los que el archivo del usuario define o pisa y los que guardan las sesiones del repo actual; y los launchers del archivo del usuario y los de los perfiles. La alternativa es chequear todo lo definido y reportar lo que falta como `skipped` en vez de `error`.
- **(decidir) Qué es error y qué es advertencia.** Error es lo que va a hacer fallar un comando que el usuario ya pidió en la config: git que falta o es viejo, una config inválida, el programa de un agente o de un launcher en uso que no se encuentra, un `detect` que falla, un perfil que nombra algo que no existe, y la terminal o el editor del perfil de `default_profile` que no existen en este OS. Advertencia es lo que avisa pero no rompe, o que es tuyo decidir: la shell integration no activa en esta corrida (podés estar corriendo `git wt doctor` a propósito), una raíz de `repos_root` que no existe (hoy ya es una advertencia), un preset de otro OS en una config compartida, hooks del repo sin aprobar (frenan con exit 8, pero aprobarlos es una decisión de seguridad), y los registros huérfanos o ilegibles. La alternativa más estricta es que la shell integration y los hooks sin aprobar también sean errores.
- **(decidir) `detect` con presets.** Los cinco presets traen `detect = ["<agente>", "--version"]`, así un agente en uso muestra su versión y un agente que no arranca (Node viejo, instalación rota) es un error sin que el usuario escriba nada. `detect` es un argv sin plantillas (corre fuera de cualquier worktree), con el `env` del agente, la entrada vacía y 10 segundos de límite; los de distintos agentes corren en paralelo. La alternativa es que los presets no traigan `detect` y que `doctor` solo busque el programa, salvo que el usuario lo declare.
- **(decidir) Con un error, `--json` igual imprime el documento y sale con 1.** El contrato de hoy dice que un comando que falla deja stdout vacío y escribe `wt.error.v1`, pero el diagnóstico es justamente el documento. Se suma una excepción a `cli-contract`, como la de `wt each`. La alternativa es que `doctor --json` salga siempre con 0 y el resultado esté solo en `errors`, lo que rompe "sale con 1 si algo está roto" para scripts y CI.
- **(decidir) Solo el repo actual.** La sección `repository` mira el repo del directorio de trabajo (o de `-C`), no cada repo de `repos_root`: recorrerlos todos es un `git worktree list` por repo, y lo que se arregla (`wt hook approve`, `wt prune`) también es del repo actual. Sin `--all-repos` en 1.0; se puede sumar después sin romper nada.
- **La terminal de un preset**, chequeada por el mismo camino por el que `wt` la abre: Warp en macOS es `Warp.app` en `/Applications` o `~/Applications`, y en Windows el esquema `warp://` registrado; `pwsh` en Windows es `pwsh` en el `PATH`; Terminal.app en macOS siempre está.
- **Un programa que es una plantilla** (`command = ["{repo_path}/bin/agent"]`) no se puede buscar sin un worktree: el chequeo queda `skipped` con el motivo.
- **Las advertencias de la config no se imprimen dos veces**: dentro de `doctor` son chequeos del reporte, no líneas `wt: warning:` en stderr.
- **`--dry-run` no cambia nada**: `doctor` nunca escribe, y corre los `detect` igual, porque son parte de la lectura.

El change actualiza esa fila de §7.

## Capabilities

### New Capabilities

- `doctor`: la línea de comandos de `wt doctor`, el formato del reporte y de `wt.doctor.v1`, el exit code, y los chequeos de cada sección (git, shell, config, raíces, agentes y `detect`, launchers, perfiles y el repo actual), con qué cuenta como "en uso" y qué es error o advertencia.

### Modified Capabilities

- `agents`: "Agent definitions" (el campo `detect`) y "Presets" (el `detect` de cada preset).
- `config-layers`: "Configuration keys" (`agents.<name>.detect`).
- `cli-contract`: "Human-readable error format" y "Machine-readable output" (la excepción de `wt doctor`).

## Non-goals

- **Arreglar lo que encuentra** (`wt doctor --fix`): cada problema trae el `hint:` con el comando que lo arregla, y esos comandos ya existen.
- **Chequear todos los repos de `repos_root`** (`--all-repos`): ver "Diferencias con el desglose".
- **Chequear los comandos de los hooks**: son líneas de shell, no un programa que se pueda buscar sin correrlas.
- **Aliases y subcomandos `wt-<x>`**: los suma `aliases-plugins`, el próximo change, como una sección más.
- **Chequear que la línea de instalación esté en el archivo de la shell** (`~/.zshrc`, `$PROFILE`): `doctor` solo sabe si esta corrida pasó por la función. Leer archivos de la shell depende de cómo cada usuario arma su configuración.
- **Una versión mínima de cada agente**: `detect` dice si anda, no si es lo bastante nuevo; quien necesite más puede apuntar `detect` a su propio script.
- **Red**: `doctor` no hace fetch ni consulta nada remoto.

## Milestone

M5, quinto corte (`agents` → `sessions` → `launchers` → `profiles` → **`doctor`** → `aliases-plugins`). Ver la tabla "M5, desglosado en changes" en `docs/design/product.md` §7.

Rama del change: `v1.0/doctor`, desde la rama del milestone `m5/sessions`, y su PR va a `m5/sessions`. El change no publica versión: llega a `main` con `release/v1.0.0` ([`0004`](../../../docs/decisions/0004-rama-de-milestone.md)).

## Diferencias por OS

- **Presets**: `warp` se chequea con `Warp.app` en macOS y con el esquema `warp://` registrado en Windows; `pwsh` (solo Windows) con `pwsh` en el `PATH`; `terminal` (solo macOS) no necesita chequeo. Un preset de otro OS es una advertencia en los tres.
- **Buscar un programa** usa `PATHEXT` en Windows, como ya lo hacen los launchers.
- **La línea de instalación del hint de `shell`**: la de la shell de `$SHELL` en macOS y Linux, y la de `pwsh` en Windows.
- **Un `detect` que no termina** se corta a los 10 segundos con el mecanismo de cada OS (señal en unix, `TerminateProcess` en Windows).

## Impact

- **Código**: `internal/doctor` nuevo (los chequeos como decisiones puras sobre datos ya leídos, y el reporte); en `internal/agent`, el campo `Detect` y el `detect` de los presets; en `internal/config`, la clave `agents.<name>.detect` y una forma de cargar la config que devuelva el error en vez de cortar; en `internal/launch`, saber si la terminal de un preset está instalada; en `internal/cli`, el comando `doctor`, que lee (git, archivos, registros, `PATH`) y corre los `detect`. Ver `design.md`.
- **Dependencias nuevas**: ninguna (`golang.org/x/sys/windows/registry` ya es parte de `golang.org/x/sys`).
- **Contrato público**: un comando nuevo, un documento JSON nuevo (`wt.doctor.v1`), una clave nueva (`agents.<name>.detect`) y una excepción en `cli-contract`. Sin exit codes nuevos.
- **CI**: sin jobs nuevos. Todo se prueba in-process con repos reales, un `PATH` armado por el test y agentes de prueba.
- **Documentación**: help de `wt doctor` y de `wt config` (`detect`); `README.md`; `docs/design/product.md` (§4, §5, §6 y §7); `CHANGELOG.md`.
