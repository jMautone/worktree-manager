# Design: aliases-plugins

## Context

El por qué está en `proposal.md`, y el comportamiento en `specs/aliases-plugins/spec.md` y en los deltas de `cli-contract`, `path-templates`, `config-layers`, `shell-integration` y `doctor`. Lo que ya existe y moldea el diseño:

- **`cli.Run`** arma el árbol de cobra y lo ejecuta. La raíz tiene `Args: unknownSubcommand`, que hoy convierte cualquier palabra desconocida en `unknown command "x"` con sugerencias de cobra (`SuggestionsFor`, distancia 2). `jsonRequested` ya recorre los argumentos saltando los flags globales y el valor de `-C`, y corta en el primer comando: es la misma lectura que necesita el despacho.
- **`internal/template`** parsea `{var|filtro|...}` con `filters map[string]func(string) string`; un filtro no tiene argumentos y el mensaje de error lista `lower, sanitize` a mano. `ParseVars` acepta familias con prefijo (`var.<k>`).
- **`hook.TemplateVars(e)`** da las variables de un evento; `config.LauncherVars()` ya arma, sobre las de `pre-cd`, un conjunto para plantillas que no son de un hook. Las de "todo evento" más `{marker}` y `{var.<k>}` son exactamente las que pide un alias, más `{args}`.
- **`process.Line` y `process.ArgvLine`** escriben palabras para `sh` y para `cmd.exe` con las reglas de `wt each`; **`process.Run`** corre una línea con el intérprete de `-x` (Ctrl-C al hijo, exit code sin tocar, 128+señal en unix), y **`process.RunArgv`** corre un argv sin intérprete. `shell.ChildEnviron` ya saca `WT_DIRECTIVE_CD_FILE` y `WT_PREVIOUS_DIR`.
- **`(*app).lookPath`** (`cli/launchcmd.go`) busca un programa como lo hace un launcher: `PATH`, `PATHEXT` en Windows, bit de ejecución en unix.
- **`config.Key`** con `Validate`, `NoEnv` e `InRepo: false` ya da "clave del usuario, sin variable de entorno, ignorada con advertencia en `.wt.toml`"; `validateStringTable` valida una tabla de strings y `SubKeyError` nombra `<clave>.<subclave>` en el error.
- **`internal/doctor`** son funciones puras por sección sobre hechos que junta `cli/doctor.go`; `doctor.Sections` fija el orden.

## Goals / Non-Goals

**Goals:**
- Que los comandos de `wt` no paguen nada: ni leer la config de más ni recorrer el `PATH`. El despacho de aliases y externos ocurre solo cuando la primera palabra no es un comando.
- Que resolver un nombre, armar la línea de un alias y listar los externos sean decisiones puras, testeables sin git, sin filesystem y sin `PATH`.
- Que alias y externo corran por los mismos caminos que `-x` y los agentes (`process.Run`, `process.RunArgv`), sin un tercer modo de correr procesos.
- `hash_port` y `codename` reproducibles leyendo la spec: el test fija los valores de las tablas de la spec.

**Non-Goals:**
- Aliases a comandos de `wt`, completions propias de externos, el directive para plugins, aliases en `-h` (ver `proposal.md`).

## Decisions

### D1. Filtros con argumento en `internal/template`

El mapa de filtros pasa a describir cada filtro:

```go
type filter struct {
    fn       func(s string, n int) string
    arg      bool // acepta un argumento entero
    def      int  // valor sin argumento
    min, max int
}

var filters = map[string]filter{
    "sanitize":  {fn: plain(Sanitize)},
    "lower":     {fn: plain(strings.ToLower)},
    "hash_port": {fn: plain(HashPort)},
    "codename":  {fn: Codename, arg: true, def: 2, min: 1, max: 8},
}
```

`parseExpr` separa `nombre(arg)` (espacios permitidos adentro), valida el entero con `strconv.Atoi` y el rango, y guarda en `part.filters` un cierre `func(string) string` con el argumento ya fijado, así `Render` no cambia. El mensaje de filtro desconocido lista los nombres ordenados desde el mapa en vez de escribirlos a mano. Un argumento a un filtro que no lo acepta, o fuera de rango, es un `SyntaxError` cuyo `Part` es el filtro tal como se escribió (`sanitize(2)`, `codename(9)`), que es lo que la spec pide nombrar.

