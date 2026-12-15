# wt — diseño del producto (v1)

> Fuente de verdad del alcance, el contrato de CLI y el orden de ejecución.
> Agnóstico de implementación a propósito: las specs de OpenSpec derivan de acá,
> y el detalle de Go vive en el `design.md` de cada change.
>
> Estado: borrador para revisión. Fecha: 2026-09-21.
> Antecedentes: `docs/decisions/0000-analisis-worktrunk.md`, `0001-de-cero-en-go.md`.
> Sesiones, principios 1 a 3 y roadmap desde M4: `docs/decisions/0003-orquestacion-de-sesiones.md` (2026-11-27).

---

## 1. Qué es

`wt` administra git worktrees sobre un **workspace multi-repo**, desde la terminal.

La diferencia con las herramientas del mismo espacio (worktrunk, git-worktree-wrapper, scripts caseros) es que `wt` **no asume que ya estás dentro de un repo**. Descubre repos bajo raíces configurables, resuelve nombres entre repos detectando ambigüedad, y opera en lote. El caso de uso que lo define:

```
   Tenés 10 repos y 3 agentes trabajando en paralelo en worktrees distintos,
   repartidos entre esos repos. Querés saltar a cualquiera por nombre, ver el
   estado de todos en una tabla, correr algo en todos, y cerrar un worktree
   (rebase + tests + merge + borrar) con un comando.
```

Para quién: un dev que trabaja en macOS y Windows, con varios repos y agentes de IA corriendo en worktrees.

Desde M5, cada worktree es además una **sesión**: el worktree más un registro que dice qué agente, qué terminal y qué editor usa, y cómo retomarlo al día siguiente. Desde M6, un agente puede crear, lanzar y cerrar sesiones de otros agentes por MCP. Ver [`0003-orquestacion-de-sesiones.md`](../decisions/0003-orquestacion-de-sesiones.md).

## 2. Principios

1. **Terminal-first.** El resultado de un comando es dejarte parado en el worktree, en la misma terminal. Abrir una app externa (otra terminal, un editor) es siempre opt-in: un flag explícito (`--in <launcher>`, `--editor`) o un perfil del usuario que lo declara. Sin flag ni perfil, ningún comando abre nada.
2. **Los agentes corren en foreground.** `-x <cmd>` y `--agent` corren dentro del worktree, en tu terminal, y propagan el exit code. Cuando un launcher abre otra terminal, el agente corre en foreground ahí, lanzado por `wt` con `git-wt session run`; el launcher nunca ve su comando.
3. **Nada hardcodeado a una herramienta.** Agentes, terminales, editores y perfiles son datos de config, con presets por OS que se pueden pisar. Agregar uno nuevo no toca el código.
4. **El repo no ejecuta código sin permiso.** Config del repo con lista blanca; hooks del repo con aprobación por repo, evento y hash del comando.
5. **El contrato es público.** Exit codes, `--json` versionado y `--dry-run` con lecturas reales son parte de la API, no cosmética. También lo son el registro de sesión (`wt.session.v1`), el protocolo de los plugins de launcher (`wt.launch.v1`) y las herramientas MCP, que devuelven los mismos documentos.

Los principios 1 a 3 se reescribieron en [`0003`](../decisions/0003-orquestacion-de-sesiones.md) para dar lugar a las sesiones, sin cambiar lo que pasa cuando no pedís nada.

## 3. Identidad y plataformas

```
   binario          git-wt        -> tambien expone `git wt <x>` gratis
   lo que tipeas    wt            -> SIEMPRE una funcion de shell

   Por que una funcion y no el binario:
     1. un binario no puede cambiar el directorio de su shell padre.
        Sin wrapper no hay `wt cd`, que es el verbo central.
     2. una funcion de shell gana sobre el PATH, lo que resuelve de
        paso la colision con wt.exe (Windows Terminal).
```

| | |
|---|---|
| macOS (arm64, x64) | Primera clase. Desarrollo diario. |
| Windows (x64) | Primera clase. Uso laboral. |
| Linux (x64, arm64) | Best-effort. Se compila y testea en CI, no se usa a diario. |
| Shells | zsh, bash, fish, PowerShell 7. (nushell: candidato, no v1) |

Toda diferencia de comportamiento entre OS es **explícita**, nunca emergente: separadores de ruta, sensibilidad a mayúsculas del filesystem (APFS case-insensitive, ext4 no), nombres reservados (`CON`, `NUL` solo en Windows), shell de hooks (`sh -c` vs `cmd.exe /c`).

---

## 4. Contrato de CLI

### Ciclo de vida del worktree

| Comando | Qué hace |
|---|---|
| `wt create <name> [-b <branch>] [--base <ref>] [-x <cmd>\|-a\|--agent=<a>\|--no-agent] [--cd\|--no-cd] [--no-hooks] [--in <launcher>] [--editor=<launcher>] [--profile <p>] [--no-launch]` | Crea el worktree sobre una rama nueva, entre `pre-create` y `post-create` (los dos bloquean), y te deja parado adentro. Con `-x` corre el comando ahí, en foreground, después de `post-create`; con `--agent=<a>`, el `command` del agente `<a>`, de la misma forma, y con `-a` solo, el de la clave `agent`. `--cd`/`--no-cd` pisan `create_cd`; `--no-hooks` no corre ningún hook. Con `--in <launcher>`, la sesión (y el agente) corre en otra terminal y la tuya queda donde estaba; `--editor=<launcher>` abre además la carpeta en un editor. `--profile <p>` (o `default_profile`) aplica un perfil: su agente corre sin `--agent`, salvo `-x`, `--agent=<a>` o `--no-agent`; su terminal y su editor se abren como `--in` y `--editor`, salvo que un flag los reemplace o `--no-launch`; y sus hooks corren después de los del repo. Solo `--profile` queda guardado en la sesión. |
| `wt cd [<name>\|-\|^\|@] [--all-repos] [--no-hooks]` | Salta a un worktree, a un repo, al anterior (`-`), al principal (`^`) o al actual (`@`). Corre `pre-cd` antes del salto y `post-cd` en background después, en el worktree destino; `--no-hooks` no corre ninguno. Sin argumento, en una terminal, abre el picker sobre las filas de `wt list` (con `--all-repos`, o fuera de un repo con `repos_root`, las de `wt list --all-repos`), con filtro por palabras; `Esc` sale con 130 sin moverse. |
| `wt list [--full] [--all-repos] [--json]` | Una sola tabla con todo el estado: cambios sin commitear, ahead/behind de la base y del upstream, antigüedad del último commit, operación en curso, y si la rama ya está `merged` o `integrated` en la base (un squash merge cuenta). `--full` suma el diff contra la base y el asunto del último commit. Nunca va a la red. Reemplaza al `status` de v0.9. |
| `wt remove <name> [--keep-branch] [-D] [-f] [--no-hooks]` | Borra el worktree y, por defecto, su rama si está mergeada (en la base o en su upstream). `--keep-branch` la conserva; `-D` la borra aunque no lo esté; `-f` borra el worktree con archivos sin commitear. Corre `pre-remove` antes de borrar y `post-remove` en background después; `--no-hooks` no corre ninguno. |
| `wt merge [<target>] [--squash] [-m <msg>] [--no-commit] [--no-rebase] [--no-remove] [--no-hooks]` | Cierra el ciclo desde adentro del worktree: commit de lo pendiente (o `--squash`) → rebase sobre el target → `pre-merge` → fast-forward del target → remove con sus hooks → `post-merge` en background. El target es una rama local, por defecto la base sin el remote. El mensaje es `-m` o el editor de git; sin terminal, hace falta `-m` (exit 2). Frena en el primer paso que falla: un commit que falla no deja nada hecho, y el conflicto aborta el rebase (exit 6). `--no-commit` frena con exit 5 si hay cambios pendientes. |
| `wt step commit\|squash\|rebase\|push [<target>] [-m <msg>] [--no-hooks]` | Corre un paso suelto del pipeline de `merge`, con sus mismos hooks: `commit` y `squash` con `pre-commit`/`post-commit`, `push` con `pre-merge`/`post-merge`, `rebase` sin hooks. Para cuando querés el rebase sin mergear, o el squash sin borrar. `push` adelanta el target local: no hace `git push`. |
| `wt sync [<name>...] [--all] [--base <ref>] [--no-fetch]` | Rebase de uno o varios worktrees sobre su base (la de `wt remove`, o `--base`), con un fetch por repo. Nunca stashea: el worktree sucio se saltea. El conflicto se aborta, se reporta y se sigue; exit 1, 6 o 5 si alguno no quedó al día. |
| `wt path <name>` | Imprime la ruta. Para scripts. |
| `wt lock <name> [reason]` / `wt unlock <name>` / `wt prune` | Mantenimiento. |

### Workspace (el diferencial)

| Comando | Qué hace |
|---|---|
| `wt repos [--json]` | Lista los repos descubiertos bajo las raíces configuradas. |
| `wt cd <repo>` | Salta al repo principal. Mismo verbo que para worktrees; la resolución decide. |
| `wt each [--all-repos] [--] <cmd>...` | Corre un comando en cada worktree del repo actual o, con `--all-repos`, en cada uno de `wt list --all-repos`: en serie, en tu terminal, con una cabecera por worktree, y sigue cuando uno falla. Para uno solo alcanza `wt path` (`git -C "$(wt path x)" …`). |

### Extensión y estado

