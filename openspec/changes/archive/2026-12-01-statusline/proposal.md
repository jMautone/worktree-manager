# Proposal: statusline

## Why

`wt list` dice en qué estado está cada worktree, pero hay que correrlo. Lo que se mira todo el tiempo es el worktree donde uno está parado: si está sucio, cuántos commits lleva sobre la base, si el upstream se fue, qué marcador tiene. Ese dato tiene que estar a la vista sin tipear nada, en el prompt de la shell o en la statusline de Claude Code, que corren un comando en cada prompt o en cada turno. Hoy la única opción es armar eso a mano con varios `git` y no se ve el marcador de `wt mark`.

Un comando que corre en cada prompt tiene dos exigencias que `wt list` no tiene: no puede tardar (un `git status` lento no puede trabar la shell) y no puede ensuciar (fuera de un repo, o con un registro roto, no puede imprimir errores en cada prompt). Es el quinto y último corte de M4.

## What Changes

**Se agrega**

- **`wt statusline`**: imprime una sola línea con el estado del worktree que contiene el directorio de trabajo y sale con 0. Sin `--format`, la línea es, separado por un espacio y omitiendo lo vacío:
  - la rama, como la columna `BRANCH` de `wt list` (`(detached)`, `(bare)`);
  - el marcador de `wt mark`;
  - los cambios sin commitear, como `CHANGES` (`+1 ~2 ?3`);
  - la comparación con la base, como `BASE` (`↑3 ↓1`), salvo cuando es `=`;
  - la comparación con el upstream, como `UPSTREAM` (`⇡1`, `gone`), salvo cuando es `=`;
  - el estado, como `STATE` (`locked,rebasing`).

  Por ejemplo: `feat 🤖 refactor +1 ~2 ↑3 ↓1 ⇡1`.
- **`--format <template>`**: la línea como plantilla, con la sintaxis y los filtros de `path-templates` y estas variables: `{repo}`, `{name}`, `{branch}`, `{head}`, `{path}`, `{marker}`, `{var.<key>}`, `{changes}`, `{base}`, `{base_counts}`, `{upstream}`, `{upstream_counts}`, `{age}`, `{state}` y `{subject}`. Después de dibujarla, los espacios repetidos quedan en uno y se recortan los de los extremos, para que una variable vacía no deje huecos. Una plantilla inválida es un error de uso (exit 2).
- **`--timeout <duration>`** (por defecto `500ms`): el presupuesto de tiempo. Las lecturas de git corren en paralelo; lo que no terminó a tiempo se corta, queda fuera de la línea y la línea termina con ` …`, para que un worktree que no se leyó no parezca limpio.
- **`wt statusline --json`**: el esquema `wt.statusline.v1`, con `line` (la línea dibujada), `complete` (si todo se leyó a tiempo) y `worktree` (el elemento de `wt.list.v1` del worktree, con `null` en lo que no se leyó).
- **Silencioso por diseño**: fuera de un repositorio, o en un directorio que no es de ningún worktree, imprime una línea vacía y sale con 0. Nunca escribe warnings (base que no resuelve, registro ilegible, una lectura de git que falla): lo que no se pudo leer queda afuera. Nunca escribe color.
- La sección del `README.md` para el prompt de zsh, bash, fish y PowerShell, y para la statusline de Claude Code, siempre con `git-wt statusline` (no hace falta la función de shell).

**Se modifica**

- `docs/design/product.md` §4: la fila de `wt statusline` con `--timeout`.

**Se quita**

- Nada. Ninguna clave de config nueva y ningún exit code nuevo. Un esquema JSON nuevo, `wt.statusline.v1`.

## Capabilities

### New Capabilities

- `statusline`: el comando `wt statusline`: qué worktree describe, la línea por defecto, las variables de `--format` y cómo se limpia la línea, el presupuesto de tiempo y qué pasa cuando se agota, la salida fuera de un repositorio, la ausencia de warnings y de color, y `wt.statusline.v1`.

### Modified Capabilities

- Ninguna. El estado que muestra es el que ya especifica `list-worktrees` y el marcador el de `branch-state`; la spec nueva los referencia sin cambiarlos.

## Non-goals

- **Leer el JSON que Claude Code manda por stdin** (modelo, costo, `workspace.current_dir`): `wt statusline` no lee stdin y usa el directorio en el que lo corren. Que `wt agent install claude` configure la statusline y aproveche ese JSON es de `agent-integrations` (M6).
- **Color**: en un prompt el color necesita escapes propios de cada shell (`%{…%}` en zsh, `\[…\]` en bash) para no romper el ancho de la línea, y en `$(…)` stdout nunca es una terminal. Se puede sumar más adelante con un flag.
- **Una clave de config para el formato** (`statusline_format`): el comando ya vive en la config del prompt o en `settings.json` de Claude Code, donde un flag alcanza.
- **Caché entre invocaciones**, un daemon o un proceso en background que precalcule el estado: contradice "sin daemon" ([`0003`](../../../docs/decisions/0003-orquestacion-de-sesiones.md)). El presupuesto de tiempo es la respuesta a un repo lento.
- **Condicionales en la plantilla** (`{?changes}…`): la limpieza de espacios cubre el caso común; si hace falta más, se diseña con las columnas de `list`.
- **Instalar el prompt**: `wt shell init` no toca `PS1`, `prompt` ni `fish_prompt`; el `README` muestra cómo hacerlo.
- **Un worktree que no es el actual** (`wt statusline <name>`): para eso está `wt list`.

## Milestone

M4, quinto y último corte (`merge-steps` → `list-worktrees` → `branch-state` → `picker` → **`statusline`**). Ver la tabla "M4, desglosado en changes" en `docs/design/product.md` §7. Con este change M4 queda completo y se puede cortar `release/v0.4.0`.

Rama del change: `v0.4/statusline`, desde la rama del milestone `m4/session-state`, y su PR va a `m4/session-state`. El change no publica versión: llega a `main` con `release/v0.4.0` ([`0004`](../../../docs/decisions/0004-rama-de-milestone.md)).

## Diferencias por OS

Ninguna en la salida: la misma línea y los mismos exit codes en macOS, Windows y Linux. Lo que difiere es interno: cortar las lecturas de git cuando se agota el tiempo mata el proceso (`SIGKILL` en macOS y Linux, `TerminateProcess` en Windows). En PowerShell, `$(git-wt statusline)` decodifica la salida con `[Console]::OutputEncoding`: si no es UTF-8, las flechas y los emojis se ven mal. El `README` lo dice en el ejemplo de PowerShell.

## Impact

- **Código**: un comando nuevo en `internal/cli` (`statusline.go`) que reusa el descubrimiento del repo, la base, el registro y las lecturas de `wt list`, partidas para correr en paralelo bajo un `context` con deadline; las variables nuevas en `internal/template`, que ya tiene el motor. Ver `design.md`.
- **Dependencias nuevas**: ninguna.
- **Contrato público**: un comando (`wt statusline`), dos flags (`--format`, `--timeout`) y un esquema JSON (`wt.statusline.v1`). Sin exit codes ni claves de config nuevas.
- **CI**: sin jobs nuevos.
- **Documentación**: help de `wt statusline`, `README.md` (la lista de comandos y la sección del prompt), `docs/design/product.md` §4 y `CHANGELOG.md`.
