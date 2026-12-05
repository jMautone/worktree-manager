# Proposal: aliases-plugins

## Why

Hoy, lo que repito en cada worktree vive fuera de `wt`: un alias de zsh para levantar el dev server, otro distinto en el `$PROFILE` de pwsh, y un puerto que elijo a mano para que dos worktrees no choquen. Ninguno sabe en qué rama estoy, y cada máquina tiene su versión. Lo que necesita más que una línea (un script que arma una base de datos por rama, un reporte de PRs) tampoco tiene dónde engancharse: no hay forma de que `wt algo` corra algo que no sea un comando de `wt`.

`aliases-plugins` responde "¿cómo extiendo `wt` sin tocar su código?" con los dos mecanismos de git: aliases en la config del usuario (`wt dev` corre una línea de shell con las variables del worktree, `{branch|hash_port}` incluida) y subcomandos externos (`wt pr` corre `wt-pr` si está en el `PATH`). Es el último change de M5: cierra la superficie de 1.0 y suma su sección a `wt doctor`, que ya existe.

## What Changes

**Se agrega**

- **`[aliases]` en el archivo del usuario**: una tabla `nombre = "plantilla"`. `wt <alias> [<arg>...]` renderiza la plantilla y la corre como una línea del intérprete de `-x` (`sh -c` en macOS y Linux, `cmd.exe` en Windows), en el directorio actual (o el de `-C`), en foreground, con tu terminal, y sale con el exit code del comando, como `-x`.
  - Variables: `{args}` (los argumentos, cada uno escrito para que llegue como un argumento, como en `wt each`) y las del worktree actual que tienen los hooks en todos los eventos: `{repo}`, `{repo_parent}`, `{repo_path}`, `{name}`, `{branch}`, `{path}`, `{marker}` y `{var.<k>}`. Una plantilla sin `{args}` recibe los argumentos al final, como un alias `!` de git.
  - Fuera de un repo, un alias que no usa variables del worktree corre igual; uno que las usa falla con exit 3.
  - `--dry-run` imprime `would run <línea> in <dir>` y no corre nada; `--json` es un error de uso (exit 2), como en `wt each`.
- **Subcomandos externos `wt-<x>`**: `wt <x> [<arg>...]`, cuando `<x>` no es un comando de `wt` ni un alias, corre el programa `wt-<x>` del `PATH` (con `PATHEXT` en Windows) con los argumentos tal cual, en el directorio actual, en foreground, y sale con su exit code. `--dry-run` y `--json` se comportan como con un alias.
- **Precedencia fija**: comando de `wt` > alias > `wt-<x>`. Un alias o un `wt-<x>` con el nombre de un comando de `wt` nunca corre, y no es un error de config: así una versión nueva de `wt` que suma un comando no rompe tu config. `doctor` lo avisa. Los `wt-launch-<x>` son plugins de launcher y no son subcomandos.
- **`wt help <alias>`** imprime su plantilla, y **`wt help <x>`** de un externo, la ruta del programa.
- **Completions**: después de los comandos de `wt`, los aliases (descripción `alias`) y los externos del `PATH` (descripción `external command`). Para los argumentos de un alias o un externo, lo que la shell ofrece por defecto (archivos).
- **`wt doctor`**: dos secciones nuevas, `aliases` (una línea por alias, `warning` si lo tapa un comando de `wt`) y `external` (una línea por `wt-<x>` encontrado en el `PATH`, `warning` si lo tapa un comando o un alias), entre `profiles` y `repository`.
- **Filtros de plantilla** `hash_port` y `codename(n)`, en todas las plantillas (rutas, hooks, agentes, launchers y aliases):
  - `hash_port`: un puerto entre 10000 y 19999, determinístico, igual en todos los OS (FNV-1a de 32 bits del texto, módulo 10000, más 10000). `{branch|hash_port}` da un dev server por worktree sin choques.
  - `codename(n)`: un nombre de `n` palabras (1 a 8, 2 si se escribe `codename` sin paréntesis) separadas por `-`, `n-1` adjetivos y un sustantivo de dos listas fijas de 256 palabras que la spec publica: `{branch|codename(2)}` de `feat` es `pink-gorilla`.
  - Un filtro puede llevar un argumento entero entre paréntesis; solo `codename` lo acepta.
- **Clave de config**: `aliases`, una tabla de strings, sin variable `WT_*`, fuera de `.wt.toml`.

**Se modifica**

