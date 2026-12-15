# Proposal: session-context

## Why

Desde 1.0, `wt resume feat` te deja parado en el worktree, imprime un brief y retoma el agente. Lo que no retoma es *para qué* estabas ahí: el objetivo, lo que ya se decidió y qué falta hacer viven en tu cabeza, en la conversación del agente (que se compacta, se pierde con `--fresh` o es de otro agente) o en un `wt mark` de una línea. Al día siguiente, o en el worktree número siete de la semana, hay que reconstruirlo leyendo el diff y el historial.

`session-context` le da a cada sesión una memoria de trabajo curada, escrita por vos o por el agente: `context.md` con secciones fijas (objetivo, decisiones, siguiente paso, enlaces) y un diario de notas con fecha. `wt resume` muestra el siguiente paso en el brief, y el agente encuentra el archivo sin acoplarse a `wt`: por variables de entorno, por una variable de plantilla o por argumentos que `wt` le agrega cuando hay contexto. Es el primer change de M6 porque todo lo que sigue lo lee: las herramientas de memoria de MCP, la acción "anotar" de `wt dash` y el brief que arma el prompt `handoff`.

## What Changes

**Se agrega**

- **`context.md`** en el registro de la sesión (`<git-common-dir>/wt/sessions/<id>/context.md`): Markdown con cuatro secciones fijas, `## Goal`, `## Decisions`, `## Next step` y `## Links`. Nace de una plantilla embebida la primera vez que se escribe, no al crear el worktree: una sesión sin contexto no tiene archivo. Se escribe de forma atómica (temporal y rename, con reemplazo explícito en Windows), bajo el lock del registro.
- **`journal.md`** en el mismo directorio: solo se agrega, una línea por nota, `- <hora> <texto>`, con la hora local y su offset (`2026-12-06T00:10:42-03:00`).
- **`wt session edit <target>`**: abre `context.md` (o la plantilla, si no existe) en el editor de git (`git var GIT_EDITOR`), en la misma terminal, sobre una copia. Al salir con 0, la copia reemplaza a `context.md`; si quedó igual a la plantilla o vacía, el archivo se borra. Sin terminal, error de uso (exit 2) con un `hint:` que nombra `wt session note`. Si el editor falla, nada cambia y sale con 1.
- **`wt session note <target> <texto>`**: agrega una nota al diario. Un texto vacío o con un carácter de control es error de uso, como en `wt mark`. **`wt session note <target>`** sin texto imprime el diario.
- **El brief** (`wt resume`, `wt session show`, `wt session run`) suma la línea `next`, después de `marker`: la primera línea no vacía de la sección `## Next step`, sin la viñeta. `wt session show` suma además `context` y `journal`, las rutas de los dos archivos, existan o no, como ya hace con `record`.
- **`wt.session.v1`** suma `context_file`, `journal_file` y `next_step` (el texto de la sección, o null), sin cambiar de versión.
- **Entorno del agente y de `-x`**: `WT_SESSION` (`<repo>:<name>`), `WT_SESSION_DIR` (el directorio del registro) y `WT_CONTEXT_FILE` (la ruta de `context.md`, exista o no), en lo que `wt` arranca en la sesión: el agente de `wt create`, `wt resume` y `wt session run`, y el comando de `-x`.
- **Variable de plantilla `{context_file}`**, en todos los eventos de los hooks salvo `pre-create` y, por lo tanto, en los `command` y `resume` de los agentes y en los aliases.
- **Campo `context` en `[agents.<nombre>]`**: argumentos (plantillas) que `wt` agrega al final de `command` o de `resume` solo cuando la sesión tiene `context.md`. El preset `claude` trae `["--append-system-prompt-file", "{context_file}"]`; los otros cuatro, `[]`.
- **Clave de config**: `agents.<nombre>.context`, sin variable `WT_*` y fuera de `.wt.toml`.
- Completions: `note` y `edit` entre los subcomandos de `wt session`, y los targets de `wt mark` para los dos.