| Comando | Qué hace |
|---|---|
| `wt mark <name> [<text>] [--clear]` / `wt var <name> [<k>[=<v>]...] [--unset <k>]` | Estado por worktree: un marcador de texto libre y variables `clave=valor`, guardados en su registro de sesión (`<git-common-dir>/wt/sessions/<id>/session.toml`) y archivados con el worktree. El marcador se ve en la columna `MARK` de `list`; los dos, en `--json` y en las plantillas de los hooks (`{marker}`, `{var.<k>}`). |
| `wt hook list [--json]` / `wt hook approve [<evento>...]` | Los hooks que correrían en el repo actual, del usuario y del repo, con su estado de aprobación; y la aprobación de los del repo que falten. `--dry-run` muestra qué aprobaría. |
| `wt config get\|set\|list\|path` | Config. |
| `wt shell init <zsh\|bash\|fish\|pwsh>` / `wt shell install` | Shell integration y completions. |
| `wt statusline [--format <plantilla>] [--timeout <duración>]` | Una sola línea con el estado del worktree actual (rama, marker, sucio, ahead/behind de la base y del upstream, estado), sin red y dentro de un presupuesto de tiempo (500 ms por defecto; lo que no llega se omite y la línea termina en `…`), para el prompt de la shell o la statusline de Claude Code. Fuera de un repo imprime una línea vacía; nunca escribe warnings ni color. |
| `wt agent install <claude\|codex\|copilot\|gemini\|opencode>` | Instala la integración con el agente (y `wt agent uninstall` la saca): sus hooks ponen en el marcador 🤖 mientras trabaja y 💬 cuando espera input, sin tocar nunca uno que puso el usuario ni otro agente, y así `list` y `dash` muestran qué agente está en qué sesión. Si el agente tiene un id de conversación propio, lo guarda en el registro como `resume_ref`, que un `resume` con `{agent_state.resume_ref}` usa para retomar esa conversación. Con Claude Code, cuando la sesión termina dejando algo colgado, el marcador lo dice: ⏸️ una promesa o un TODO, ✂️ un corte (al instante si fue un error de API), 💬 una pregunta sin responder; `list --full` y el brief muestran la frase, y `{loose_end}` la da a las plantillas (ver `agent-loose-ends` en §7). |
| `wt doctor [--json]` | Diagnóstico derivado de la config: git, la shell integration, la config, las raíces, y los agentes, launchers y perfiles en uso, más los hooks sin aprobar y los registros huérfanos del repo actual. No chequea nada que no esté en uso, nunca escribe, y sale con 1 si algo está roto. |
| `wt dash` | Tablero de sesiones (TUI), con acciones por tecla: `Enter` retoma, `l` lanza en otra terminal, `n` anota, `x` cierra (después de `y`), `/` filtra, `r` relee y `q` sale. |
| `wt <alias>` / `wt-<x>` en el PATH | Aliases de config (`[aliases]`, una línea de shell con las variables del worktree y `{args}`, en el directorio actual) y subcomandos externos (`wt <x>` corre `wt-<x>` del PATH), patrón git. Un comando de `wt` gana siempre, y un alias a un externo; `wt help <x>` dice qué corre. |

### Sesiones (M5) y orquestación (M6)

Propuesto en [`0003`](../decisions/0003-orquestacion-de-sesiones.md); el contrato exacto lo fija el change de cada uno.

| Comando | Qué hace |
|---|---|
| `wt create <name> [--profile <p>] [--agent[=<a>]\|--no-agent] [--in <launcher>] [--no-launch]` | Crea el worktree y su registro de sesión. Con `--agent` o el agente del perfil, arranca el agente en foreground; con `--in` o la terminal del perfil, en otra terminal, y la tuya queda donde estaba. `--no-launch` no abre nada del perfil. |
| `wt resume [<name>] [--agent[=<a>]] [--fresh] [--no-agent] [--in <launcher>] [--editor=<launcher>] [--profile <p>] [--no-launch]` | Retoma una sesión: te deja parado en el worktree, imprime un brief (estado, marcador y, desde M6, `next`, el siguiente paso del contexto) y lanza el `resume` del agente. Sin nombre, abre el picker por último uso. `--agent` le da un agente a la sesión, o le cambia el que tenía, y lo guarda. Con `--in`, la sesión se retoma en otra terminal y la tuya no se mueve; `--editor=<launcher>` abre además la carpeta en un editor. El perfil de la sesión (el guardado, o `default_profile`) abre su terminal y su editor sin flags y le da su agente si no tiene uno guardado; `--profile <p>` lo cambia y lo guarda, y `--no-launch` no abre nada. |
| `wt session show <name> [--json]` | El brief completo, con la metadata. Con `--json`, el documento `wt.session.v1`. |
| `wt session note <name> [<texto>]` / `wt session edit <name>` | Agrega una línea con fecha al diario (`journal.md`), o lo imprime sin texto / edita `context.md` (Goal, Decisions, Next step, Links) con el editor de git, en la misma terminal, sobre una copia (M6, con `session-context`). |
| `wt session run <target> [--agent[=<a>]] [--fresh] [--no-agent]` | Lo que corre un launcher en la terminal nueva, como `<git-wt> -C <worktree> session run @ --agent=<a>`: imprime el brief, arranca el agente en foreground y, cuando termina (o después de un error), abre tu shell en el worktree. |
| `wt mcp serve` | Servidor MCP por stdio sobre las mismas operaciones de la CLI (M6). |

`wt remove` y `wt merge` cierran la sesión y archivan su contexto en `<git-common-dir>/wt/archive/`, salvo `session.archive = false`.

### Flags globales

`--dry-run` (lecturas reales, cero escrituras) · `--json` (esquema versionado) · `-C <dir>` · `--no-color` · `-h`

### Exit codes

| | |
|---|---|
| 0 | OK |
| 1 | Error de ejecución |
| 2 | Error de uso (flag desconocido, argumento faltante) |
| 3 | No encontrado (worktree, repo, rama) |
| 4 | **Nombre ambiguo entre repos** (el caso propio del workspace) |
| 5 | Bloqueado por estado (worktree sucio, lock, rama con cambios) |
| 6 | Conflicto de git (rebase/merge) |
| 7 | Hook falló |
| 8 | Hook del repo no aprobado |
| 130 | Interrumpido con Ctrl-C antes de terminar, en los tres OS |

Con `-x`, el exit code del comando ejecutado se propaga tal cual y desplaza a estos. `wt each` no propaga el de sus comandos: sale con 1 si alguno falló y con 130 si lo interrumpiste.

### Lo que NO existe (y no va a existir)

`open`, `clean`, `status` como comando aparte, `editor`/`terminal` como claves de primer nivel, cualquier clave `warp*`, chequeos de Node/fnm/Copilot en `doctor`. Son las nueve cosas que el §7 del análisis marcó para quitar: en greenfield simplemente no nacen.

Abrir otra terminal o un editor sí existe desde M5, pero como `--in <launcher>`, `--editor` y perfiles del usuario, nunca como `open` ni por defecto. `terminal` y `editor` viven dentro de un perfil, y Warp es un preset de launcher, no una clave.

---

## 5. Config

Capas, de menor a mayor precedencia: **defaults → usuario → repo (lista blanca) → perfil → env `WT_*` → flags**. La capa de perfil es la de la sesión: el perfil guardado con `--profile`, o el de `default_profile`; sin ninguno, no existe. Aplica en todos los comandos que actúan sobre una sesión (`create`, `resume`, `cd`, `remove`, `merge`, `step`, `session`), y `wt config list`/`get` la muestran con `--profile`. Un perfil declara solo `agent`, `terminal`, `editor` y `hooks`; su `agent` pisa al del usuario y pierde con `WT_AGENT`, y sus hooks corren después de los del usuario y los del repo, sin aprobación.

```
   macOS/Linux   $XDG_CONFIG_HOME/wt/config.toml   (default ~/.config/wt/config.toml)
   Windows       %APPDATA%\wt\config.toml
   Repo          .wt.toml en la raiz  -> SOLO claves de la lista blanca
   Env           WT_DEFAULT_BASE, WT_REPOS_ROOT, ...
```

```toml
worktree_path       = "{repo_parent}/{repo}.worktrees/{name|sanitize}"
repos_root          = ["~/Repos", "~/Documents/GIT"]
repos_depth         = 2
default_base        = "origin/main"
branch_prefix       = ""
fetch_before_create = true
create_cd           = true          # create termina parado en el worktree (no va en .wt.toml)
agent               = "claude"      # el agente de --agent sin nombre
default_profile     = ""            # sin perfil, nada se abre afuera

[agents.claude]                     # agentes como datos; hay presets embebidos
command = ["claude"]
resume  = ["claude", "--continue"]
detect  = ["claude", "--version"]   # lo que corre wt doctor; sin plantillas
context = ["--append-system-prompt-file", "{context_file}"]  # solo si la sesión tiene context.md
# resume = ["claude", "--resume", "{agent_state.resume_ref}"]  # con wt agent install; sin id, arranca una nueva

[launchers.warp]
preset = "warp"                     # presets iniciales: warp, pwsh (Windows), terminal (macOS)

[launchers.code]
command = ["code", "{path}"]        # un editor abre la carpeta, no corre el agente

[profiles.bugfix]                   # overlay: solo pisa lo que declara
agent    = "claude"
terminal = "warp"
editor   = "code"

[profiles.bugfix.hooks]             # corren después de los del usuario y del repo
post-create = ["npm ci"]

[hooks]
post-create = ['cp "{repo_path}/.env" .env', "npm ci"]
pre-merge   = ["npm test"]

[aliases]
dev = "npm run dev -- --port {branch|hash_port}"
```

**Lista blanca del repo** (`.wt.toml`): `default_base`, `branch_prefix`, `fetch_before_create`, `worktree_path`, `hooks` (con aprobación). Nunca `agent`, `agents`, `launchers`, `profiles`, `default_profile`, `aliases` ni rutas absolutas del usuario. En 1.0 un repo tampoco puede sugerir perfiles.

### Plantillas

Un solo motor, usado por rutas, hooks, launchers, aliases y columnas de `list`.

| Variables | `{repo}` `{repo_parent}` `{repo_path}` `{branch}` `{name}` `{path}` `{base}` `{context_file}` `{default_branch}` `{upstream}` `{owner}` `{args}` `{vars.X}` |
|---|---|
| Filtros | `sanitize` (`feature/x` → `feature-x`) · `hash_port` (puerto determinístico 10000-19999 por rama: FNV-1a de 32 bits, módulo 10000, más 10000) · `codename(n)` (`n` palabras, 1 a 8, 2 sin argumento, de dos listas de 256 publicadas en la spec `path-templates`: `feat` → `pink-gorilla`) · `lower` |

`sanitize` no es un lujo: sin él, una rama como `feature/abc1` no tiene ruta válida.

`{{` y `}}` escriben una llave literal, para lo que la usa en un comando: `awk '{{print $1}}'`, `${{HOME}}`. Se leen de izquierda a derecha, así que `{{{name}}}` es `{`, la expresión y `}`.

### Hooks

