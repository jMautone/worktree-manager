# Tasks

Los tests in-process corren contra repos git reales en directorios temporales, con los helpers de `list_test.go`, `remove_test.go` y `sync_test.go`. Los commits de prueba fijan `GIT_COMMITTER_DATE` y el harness un reloj fijo (D5), así los escenarios de `AGE` son exactos. Ninguna tarea necesita verificación a mano: lo que cambia por OS (rutas, flechas en la tabla) lo cubre el CI en los tres OS.

## 1. Decisión pura (`internal/worktree`)

- [x] 1.1 Implementar `Changes`, `Counts`, `Upstream`, `Integration` y `State` en `internal/worktree/state.go`, con `ChangesText`, `CountsText`, `UpstreamText`, `DiffText` y `StateWords`, según D1. Verificar con tests de tabla:
  - `ChangesText`: el orden `+ ~ ? !`, los ceros afuera, vacío si limpio, `nil` vacío;
  - `CountsText`: `↑3 ↓1`, solo `↑3`, solo `↓1`, `=`, `nil` vacío; y con `⇡`/`⇣`;
  - `UpstreamText`: `gone`, `=`, `nil` vacío;
  - `StateWords`: el orden `locked, prunable, <operación>, merged|integrated`, y que `merged` e `integrated` no salen en el principal ni en un HEAD detached.
- [x] 1.2 Implementar `Age(now, t)` según la spec "Age column". Verificar con tests de tabla en cada borde (59 s, 1 m, 59 m, 1 h, 23 h 59 m, 1 d, 13 d, 14 d, 59 d, 60 d, 364 d, 365 d) y con una fecha futura (`now`).
- [x] 1.3 Sumar `Integrated` a `worktree.Merged` y contarla en `BranchOutcome`. Verificar con los tests de `remove_test.go` ampliados: integrada sin `-D` se borra, integrada con `--keep-branch` se deja.

## 2. Lecturas (`internal/git`)

- [x] 2.1 Implementar `StatusV2` según D2. Verificar con tests sobre repos reales: un stageado, dos modificados y tres sin versionar dan `1/2/3/0`; un archivo stageado y modificado cuenta en los dos; un conflicto de rebase da `conflicted 1`; un ignorado no cuenta; con `status.showUntrackedFiles=no` no cuenta los sin versionar; el upstream con `branch.ab`, y un upstream borrado con `fetch --prune` da `gone`.
- [x] 2.2 Implementar `AheadBehind`, `LastCommit` y `DiffStat`. Verificar con tests sobre repos reales: `↑3 ↓1` contra `origin/main`; la hora y el asunto con `GIT_COMMITTER_DATE` fijo; `+12 -3` contra el merge-base aunque la base haya seguido.
- [x] 2.3 Implementar `Version` (con `sync.Once`) y el parseo de `git version` para Homebrew, Apple Git y Git for Windows. Verificar con un test de tabla del parseo y un test que lo corre contra el git del runner.
- [x] 2.4 Implementar la integración de D3 (`Integrated(dir, base, tip)`), con los dos atajos. Verificar con tests sobre repos reales: squash merge; squash y la base siguió con un commit ajeno; integrada solo en parte; el squash revertido en la base; un merge que conflictúa; y que después de correrla `git status` y las ramas no cambiaron.

## 3. El estado de cada worktree (`internal/cli`)

- [x] 3.1 Sumar `Now` a `Env` y llenarlo en `cmd/git-wt/main.go` según D5. Verificar con los tests existentes en verde.
- [x] 3.2 _(El git viejo se simula envolviendo el runner de git de los tests (`cli.FakeGitVersion`), que responde `git version 2.37.1`: igual en los tres OS y sin un script en el PATH.)_ Extraer `a.readBase` de `a.readMerged` sin cambiar su comportamiento, y sumar la integración a `a.readMerged` con el aviso de git viejo. Verificar con los tests existentes de `wt remove` en verde, y con los escenarios de `git-worktrees` "Squash merge", "Squash merge after the base moved on", "Partly integrated", "Changes reverted in the base", "Merge that would conflict" y "Old git" (este con un `git` falso en el PATH que responde `git version 2.37.1` y delega el resto al git real).
- [x] 3.3 _(El worktree que git no puede leer es uno cuyo archivo `.git` apunta a un directorio que no existe: falla igual en los tres OS, también como root.)_ Implementar `a.readStates` en `internal/cli/state.go`, en paralelo con el tope de D4, con el worktree prunable leído desde el principal y los avisos ordenados. Verificar con tests in-process "Directory gone", un worktree cuyo directorio no es legible (aviso con su nombre, exit 0; en Windows, con un directorio sin permisos de lectura), "Base not found" con un solo aviso, y que dos corridas seguidas dan la misma salida.

## 4. La tabla y el JSON (`list-worktrees`)

- [x] 4.1 Sumar las columnas a `listRows` y `--all-repos` según D6. Verificar con tests in-process "Header", "Mixed changes", "Clean worktree", "Conflict", "Ahead and behind", "Same commit", "Ahead of the upstream", "Upstream deleted", "No upstream", "Hours", "Weeks", "Merged branch", "Squash-merged branch", "Rebase stopped", "Base of each repository", y los existentes de la tabla ("Alignment with color" con las flechas incluidas) en verde.
- [x] 4.2 Implementar `--full`. Verificar con tests in-process "Full table", "Without full", y `--full --all-repos`.
- [x] 4.3 Sumar los campos de "JSON state" a `wt.list.v1`. Verificar con tests in-process "State as JSON", "Gone upstream as JSON", `diff` con y sin `--full`, y los tests existentes del JSON en verde.
- [x] 4.4 Verificar "Stale remote-tracking branch" con un remote que no existe en el disco (una URL a un directorio borrado): `wt list` sale con 0 y no escribe nada de git en stderr.
- [x] 4.5 Actualizar el help de `wt list` (las columnas y `--full`). Verificar con el test de help existente.

## 5. Docs e integración

- [x] 5.1 _(También el help de `wt remove`, que decía que un squash merge no cuenta.)_ Actualizar `docs/design/product.md` §4 (la fila de `wt list`: las columnas y que no usa la red) y la lista de comandos de `README.md`. Verificar con `grep -n "wt list" docs/design/product.md README.md`.
- [x] 5.2 _(Corrido en Linux: gofmt, vet (también con `GOOS=windows`), `go test -race`, validate 1.13.0 sin fallos y los 5 targets. macOS y Windows los cubre el CI.)_ Correr `gofmt -l .`, `go vet ./...` (también con `GOOS=windows`), `go test -race ./...`, `openspec validate --all --strict` (CLI 1.13.0) y la cross-compilación de los 5 targets de `.goreleaser.yaml`. Verificar que gofmt no imprime nada y que no hay fallos nuevos.
- [x] 5.3 _(El PR #37 ya tiene el título.)_ Integrar el change:
  - Sumar en `## [Unreleased]` de `CHANGELOG.md`: en *Added*, las columnas de estado de `wt list`, `--full` y los campos de `wt.list.v1`; en *Changed*, que `wt remove` borra la rama integrada en la base (un squash merge) sin `-D`.
  - Abrir el PR titulado `feat(list-worktrees): show the state of every worktree in wt list [v0.4.0-alpha.2]`.

  Verificar el título con `git fetch origin && go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<título>"`.

## Workflow follow-up

- Archivar con `/opsx:archive list-worktrees` en el mismo PR, sincronizando las specs, con todas las tareas tildadas y el CI en verde.
- Correr `openspec validate --all --strict` después del archive y commitear en la misma rama.
