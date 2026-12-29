# format-env (fenv): agent notes

Sources: `main.go` (flags, exit codes), `render.go` (parse, render, atomic write), `check.go`
(`--check-template`, `--missing`). The package stays at the repository root: the remote pre-commit
hook (`.pre-commit-hooks.yaml`, `language: golang`) installs it as `format-env`. Release asset names
stay `fenv_<os>_<arch>`: mise's github backend picks the asset by that suffix.

## CI levels

| Level | Checks | When | Measurement |
|---|---|---|---|
| `ci:fast` | `fmt:check`, `lint` (`go vet`), `test` (`go test ./...`) | every commit (prek pre-commit hook, after the staged secret scan) | 2.2 s, 2026-12-29, laptop (macOS), test cache cleared, `mise run ci:fast` timed from a Python parent with `time.perf_counter()` |
| `ci` | the same steps as `ci:fast` | once when a change is done | not measured separately |
| `ci:full` | `ci:fast` plus `security:secrets` (betterleaks over the git history) | the pipeline: every pull request, `main`, and a release tag | not measured |

Every test is hermetic (temp dirs only). The pipeline is GitHub Actions (`.github/workflows/ci.yml`);
it installs the tools from `mise.lock` and runs `mise run ci:full`. `ci:full` does not include
`test:e2e`, `test:load`, `smoke` and `uat` (none exist).

## Release

Push a tag `vX.Y.Z` on `main`: `.github/workflows/release.yml` runs `ci:full`, `mise run build` and
publishes the release with the four binaries and `sha256sums.txt`.