Eventos: `pre`/`post` × `create`, `cd`, `remove`, `merge`, `commit`. Los de `commit` los disparan `wt step commit`, `wt step squash` y `wt merge` cuando commitea; los de `merge`, también `wt step push`. Cada evento es una lista de comandos que corren en serie, con el intérprete de `-x`, y el primero que falla corta la lista.

- **Bloquean** los `pre-*` y `post-create`: corren en la terminal, con la salida en stderr, y si uno falla la operación termina con exit 7. Un `pre-*` que falla no deja nada hecho. `post-create` bloquea, y no va en background, porque `-x` no puede arrancar antes de que termine `npm ci`.
- **En background** corren `post-cd`, `post-remove`, `post-merge` y `post-commit`: desacoplados de la terminal, sobreviven a `wt`, a Ctrl-C y al cierre de la pestaña, y su salida va a `<git-common-dir>/wt/logs/<name|sanitize>/<evento>.log`, que cada corrida pisa.

Los hooks declarados en `.wt.toml` se **suman** a los del usuario: en cada evento corren primero los del usuario y después los del repo, que nunca los pisan. Requieren **aprobación explícita** la primera vez: una aprobación es el repo (la ruta de su worktree principal), el evento y el hash SHA-256 del comando tal como está escrito, y se guarda en `approvals.toml`, junto a la config del usuario, que el repo no puede escribir. Si el comando cambia, se vuelve a pedir. Hasta entonces, `create`, `cd`, `remove`, `merge` y `step` fallan con exit 8 antes de hacer nada, y `wt hook approve` los aprueba. Eso habilita "el equipo comparte `npm ci` al crear" sin darle ejecución arbitraria a un repo clonado.

### Shell integration

```
   funcion wt() en zsh/bash/fish/pwsh
     1. crea un archivo temporal
     2. exporta WT_DIRECTIVE_CD_FILE=<tmp>
     3. corre git-wt con los argumentos tal cual
     4. si el archivo tiene contenido -> cd a esa ruta
     5. borra el temporal
```

Es el único mecanismo portable para que un binario cambie el directorio de su shell padre, y es el que hace posible `wt cd` en zsh igual que en pwsh.

---

## 6. Capabilities

Veintinueve capabilities. Cada una responde una pregunta, y ese es el criterio para saber si una spec está completa.

| Capability | La pregunta que responde |
|---|---|
| `cli-contract` | ¿Cómo se parsea, se despacha, se falla y se documenta un comando? Fuente única de help, completions y docs. |
| `config-layers` | ¿De dónde sale un valor efectivo y quién puede sobrescribirlo? |
| `path-templates` | ¿Cómo se convierte una rama en una ruta válida en este OS? |
| `git-worktrees` | ¿Qué worktrees hay y cuál es su estado, según git? |
| `shell-integration` | ¿Cómo cambia un binario el directorio de su shell padre? |
| `create-worktree` | ¿Cómo nace un worktree y dónde te deja? |
| `navigate` | ¿Cómo salto a algo por nombre, incluidos `-`, `^`, `@`? |
| `list-worktrees` | ¿Qué está pasando en todos mis worktrees, en una tabla? |
| `remove-worktree` | ¿Cómo se borra un worktree sin perder trabajo? |
| `merge-worktree` | ¿Cómo se cierra un worktree completo, de una? |
| `merge-steps` | ¿Cómo corro un solo paso del cierre (commit, squash, rebase, push) sin el resto? |
| `sync-worktrees` | ¿Cómo pongo N worktrees al día sin stashear nada? |
| `workspace-discovery` | ¿Qué repos existen bajo mis raíces? |
| `cross-repo-resolution` | Este nombre, ¿a qué repo pertenece? ¿Y si es ambiguo? |
| `batch-execution` | ¿Cómo corro algo en muchos worktrees y qué pasa si uno falla? |
| `hooks` | ¿Qué corre automáticamente y cuándo? |
| `project-hooks-approval` | ¿Cómo permito hooks del repo sin confiar en el repo? |
| `agents` | ¿Cómo arranco y retomo un agente sin que `wt` sepa cuál es? |
| `sessions` | ¿Cómo retomo un worktree al día siguiente, con su agente y su contexto? |
| `launchers` | ¿Cómo abro una sesión en otra terminal o un editor, cuando lo pido explícitamente? |
| `profiles` | ¿Cómo elijo agente, terminal y editor de una sesión con un solo nombre? |
| `doctor` | ¿Está todo lo que la config usa en esta máquina, y qué arreglo si no? |
| `branch-state` | ¿En qué worktree está trabajando quién/qué? |
| `aliases-plugins` | ¿Cómo extiendo `wt` sin tocar su código? |
| `statusline` | ¿Cómo veo el estado del worktree actual en una línea, sin salir del prompt? |
| `session-context` | ¿Cómo no pierdo el objetivo, las decisiones y el siguiente paso de una sesión, y cómo los ve el agente? |
| `agent-integrations` | ¿Cómo sabe `wt`, sin que yo haga nada, si un agente está trabajando, esperándome o dejó algo colgado? |
| `mcp-server` | ¿Cómo opera un agente a `wt`, y orquesta las sesiones de otros agentes, sin parsear texto? |
| `dashboard` | ¿Cómo veo N sesiones con agentes, en vivo, y actúo sobre ellas? |

Más dos que no son de producto pero sí de contrato: `distribution` (brew/scoop/winget, binarios con checksums, firmados solo donde es gratis) y `docs-generation` (docs por comando derivadas de `cli-contract`).

---

## 7. Orden de ejecución

El orden es **vertical**, no por capas. La tentación en greenfield es construir toda la infraestructura primero; así se muere un rewrite: meses de fundaciones sin producto usable, mientras seguís usando la herramienta vieja. Cada milestone tiene que ser usable de punta a punta.

```
  M1  ESQUELETO USABLE      objetivo: abandonar v0.9 en macOS
       cli-contract, config-layers, path-templates, git-worktrees,
       shell-integration, create-worktree, navigate, list (basico),
       remove-worktree
         |
  M2  EL DIFERENCIAL        objetivo: mejor que worktrunk para tu flujo
       workspace-discovery, cross-repo-resolution, batch-execution
         |
  M3  CERRAR EL CICLO       objetivo: un worktree se abre y se cierra solo
       hooks, project-hooks-approval, sync-worktrees,
       merge-worktree
         |
  M4  RIQUEZA               objetivo: una sola vista dice todo
       list-worktrees (completo, detecta squash-merges),
       branch-state, picker, statusline, merge-steps
         |
  M5  EXTENSION Y SESIONES  objetivo: retomar cualquier worktree con su agente
       agents, sessions, launchers, profiles,
       doctor, aliases-plugins
         |
  M6  ORQUESTACION          objetivo: un agente orquesta a otros
       session-context, agent-integrations,
       mcp-server, dashboard
         |
  M7  PRODUCTO              objetivo: que lo instale alguien mas
       docs-generation, distribution, llm-commits
       (context-summary y forge, a decidir al cerrar llm-commits)
```

M4 no cambia de alcance con las sesiones: solo `branch-state`, que guarda en el registro por worktree y es su semilla. Los milestones M5 a M7 y su orden salen de [`0003`](../decisions/0003-orquestacion-de-sesiones.md).

### M1, desglosado en changes

Los cuatro cortes de M1 se abren ahora. M2 en adelante se desglosa cuando le toca: un proposal escrito hoy para M5 va a estar mal, porque M1 va a enseñar cosas.

| Change | Entrega | Por qué en ese orden |
|---|---|---|
| `walking-skeleton` | `wt list` del repo actual. Contrato de CLI, exit codes, `--json`, config mínima, porcelain, CI en 3 OSes. | Prueba el vertical completo end-to-end antes de acumular superficie. |
| `shell-integration` | Archivo-directiva, `wt shell init` para 4 shells con completions, `wt cd <name>\|^\|@\|-`. | Es el mecanismo con más riesgo multiplataforma del proyecto. Lo querés roto en la semana 2, no en el mes 5. |
| `create-worktree` | Motor de plantillas con `sanitize` y `lower`, `wt create` sobre una rama nueva que te deja adentro, `-x` en foreground, `branch_prefix`, `fetch_before_create` y `create_cd`. | Sin `sanitize` no hay ruta para una rama con barra. |
| `remove-worktree` | `remove`, `lock`/`unlock`, `prune`. | Cierra el ciclo mínimo: ya podés dejar v0.9 en macOS. |

### M2, desglosado en changes

Tres cortes, uno por capability de M2, cada uno usable de punta a punta.

| Change | Entrega | Por qué en ese orden |
|---|---|---|
| `workspace-discovery` | `repos_root` y `repos_depth` (con `WT_REPOS_ROOT` y `WT_REPOS_DEPTH`), `wt repos` con `wt.repos.v1`, y `wt cd <repo>` desde cualquier directorio (nombre exacto, sin mayúsculas, prefijo único), con los repos en la completion de `wt cd`. | Es el salto de todos los días y lo que todavía hace volver a v0.9. El primer corte ya se usa entero, no es solo un listado. Lee el filesystem y no corre git, así que no agrega costo a lo que ya resolvía el repo actual. |
| `cross-repo-resolution` | `wt cd <worktree>` de otro repo o desde fuera de todos, la forma calificada `<repo>:<name>`, `wt list --all-repos`, `path`, `remove`, `lock` y `unlock` que resuelven en otros repos, y `wt create <repo>:<name>` que crea en otro repo. | Necesita un `git worktree list` por repo descubierto: su costo y su ambigüedad merecen un diseño propio, sobre un descubrimiento ya probado. |
| `batch-execution` | `wt each [--all-repos] [--] <cmd>...` sobre los worktrees del repo actual o de todos: en serie, sin cortar cuando uno falla, con resumen y exit 1, y exit 130 con Ctrl-C. `wt exec` no se hace: lo cubre `wt path`. | Itera sobre el conjunto que resuelven los dos anteriores; sin ellos no hay sobre qué iterar. |

### M3, desglosado en changes

Cuatro cortes: las tres capabilities de M3 y `project-hooks-approval`, que se adelanta de M5 porque sin ella los hooks son los mismos para todos los repos.

