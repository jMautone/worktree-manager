# Design: agent-loose-ends

## Context

`agent-integrations` dejó todo lo que este change necesita:

- **El hook.** `git-wt agent hook <agente> <evento>` lee el JSON del agente, encuentra la sesión y aplica `session.AgentEvent(s, agent, e, id, now)`. Esa función es pura, sobre `session.State`, y nunca toca un marcador con otro `source`.
- **El registro.** `[agent_state]` (`agent`, `state`, `time`, `resume_ref`) vive en `session.State.AgentState`. `record.go` lo codifica conservando las claves que no conoce.
- **Las integraciones.** `internal/integration` define, por agente, el archivo y el mapa `Events` de evento de `wt` a evento del agente. La lista de eventos es `events = [start, prompt, stop, end]`, y `Install` agrega solo los que el agente mapea.
- **Los lectores.** La lista, el brief y `statusline` ya muestran el marcador, y `wt.list.v1`/`wt.session.v1` ya tienen `agent_state`.
- **El ancho.** `internal/textwidth.Width` ya cuenta `⏸️` y `✂️` (con U+FE0F) como dos columnas, que es como los muestra una terminal.

Lo verificado el 2026-12-06 contra la [referencia de hooks de Claude Code](https://code.claude.com/docs/en/hooks):

| Evento | Qué trae | Nota |
|---|---|---|
| `Stop` | `last_assistant_message`, el texto final del turno | No corre si el usuario interrumpe con Esc. |
| `StopFailure` | `error` (`rate_limit`, `authentication_failed`, `billing_error`, `server_error`, `max_output_tokens`, `unknown`, …), `error_details` opcional, `last_assistant_message` opcional | En este evento, el mensaje es el texto del error, por ejemplo `API Error: Rate limit reached`. Su salida se ignora. |
| `SessionEnd` | `reason` | Presupuesto de 1,5 s, que sube al `timeout` más alto que declare un hook. El de `wt` declara 5. |

## Goals / Non-Goals

**Goals:**

- Que la clasificación sea una función pura de un string, con una tabla de casos en español e inglés.
- Que el hook siga sin fallar nunca y sin escribir a stdout/stderr, ahora con un mensaje de hasta 1 MiB.
- Que `agent_state.loose_end` y el marcador cambien juntos, en el mismo `Update` y bajo el mismo lock.
- Que ningún lector nuevo tenga que decidir cuándo se ve la frase: la regla "shown" vive en un solo lugar.

**Non-Goals:**

- Cabos sueltos para `codex`, `copilot`, `gemini` y `opencode`.
- Leer `transcript_path`.
- Configurar la tabla de frases.
- Un filtro de plantilla para recortar `{loose_end}`.

## Decisions

### D1. Clasificación pura: `internal/session/looseend.go`

```go
type LooseEnd struct {
    Kind string    // LoosePending, LooseQuestion, LooseInterrupted
    Text string    // "" when none
    Time time.Time
}

const (
    LoosePending     = "pending"
    LooseQuestion    = "question"
    LooseInterrupted = "interrupted"
)

// Classify is the loose end of a last message of claude, ok false when none.
func Classify(msg string) (kind, text string, ok bool)

// Phrase normalizes a text of a loose end: whitespace runs to one space,
// trimmed, at most 200 runes with … as the 200th.
func Phrase(s string) string
```

`Classify` sigue los pasos de "Loose ends":

1. `stripCode` quita los bloques entre líneas que empiezan con tres backticks (o hasta el final) y los spans entre dos backticks de la misma línea.
2. Recorta los espacios del final y se queda con las últimas 500 runas.
3. `sentences` corta en `.`, `!` o `?` seguidos de espacio o del final, y en cada salto de línea.
4. Busca primero una pregunta: final en `?` (ignorando `*`, `_`, `)`, `"`, `'`, `”`, `»` y espacios) o un `¿` con un `?` después. Si no hay, busca una frase pendiente.

Para comparar, `fold` pasa a minúsculas, quita los acentos de `á é í ó ú ü` y pasa `’` a `'`, sin `golang.org/x/text`: es una tabla de seis letras.

El match es por palabra entera: el rune anterior y el siguiente no son `unicode.IsLetter` ni `unicode.IsDigit`. `TODO`, `FIXME` y `TBD` se buscan sin `fold`, en mayúsculas. Las negaciones se buscan en la misma oración, también sin acentos.

La tabla es una `var` del paquete. Los tests la recorren entera con un caso positivo por frase, y además tienen los casos de la spec y unos negativos ("todo listo", "follow-uping", "No queda nada pendiente").

Es puro: no lee archivos ni el reloj. Va en `session` y no en `integration` porque `AgentEvent` lo usa y `session` no importa `integration`.

### D2. `AgentEvent` recibe un evento con datos

La firma pasa a:

```go
type Event struct {
    Agent, Name, ID string
    Message string // last_assistant_message, stop and failure
    Error   string // error, failure
}

func AgentEvent(s State, e Event, now time.Time) (State, bool)
```

`AgentState` suma `LooseEnd *LooseEnd`. Sobre la lógica de `agent-integrations`, solo cuando `e.Agent == "claude"`:

| Evento | Efecto |
|---|---|
| `prompt` | Como hoy. El `AgentState` nuevo nace sin `LooseEnd`. |
| `stop` | Como hoy. Después `LooseEnd = Classify(e.Message)` con `Time` now, o nil. |
| `failure` | Como `prompt`, con `State` `waiting`, el marcador `✂️` y `LooseEnd{interrupted, Phrase(Message) o Phrase(Error), now}`. |
| `end` | Si `State` era `working`, primero `LooseEnd{interrupted, "", now}`. Después, si el marcador es del agente: con `LooseEnd`, el glifo de su tipo; sin `LooseEnd`, se borra. |

`failure` es un evento más en `session` (`EventFailure = "failure"`). Que solo `claude` lo instale lo decide `integration`, no `session`.

Una constante `LooseEndAgent = "claude"` marca el único agente con cabos sueltos, para que sumar otro sea cambiar una línea y sus tests.

`sameAgentView` compara también `LooseEnd`, para que el hook no escriba cuando nada cambió.

`func (s State) ShownLooseEnd() (LooseEnd, bool)` implementa la regla "shown": el marcador tiene el `source` de `AgentState.Agent`, su texto es el glifo de `LooseEnd.Kind`, y hay `Text`. La usan la lista, el brief, `statusline` y los hooks. `GlyphOf(kind)` y las constantes `MarkerPending = "⏸️"` y `MarkerInterrupted = "✂️"` viven junto a `MarkerWorking`/`MarkerWaiting`.

### D3. Registro: `[agent_state.loose_end]`

En `record.go`, `decodeAgentState` lee la subtabla `loose_end` con `kind`, `text` y `time`, con los mismos errores de tipo que el resto: una subtabla que no es tabla, o un campo de otro tipo, hace ilegible el registro.

`With` escribe la subtabla dentro de `agent_state` partiendo de la vieja (`maps.Clone`), para conservar claves desconocidas, y la borra cuando `LooseEnd` es nil. `go-toml/v2` ya codifica un `map[string]any` anidado como `[agent_state.loose_end]`.

### D4. El hook lee el mensaje sin romperse

`agentHookInput` suma `Message json.RawMessage` (`last_assistant_message`) y `Error json.RawMessage` (`error`). Un helper `stringOf(raw)` devuelve el string, o `""` si el campo falta, es `null` o es de otro tipo. Así un tipo inesperado no hace fallar el `Decode` de todo el objeto, que dejaría sin 💬.

El límite de stdin sigue en 1 MiB. Con un mensaje más largo el JSON queda cortado, `Decode` falla y el hook no escribe nada, como con cualquier entrada inválida. Un turno de más de 1 MiB de texto es raro, y subir el límite no cambia el presupuesto.

El evento llega a `AgentEvent` como `Event{Agent, Name, ID, Message, Error}`.

### D5. Integración: `StopFailure` de `claude`

`integration.events` pasa a `[start, prompt, stop, failure, end]`, y `claude.Events[failure] = "StopFailure"`, con el mismo handler (timeout 5). Los otros cuatro no mapean `failure`, así que `Install` no les agrega nada y su archivo no cambia.

El hook rechaza un evento que la integración no mapea (ya lo hace: `in.Events[event]`), así que `git-wt agent hook codex failure` no hace nada.

Una instalación de `agent-integrations` no tiene `StopFailure`, así que `Status` la ve `Outdated` y `wt agent install claude` la deja `updated`. No hace falta código nuevo: es la comparación por multiconjunto que ya existe.

### D6. `wt mark` y el cabo suelto

En `mark.go`, la función que arma el estado nuevo (poner o limpiar) mira el marcador viejo. Si su `Source` no es `user` y `AgentState != nil && AgentState.Agent == Source`, pone `AgentState.LooseEnd = nil`. Es puro, sobre `State`, con un test de tabla en `session` (`DropLooseEnd(old State) State`) y tests in-process de los escenarios de la spec.

### D7. Lectores

- **`wt list --full`:** la celda `MARK` es `marker + " \"" + textwidth.Truncate(text, 40) + "\""` cuando `ShownLooseEnd` da ok. Sin `--full` no cambia. `listRows` ya recibe `full`.
- **JSON:** `agentStateJSON` suma `LooseEnd *looseEndJSON{Kind string; Text *string; Time string}` (`json:"loose_end"`). `wt.session.v1` lo hereda porque usa el mismo tipo.
- **Brief:** `add("marker", text)`, donde `text` es el marcador más `" \"" + Text + "\""` cuando se muestra. La frase va entera, hasta 200 caracteres.
- **`statusline`:** `Parts` suma `LooseEnd string`, y `names` y `values` suman `loose_end`. `Default` no lo usa.
- **Hooks y lo que usa sus variables:** `hook.Vars` suma `loose_end` en todos los eventos. Como `config.AliasVars`, `config.LauncherVars`, `validateArgv` y `agent.ResumeVars` parten de `hook.TemplateVars`, la variable queda válida en alias, launchers y `command`/`resume` de los agentes. Su valor se arma en los mismos tres lugares que hoy arman `values["marker"]`: `hooks.go`, `extendcmd.go` y `agentValues` de `resume.go`. Con un helper `stateValues(values, State)` no se repite la regla.

### D8. Windows

No hay nada propio de Windows. El hook es el mismo binario y Claude Code lo corre con Git Bash o PowerShell, como en `agent-integrations`. La detección es texto UTF-8.

El único riesgo es la consola: `⏸️` y `✂️` con U+FE0F se ven como emoji en Windows Terminal, y `textwidth` ya los mide así. La prueba de `cmd/git-wt/agent_hook_test.go` suma un caso de `failure` que corre en el job de Windows del release.

## Risks / Trade-offs

- **Falsos positivos de ⏸.** Una tabla fija no entiende contexto: "lo dejo para después de los tests" es pendiente aunque no lo sea. Para acotarlo, se mira solo el final, se ignora el código, se exige palabra entera y se aceptan negaciones. Si la tabla resulta corta o ruidosa, se ajusta con fixtures nuevos en otro change.
- **Esc sin cerrar.** Si interrumpís con Esc y no escribís más, el marcador queda en 🤖 hasta que cierres (✂️) o mandes otro prompt. Es el límite de `Stop`, que no corre en ese caso.
- **Un `Stop` que otro hook bloquea** (`stop_hook_active`): Claude sigue trabajando, pero el hook de `wt` ya puso 💬 y clasificó un mensaje intermedio. El siguiente `Stop` lo corrige. Es lo mismo que en `agent-integrations`.
- **Sesión con trabajo en segundo plano.** `Stop` puede llegar con `background_tasks` en curso. Se trata igual: el agente te devolvió el turno.
- **El texto del registro es del agente.** Hasta 200 caracteres por sesión, en `session.toml`, que es local. No se guarda nada más del transcript.

## Alternativas descartadas

- **Leer `transcript_path`**: la doc avisa que puede ir atrasado en `Stop`, y `last_assistant_message` ya trae lo necesario.
- **Clasificar en `SessionEnd`**: `SessionEnd` no trae el mensaje, y si la terminal muere sin `SessionEnd` se perdería todo.
- **Regex configurables**: dejan de ser testeables desde la spec y abren la puerta a patrones lentos dentro del presupuesto de 1,5 s.
- **Guardar el cabo suelto en `wt var`**: `vars` es del usuario (ver "Dónde se guarda" en el punto de partida de §7).
- **Un archivo aparte por cabo suelto**: rompería la escritura atómica junto al marcador.
- **Glifos sin U+FE0F**: se ven de una columna, con un ancho distinto al de 🤖 y 💬 en la misma columna `MARK`.
