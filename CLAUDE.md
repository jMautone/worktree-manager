# worktree-manager

`wt` manages git worktrees across a multi-repo workspace. It is a from-scratch
Go rewrite of an earlier PowerShell tool, which is retired.

## Read first

- `openspec/config.yaml`: product context, non-negotiable principles, stack,
  and the rules each OpenSpec artifact follows.
- `docs/design/product.md`: scope and milestone order (M1..M7). It is the
  source of truth for what comes next (§7).
- `CONTRIBUTING.md`: branches, pull request titles, versions, releases, and
  [Working on an OpenSpec change](CONTRIBUTING.md#working-on-an-openspec-change).

## How work flows

Every change to what `wt` does is an OpenSpec change, on its own branch:

```
vX.Y/<change> (from mN/<slug>) -> /opsx:propose -> author approves -> /opsx:apply
  -> CHANGELOG + PR into mN/<slug> -> /opsx:archive (same PR) -> squash merge into mN/<slug>
mN/<slug> -> release/vX.Y.0 -> PR into main (full CI matrix) -> squash merge
```

- Never commit to `main` or to a milestone branch `mN/<slug>`. Pick the branch
  prefix from `CONTRIBUTING.md`.
- This holds for every milestone, not only M4. `N` is the milestone that
  ships as `X.Y` (table in `CONTRIBUTING.md`, Versions): `v0.4/` goes into
  `m4/session-state`, `v1.0/` into `m5/<slug>`, `v1.1/` into `m6/<slug>`.
  `<slug>` is a short kebab-case name for the milestone's theme, picked from
  its name in `docs/design/product.md` §7; a milestone has one branch.
- A change branches from its milestone branch and its pull request goes back
  into it, with no version in the title. If `mN/<slug>` does not exist yet when the
  milestone's first change starts, create it from an up-to-date `main` and
  push it. Only `release/vX.Y.0` (cut from `mN/<slug>` when the milestone is done),
  fixes of published code and work outside the milestone go to `main`. See
  `docs/decisions/0004-rama-de-milestone.md`.
- After `/opsx:propose`, stop and wait for the author to approve the
  artifacts. Do not start `/opsx:apply` on your own.
- Archive in the change's own pull request, before the merge, always syncing
  the specs.
- Before pushing a pull request, `git fetch origin` and check its title with
  `go run ./tools/relcheck pr --branch "$(git branch --show-current)" --title "<title>"`.

## Checks

The CI runs these on Linux for pull requests into `mN/<slug>`, and on macOS, Windows
and Linux for pull requests into `main`; run them on macOS before closing a
task:

```sh
gofmt -l .
go vet ./...
go test -race ./...
openspec validate --all --strict
```

Tasks marked **[Windows]** cannot be closed from macOS alone. Pull requests
into `mN/<slug>` do not run the Windows job: until the milestone's release pull
request, `cross-build` is the only check that covers Windows.

## Language

Code, comments, CLI output, help, specs and `README`/`CONTRIBUTING`/`CHANGELOG`
in English. `proposal.md`, `design.md`, `tasks.md`, `docs/decisions/`,
`docs/design/` and pull request bodies in Spanish.