- `HashPort(s)`: `hash/fnv` `New32a`, `10000 + h%10000`, como string decimal.
- `Codename(s, n)`: `crypto/sha256`; posiciones `0..n-2` en `adjectives`, la `n-1` en `nouns`, saltando adjetivos repetidos al siguiente libre. Las listas viven en `internal/template/words.go` como `[256]string`, en el orden de la spec.

Test: tabla con los valores de la spec (`feat` → `15681`, `pink-gorilla`, ...), y un test que comprueba que cada lista tiene 256 palabras únicas, solo `[a-z]`, ordenadas, y sin palabras en común entre las dos (así `codename` nunca repite una palabra). Las tablas de la spec se generaron con el mismo algoritmo en Python; si la implementación en Go da otros valores, la que está mal es una de las dos y se corrige antes del archive.

Alternativa descartada: los algoritmos de worktrunk (`DefaultHasher` de Rust, listas de `petname`): no son reproducibles desde una spec y el hasher de Rust no promete estabilidad entre versiones.

### D2. La clave `aliases`

En `config.Keys`, después de `session.archive`:

```go
{Name: "aliases", Type: "table", Default: map[string]string{}, NoEnv: true,
 Validate: validateAliases}
```

`validateAliases` reusa `validateStringTable`, y por cada entrada, en orden, chequea el nombre con `ValidEntryName` (la regla de los agentes), que el valor no esté vacío ni sea solo espacios, y que parsee con `config.AliasVars()`; un error vuelve como `SubKeyError{Key: name}`, que `Resolve` nombra `aliases.<name>` con el archivo. `AliasVars()` es `hook.TemplateVars` de las variables de todo evento, más `{marker}`, `{var.<k>}` y `args`. Al no ser `InRepo`, `.wt.toml` ya la ignora con la advertencia de siempre, y `wt config get`/`list` ya saben mostrar una tabla de strings.

Alternativa descartada: una tabla con nombre (`aliases.<name>` como claves sueltas, como `agents`). Las tablas con nombre son tablas de tablas con campos; un alias es un solo string, y `validateStringTable` más "Table values" ya cubren `get`, `list` y `--json` sin código nuevo.

### D3. Paquete `internal/extend`: las decisiones

```go
type Kind int // Builtin, Alias, External, Unknown

type Resolution struct {
    Kind    Kind
    Name    string
    Line    string // del alias, como está escrita en la config
    Program string // ruta del externo
}

// Resolve aplica la precedencia de la spec. builtin dice si un nombre es
// un comando de wt; find busca un programa como lookPath.
func Resolve(name string, builtin func(string) bool, aliases map[string]string,
    find func(program string) (string, bool)) Resolution

// ValidName: la regla de los agentes y sin el prefijo launch-.
func ValidName(name string) bool

// Suggest: los nombres a distancia de Levenshtein <= 2, para el error.
func Suggest(name string, candidates []string) []string

// External es un wt-<x> encontrado; Externals se queda con el primero de
// cada nombre en el orden de PATH, filtra los inválidos y los launch-, y
// en Windows quita la extensión de PATHEXT.
type ExternalCommand struct{ Name, Path string }
func Externals(dirs []Listing, goos string, pathext []string) []ExternalCommand
```

La línea de un alias también es pura: `AliasLine(t *template.Template, values map[string]string, args []string, goos string) string`. Para `{args}` se suma a `template` un render con variables de lista:

```go
// RenderLists es Render con variables cuyo valor es una lista: los filtros
// se aplican a cada elemento y join arma el resultado.
func (t *Template) RenderLists(values map[string]string, lists map[string][]string,
    join func([]string) string) string
func (t *Template) Uses(name string) bool              // ¿aparece la variable?
func (t *Template) UsesOther(names ...string) bool    // ¿usa una variable que no es ninguna de names?
```

`join` es `process.ArgvLine(goos, words)` para no repetir las reglas de comillas; sin `{args}` en la plantilla, `AliasLine` agrega `" " + ArgvLine(args)` si hay argumentos. `ArgvLine` y no `Line`: un solo argumento también va entre comillas, porque es un argumento y no una línea.

