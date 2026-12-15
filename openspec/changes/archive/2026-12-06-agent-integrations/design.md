# Design: agent-integrations

## Context

El por qué está en `proposal.md`. El comportamiento está en `specs/agent-integrations/spec.md` y en los deltas de `branch-state`, `sessions`, `list-worktrees`, `agents` y `doctor`. Lo que ya existe y moldea el diseño:

- **`session.Store`** (`internal/session/store.go`) tiene `Common`, `Now` y `LockWait`.
  - `Update(id, change)` toma el lock (`session.toml.lock`), decodifica, aplica `change(State)` y reemplaza el archivo entero. `Record` guarda las claves que `State` no nombra, así que hoy un `[agent_state]` ya sobrevive a un `wt mark`.
  - `wt cd` usa `LockWait = 250 ms` (`cdLockWait`) para no trabarse. El hook hace lo mismo.
- **`session.State`** tiene `Marker{Text, Source, Time}`. `SourceUser = "user"` es lo que escribe `wt mark`. El marcador se muestra tal cual en `MARK`, en `statusline` y en el brief, así que 🤖 y 💬 aparecen sin tocar esas vistas.
- **`(*app).stateStore(ctx, dir)`** resuelve el `git-common-dir` con una llamada a git. **`assignIDs(st, ws)`** lee `<common>/worktrees/*/gitdir` sin git para dar el id administrativo. El hook usa los dos cuando no tiene `WT_SESSION_DIR`.
- **`session-context`** dejó `WT_SESSION`, `WT_SESSION_DIR` y `WT_CONTEXT_FILE` en el entorno de todo agente que arranca `wt`. `WT_SESSION_DIR` es `<common>/wt/sessions/<id>`, así que el hook no necesita git cuando el agente lo arrancó `wt`.
- **`internal/doctor`** es puro. Recibe "facts" (`AgentFact`, `LauncherFact`…) y devuelve `[]Check`. `AgentsInUse(cfg, profiles, recorded)` ya calcula los agentes en uso. `internal/cli/doctor.go` junta los facts.
- **Plantillas de agentes**: `agent.vars = hook.TemplateVars(hook.PostCreate)` valida `command`, `resume` y `context` en la carga de la config. `agent.PlanResume` decide entre `command` y `resume`, y `agentValues(v, goos)` arma los valores.
- **Mecanismos de los agentes**, verificados el 2026-12-06:
  - Claude Code ([referencia de hooks](https://code.claude.com/docs/en/hooks)): `~/.claude/settings.json`, `hooks.<Evento>[].hooks[]` con `type`, `command` y `timeout` en segundos. Usa `sh` en macOS y Linux. En Windows usa Git Bash, o PowerShell si no hay Git Bash. Lo que el hook imprime en stdout en `SessionStart` y `UserPromptSubmit` entra al contexto del modelo.
  - Codex ([hooks](https://learn.chatgpt.com/docs/hooks)): `$CODEX_HOME/hooks.json` o `[hooks]` en `config.toml`, habilitados por defecto. `SessionStart`, `UserPromptSubmit`, `Stop` y `SessionEnd`, con `session_id` y `cwd` por stdin. `timeout` va en segundos, y `SessionEnd` tiene 1 s por defecto y 3 s como máximo. Existe `commandWindows`. Los hooks que no son administrados se corren solo después de confiar en ellos con `/hooks`.
  - Copilot CLI ([referencia de hooks](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-hooks-reference)): `~/.copilot/hooks/*.json` (o `$COPILOT_HOME/hooks/`), `{"version": 1, "hooks": {...}}`. Cada entrada tiene `bash`, `powershell` y `timeoutSec`. Los eventos `sessionStart`, `userPromptSubmitted`, `agentStop` y `sessionEnd` mandan `sessionId` y `cwd`.
  - Gemini CLI ([referencia de hooks](https://geminicli.com/docs/hooks/reference/)): `~/.gemini/settings.json`, `hooks.<Evento>[]` con `matcher` y `hooks[]` (`type`, `command`, `name` y `timeout` en ms). `SessionStart`, `BeforeAgent`, `AfterAgent` (una vez por turno) y `SessionEnd`, con `session_id` y `cwd` por stdin. Exit 0 parsea stdout como JSON. No documenta qué shell usa en Windows.
  - OpenCode ([plugins](https://opencode.ai/docs/en/plugins/)): carga solos los `.js` y `.ts` de `~/.config/opencode/plugins/`. El plugin recibe `$` (el shell de Bun), `directory` y otros datos. Tiene los eventos `session.created`, `session.idle` (con `properties.sessionID`) y el hook `chat.message` (con `input.sessionID`). No tiene evento de cierre.

## Goals / Non-Goals

**Goals:**
- Que las decisiones vivan en código puro, testeable sin filesystem ni git. Eso incluye qué escribir en cada archivo, cómo reconocer las entradas de `wt`, cómo traducir un evento a un cambio de `State` y qué estado reporta `doctor`.
- Que el hook sea a prueba de todo: sale con 0, no imprime nada y entra holgado en el segundo de `SessionEnd` de Codex.
- Que editar un archivo ajeno deje igual todo lo que no es de `wt`, incluido el orden de las claves.

**Non-Goals:**
- Cabos sueltos, permisos a mitad de turno, `run.toml`, integración por proyecto (ver `proposal.md`).

## Decisions

### D1. Paquete `internal/integration`, puro

```go
type Event string // "start", "prompt", "stop", "end"

// Integration is what wt installs for one agent.
type Integration struct {
	Name   string                // "claude", ...
	Owned  bool                  // the whole file is wt's (copilot, opencode)
	Events map[Event]string      // wt event -> the agent's event name
	File   func(home string, getenv func(string) string) string
}

func All() []Integration           // in alphabetical order
func Lookup(name string) (Integration, bool)

// Line is the command line of a hook: "git-wt agent hook <name> <event>".
func Line(name string, e Event) string

// Install and Uninstall take the current bytes of the file (nil when it
// does not exist) and return the new ones (nil: delete) and the result.
func Install(in Integration, cur []byte) ([]byte, Result, error)
func Uninstall(in Integration, cur []byte) ([]byte, Result, error)

// Status is what doctor reports: NotInstalled, Current, Outdated, Broken.
func Status(in Integration, cur []byte) (State, error)
```

`Install` y `Uninstall` no leen ni escriben nada. `internal/cli/agentcmd.go` lee el archivo, llama, y escribe con un temporal en el mismo directorio más `os.Rename`, como ya hacen `approval` y `launch`, o borra. Hoy hay tres copias de ese patrón (`session.replace`, `approval`, `launch`), y esta sería la cuarta. Este change no las unifica. `Result` es `installed|updated|unchanged|removed|not_installed`. Lo que imprime cada comando, `--dry-run` y `wt.integration.v1` salen de `Result`.

Las entradas por agente:

- **claude** y **gemini**: el grupo es `{"hooks": [{"type": "command", "command": <line>, "timeout": 5}]}`. En Gemini, `timeout` va en ms (5000) y suma `"name": "wt"`.
- **codex**: `hooks.json` con la misma forma más `"commandWindows": <line>`. El timeout es de 5 s, salvo `SessionEnd`, que usa 3 (el máximo que admite).
- **copilot**: un archivo propio, `{"version": 1, "hooks": {"sessionStart": [{"type": "command", "bash": <line>, "powershell": <line>, "timeoutSec": 5}], ...}}`.
- **opencode**: un `wt.js` propio, embebido con `//go:embed`:

```js
// Written by wt agent install opencode; wt agent uninstall opencode deletes it.
export const WtPlugin = async ({ $, directory }) => {
  const hook = async (event, id) => {
    const input = JSON.stringify({ session_id: id ?? "", cwd: directory })
    try { await $`git-wt agent hook opencode ${event} < ${new Response(input)}`.quiet().nothrow() } catch {}
  }
  return {
    event: async ({ event }) => {
      if (event.type === "session.created") await hook("start", event.properties?.info?.id)
      if (event.type === "session.idle") await hook("stop", event.properties?.sessionID)
    },
    "chat.message": async (input) => { await hook("prompt", input?.sessionID) },
  }
}
```

  La forma exacta del payload de `session.created` (`properties.info.id`) se verifica en el apply contra los tipos de `@opencode-ai/sdk`. Si cambia, solo se pierde el `resume_ref` del `start`, porque `prompt` y `stop` también lo traen.

Las entradas de `wt` se reconocen porque su comando (o su `bash` y `command` en Copilot) empieza con `git-wt agent hook `. `Status` compara las entradas de `wt` del archivo con las que `Install` escribiría.

### D2. JSON que conserva el orden

`encoding/json` con `map[string]any` reordena las claves. `internal/integration/jsonorder.go` decodifica con `json.Decoder.Token()` a un árbol propio:

```go
type object []member         // keys in file order
type member struct{ key string; value any } // value: object, []any, json.Number, string, bool, nil
```

y lo vuelve a escribir con sangría de dos espacios y un salto de línea final. Los números se guardan como `json.Number`, así que `1.0` sigue siendo `1.0`. Un archivo que no es un objeto JSON, o cuyo `hooks` no es un objeto, da error y no se toca. JSON con comentarios no se acepta: ninguna de las tres documentaciones los admite en esos archivos.

### D3. Eventos a `State`, en `internal/session`

```go
type AgentState struct {
	Agent     string
	State     string    // "working", "waiting", "" when the session closed
	Time      time.Time
	ResumeRef string
}

// State gains: AgentState *AgentState

// AgentEvent is s after event e of agent, with conversation id and now.
func AgentEvent(s State, agent string, e string, id string, now time.Time) (State, bool)
```

`AgentEvent` es la tabla de "Agent events". Devuelve `false` si nada cambia (por ejemplo, `end` de otro agente), y entonces el hook no escribe. El marcador del agente es `Marker{Text: "🤖"|"💬", Source: agent}`, y la regla de no tocar un `Source` ajeno vive en esa función. `record.go` codifica y decodifica `[agent_state]`. Una clave con el tipo equivocado hace al registro ilegible, igual que con las demás claves que `State` nombra.

### D4. El hook: `git-wt agent hook`

`agentHookCommand` es un subcomando `Hidden: true` de `wt agent`, con `DisableFlagParsing` para que un flag inesperado no sea un error de uso. Su `RunE`:

1. Recupera cualquier `panic` y siempre devuelve `nil`. Su `stdout` y `stderr` son `io.Discard` desde el arranque.
2. Lee stdin con un tope de 1 MiB y lo decodifica a `{session_id, sessionId, cwd}`.
3. Resuelve el store:
   - Si `WT_SESSION_DIR` existe y su padre se llama `sessions` y su abuelo `wt`, usa `Store{Common: <bisabuelo>}` con `id = base`. No llama a git.
   - Si no, usa `stateStore(ctx, cwd)` y `git rev-parse --show-toplevel` en `cwd` para encontrar el worktree, y `assignIDs` para el id. Son dos llamadas a git, con un `context` de 800 ms.
4. Con `LockWait = 250 ms`, hace `Update(id, func(s) { AgentEvent(...) })`.

No carga la config de `wt`, no corre hooks y no escribe advertencias. Cobra no imprime el help ni errores: `SilenceUsage` y `SilenceErrors`.

**Por qué nada en stdout**: Claude agrega al contexto del modelo lo que un hook de `SessionStart` o `UserPromptSubmit` imprime, y Gemini parsea stdout como JSON. Un hook mudo no cambia la conversación.

### D5. `wt agent install|uninstall`

Está en `internal/cli/agentcmd.go`, y `wt agent` es un comando nuevo en `run.go` con el mismo patrón que `wt session`. Los nombres se validan todos antes de escribir nada: un nombre desconocido es exit 2. Después procesa en orden: lee, llama a `integration.Install`, y escribe o borra salvo con `--dry-run`. Con `codex`, suma el `hint:` de `/hooks`, salvo con `--json`.

`home` sale de `os.UserHomeDir()`. Los tests lo fijan con `HOME` y `USERPROFILE`, como ya hace el harness para la config de usuario.

### D6. `{agent_state.resume_ref}`

- `agent.ResumeVars = append(vars, "agent_state.resume_ref")` valida `resume`. `command`, `context` y `detect` siguen con `vars`, así que usarla ahí da el error de variable desconocida que ya existe.
- `agent.PlanResume` recibe si hay `resume_ref`. Lo hay cuando `AgentState.Agent == a.Name` y `ResumeRef != ""`. Si `resume` usa la variable y no la hay, `PlanResume` elige `command`, como con `--fresh`, y devuelve un aviso.
- `agentValues` suma el valor.

La detección de "usa la variable" se hace sobre las plantillas parseadas (`template.Vars()`), no con un `strings.Contains`.

### D7. `agent_state` en JSON y en `doctor`

- `sessionJSON` y el elemento de `wt.list.v1` suman `AgentState *agentStateJSON` con `agent`, `state` (`*string`), `time` y `resume_ref` (`*string`), todos con `nullable`.
- En `doctor`, `IntegrationFact{Name, File string, State integration.State, Err error}` alimenta `doctor.Integrations(facts, gitwt Program)`, que es puro. `internal/cli/doctor.go` lee los archivos de los agentes en uso que son integraciones y busca `git-wt` con `exec.LookPath` (el `PATH` de `doctor`). La sección va después de `agents`.

### D8. Windows

- La línea del hook no tiene comillas ni ruta: `git-wt agent hook claude stop` se lee igual en `sh`, Git Bash, `cmd.exe` y PowerShell. Por eso el hook llama a `git-wt` por nombre (proposal, **(decidir)**).
- Rutas: `<home>` es `%USERPROFILE%`. OpenCode usa `~/.config/opencode` también en Windows, según su documentación.
- El hook escribe el registro con el mismo `replace` que reintenta mientras un lector tiene el archivo abierto.
- Los tests de instalación corren en los tres OS. El hook se prueba in-process con stdin falso. En Windows, un test arranca `git-wt agent hook` como proceso real con `cmd /c`, para probar el `PATH`.

## Risks / Trade-offs

- **Cinco formatos ajenos que cambian seguido**: el mecanismo de cada agente puede cambiar de nombre de evento o de archivo. Mitigación: las tablas de D1 están en un solo lugar, `doctor` marca una integración como desactualizada, y reinstalar la corrige. Los tests fijan el JSON que escribimos, no el comportamiento del agente.
- **Estado viejo**: si la terminal muere sin `end`, queda 🤖 o 💬 hasta el próximo prompt o un `wt mark --clear`. `agent-loose-ends` va a tratar el 🤖 sin cierre como ✂, y `dash` puede usar `run.toml`.
- **`git-wt` fuera del `PATH` del agente**: un agente abierto desde una app gráfica puede tener otro `PATH`. Mitigación: el hook falla en silencio (no rompe nada), y `doctor` revisa su propio `PATH`. La documentación lo menciona.
- **Escribir en `settings.json` mientras Claude o Gemini lo leen o lo escriben**: el reemplazo es atómico. Si el agente escribe el archivo entre nuestra lectura y nuestra escritura, gana la última escritura. Pasa solo al correr `wt agent install`, que es raro, y se arregla reinstalando.
- **Un hook por turno**: cada prompt arranca `git-wt` dos veces (prompt y stop). Son unos 10 ms con `WT_SESSION_DIR`, y unos 30 ms con dos llamadas a git.

## Alternativas descartadas

- **Ruta absoluta de `git-wt` en los hooks**: se rompe al actualizar con Homebrew, y las comillas dependen del shell de cada agente.
- **Un archivo de estado aparte (`agent.toml`)**: dos archivos que leer y dos locks; `[agent_state]` ya estaba previsto en el registro.
- **Hooks en la config del proyecto**: se commitean y los ve todo el equipo; la integración es del usuario.
- **Plugin de OpenCode en TypeScript**: OpenCode carga los dos, y `.js` no necesita tipos ni build.
- **Leer el transcript para el estado**: el evento alcanza y `product.md` §8 descarta guardar transcripciones.
- **Detectar la sesión solo por `cwd`**: un agente que hace `cd` a otro worktree marcaría el equivocado; `WT_SESSION_DIR` lo evita cuando lo arrancó `wt`.
- **`run.toml` en este change**: no tiene lector hasta `dashboard`.