| Change | Entrega | Por qué en ese orden |
|---|---|---|
| `hooks` | `[hooks]` en la config del usuario, con los eventos `pre`/`post` de `create`, `cd` y `remove`. Los `pre-*` y `post-create` bloquean y fallan con exit 7: `post-create` porque `-x` no puede arrancar antes de `npm ci`. `post-cd` y `post-remove` corren en background, con la salida en `.git/wt/logs/`. Mismo intérprete que `-x`, y `{path}`, `{base}` y el escape `{{`/`}}` en el motor de plantillas. | `post-create` (copiar el `.env`, `npm ci`) es la fricción diaria más grande, y `post-cd` y `post-remove` en background son el riesgo multiplataforma de M3: un proceso que sobrevive a `wt` en Windows. Como `shell-integration` en M1, lo querés roto temprano. Y `merge` lo necesita. |
| `project-hooks-approval` | `hooks` en la lista blanca de `.wt.toml`, con aprobación por repo, evento y hash del comando guardada del lado del usuario (`approvals.toml`), `wt hook list`, `wt hook approve` y exit 8 cuando un hook del repo no está aprobado. | Sin ella los hooks son globales: un `post-create = ["npm ci"]` corre también en un repo de Go, y los tests de `pre-merge` no pueden ser por repo. Va antes de `merge` para que sus tests sean del repo desde el primer día. |
| `sync-worktrees` | `wt sync [<name>...] [--all] [--base <ref>] [--no-fetch]`: rebase sobre la base con un solo fetch por repo. Nunca stashea (el worktree sucio se saltea), el conflicto se reporta y se sigue, y termina con un resumen y un exit code. | El rebase y la política de conflicto se prueban solos, sin hooks, fast-forward ni borrado. `merge` reusa ese rebase. |
| `merge-worktree` | `wt merge [<target>] [--no-rebase] [--no-remove] [--no-hooks]` desde adentro del worktree: limpio o exit 5, rebase (exit 6), `pre-merge` (exit 7 u 8), fast-forward del target, `remove` con sus hooks y `post-merge`. | Compone los tres anteriores: es el único que depende de todos. |

Dos reglas del corte:

- **Cada evento de hook llega con el comando que lo dispara**: `create`, `cd` y `remove` con `hooks`; `merge` con `merge-worktree`; `commit` con `merge-steps`, en M4.
- **`merge` no escribe commits en M3**: solo mueve los que hay (rebase y fast-forward). El commit pendiente y `--squash` comparten el problema del mensaje (editor, `-m`, los mensajes de la rama, `llm-commits` en M7), y se diseñan una sola vez, con `merge-steps`. Tampoco detecta ramas squash-mergeadas: después del fast-forward la rama ya cuenta como mergeada. Esa detección la necesitan `remove` y la vista completa de `list`, y llega con `list-worktrees` en M4.

### M4, desglosado en changes

Cinco cortes, uno por capability de M4. `merge-steps` va primero porque cierra lo que M3 dejó afuera, y los otros cuatro van en orden de dependencia: cada uno lee lo que calcula el anterior.

| Change | Entrega | Por qué en ese orden |
|---|---|---|
| `merge-steps` | `wt step commit\|squash\|rebase\|push [<target>]`, `wt merge` que commitea lo pendiente en vez de frenar con exit 5, `wt merge --squash`, `-m` para el mensaje (si no, el editor de git), y los eventos `pre-commit` y `post-commit`. | Es la fricción diaria que dejó M3: un worktree sucio no se puede mergear. No depende de nada de M4, y el mensaje de commit se diseña una sola vez para `commit`, `squash` y `merge`. |
| `list-worktrees` | La vista completa de `wt list`: ahead/behind de la base y del upstream, sucio, último commit, `--full`, y la detección de ramas squash-mergeadas, que también usa `wt remove` para borrar la rama. | Es el objetivo del milestone, y la fuente del estado que leen los tres que siguen. |
| `branch-state` | `wt mark` y `wt var`, guardados por worktree en `<git-common-dir>/wt/sessions/<id>/session.toml`, visibles en `list` y en las plantillas. | Agrega una columna y variables sobre la tabla ya completa. Es la semilla del registro de sesión: `sessions` (M5) le suma campos y `agent-integrations` (M6) escribe ahí, sin migrar nada. |
| `picker` | `wt cd` sin argumento abre un picker (TUI con `bubbletea`) sobre las filas de `list`, con filtro por nombre. | Es la primera TUI del proyecto: muestra lo que `list` ya calcula, con el marker. |
| `statusline` | `wt statusline [--format <plantilla>]`: una línea con el estado del worktree actual, rápida y sin red. | Es un subconjunto de una fila de `list` con su marker, con un presupuesto de tiempo propio. Va último porque reusa los dos anteriores. |

Dos reglas del corte:

- **`merge-steps` no detecta squash-merges** hechos fuera de `wt` (en GitHub, por ejemplo). Su `--squash` deja la rama con un solo commit que el fast-forward mete en el target, así que la rama queda mergeada sin necesidad de detectarla. La detección llega con `list-worktrees`.
- **M4 no trae sesiones** ([`0003`](../decisions/0003-orquestacion-de-sesiones.md)), pero no les cierra la puerta: `branch-state` guarda en el registro por worktree en vez de `git config`, y `wt.list.v1` admite los campos de sesión que suma `sessions`, sin cambiar de versión.

### M5, desglosado en changes

Seis cortes, uno por capability de M5, en el orden de [`0003`](../decisions/0003-orquestacion-de-sesiones.md): cada uno usa lo que entrega el anterior. `sessions` ya alcanza para retomar en tu terminal sin abrir nada; `launchers` y `profiles` suman abrir afuera, siempre opt-in; `doctor` y `aliases-plugins` cierran la superficie de 1.0.

| Change | Entrega | Por qué en ese orden |
|---|---|---|
| `agents` | Agentes como datos: `[agents.<nombre>]` con `command` (obligatorio), `resume` y `env`, los presets `claude`, `codex`, `copilot`, `gemini` y `opencode`, que el usuario pisa campo por campo, y la clave `agent` como agente por defecto. `wt create --agent[=<nombre>]` (`-a`) arranca el agente en foreground en el worktree nuevo, después de `post-create` y con su exit code, como `-x`. `-x` sigue tomando siempre un comando. La config suma un tipo de clave, la tabla con nombre (`agents.<nombre>.command`), sin variable `WT_*`. | No depende de nada de M5, y la tabla con nombre, que después usan `launchers` y `profiles`, se diseña una sola vez, acá. Sin un agente como dato, una sesión no tiene qué retomar. |
| `sessions` | El resto del registro en `session.toml` (`wt.session.v1`, el esquema que ya escribe `branch-state`): agente, creación y último uso, que escriben `wt create`, `wt cd` y `wt resume`. `wt resume [<name>] [--agent[=<a>]] [--fresh] [--no-agent]`: te deja parado en el worktree con la directiva y los hooks de `wt cd`, imprime el brief (rama, sucio, ahead/behind, último commit y marcador) y lanza el `resume` del agente en foreground; sin nombre, abre el picker ordenado por último uso. `--agent` le da un agente a un worktree que no lo tenía (uno anterior a M5, o creado con `-x`) y lo guarda; `--json` solo va con `--no-agent`. `wt session show <name> [--json]`, los campos de sesión en `wt list --json` sin cambiar de versión y `session.archive = false` para borrar el registro en vez de archivarlo, también en el `wt prune` que ya archivaba los registros de worktrees borrados a mano desde `branch-state`. | Es el objetivo del milestone: retomar cualquier worktree con su agente, en tu terminal y sin abrir nada. Lee el agente de `agents`, y el estado, el marcador y el picker de M4. |
| `launchers` | `[launchers.<nombre>]` en sus tres niveles (`preset`; `command` con `{path}`, `{title}` y `{argv}`; y el plugin `wt-launch-<x>`, que recibe `wt.launch.v1` por stdin), los presets `warp` (macOS y Windows), `pwsh` (Windows) y `terminal` (macOS), `--in <launcher>` en `wt create` y `wt resume` (reemplaza al `--detach` que `create` reservaba), `--editor=<launcher>` para abrir la carpeta en un editor, y `wt session run`, que es lo que corre la terminal nueva. Al implementarlo cambió: los presets son entradas que el usuario reemplaza enteras (`--in warp` anda sin config); el argv es `<git-wt> -C <worktree> session run @` con el agente explícito (`--agent=<a>` y `--fresh`, o `--no-agent`), no `wt session run <name>`; `session run` siempre abre tu shell al final, también después de un error; `--editor` lleva `=` y no tiene valor por defecto hasta `profiles`; los plugins se declaran (`plugin = "x"`), no se descubren; no hay presets de editor; `terminal` abre un `.command` con `open -a Terminal`, sin AppleScript; y un `command` arranca desacoplado, con su salida en `launch.log`. | Necesita una sesión que abrir: la terminal nueva vuelve a entrar por `wt session run`, que la resuelve y arranca su agente. Es el change de más riesgo multiplataforma desde `shell-integration` (AppleScript y el permiso de Automatización en macOS, el YAML de Warp, `wt.exe` tapado por la función `wt` en Windows), y conviene que llegue con `sessions` ya andando sin abrir nada. |
| `profiles` | `[profiles.<nombre>]` como capa de config entre la del repo y la del entorno, que solo pisa lo que declara; `terminal` y `editor` adentro de un perfil, nunca en la raíz; `default_profile`; `wt create --profile <p>`; los hooks del perfil sumados a los del usuario y del repo; y el nombre del perfil (no una copia) en el registro, con los flags explícitos de la creación fijados en la sesión. Un perfil con `terminal` o `editor` abre la sesión ahí sin flags, y siempre hay un flag para no abrir nada (lo nombra el change). Al implementarlo se fijó: un perfil declara solo `agent`, `terminal`, `editor` y `hooks` (otra clave es una advertencia); se guarda solo lo que tipeaste (`--profile` y `--agent`), no el perfil de `default_profile` ni el agente del perfil, así que una sesión sin perfil guardado, también un worktree de antes de M5, sigue a `default_profile`; el flag para no abrir nada es `--no-launch`, en `create` y `resume`; `--editor` sigue pidiendo nombre; el perfil se aplica también en `cd`, `remove`, `merge` y `step`; el `agent` de un perfil arranca sin `--agent` (`-x`, `--agent=<otro>` y el nuevo `--no-agent` lo reemplazan); `wt resume --profile` cambia el perfil de una sesión; `-x` y `--cd` dejan la sesión acá y solo abren el editor del perfil; un perfil guardado que ya no existe es una advertencia, y un `agent`, `terminal` o `editor` que no existe falla solo al usarse; y `wt config list`/`get` aceptan `--profile`. | Junta agente, terminal y editor bajo un nombre, así que necesita los tres antes. Es la primera capa nueva de la config desde M1, y sin `default_profile` ni `--profile` no existe. |
| `doctor` | `wt doctor [--json]`: un diagnóstico derivado de la config, que no chequea nada que no esté configurado. Git y la shell integration; las raíces de `repos_root`; los comandos de los agentes (y un `detect` por agente, que suma este change), los launchers y sus plugins en este OS; perfiles que nombran agentes o launchers que no existen; hooks del repo sin aprobar; registros de sesión huérfanos. Sale con 1 si algo está roto. Al implementarlo se fijó: "configurado" quiere decir "en uso" (el agente de `agent`, los de los perfiles, los que el archivo del usuario define o pisa y los que guardan las sesiones del repo actual; los launchers del archivo del usuario y los de los perfiles), así que un preset que nadie usa no se chequea; son error git que falta o anterior a 2.36, una config inválida, un programa en uso que no se encuentra, un `detect` que falla o no termina en 10 segundos, un perfil que nombra algo que no existe o que no es del tipo correcto, y la terminal o el editor de otro OS en el perfil de `default_profile`; son advertencia git anterior a 2.38, la shell integration no activa en esta corrida, una raíz que no existe, un preset de otro OS, hooks del repo sin aprobar y registros huérfanos o ilegibles; los presets traen `detect = ["<agente>", "--version"]`, un argv sin plantillas que corre con el `env` del agente, en paralelo; un programa escrito como plantilla queda `skipped`; `--json` imprime `wt.doctor.v1` aunque haya errores y sale con 1 (una excepción de `cli-contract`, como `wt each`); y la sección del repo mira solo el repo actual, sin `--all-repos`. | Diagnostica lo que suman los cuatro anteriores. La definición de "listo" de cada milestone lo usa, así que 1.0 no cierra sin él. |
| `aliases-plugins` | `[aliases]` en la config del usuario (`wt <alias>` expande una plantilla con `{args}`), subcomandos externos `wt-<x>` en el PATH (el patrón de git), los dos en las completions y en `doctor`, y los filtros `hash_port` y `codename(n)` del motor de plantillas. Un alias nunca tapa un comando de `wt`, y `.wt.toml` no declara aliases. Al implementarlo se fijó: un alias es solo una línea de shell (sin aliases a comandos de `wt`), corre con el intérprete de `-x` en el directorio actual (no en la raíz del worktree) y `wt` sale con su exit code; tiene las variables de los hooks de todo evento del worktree actual más `{args}` (cada argumento escrito como en `wt each`, con los filtros aplicados a cada uno, y agregados al final si la línea no usa `{args}`), y una que usa variables del worktree fuera de un repo sale con 3; la precedencia es comando > alias > `wt-<x>`, y un nombre tapado nunca corre pero no es un error de config (`doctor` lo marca como `warning` en las secciones `aliases` y `external`); los `wt-launch-<x>` no son subcomandos; un externo recibe los argumentos tal cual y no recibe el directive, así que no mueve la shell; antes del nombre, `--dry-run` imprime `would run`, `--json` es error de uso y `--no-color` pone `NO_COLOR=1`; `wt help <x>` dice qué corre; `hash_port` es FNV-1a y `codename` SHA-256 sobre dos listas propias de 256 palabras publicadas en la spec, distintos de los de worktrunk; y `aliases` es una sola clave, una tabla de strings. | Es extensión pura y no lo necesita ninguno de los otros: va último porque es lo que menos falta hace para retomar, y así suma su chequeo a un `doctor` que ya existe. |