Alternativa descartada: que `{args}` sea una variable string más, con los argumentos ya escritos. Los filtros se aplicarían a las comillas (`{args|sanitize}` rompería el escape), y la spec pide aplicarlos a cada argumento.

### D4. El despacho, antes de cobra

En `cli.Run`, antes de `root.ExecuteContext`:

1. `splitGlobal(args)` recorre como `jsonRequested`: los flags globales y el valor de `-C` hasta la primera palabra que no es flag. Devuelve los flags globales, el nombre y el resto.
2. Si no hay nombre, o el nombre es un comando (`root.Find` lo resuelve a un subcomando, o es `help`, `__complete`, `__completeNoDesc`), sigue cobra como hoy. Ningún comando de `wt` llega a leer la config ni el `PATH` por este camino.
3. Si no, parsea los flags globales con un `pflag.FlagSet` que declara los mismos cinco que la raíz (así `wt --bogus dev` es el mismo error de uso que hoy, y `-C` se valida igual), lee la config con la capa del repo del directorio (`loadConfig`, con sus advertencias) y llama a `extend.Resolve`, con `builtin` armado desde `root.Commands()` (nombres y `Aliases` de cobra, ocultos incluidos) y `find` = `a.lookPath("wt-"+name)` solo si `extend.ValidName(name)`.
4. `Unknown` devuelve el mismo `*Error` que `unknownSubcommand`, con las sugerencias de cobra más `extend.Suggest` sobre los aliases.

Correr (`cli/extend.go`):

- **Alias**: si la plantilla usa variables del worktree, `a.optionalRepository` (exit 3 con el nombre del alias si no hay repo) y los valores de "todo evento" del worktree que contiene el directorio, más `{marker}`/`{var.<k>}` del registro con la misma lectura que los hooks (y su advertencia si es ilegible). Sin variables del worktree, no se llama a git. Después `process.Run(dir, line, env, ...)` y el exit code como `exitStatus`, igual que `-x`.
- **Externo**: en unix `process.RunArgv(dir, append([]string{path}, rest...), ...)`; en Windows `process.Run(dir, process.ArgvLine("windows", ...), ...)`, el camino de los agentes, para que `.cmd` y `.bat` arranquen.
- **Entorno**: `shell.ChildEnviron(...)` (sin protocolo), más `NO_COLOR=1` con `--no-color`.
- **`--dry-run`**: `would run <line> in <dir>` con el mismo formato de `wt each`; para un externo, `<line>` es `process.ArgvLine(goos, argv)`.
- **`--json`**: el error de uso de `wt each`, con el hint adaptado.

Alternativa descartada: dejar que cobra falle y despachar en el `RunE` de la raíz. cobra parsea los flags antes de llamar a `RunE`, así que `wt dev --port 3` fallaría por `--port` desconocido; habría que poner `DisableFlagParsing` en la raíz y reimplementar sus flags.

### D5. `wt help <nombre>`

`helpCommand` ya maneja el tema desconocido; antes de devolver el error, si `args` es una sola palabra, hace la misma resolución que D4 (paso 3) y, para un alias o un externo, imprime la línea de la spec y sale con 0. `-h` después del nombre no pasa por acá: D4 lo deja en `rest`.

### D6. Completions

La raíz gana un `ValidArgsFunction` que, solo para el primer argumento (`len(args) == 0`), devuelve los aliases (`nombre\talias`) y los externos del `PATH` (`nombre\texternal command`) que empiezan con lo tipeado y que no son comandos ni, para los externos, aliases. cobra suma esto a los subcomandos que ya ofrece. Para `len(args) >= 1` (el usuario está completando argumentos de un nombre que cobra no conoce), devuelve `ShellCompDirectiveDefault`: la shell ofrece archivos. La config se lee con `loadConfigQuiet`; si falla, sin aliases. Como el despacho de D4 no corre para `__complete`, la completion nunca ejecuta un alias ni un externo.

A verificar al implementar (tarea 4.1): que cobra llama al `ValidArgsFunction` de una raíz con subcomandos y `Args` propio cuando el primer argumento no es un subcomando. Si no lo hace, el plan B es resolver en el `__complete` de `Run` antes de cobra, como D4.

