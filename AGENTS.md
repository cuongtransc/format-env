# format-env (fenv): agent notes

## CI levels

| Level | Checks | When | Measurement |
|---|---|---|---|
| `ci:fast` | `fmt:check`, `lint` (`go vet`), `test` (`go test ./...`) | every commit (pre-commit hook) | 2.2 s, 2026-12-29, laptop (macOS), test cache cleared, `mise run ci:fast` timed from a Python parent with `time.perf_counter()` |
| `ci` | the same steps as `ci:fast` | once when a change is done | not measured separately |
| `ci:full` | the same steps as `ci:fast` | a release | not measured separately |

Every check is hermetic (temp dirs only), so the three levels run the same steps. The repository
has no pipeline. `ci:full` does not include `test:e2e`, `test:load`, `smoke` and `uat` (none exist).
