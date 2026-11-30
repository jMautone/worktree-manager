<!--
Título (lo valida el check pr-conventions; ver CONTRIBUTING.md):
  <type>(<scope>)[!]: <summary> [<version>]

  vX.Y/<change>   feat(<change>): ...                 (PR a mN/<slug>, sin versión)
  fix/<slug>      fix(<area>): ... [vX.Y.0-alpha.N]   (PR a main; a mN/<slug> sin versión)
  release/vX.Y.0  chore(release): close MN [vX.Y.0]   (PR a main, cortada de mN/<slug>)
  el resto        sin versión

Un change, o un fix que publica, suma sus líneas bajo [Unreleased] en CHANGELOG.md.
-->

## Resumen

## Qué incluye

## Fuera de alcance

## Plan de pruebas

- [ ] CI verde (ubuntu-latest en un PR a mN/<slug>; macos-latest, windows-latest y ubuntu-latest en un PR a main)
- [ ] `go test ./...` en verde en macOS
