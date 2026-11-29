# 0004 — Rama de milestone

- **Fecha**: 2026-11-29
- **Estado**: aceptada
- **Antecedentes**: [0002-versionado-y-releases.md](0002-versionado-y-releases.md)

## Contexto

Con [0002](0002-versionado-y-releases.md), cada change entra a `main` en su propio PR y publica una alpha. Cada PR corre la matrix completa, y la corre dos veces: el workflow `CI` escucha `push` en `v*/**`, `fix/**` y `release/**`, y además `pull_request` hacia `main`. Después del merge corre una vez más, en el push a `main`.

El job que cuesta es `test (windows-latest)`. En los PR de `list-worktrees` y `branch-state` tardó de 10 a 16 minutos, contra 1,5 de Linux y 3,5 de macOS, porque los tests de integración lanzan miles de procesos `git` y en los runners de Windows cada proceso es caro. Los minutos de macOS y Windows además cuentan más que los de Linux. Un milestone de cinco changes, con un par de pushes por PR, corre Windows unas veinte veces.

Las alphas por change, en cambio, no se están usando: las pruebas manuales en macOS y Windows esperan a que esté lanzado todo lo planificado (decisión del autor, 2026-11-28).

## Decisión

### Una rama por milestone

Cuando abre un milestone, se crea la rama **`mN`** desde `main` (`m4` para M4). Los changes del milestone entran ahí:

```
main ──┬─────────────────────────────────────────────┬──► vX.Y.0
       └─ mN ◄── vX.Y/<change> (PR, squash)           │
              ◄── vX.Y/<change> (PR, squash)          │
              └─ release/vX.Y.0 (PR a main, squash) ──┘
```

- **`vX.Y/<change>` → `mN`**. `N` es el milestone que sale como `X.Y` (la tabla de 0002: `v0.4` → `m4`, `v1.0` → `m5`). El título no lleva versión: mergear a `mN` no publica. El change suma sus líneas bajo `## [Unreleased]` y se archiva en su PR, como antes.
- **`fix/` y `chore/` `docs/` `ci/` `refactor/` `test/` → `mN`** también se permiten, sin versión, para lo que solo existe en `mN`.
- **`release/vX.Y.0`** se corta de `mN` cuando el milestone está completo, renombra `[Unreleased]` a `[X.Y.0]` y abre el PR a `main` titulado `chore(release): close MN [vX.Y.0]`. Es el único PR del milestone que llega a `main`. Al mergearlo se publica el final y `mN` se borra.
- Lo que no es del milestone (`docs/`, `ci/`, Dependabot, un `fix/` de algo ya publicado) sigue yendo a `main` como hasta ahora. Un `fix/` a `main` publica su alpha; después `mN` mergea `main` para no quedarse atrás.

`mN` no lleva `/`: `v0.4` no puede ser una rama mientras existan ramas `v0.4/<change>`, porque git no admite una ref que sea a la vez archivo y directorio.

### CI

- **PR a `mN`**: `test (ubuntu-latest)`, `cross-build` (compila los 5 targets, incluido Windows) y `pr-conventions`.
- **PR a `main` y push a `main`**: la matrix completa, macOS, Windows y Linux, como pide el ruleset de `main`.
- El push dispara solo en `main`. Cada PR corre una vez, por su evento `pull_request`.
- `concurrency` con `cancel-in-progress` en los PR: un push nuevo corta el run viejo. En `main` no se cancela nada.

macOS y Windows corren una vez por milestone, en el PR de `release/vX.Y.0`, más los PR que van directo a `main`.

### Versiones

- Mergear a `mN` no publica nada.
- Un final ya no necesita una alpha antes: los changes del milestone llegan juntos en el PR que lo cierra. El resto de 0002 no cambia: los finales en orden, las alphas de `fix/` en `main`, el minor abierto.
- Las alphas de M4 ya publicadas (`v0.4.0-alpha.1` a `.3`) quedan como están. M4 pasa a este flujo desde `picker`: `m4` se creó desde `main` después de `branch-state`.

### `relcheck`

`relcheck pr` recibe la rama de destino con `--into` (`main` o `mN`). Por defecto es la rama del milestone para `vX.Y/<change>` y `main` para el resto, así que el chequeo local antes de pushear no cambia. Rechaza:

- un `vX.Y/<change>` hacia `main`, o hacia el `mN` de otro milestone;
- un sufijo de versión en cualquier PR hacia `mN`;
- `release/` y `dependabot/` hacia `mN`.

`pr-conventions` corre en los PR a `main` y a `mN`, con `--into` igual a la rama base del PR.

### Protecciones

`mN` no hereda el ruleset de `main`. El ruleset `milestone-branches` cubre `m*` (sin `main`): sin borrar ni force-push, historia lineal, PR con solo squash, y los checks `test (ubuntu-latest)`, `cross-build` y `pr-conventions`, sin exigir la rama al día porque mergear a `mN` no toma versiones. Los admins lo pueden saltear, para borrar `mN` al cerrar el milestone. Está en [`.github/rulesets/milestone-branches.json`](../../.github/rulesets/milestone-branches.json) y se carga una sola vez, desde *Settings → Rules → Rulesets → New ruleset → Import a ruleset*, o con `gh api -X POST repos/<owner>/<repo>/rulesets --input .github/rulesets/milestone-branches.json`. El ruleset `main` no cambia: los PR a `main` siguen corriendo los tres `test`.

## Consecuencias

- Windows corre una o dos veces por milestone en vez de una o dos por push de cada change.
- Un problema que solo aparece en macOS o en Windows se ve recién en el PR de release. `cross-build` sigue atrapando lo que no compila en Windows, y si hace falta antes se puede correr la matrix completa a mano, con un PR de prueba a `main` que se cierra sin mergear.
- No hay binarios publicados entre una alpha de `main` y el final. Para probar a mano a mitad de milestone, se compila `mN` (`go build ./cmd/git-wt`).
- En `main`, un milestone queda como un solo commit, `chore(release): close MN [vX.Y.0] (#N)`. El detalle por change queda en `mN` mientras exista, en los PR mergeados a `mN` y en el `CHANGELOG.md`.
- `release/vX.Y.0` tiene que estar al día con `main`: si entró un `fix/` mientras tanto, `mN` mergea `main` antes.

## Alternativas descartadas

- **Seguir con un PR a `main` por change, sacando solo el doble disparo**: corta la mitad de los runs, pero Windows sigue corriendo en cada change.
- **Matrix completa solo cuando un label lo pide**: depende de acordarse, y el ruleset de `main` exige los tres `test` igual.
- **`mN` → `main` directo, sin `release/vX.Y.0`**: el `CHANGELOG.md` se renombraría en `mN` por fuera de un PR, y `relcheck` tendría que tratar `mN` como rama de release.
- **Alpha en cada merge a `mN`**: los tags quedarían en commits que el squash a `main` no conserva.
- **Merge commit de `mN` a `main`**: rompe "solo squash" y la historia lineal del ruleset de `main`.
- **Rama `milestone/vX.Y`**: más larga y no agrega nada sobre `mN`; el nombre del milestone ya se usa en todo el roadmap.