Tres reglas del corte:

- **La memoria de trabajo llega en M6.** `sessions` guarda lo que hace falta para retomar (agente, perfil, último uso), pero `context.md`, `journal.md`, `wt session note`/`edit`, el "Siguiente paso" del brief y `WT_CONTEXT_FILE`/`{context_file}` son de `session-context`, la capability que responde por esa memoria. Hasta entonces, lo que falta hacer se anota con `wt mark`, que el brief ya muestra. Por eso `agents` no trae `prompt` ni `context`, y `run.toml` (qué agente corre ahora) llega en M6 con quien lo lee, `dashboard`.
- **Sin los flags nuevos, `wt` hace lo de hoy.** Ningún change de M5 abre nada sin `--in`, `--editor` o un perfil que lo declare, y los `--json` solo suman campos. Los worktrees que ya existen son sesiones implícitas: nadie migra nada.
- **`.wt.toml` no aprende nada en M5.** `agent`, `agents`, `launchers`, `profiles`, `default_profile` y `aliases` quedan fuera de la lista blanca, como fija `0003`.

### M6, desglosado en changes

Seis cortes sobre las cuatro capabilities de M6, en el orden de [`0003`](../decisions/0003-orquestacion-de-sesiones.md), más dos deltas: `agent-loose-ends` sobre `agent-integrations` (D5) y `mcp-orchestration`, la segunda fase de MCP, sobre `mcp-server`. Cada uno usa lo que entrega el anterior. `session-context` le da a la sesión su memoria; `agent-integrations` y `agent-loose-ends` dicen qué hace el agente sin que hagas nada; `mcp-server` y `mcp-orchestration` le dan todo eso a un agente, primero para leer y anotar y después para orquestar; y `dashboard` lo junta en una vista para vos.