- **`cli-contract`**: un comando desconocido es un error de uso solo si tampoco es un alias ni un `wt-<x>`; los flags globales después del nombre de un alias o un externo son suyos, como en `wt each`; la excepción de exit codes de `-x` se extiende a aliases y externos; `wt help` acepta un alias o un externo.
- **`path-templates`**: la sintaxis suma filtros con argumento.
- **`config-layers`**: la fila de `aliases` en "Configuration keys".
- **`shell-integration`**: "Completions" suma aliases y externos.
- **`doctor`**: el orden de las secciones suma `aliases` y `external`.
- `docs/design/product.md`: §4 (la fila de `wt <alias>`), §5 (la tabla de filtros) y la fila de `aliases-plugins` en "M5, desglosado en changes" (ver "Diferencias con el desglose").

**Se quita**

- Nada. Esquemas JSON: ninguno nuevo; `wt.doctor.v1` solo suma valores de `section`.

## Diferencias con el desglose

La fila de `aliases-plugins` en `docs/design/product.md` §7 dice qué entra pero no cómo. Las marcadas con **(decidir)** son las que más conviene que mires:

- **(decidir) Un alias es una línea de shell, nada más.** Git tiene dos clases de alias: `co = checkout` (se expande a otro comando de git) y `!cmd` (una línea de shell). Propongo solo la segunda: el ejemplo de §5 ya es una línea de shell, y para abreviar un comando de `wt` alcanza con un alias de tu shell (`alias wn='wt create --agent'`), que además mueve la shell, cosa que un alias de `wt` que corre en un proceso hijo no puede. La alternativa es sumar `wt:` (o sin `!`) para aliases que expanden a argumentos de `wt`, con su propio camino para el directive de `cd`.
- **(decidir) Un alias corre en el directorio actual, no en la raíz del worktree.** `npm run dev` en `web/` de un monorepo tiene que correr en `web/`. Git corre sus `!` en la raíz y después tuvo que sumar `GIT_PREFIX` para recuperar el directorio. Quien quiera la raíz escribe `cd {path} && ...`. La alternativa es la raíz, como los hooks y `wt each`.
- **(decidir) Un nombre tapado no es un error.** Un alias o un `wt-<x>` con el nombre de un comando de `wt` (hoy o en una versión futura) nunca corre, sin fallar ningún comando, y `wt doctor` lo marca como `warning`. La alternativa, que la config sea inválida, rompería todos los comandos el día que `wt` sume uno con el nombre de tu alias.
- **(decidir) Los externos no mueven la shell.** Un `wt-<x>` corre sin `WT_DIRECTIVE_CD_FILE` ni `WT_PREVIOUS_DIR`, como `-x`, los hooks y los agentes: el protocolo de la función `wt` sigue siendo interno y no pasa a ser contrato público. Un externo que quiera dejarte en un worktree imprime la ruta y vos hacés `wt cd`. La alternativa es documentar el directive como API de plugins, algo que se puede sumar después sin romper nada.
- **(decidir) `hash_port` y `codename` son nuestros, no los de worktrunk.** worktrunk calcula `hash_port` con el hasher por defecto de Rust y `codename` con listas de un crate externo; ninguno de los dos se puede reproducir leyendo una spec, y la nuestra tiene que serlo (en Go, igual en los tres OS y estable entre versiones). Propongo FNV-1a de 32 bits para `hash_port` y SHA-256 con dos listas de 256 palabras propias, publicadas en la spec, para `codename`. Consecuencia: los puertos y nombres no coinciden con los de worktrunk.
- **`{args}` con filtros** aplica los filtros a cada argumento antes de escribirlo: `{args|lower}`.
- **`--no-color` antes de un alias o un externo** pone `NO_COLOR=1` en su entorno, la convención que la mayoría de las herramientas ya respeta.
- **Leer la config para un nombre desconocido**: `wt lsit` ahora lee la config (para buscar un alias) antes de decir que el comando no existe. Con una config inválida, el error es el de la config (exit 1). Los comandos de `wt` no leen nada de más ni recorren el `PATH`.

El change actualiza esa fila de §7.

## Capabilities

### New Capabilities

- `aliases-plugins`: los aliases de `[aliases]` (nombres, variables, `{args}`, dónde y cómo corren, exit code), los subcomandos externos `wt-<x>` (búsqueda, argumentos, exit code), la precedencia entre comandos, aliases y externos, `--dry-run` y `--json` con ellos, y `wt help` de un alias o un externo.

