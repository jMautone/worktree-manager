# Design: copilot-loose-ends

## Context

Hoy:

- **`internal/session/agentstate.go`.** Decide con `loose := e.Agent == LooseEndAgent` (`"claude"`) si un evento lee o escribe `agent_state.loose_end`.
  - `stop` clasifica `e.Message`.
  - `failure` arma el cabo suelto con `e.Message` o `e.Error`.
  - `end` promueve el marcador.
- **`internal/cli/agentcmd.go`.** Lee `last_assistant_message` y `error` como strings crudos (`stringOf`).
- **`internal/integration`.** Cada `Integration` tiene `Events` (evento de `wt` → evento del agente). `copilot` es un archivo propio que se arma en `init` recorriendo `events`.

Lo verificado el 2026-12-06 en la [referencia de hooks de Copilot CLI](https://docs.github.com/en/copilot/reference/copilot-cli-reference/cli-hooks-reference), con la forma camelCase, que es la que recibe un hook declarado con nombres camelCase como los de `wt.json`:

```ts
// agentStop
{ sessionId, timestamp, cwd, transcriptPath, stopReason: "end_turn", stop_hook_active }
// errorOccurred
{ sessionId, timestamp, cwd,
  error: { message: string; name: string; stack?: string },
  errorContext: "model_call" | "tool_execution" | "system" | "user_input",
  recoverable: boolean }
// sessionEnd
{ sessionId, timestamp, cwd, reason: "complete" | "error" | "abort" | "timeout" | "user_exit" }
```

La salida de `errorOccurred` y `sessionEnd` se ignora, así que el hook puede seguir sin imprimir nada.

## Goals / Non-Goals

**Goals:**

- Que el agente con cabos sueltos sea un dato de `integration`, no un `if` en `session`.
- Que `session.AgentEvent` siga siendo puro y no sepa nombres de campos JSON de ningún agente.
- Que Copilot marque ✂️ solo con campos documentados.

**Non-Goals:**

- Leer `transcriptPath`.
- Una tabla configurable por el usuario.
- Cabos sueltos para Codex, Gemini u OpenCode.

## Decisions

### D1. La fila de cabos sueltos vive en `integration`

```go
// LooseEnds is where an integration's hooks carry what a session left
// open (agent-integrations, "Loose-end sources"). nil: no loose ends.
type LooseEnds struct {
    // Message reads the last message from the input of stop; nil when
    // the agent's stop carries none.
    Message func(in Input) string
    // Failure reports whether the input of failure is a cut, and its text.
    Failure func(in Input) (text string, cut bool)
    // EndCut reports whether the input of end is a cut.
    EndCut func(in Input) bool
}

type Integration struct {
    ...
    LooseEnds *LooseEnds
}
```

`Input` es el objeto JSON del hook, decodificado como `map[string]json.RawMessage`. Tiene helpers puros: `Str(in, keys...)` toma el primer campo string no vacío, `Bool(in, key) (v, ok bool)` lee un booleano, y `Nested(in, key)` devuelve el objeto de un campo.

Las dos filas:

- **`claude`:**
  - `Message`: `last_assistant_message`.
  - `Failure`: siempre es un corte; el texto es `last_assistant_message` o, si está vacío, `error`.
  - `EndCut`: nil.
- **`copilot`:**
  - `Message`: nil.
  - `Failure`: `errorContext`/`error_context` ∈ {`model_call`, `system`} y `recoverable` es `false`; el texto es `error.message` o, si está vacío, `error.name`.
  - `EndCut`: `reason` ∈ {`error`, `abort`, `timeout`}.

Son funciones porque los campos están anidados y varían de agente a agente. Siguen siendo una fila por agente, junto a sus `Events`: sumar uno es escribir su fila y sus tests de tabla con el JSON de su documentación.

`Install` sigue igual. `copilot.Events[Failure] = "errorOccurred"` hace que `init` lo incluya en `wt.json`.

### D2. `session.Event` dice qué trae, no quién es

```go
type Event struct {
    Agent, Name, ID string
    LooseEnds  bool   // the integration has loose ends
    HasMessage bool   // stop carries the last message
    Message    string // stop: the last message
    FailText   string // failure: the text of the cut
    Cut        bool   // failure: it is a cut; end: its reason is a cut
}
```

Reemplaza a `Error`; `LooseEndAgent` desaparece. La lógica de `agent-loose-ends` queda igual, cambiando la condición:

| Evento | Cambio |
|---|---|
| `stop` | Si `LooseEnds && HasMessage`, `Classify(Message)` como hoy. Si `LooseEnds && !HasMessage` y el estado anterior era del mismo agente con `LooseEnd.Kind == interrupted`, lo conserva y el marcador es `✂️`. |
| `failure` | Si `!LooseEnds \|\| !Cut`, no cambia nada. Si no, como hoy, con `FailText`. |
| `end` | `State == working \|\| Cut` → `interrupted` sin texto; la promoción usa `LooseEnds` en vez de `agent == "claude"`. |

`AgentEvent` sigue sin leer JSON. La tabla de tests de `agent-loose-ends` pasa a construir los eventos con `LooseEnds: true, HasMessage: true` para `claude`, y suma los casos de Copilot.

### D3. El hook arma el `Event` con la fila

`agentHook` decodifica la entrada una vez, en `agentHookInput` para `session_id`/`sessionId`/`cwd` y en `integration.Input` para el resto, y arma el evento:

```go
e := session.Event{Agent: agent, Name: event, ID: id}
if le := in.LooseEnds; le != nil {
    e.LooseEnds = true
    switch event {
    case integration.Stop:
        if le.Message != nil { e.HasMessage, e.Message = true, le.Message(raw) }
    case integration.Failure:
        e.FailText, e.Cut = le.Failure(raw)
    case integration.End:
        e.Cut = le.EndCut != nil && le.EndCut(raw)
    }
}
```

Un campo de otro tipo cuenta como vacío. Un `recoverable` que falta o no es booleano es "desconocido" y no corta. Así una versión de Copilot que cambie un tipo deja de marcar ✂️, pero nunca marca de más ni rompe el 💬.

### D4. Windows

No hay nada propio de Windows. `wt.json` ya declara `powershell` con la misma línea. El test de proceso de `cmd/git-wt/agent_hook_test.go` suma `copilot failure`, que corre en el job de Windows del release.

## Risks / Trade-offs

- **Sin ⏸️ para Copilot.** Una sesión de Copilot que cierra con "queda pendiente" no deja rastro. Es la decisión de no leer un formato sin contrato.
- **El orden de `errorOccurred` y `agentStop` no está documentado.** La regla de D2 cubre los dos órdenes. Si Copilot no llama a `agentStop` después de un error, el ✂️ ya quedó puesto por `failure`.
- **`abort` puede ser un Ctrl-C del usuario.** Se marca ✂️ igual: el usuario cortó la sesión y es justo lo que conviene ver al otro día. Si molesta, sacarlo es cambiar la fila.
- **La doc es una copia del 2026-10-27** según el fetch. Los campos se verifican en el pase manual final con Copilot real.

## Alternativas descartadas

- **Leer `events.jsonl`**: sin contrato (ver el pedido abierto en `github/copilot-cli`), y contradice "no leer transcripts" de `agent-loose-ends`.
- **Una tabla declarativa con rutas JSON (`error.message`)**: más ceremonia que una función de cinco líneas por agente, y los tests de tabla prueban lo mismo.
- **Tabla configurable por el usuario**: cada fila es un contrato con un agente concreto y necesita sus fixtures; un error de config marcaría ✂️ en sesiones sanas.
- **`subagentStop.response` como último mensaje**: es la respuesta de un subagente, no lo que el agente te dijo a vos.