| Change | Entrega | Por qué en ese orden |
|---|---|---|
| `session-context` | La memoria de trabajo de la sesión, en su registro: `context.md`, con las secciones fijas Objetivo, Decisiones, Siguiente paso y Enlaces, que nace de una plantilla embebida la primera vez que se escribe (un worktree sin contexto no tiene archivo); `journal.md`, que solo se agrega, una nota con fecha por entrada. `wt session note <name> <texto>` y `wt session edit <name>`, con el editor del usuario en la misma terminal. La sección "Siguiente paso" en el brief de `wt resume` y `wt session show`, y el contexto en `wt.session.v1` sin cambiar de versión. Escrituras atómicas (temporal y rename, con reemplazo explícito en Windows). Del lado del agente: `WT_SESSION`, `WT_SESSION_DIR` y `WT_CONTEXT_FILE` en el entorno de lo que `wt` arranca en la sesión (el agente de `create`, `resume` y `session run`, y `-x`), la variable `{context_file}` en las plantillas de `command` y `resume`, y el campo `context` de `[agents.<nombre>]` que `0003` dejó para acá. `wt remove` y `wt merge` ya archivan el directorio entero del registro, así que el contexto se archiva sin nada nuevo. Al implementarlo se fijó: `context.md` nace al escribirlo, con encabezados en inglés (`## Goal`, `## Decisions`, `## Next step`, `## Links`), y dejarlo igual a la plantilla o vacío lo borra; el editor es el de git (`git var GIT_EDITOR`), sobre una copia, y sin terminal es error de uso; una nota es una línea `- <hora local con offset> <texto>`, y `wt session note <name>` sin texto imprime el diario; el brief suma la línea `next` (la primera de la sección, sin viñeta) y `wt session show` las rutas `context` y `journal`; `wt.session.v1` suma `context_file`, `journal_file` y `next_step`; las variables de entorno van al agente y a `-x`, no a los hooks; `{context_file}` está en todos los eventos salvo `pre-create` (el id del registro todavía no existe); solo el preset `claude` trae `context` (`--append-system-prompt-file`); y sin copia del contexto en el worktree ni plantilla por perfil. | Es la memoria que leen todos los que siguen: el brief, los recursos y las herramientas de memoria de MCP, y la acción "anotar" de `dash`. No depende de ninguna integración: sirve escrita a mano desde el primer día, y reemplaza lo que hoy se anota con `wt mark`. |
| `agent-integrations` | `wt agent install <agente>` y `wt agent uninstall <agente>` para `claude`, `codex`, `copilot`, `gemini` y `opencode`, con lo que permita el mecanismo de hooks de cada uno, verificado contra su documentación en el propose; un agente sin mecanismo falla con un mensaje claro y queda para después. Escriben solo en la config del agente, nunca sin el comando, y `--dry-run` muestra qué cambiaría. Los hooks instalados llaman a un subcomando interno de `git-wt` que lee el JSON del agente por stdin, encuentra la sesión por `WT_SESSION` o por el directorio, y nunca rompe la sesión del agente: ante cualquier error no escribe nada y sale con 0. Escribe el marcador 🤖 mientras el agente trabaja y 💬 cuando espera, con `marker.source` igual al agente, sin pisar ni limpiar nunca un marcador con `source = "user"`; y `[agent_state]` con el estado (`working`, `waiting`), la hora y `resume_ref`, el id de conversación, que las plantillas de `resume` usan como `{agent_state.resume_ref}`. El estado del agente en `list`, `statusline` y el brief, con palabras en `--json`, y su sección en `doctor` (integración instalada para los agentes en uso, `git-wt` alcanzable desde los hooks). | Es la señal en vivo que `0003` eligió en vez de un daemon, y la leen todos los que siguen: `agent-loose-ends` la extiende, y `list_sessions` y `dash` la muestran. Usa el `WT_SESSION` de `session-context` para encontrar la sesión aunque el agente cambie de directorio. Es el change de más riesgo de M6: cinco mecanismos de hooks ajenos, que cambian seguido, y archivos de config del usuario que `wt` modifica. Al implementarlo se fijó: los hooks llaman a `git-wt agent hook <agente> <evento>` por nombre, sin ruta, y `doctor` avisa si `git-wt` no está en el `PATH`; solo estado por turno (🤖 al prompt, 💬 al terminar el turno), sin un estado de permiso pendiente; el fin de sesión del agente limpia su marcador y su estado pero guarda `resume_ref` (OpenCode no tiene evento de fin); los presets mantienen su `resume` y `{agent_state.resume_ref}` es opt-in: sin id guardado, `wt resume` avisa y arranca una conversación nueva con `command`; Copilot usa su propio archivo `~/.copilot/hooks/wt.json` y OpenCode un plugin `wt.js`; `run.toml` pasó a `dashboard`. |
| `agent-loose-ends` | Los cabos sueltos de una sesión de agente, como delta de `agent-integrations`. Cuando la sesión termina dejando algo colgado, el worktree queda marcado con ⏸ (el agente cerró con una promesa o un TODO), ✂ (el turno se cortó por un error de API, un límite de uso o un cierre a mitad de turno) o 💬 (cerró con una pregunta sin responder: el 💬 de `agent-integrations`, que ahora sobrevive al cierre). `list --full`, `dash`, `statusline` y las plantillas muestran la frase detectada, por ejemplo `⏸ auth-fix: "queda pendiente el test de expiración"`. Detección determinística, sin LLM ni red, sobre los últimos 500 caracteres del último mensaje (D7). `--json` usa palabras (`pending`, `question`, `interrupted`), nunca emojis (D6). El marcador se limpia cuando el agente vuelve a trabajar en el worktree o a mano, no con un commit (D8). La v1 es solo para Claude Code. El punto de partida está abajo. | Necesita los hooks y el `[agent_state]` de `agent-integrations`, y va en un change propio (D5) porque sus reglas de detección y sus fixtures merecen su propia spec y su propia revisión. Va antes de MCP para que `list_sessions` y `get_session` nazcan con el estado completo. Al implementarlo se fijó: un quinto evento, `failure`, sobre `StopFailure`, que pone ✂️ en el momento sin esperar el cierre; si el final tiene una pregunta y una promesa, gana la pregunta; la frase va en el brief, en `list --full` (recortada a 40 columnas) y en `{loose_end}` (statusline, hooks, alias, agentes y launchers), pero no en la línea por defecto de `statusline`; `wt mark` sobre el marcador de un agente borra su cabo suelto; la frase se ve solo junto a su glifo, así que una promesa con la sesión abierta sigue en 💬 sin frase; el código entre backticks no cuenta y una negación ("nada pendiente", "nothing left") anula la frase; `[agent_state.loose_end]` guarda `kind`, `text` (hasta 200 caracteres) y `time`; los glifos llevan U+FE0F (⏸️, ✂️) para ocupar dos columnas como 🤖 y 💬; una integración de `claude` anterior queda desactualizada en `doctor` hasta reinstalarla. |
| `mcp-server` | `wt mcp serve`: un servidor MCP por stdio, que arranca el cliente del agente y muere con él, con la primera fase de `0003` §9. Herramientas de lectura y memoria: `list_repos`, `list_sessions`, `get_session`, `list_profiles`, `list_agents`, `list_launchers`, `resume_session` (ruta, brief y comando de retomar, sin abrir nada), `update_session_context`, `append_session_note` y `set_session_status`. Los recursos `wt://session/{repo}/{name}/context`, `…/journal` y `…/logs/{evento}`, y el prompt `handoff`. Cada herramienta llama a la misma operación que su comando, devuelve el mismo documento `wt.*.v1` como salida estructurada y traduce el exit code a un error con código. `[mcp] tools` elige qué grupos expone. Cómo se registra el servidor en cada agente (documentado, o sumado a `wt agent install`) y si se usa el SDK oficial de Go o una implementación propia del protocolo lo decide el propose. Al implementarlo se fijó: un servidor MCP propio por stdio, sin dependencias, que habla `2025-06-18`, `2025-11-25` y `2026-07-28`, con el SDK oficial de Go (`go-sdk` v1.9.0) solo como cliente de referencia en los tests (con el SDK en el binario, `git-wt` pasaba de 8,8 a 15,0 MB por su transporte HTTP; con el propio, 9,0 MB); el registro solo documentado, con el `mcp add` de cada agente en `wt mcp --help` y el README, sin que `wt` escriba la config de un agente; `update_session_context` reemplaza una sección (`goal`, `decisions`, `next_step`, `links`) y no el archivo entero; el marcador de `set_session_status` tiene la fuente `mcp`, que los hooks de los agentes respetan; `list_profiles`, `list_agents` y `list_launchers` son el `wt.config.list.v1` filtrado, con `default_profile` y `agent` adelante; las herramientas se listan ordenadas por nombre (`2026-07-28` pide un orden determinista); el servidor contesta lo que ya leyó antes de salir cuando se cierra su stdin; los logs de los recursos son los de los hooks de fondo (`post-cd`, `post-remove`, `post-merge`, `post-commit`) y `launch`, porque `post-create` no deja log. | Es la primera mitad del objetivo del milestone, y la más segura: un agente lee y lleva su propia memoria sin parsear texto. Necesita la capa de operaciones (ver las reglas), la memoria de `session-context` y el estado de los dos anteriores. |
| `mcp-orchestration` | La segunda fase de `0003` §9, como delta de `mcp-server`: `create_worktree`, `create_session`, `launch_session`, `sync_worktrees` y `close_session`. `create_*` y `sync_worktrees` admiten `dry_run`; `close_session` es destructiva, con `dry_run` por defecto y `confirm: true` para ejecutar; `launch_session` acepta launchers y agentes solo por nombre, de la config del usuario, nunca un comando. El campo `prompt` de `[agents.<nombre>]`, para que la sesión nueva arranque con una tarea, y su equivalente en la CLI si el propose lo justifica. No existen `approve_hooks`, `merge` ni "correr un comando en el worktree". Al implementarlo se fijó: un grupo propio, `orchestration`, apagado por defecto (`mcp.tools` sigue en `read`, `sessions`); `prompt` en `[agents.<n>]`, con la variable `{prompt}` válida solo ahí, que se suma después de `command` y `context` solo en una conversación nueva (implica `--fresh`), con `wt create --prompt` y `wt resume --prompt` en la CLI; la tarea llega a una terminal nueva por un archivo en `<common>/wt/prompts/` que `wt session run --prompt-file` lee y borra, nunca en el argv del launcher; `create_session` y `launch_session` abren solo la terminal (`launcher`, o la del perfil; sin ninguna, código 2), nunca el editor del perfil; los hooks corren como con `--json`, con los bloqueantes en su log (el recurso `logs` sirve ahora todos los eventos) y código 8 si no están aprobados, sin `no_hooks`; `close_session` borra solo con `confirm: true`, nunca fuerza y rechaza el worktree del servidor (código 2); y todo launch saca `WT_SESSION`, `WT_SESSION_DIR` y `WT_CONTEXT_FILE` del entorno del launcher. El binario crece unos 85 KB (9,13 MB en `linux/amd64`). | Es lo que hace que un agente orqueste a otros, y lo de más riesgo para el usuario: un agente inducido por el contenido de un repo. Merece su propia revisión de límites, sobre un servidor ya probado. Lanza con los launchers y perfiles de M5 sin tocarlos. |
| `dashboard` | `wt dash`: un tablero de sesiones (TUI con `bubbletea`, la segunda después del picker) sobre las del repo actual o, con `--all-repos`, de todos: marcador, estado del agente, cabo suelto, siguiente paso y último uso, refrescado releyendo los registros y git cada pocos segundos. `run.toml` (pid y hora de inicio) mientras corre un agente que lanzó `wt`, tratado como pista, llega acá desde `agent-integrations`. Acciones: retomar (sale y te deja parado, como `wt resume`), lanzar (`--in` con un launcher), anotar (una nota al diario) y cerrar (`wt remove` con confirmación). Sin terminal, error de uso. Al implementarlo se fijó: las acciones son letras (`Enter`, `l`, `n`, `x`, `r`, `q`) y `/` abre el filtro del picker; `l` muestra la lista de launchers que son terminales, con la del perfil primero, abre solo la terminal (nunca el editor del perfil) y el tablero sigue abierto; `x` pregunta `[y/N]` con lo que haría `wt remove`, nunca fuerza y rechaza el worktree donde corre `wt dash` (con la pista `wt remove @`); `run.toml` guarda el agente, el pid del intérprete (`sh` o `cmd.exe`) y la hora de inicio, "vivo" es solo que el pid existe, y `run` (`agent`, `pid`, `started`, `alive`) está en `wt.list.v1` y `wt.session.v1`, así que MCP también lo ve; la columna AGENT dice `stopped` (run muerto), `working`/`waiting` (hooks) o `running` (run vivo), en ese orden; las filas van por último uso, como el picker de `wt resume`, con los registros releídos cada 2 s y git cada 10 s (`r` fuerza las dos); los hooks de `l` y `x` corren como con `--json`, con su salida en el log; `Enter` corre `wt resume` después de cerrar el tablero, que no cierra si la shell integration no está activa; y `q`/`Esc` salen con 0 y `Ctrl-C` con 130, esperando una acción en curso. El binario crece unos 128 KB (9,21 MB en `linux/amd64`). | Es la vista humana de todo el milestone: muestra lo que producen los cinco anteriores, y sus acciones reusan la capa de operaciones que usa MCP. Va último porque es el único que lee de todos. |

Cuatro reglas del corte:

- **La capa de operaciones va antes de `mcp-server`, fuera de change.** Como fija `0003` §9, la lógica que hoy vive en `internal/cli` mezclada con cobra se extrae a una capa reutilizable, comando por comando y solo para los que necesita un segundo adaptador (MCP o `dash`). No cambia nada visible, así que va en uno o más PRs `refactor/` a `m6/orchestration`, entre `agent-loose-ends` y `mcp-server`. Las pruebas de `internal/cli` son la red y no cambian.
- **Sin instalar nada, `wt` hace lo de hoy.** Ningún change escribe en la config de un agente sin `wt agent install`, el servidor MCP solo corre si un cliente lo arranca, y los `--json` solo suman campos (`wt.session.v1` y `wt.list.v1` no cambian de versión).
- **Sin daemon ni red.** El estado en vivo es lo que escriben los hooks y `run.toml`, leído de disco cada vez; `dash` refresca releyendo. Nada sale de la máquina y no se guarda ninguna transcripción.
- **`.wt.toml` no aprende nada en M6.** `[mcp]` y las integraciones son solo del usuario, como los agentes, launchers y perfiles.