**Se modifica**

- **`sessions`**: "Brief" (línea `next`), "Showing a session" (`context` y `journal`), "Session document" (tres campos) y "Completions of resume and session".
- **`agents`**: "Agent definitions" (el campo `context`), "Presets" (su columna) y "Running an agent" (las tres variables de entorno y los argumentos de `context`).
- **`hooks`**: "Variables of hook commands" (`{context_file}`).
- **`config-layers`**: "Configuration keys" (la fila de `agents.<name>.context`).
- `docs/design/product.md`: §4 (las filas de `wt session note`/`edit` y del brief), §5 (`context` en el ejemplo de `[agents.claude]` y `{context_file}` en las variables de plantillas) y la fila de `session-context` en "M6, desglosado en changes" (ver "Diferencias con el desglose").

**Se quita**

- Nada. Ningún esquema JSON cambia de versión. Sin `context.md`, ningún comando hace nada distinto de lo de hoy, salvo las tres variables de entorno nuevas.

## Diferencias con el desglose

La fila de `session-context` en `docs/design/product.md` §7 dice qué entra pero no cómo. Las marcadas con **(decidir)** son las que más conviene que mires:

- **(decidir) `context.md` nace al escribirlo, con encabezados en inglés.** La plantilla es `## Goal`, `## Decisions`, `## Next step` y `## Links`, porque es salida de `wt` y la salida va en inglés. Crear el archivo en cada `wt create` llenaría el disco de plantillas vacías y haría que el preset `claude` le pase un contexto vacío a cada sesión. Dejarlo igual a la plantilla, o vacío, lo borra. La alternativa es encabezados en español, o que la plantilla sea configurable (una clave `session.context_template`), lo que no recomiendo en 1.1: cambia los nombres de sección que `next` y MCP buscan.
- **(decidir) El editor es el de git.** `wt session edit` usa `git var GIT_EDITOR`, que ya resuelve `GIT_EDITOR`, `core.editor`, `VISUAL` y `EDITOR` en ese orden, igual que el mensaje de commit de `wt merge`. Edita una copia y reemplaza `context.md` solo si el editor sale con 0, así un editor que se cierra mal no deja el archivo a medias. La alternativa es solo `VISUAL`/`EDITOR`, como hacen muchas herramientas, pero tendrías dos editores distintos según el comando.
- **(decidir) Una nota es una línea, con la hora local.** El diario es `- 2026-12-06T00:10:42-03:00 <texto>`, una línea por nota, con el texto de una línea como en `wt mark`: se lee con `grep`, se agrega sin parsear y no se rompe con Markdown del texto. La hora es local con offset, porque el diario lo lees vos; el registro sigue en UTC. `wt session note <target>` sin texto imprime el diario, como `wt mark <target>` imprime el marcador. La alternativa es notas multilínea con un encabezado por nota (`### <hora>`), más lindas de leer y más difíciles de procesar.
- **(decidir) Las variables de entorno van al agente y a `-x`, no a los hooks.** Los hooks ya tienen `{context_file}` en la plantilla, y sumarles variables de entorno cambia lo que ve un `npm ci` de `post-create` sin que nadie lo pida. `WT_SESSION` es siempre la forma calificada `<repo>:<name>`, para que un `wt` que corre dentro del agente la resuelva sin ambigüedad. Ninguna de las tres corresponde a una clave de config, así que `wt` las ignora al leer la config.
- **(decidir) El preset `claude` trae `context`.** `claude --append-system-prompt-file <archivo>` agrega el archivo al prompt de sistema, también en modo interactivo ([referencia de la CLI](https://code.claude.com/docs/en/cli-reference), verificada el 2026-12-06). Como `context` solo se agrega cuando existe `context.md`, una sesión sin contexto arranca exactamente como hoy. Los otros cuatro presets quedan en `[]` hasta verificar un mecanismo equivalente; el agente igual tiene `WT_CONTEXT_FILE`. Un detalle: al retomar con `--continue`, Claude Code reusa el prompt de sistema con el que empezó la conversación, así que un `context.md` editado después lo ve una conversación nueva, o el agente leyendo el archivo. La alternativa es que ningún preset traiga `context` y que cada uno lo declare.
- **`next` es una línea.** El brief tiene una línea por campo, así que `next` muestra la primera línea no vacía de la sección, sin `- `, `* `, `+ ` ni `1. `. La sección entera va en `next_step` del JSON y en el archivo.
- **La memoria se archiva sola.** `wt remove` y `wt merge` ya mueven el directorio entero del registro a `<git-common-dir>/wt/archive/`, así que `context.md` y `journal.md` se archivan, o se borran con `session.archive = false`, sin nada nuevo. Un registro con solo `context.md` o `journal.md`, sin `session.toml`, sigue siendo un registro para el archivado, `wt prune` y `wt doctor`.
- **Sin copia en el worktree ni plantilla por perfil.** `0003` §8 los menciona como canales opcionales. Un perfil quedó en M5 con solo `agent`, `terminal`, `editor` y `hooks`, y la copia en el árbol es el canal de más riesgo (un archivo más en el worktree, que hay que excluir y mantener sincronizado). El entorno, `{context_file}`, `context` y MCP alcanzan.
- **El agente no tiene `prompt` todavía.** Llega con `mcp-orchestration`, que es quien tiene una tarea para pasarle (ver el desglose).

El change actualiza esa fila de §7.

## Capabilities

### New Capabilities

- `session-context`: `context.md` y `journal.md` en el registro (plantilla, secciones, escrituras atómicas, cuándo nacen y cuándo se borran), `wt session edit` y `wt session note`, y las variables de entorno `WT_SESSION`, `WT_SESSION_DIR` y `WT_CONTEXT_FILE`.

### Modified Capabilities

- `sessions`: "Brief", "Showing a session", "Session document" y "Completions of resume and session".
- `agents`: "Agent definitions", "Presets" y "Running an agent".
- `hooks`: "Variables of hook commands".
- `config-layers`: "Configuration keys".

## Impact

- Código: `internal/session` (contexto y diario, escrituras atómicas bajo el lock del registro), `internal/cli/sessioncmd.go` (`note` y `edit`), `internal/cli/brief.go` (`next`), los lugares que arrancan un agente o `-x` (`create.go`, `resume.go`, la corrida de `session run`) y `internal/agent` (el campo `context` y su preset).
- Sin dependencias nuevas.
- **OS**: el mismo comportamiento en los tres. Lo que difiere es cómo corre el editor: en macOS y Linux, con `sh -c` como lo hace git; en Windows, con el intérprete de `-x` (`cmd.exe`), lo que se verifica con tareas **[Windows]**.

## Non-goals

- **Resumir o completar el contexto con un LLM**: es de M7, con `llm-commits`.
- **Leer la conversación del agente**: `wt` guarda la memoria curada, no transcripciones (`product.md` §8).
- **Que el agente escriba el contexto por su cuenta**: hoy puede hacerlo con `WT_CONTEXT_FILE` y `wt session note`; las herramientas `update_session_context` y `append_session_note` llegan con `mcp-server`.
- **Editar o borrar notas del diario**: solo se agrega. Quien quiera corregir abre el archivo.
- **Mostrar el contexto en `wt list`**: la tabla sigue con su marcador; el siguiente paso se ve en el brief y en `wt dash`.
- **`.wt.toml`**: no declara `context` ni plantillas.

## Milestone

M6, primer corte (**`session-context`** → `agent-integrations` → `agent-loose-ends` → `mcp-server` → `mcp-orchestration` → `dashboard`). Ver la tabla "M6, desglosado en changes" en `docs/design/product.md` §7.

Rama del change: `v1.1/session-context`, desde `m6/orchestration`, con su pull request a `m6/orchestration`. El change no publica versión: llega a `main` con `release/v1.1.0` (`docs/decisions/0004-rama-de-milestone.md`).