### Modified Capabilities

- `cli-contract`: "Strict validation of commands, flags and arguments", "Global flags", "Exit codes" y "Help".
- `path-templates`: "Template syntax" (filtros con argumento), y dos requirements nuevos, "hash_port filter" y "codename filter".
- `config-layers`: "Configuration keys" (`aliases`).
- `shell-integration`: "Completions" (aliases y externos).
- `doctor`: "Checks and report" (las secciones `aliases` y `external`), y dos requirements nuevos, "Aliases check" y "External commands check".

## Non-goals

- **Aliases que expanden a comandos de `wt`** (`co = create`): ver "Diferencias con el desglose".
- **Aliases en `.wt.toml`**: un repo no declara aliases, porque serían código que corre sin aprobación (principio 4). Una tabla `[aliases]` ahí se ignora con la advertencia de siempre.
- **Completions propias de un externo** (git deja que `git-foo` traiga su función de completion): para sus argumentos, la shell ofrece archivos.
- **Que un externo mueva la shell**: ver "Diferencias con el desglose".
- **Listar aliases y externos en `wt -h`**: se ven en las completions, en `wt config get aliases` y en `wt doctor`. `git help -a` llegó tarde por la misma razón: recorrer el `PATH` en cada `-h`.
- **Aliases como argv sin intérprete** (`dev = ["npm", "run", "dev"]`): un alias es una línea, como un hook; el argv ya existe en los agentes y los launchers.
- **Más filtros** (`upper`, `replace`, `slice`): solo los dos que fija §5.

## Milestone

M5, sexto y último corte (`agents` → `sessions` → `launchers` → `profiles` → `doctor` → **`aliases-plugins`**). Ver la tabla "M5, desglosado en changes" en `docs/design/product.md` §7. Con él, M5 queda completo y lo que sigue es `release/v1.0.0`.

Rama del change: `v1.0/aliases-plugins`, desde la rama del milestone `m5/sessions`, y su PR va a `m5/sessions`. El change no publica versión: llega a `main` con `release/v1.0.0` ([`0004`](../../../docs/decisions/0004-rama-de-milestone.md)).

## Diferencias por OS

- **El intérprete de un alias**: `sh -c` en macOS y Linux, `cmd.exe` en Windows, como `-x`. `{args}` escribe cada argumento con las reglas de `wt each` de cada OS (comillas simples de `sh`; comillas del runtime de C de Microsoft más los operadores de `cmd.exe` escapados).
- **Encontrar un `wt-<x>`**: en Windows, con las extensiones de `PATHEXT`, y corre por `cmd.exe` para que un `wt-x.cmd` o `wt-x.bat` arranque por su nombre, como un agente; en macOS y Linux, un archivo ejecutable del `PATH`, sin intérprete.
- **Nombres**: un nombre de alias o de externo sigue la regla de los nombres de agentes (minúsculas, dígitos y `-`), así que `wt Dev` no encuentra `wt-dev` en un filesystem que no distingue mayúsculas (APFS, NTFS) y sí en ext4: es desconocido en los tres.
- **`hash_port` y `codename`** dan lo mismo en los tres OS: operan sobre los bytes UTF-8 del texto.
- **Exit code de un comando cortado por una señal**: 128 más la señal en macOS y Linux, como `-x`.

## Impact

- **Código**: en `internal/template`, filtros con argumento, `hash_port` y `codename` (con las listas); en `internal/config`, la clave `aliases`; un paquete nuevo `internal/extend` con las decisiones puras (resolver un nombre, armar la línea de un alias, listar los externos de un `PATH` ya leído); en `internal/cli`, el despacho antes de cobra, `wt help`, las completions y la corrida; en `internal/doctor`, las dos secciones. Ver `design.md`.
- **Dependencias nuevas**: ninguna (`hash/fnv` y `crypto/sha256` son de la biblioteca estándar).
- **Contrato público**: una clave nueva (`aliases`), dos filtros nuevos, dos secciones nuevas de `wt.doctor.v1`, y dos formas nuevas de invocar `wt` (alias y externo) con su exit code. Sin exit codes nuevos.
- **CI**: sin jobs nuevos. Todo se prueba in-process con repos reales y un `PATH` armado por el test con externos de prueba.
- **Documentación**: help de `wt` y de `wt config` (`aliases`, filtros); `README.md`; `docs/design/product.md` (§4, §5 y §7); `CHANGELOG.md`.