Fuera de los changes, y antes del PR `release/v1.1.0`: `tools/relcheck` (`Milestones`) y la tabla de [`0002`](../decisions/0002-versionado-y-releases.md) suman M7 (`1.2.0`), en un PR `ci/` a `main`. Sin eso, el primer PR después de publicar `v1.1.0` falla en `relcheck` (consecuencia de `0003`). Hecho el 2026-12-11, en el PR #63.

#### `agent-loose-ends`, punto de partida

Cómo se apoya en lo que ya existe:

- **Señales de Claude Code**, verificadas contra la [referencia de hooks](https://code.claude.com/docs/en/hooks) el 2026-11-27 y de nuevo el 2026-12-06. Todos los eventos reciben `session_id`, `transcript_path` y `cwd`.
  - `Stop` trae `last_assistant_message`, el texto final del turno. Alcanza para ⏸ y 💬, así que la v1 no lee el transcript: la doc avisa que se escribe de forma asíncrona y puede ir atrasado.
  - `StopFailure` se dispara cuando el turno termina por un error de API, con el tipo de error como matcher (`rate_limit`, `overloaded`, `billing_error`, `server_error`, `max_output_tokens`, `unknown`, entre otros). Es la fuente de ✂, en vez de buscar "usage limit" en el texto. Trae `error`, `error_details` y un `last_assistant_message` que es el texto del error (`API Error: Rate limit reached`). Al implementarlo, ✂ aparece en el momento, sin esperar el cierre.
  - `SessionEnd` trae el motivo del cierre (`clear`, `resume`, `logout`, `prompt_input_exit`, `other`), no puede bloquear y comparte un presupuesto de 1,5 segundos.
  - `UserPromptSubmit` y `SessionStart` (`source`: `startup`, `resume`, `clear`, `compact`, `fork`) son los que `agent-integrations` usa para el 🤖.
- **Se clasifica en cada `Stop`, se promueve en `SessionEnd`.** `Stop` corre al final de cada turno, no solo al cerrar. Mientras la sesión vive, el marcador sigue siendo el 💬 de `agent-integrations` (el agente te espera), y el hook guarda en el registro cómo terminó el turno. En `SessionEnd`, ese resultado pasa al marcador: ⏸, 💬 si fue una pregunta, ✂ si el marcador seguía en 🤖 (se cerró a mitad de turno), o nada. Si la terminal muere sin `SessionEnd`, el último `Stop` ya dejó el detalle guardado.
- **Dónde se guarda**, según [`0003`](../decisions/0003-orquestacion-de-sesiones.md): el marcador con `wt mark`, en el `session.toml` del worktree, no en `git config`. El detalle va en `[agent_state]`, que es de la integración, y no en `wt var`, que es del usuario: el tipo (`pending`, `question`, `interrupted`), la frase detectada (truncada) y la hora. El id de sesión ya lo guarda `agent-integrations` como `[agent_state].resume_ref`, así que el "`claude --resume <id>`" de la idea es `wt resume <name>`, sin nada nuevo.
- **El marcador del usuario se respeta.** El hook solo pisa o limpia un marcador que puso un agente. `branch-state` ya guarda quién lo puso en `marker.source` (`user` para `wt mark`), y `agent-integrations` escribe ahí el nombre del agente.
- **Reglas**: una tabla fija de frases en español e inglés en el código, con tests ("queda pendiente", "lo dejo para después", "en un próximo paso", "TODO", "FIXME", "follow-up", "I'll leave", "left for later", "next step would be", …). Miran solo el final del último mensaje. Una pregunta es un final en `?` o un `¿…?` en ese tramo; que nadie la contestó lo garantiza el `Stop`.
- **El hook nunca rompe la sesión del agente**: ante cualquier error (stdin vacío o corrupto, registro ilegible) no escribe nada y sale con 0. Tiene que entrar holgado en el presupuesto de `SessionEnd`.
- **`--json`**: `wt.list.v1` y `wt.session.v1` suman los campos sin cambiar de versión, con palabras y no emojis.
- **Otros agentes** (Codex, Copilot, Gemini, OpenCode): lo que permita el mecanismo de cada uno en `agent-integrations`. El que no exponga el último mensaje marca solo ✂ y 💬 con lo que tenga, o nada.
- **Copilot, en pausa.** Se propuso `copilot-loose-ends` ([PR #57](https://github.com/jMautone/worktree-manager/pull/57)) y el autor lo pausó el 2026-12-06, sin aplicarlo, porque con lo que dan sus hooks aporta poco. Según la [referencia de hooks de Copilot CLI](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-hooks-reference) (copia del 2026-10-27), `agentStop` no trae el último mensaje, solo `transcriptPath` y `stopReason`, y el transcript (`events.jsonl`) no está documentado ([github/copilot-cli#3551](https://github.com/github/copilot-cli/issues/3551) pide formalizarlo). Sin el mensaje no hay ⏸️ ni frase de pregunta; lo único posible hoy es ✂️, con `errorOccurred` no recuperable de `model_call` o `system`, o con `sessionEnd` por `error`, `abort` o `timeout`. Se retoma cuando Copilot exponga el mensaje final en un campo documentado. El PR cerrado deja el diseño para ese momento: una fila por agente en `integration` con sus fuentes de cabos sueltos (mensaje, fallo, cierre cortado), para sumar Copilot u otro agente sin tocar la clasificación.
- **Fuera de alcance**: resumir sesiones con un LLM, escanear historial viejo que no pasó por el hook, y un comando propio tipo `wt loose-ends` (alcanzan `list`, `dash` y `statusline`).

Escenarios de partida para la spec, con transcripts inventados de "Mate & Co." como fixtures:

- El último mensaje dice "Queda pendiente el test de expiración del token" y la sesión se cierra: queda ⏸, con esa frase en el registro.
- El turno termina con `StopFailure` por `rate_limit`: queda ✂.
- El último mensaje es "¿Borro las notas viejas o las archivo?" y la sesión se cierra sin respuesta: queda 💬.
- El último mensaje es un resumen sin promesas ni preguntas y la sesión se cierra: no queda marcador del agente.
- El agente vuelve a trabajar en el worktree marcado: el marcador pasa a 🤖.
- El hook recibe un JSON corrupto: no marca nada y sale con 0.
- El usuario había puesto su propio `wt mark`: el hook no lo toca.

### M7, desglosado en changes

Tres cortes, el núcleo que fija D9: dos de contrato (`docs-generation`, `distribution`), que cumplen el objetivo del milestone, y uno de producto (`llm-commits`), el de más valor diario. El resto de lo que `0003` puso en M7 (el resumen automático de contexto y `forge`) queda en las ideas registradas, abajo, y se decide al cerrar `llm-commits`. Rama del milestone: `m7/product` (D16).

| Change | Entrega | Por qué en ese orden |
|---|---|---|
| `docs-generation` | Una referencia por comando que sale del mismo árbol de cobra que `--help`, como delta de `cli-contract`: páginas man (`git-wt(1)`, `git-wt-create(1)`, …), así que `man git-wt-create` y `git wt --help` (git busca `man git-wt`) andan; una página Markdown por comando en el repo; y un chequeo en CI que falla si lo generado no está al día. De paso, el texto del help se revisa para leerse fuera de la terminal, y lo que hoy solo vive en las specs y le sirve al usuario (exit codes, `--json`, variables de entorno) entra al help. Sin sitio web (D15). La dependencia nueva (`cobra/doc` con `go-md2man`) se registra en el design. | No depende de nada, y sus páginas man las empaqueta `distribution`. Es el más chico, y el que deja el help en condiciones antes de que lo lea alguien más. |
| `distribution` | Instalar con el gestor de cada OS: `brew install jmautone/tap/git-wt` (un cask de un tap propio, que GoReleaser genera con `homebrew_casks`, porque `brews` está deprecado desde v2.10), `scoop install git-wt` desde un bucket propio y `winget install` por un PR a `winget-pkgs`. Los paquetes instalan las páginas man y las completions, y muestran la línea de `wt shell init`. Una spec mínima (capability nueva, `distribution`) fija qué trae cada archivo del release (D11). Firma sin costo (D10): macOS sin firma, con un hook del cask que saca la cuarentena (`xattr`) y los pasos de Gatekeeper en el README; Windows firmado por SignPath Foundation si aprueba el proyecto, y si no, sin firma; `checksums.txt` en todos. | Es el objetivo del milestone. Necesita las páginas man de `docs-generation`. Lo que no es código (los repos del tap y del bucket, un token con escritura en ellos como secret de Actions, el fork de `winget-pkgs` y la solicitud a SignPath) arranca el día uno, en paralelo con `docs-generation`, porque sus plazos no dependen del proyecto. |
| `llm-commits` | El mensaje de `wt step commit`, `wt step squash` y `wt merge --squash` escrito por un agente que el usuario ya tiene, como delta de `merge-steps` y `agents`. Un campo nuevo de `[agents.<nombre>]` (el nombre lo fija el propose) dice cómo correrlo en una sola vuelta, con presets para los cinco (`claude -p`, `codex exec`, `gemini -p`, `copilot -p`, `opencode run`). `--generate` (o una clave de la config del usuario, nunca de `.wt.toml`) arma el prompt con el diff, los mensajes de la rama y los últimos títulos de la base, y abre el editor de git con la propuesta (D12). Sin terminal, o con `--json`, solo con `--generate` explícito, y commitea lo generado. Un tope de tamaño del diff, `--dry-run` que muestra el prompt sin correr el agente, y `doctor` que verifica el comando. `wt` no llama ninguna API ni suma ningún pago: corre el comando configurado, con el plan del agente que ya tiene el usuario. | Necesita `merge-steps` (M4) y `agents` (M5). Va último porque es producto y no contrato, y porque deja listo el mecanismo de una sola vuelta que usaría el resumen de contexto. |

Tres reglas del corte:

- **Nada pago (D10).** Ningún change depende de una cuenta, un certificado o un servicio con costo: ni el Apple Developer Program, ni un certificado OV, ni Azure Artifact Signing. Si SignPath no aprueba el proyecto, Windows también sale sin firma.
- **Sin pedirlo, `wt` hace lo de hoy.** `llm-commits` solo corre un agente con `--generate` o con la clave de la config del usuario; nunca por defecto y nunca desde `.wt.toml`, porque manda el diff a un proveedor.
- **`wt` nunca ejecuta lo que devuelve el agente.** La salida de `llm-commits` es solo un mensaje de commit, que el usuario revisa en el editor cuando hay terminal.

### Ideas registradas para milestones sin desglosar

Ideas aceptadas para el roadmap cuyo milestone todavía no tiene tabla. Cada una entra a la tabla de su milestone cuando abre, con su lugar en el orden; hasta entonces, esto fija qué es, de qué depende y qué queda por decidir (§9).

| Change | Milestone | Entrega | Depende de |
|---|---|---|---|
| `context-summary` | M7, se decide al cerrar `llm-commits` | El "resumen automático de contexto" de `0003`, como delta de `session-context`: `wt context summarize` (el nombre lo fija el propose) le pide al agente de una sola vuelta que actualice el Siguiente paso de `context.md` y sume una nota al journal. Lee solo lo que `wt` ya guarda (el contexto, el journal, el último mensaje que registra el hook) y el diff, nunca una transcripción (D13). Primero el comando a mano; el disparo en el cierre de la sesión, opt-in. | El mecanismo de una sola vuelta de `llm-commits`, `session-context` y `agent-integrations` (M6) |
| `forge-checkout` | M7, se decide al cerrar `llm-commits` | `wt create pr:123` (y `mr:45`, también `<repo>:pr:123`): un worktree con el código de un PR, solo con git (`refs/pull/N/head` en GitHub y Gitea, `refs/merge-requests/N/head` en GitLab), sin API ni token. La forge sale de la URL del remoto. La rama local se llama `pr-123` salvo `-b`. | `create-worktree`, `cross-repo-resolution` |
| `forge-status` | 1.3 o nunca (D14) | El estado del PR y del CI en `list --full`, `dash`, `statusline` y MCP, delegando en `gh` y `glab` como datos de config, con el resultado guardado en el registro y refrescado solo a pedido, porque `wt list` no contacta remotos (`list-worktrees`). Es lo que más mantenimiento pide del plan. | `list-worktrees`, `dashboard`, `mcp-server` |

### Definición de "listo" por milestone

Un milestone no está cerrado hasta que: los tests pasan en la matrix de 3 OSes, `wt doctor` no reporta nada roto, las specs están sincronizadas a `openspec/specs/`, y **lo usaste una semana en macOS sin volver a v0.9**.

### Versiones

Cada milestone sale como un minor. Sus changes se juntan en una rama `mN/<slug>` y llegan a `main` juntos, con el final del milestone; un `fix/` a `main` publica una pre-release de ese minor (`v0.4.0-alpha.N`). El detalle está en [`0002-versionado-y-releases.md`](../decisions/0002-versionado-y-releases.md) y [`0004-rama-de-milestone.md`](../decisions/0004-rama-de-milestone.md).

| Milestone | Versión |
|---|---|
| M1 | `0.1.0` |
| M2 | `0.2.0` |
| M3 | `0.3.0` |
| M4 | `0.4.0` |
| M5 | `1.0.0` |
| M6 | `1.1.0` |
| M7 (opcional) | `1.2.0` |

---

## 8. Non-goals de v1

- Portar código de v0.9. Se lee como referencia; no se traduce.
- Soportar PowerShell 5.1 o Windows sin PowerShell 7.
- Reemplazar a git. `wt` orquesta git, no lo reimplementa (sin libgit2).
- Colaboración multi-usuario, sincronización de estado entre máquinas, o servicio remoto.
- Integración con forges (PR, CI) antes de M7. Es caro de mantener y opcional.
- Sesiones sin worktree, o varias sesiones sobre un mismo worktree. En v1 la relación es 1:1.
- Guardar transcripciones de los agentes. `wt` guarda la memoria curada de la sesión; el historial es de cada agente.
- Un daemon o proceso residente. El estado vive en archivos y se deriva de git cada vez.
- Soporte de nushell en v1.

## 9. Decisiones abiertas

| # | Decisión | Recomendación | Bloquea |
|---|---|---|---|
| D1 | Formato de config: TOML o JSON | **TOML**: admite comentarios, y una herramienta con config rica los necesita. v0.9 usaba JSON, pero en greenfield no hay compatibilidad que preservar. | `config-layers` (M1) |
| D2 | ¿`wt list` muestra todos los repos por defecto, o solo el actual? | Solo el actual, con `--all-repos` para el workspace. Menos sorpresa y más rápido. | `list-worktrees` (M1) |
| D3 | Nombre del directorio de worktrees por defecto | `{repo_parent}/{repo}.worktrees/{name\|sanitize}`: el layout de v0.9 (que usaba `{name}`), más `sanitize`. Con `{name}` y no `{branch}`, `wt cd <name>` encuentra lo que creaste aunque uses `-b` o `branch_prefix`. Decidido en `create-worktree`. | `path-templates` (M1) |
| D4 | ¿`wt` gana sobre `wt.exe` en Windows, o se instala como `wtm`? | La función de shell gana; es lo que ya pasa en v0.9 sin fricción. Costo residual: tipear `wt.exe` para Windows Terminal. | `shell-integration` (M1) |
| D5 | ¿Los cabos sueltos van dentro de `agent-integrations` o en un change propio? | **Change propio, `agent-loose-ends`, justo después de `agent-integrations`**, como delta de la misma capability, sin sumar una. `agent-integrations` ya instala hooks para cinco agentes; las reglas de detección y sus fixtures merecen su propia spec y su propia revisión, y la v1 es solo para Claude Code. Decidido en el desglose de M6. | `agent-loose-ends` (M6) |
| D6 | ¿⏸ y ✂ son los definitivos? ¿Qué muestran `--no-color` y `--json`? | **Sí**, junto a 🤖 y 💬, en la salida para humanos (`list`, `dash`, `statusline`). `--json` usa palabras (`working`, `waiting`, `pending`, `question`, `interrupted`), nunca emojis. `--no-color` no los cambia, porque solo apaga el color ANSI (`cli-contract`). Decidido en el desglose de M6. | `agent-loose-ends` (M6) |
| D7 | ¿Cuánto del final del último mensaje se mira? | **Los últimos 500 caracteres**, como constante en el código, con tests en el borde. Cubren el párrafo de cierre, que es donde aparecen las promesas, y dejan afuera un "TODO" citado en medio de un resumen largo. Decidido en el desglose de M6. | `agent-loose-ends` (M6) |
| D8 | ¿El marcador se limpia solo con una sesión nueva, o también con un commit nuevo en la rama? | **Solo cuando el agente vuelve a trabajar en el worktree** (el primer prompt, no el solo hecho de abrir la sesión), o a mano con `wt mark`. Un commit no prueba que la promesa se cumplió, y verlo pediría un hook de git que `wt` no instala. Decidido en el desglose de M6. | `agent-loose-ends` (M6) |
| D9 | ¿Qué alcance tiene M7? | **El núcleo: `docs-generation`, `distribution` y `llm-commits`.** El resumen de contexto y `forge` quedan en las ideas registradas de §7 y se deciden al cerrar `llm-commits`. Decidido en el desglose de M7. | M7 |
| D10 | ¿Se firman los binarios, y con qué? | **Nada pago.** macOS sin firma, con el hook del cask que saca la cuarentena y los pasos de Gatekeeper en el README; Windows con SignPath Foundation si aprueba el proyecto, y si no, sin firma; `checksums.txt` siempre. Decidido en el desglose de M7. | `distribution` (M7) |
| D11 | ¿`distribution` es un change de OpenSpec o PRs `ci/` fuera de change? | **Un change**, con una spec mínima de qué trae cada archivo del release, para que quede en el contrato y en el CHANGELOG. Decidido en el desglose de M7. | `distribution` (M7) |
| D12 | ¿El mensaje generado pasa siempre por el editor? | **Sí cuando hay terminal.** Sin terminal, o con `--json`, solo con `--generate` explícito, y commitea lo generado. Nunca por defecto. Decidido en el desglose de M7. | `llm-commits` (M7) |
| D13 | ¿El resumen de contexto lee la transcripción del agente? | **No**: solo lo que `wt` ya guarda y el diff, porque la transcripción es del agente (§8). Primero el comando a mano; el disparo en el cierre, opt-in. Decidido en el desglose de M7. | `context-summary` |
| D14 | ¿Qué parte de `forge` entra en 1.2? | **A lo sumo `forge-checkout`**, que es solo git. `forge-status` va a 1.3 o no se hace. Decidido en el desglose de M7. | `forge-checkout`, `forge-status` |
| D15 | ¿Las docs tienen un sitio web? | **No**: Markdown en el repo y páginas man. Decidido en el desglose de M7. | `docs-generation` (M7) |
| D16 | ¿Cómo se llama la rama de M7? | **`m7/product`**, del nombre del milestone. Decidido en el desglose de M7. | M7 |

## 10. Riesgos

| Riesgo | Mitigación |
|---|---|
| La shell integration se comporta distinto en cada shell y se vuelve un pozo de bugs | Está en M1 a propósito, con tests por shell real en CI. Si va a fallar, que falle temprano. |
| El rewrite nunca cruza el umbral de "ya es mejor, me cambio" y muere al 70% | M1 tiene como criterio de cierre "una semana sin volver a v0.9". El umbral es explícito y temprano. |
| Windows se verifica poco porque el desarrollo es en macOS | Matrix de CI en los 3 OSes desde el primer change; las tareas que requieren verificación manual en Windows se marcan como tales. |
| El alcance crece hacia worktrunk y nunca termina | 1.0 cierra en M5; M6 y M7 son posteriores, y M7 es opcional. El diferencial está en M2, no en M4-M7. |
| Abrir terminales de forma portable se vuelve el nuevo pozo de bugs | Contrato mínimo (directorio + argv), presets como datos, plugins para lo raro, y verificación manual **[macOS]** y **[Windows]** en `launchers`. |
| Las frases de `agent-loose-ends` marcan de más (un resumen que menciona un "TODO" del código) y el marcador deja de creerse | Solo el final del último mensaje, una tabla fija de frases con tests de falsos positivos, y un marcador que es una pista, no bloquea nada y se pisa en el turno siguiente. |
| Un agente conectado por MCP, inducido por el contenido de un repo, borra o lanza lo que no debe | Destructivas en `dry_run` por defecto con `confirm`, launchers y agentes solo por nombre de la config del usuario, grupos de herramientas configurables y ninguna herramienta que apruebe hooks. |