### D7. `doctor`: dos secciones

```go
func Aliases(aliases map[string]string, builtin func(string) bool) []Check
func External(found []extend.ExternalCommand, builtin func(string) bool, aliases map[string]string) []Check
```

`doctor.Sections` suma `aliases` y `external` entre `profiles` y `repository`. `cli/doctor.go` arma los hechos: los aliases de la config ya cargada, y los externos con `os.ReadDir` de cada directorio del `PATH` pasado por `extend.Externals` (en unix, `lookPath` confirma el bit de ejecución de cada candidato). Con la config inválida, las dos secciones quedan afuera como las demás que dependen de la config, salvo `external`, que se arma igual sin aliases.

### D8. Docs y help

- `wt --help`: un párrafo al final de `rootLong` que dice que `wt <x>` también corre un alias de `[aliases]` o un `wt-<x>` del `PATH`, y apunta a `wt help <x>`.
- `wt config --help`: `aliases` y los filtros `hash_port` y `codename(n)`.
- `README.md`: una sección "Extending wt" con un alias y un externo de ejemplo.
- `docs/design/product.md`: §4 (fila de `wt <alias>`), §5 (tabla de filtros y el comentario de `[aliases]`) y la fila de `aliases-plugins` en §7 con las diferencias de `proposal.md`.

### Lo puro y lo efecto

| Puro (tests de tabla, cualquier OS) | Efecto (borde, `internal/cli`) |
|---|---|
| filtros y `RenderLists` (`template`), `validateAliases` (`config`), `extend.Resolve`, `ValidName`, `Suggest`, `Externals`, `AliasLine`, `doctor.Aliases`, `doctor.External` | `splitGlobal` + `FlagSet`, leer la config, `lookPath`, `os.ReadDir` del `PATH`, `optionalRepository` y el registro, `process.Run`/`RunArgv` |

### macOS y Windows

| | macOS / Linux | Windows |
|---|---|---|
| Alias | `sh -c <línea>`; `{args}` con comillas simples | `cmd.exe /d /s /c "<línea>"`; `{args}` con las reglas del runtime de C y `^` para los operadores |
| Buscar `wt-<x>` | archivo con bit de ejecución en el `PATH` | `wt-<x>` + cada extensión de `PATHEXT` (por defecto `.com;.exe;.bat;.cmd`) |
| Correr `wt-<x>` | `RunArgv`, sin intérprete | por `cmd.exe` con `ArgvLine`, como un agente |
| Listar externos (doctor, completions) | nombre exacto `wt-<x>` | `wt-<x>.<ext>` con `<ext>` de `PATHEXT`, comparando la extensión sin mayúsculas |
| Exit code de una señal | 128 + señal | no aplica |

## Risks / Trade-offs

- [Un `PATH` largo hace lento completar el primer argumento] → Solo se recorre para el primer argumento y en `doctor`; un `ReadDir` por directorio, sin `stat` salvo para los `wt-*`. Los comandos de `wt` nunca lo recorren.
- [Las listas de `codename` son contrato: cambiarlas cambia rutas de worktrees que ya existen] → Están en la spec y un test las fija; cambiarlas es un cambio de contrato que pide major.
- [Una config inválida ahora también hace fallar `wt lsit` con exit 1 en vez de 2] → Solo para nombres que no son comandos; un comando de `wt` sigue igual. Está en la spec ("Unknown name with an invalid configuration").
- [cobra puede no llamar al `ValidArgsFunction` de la raíz] → D6 tiene plan B y la tarea 4.1 lo verifica primero.
- [Un externo malicioso en el `PATH`] → Es el mismo modelo de confianza de git y de cualquier programa del `PATH`; `wt` nunca corre un externo que el usuario no tipeó (ni `doctor` ni las completions lo ejecutan).
- [Un alias que tapa un externo pasa desapercibido] → `doctor` lo marca como `warning` en la sección `external`.

## Migration Plan

Nada que migrar: una config sin `[aliases]` y un `PATH` sin `wt-*` se comportan como hoy, y los filtros nuevos no cambian ninguna plantilla existente. Rollback: revertir el squash del PR en `m5/sessions`.
