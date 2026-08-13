# GitFleet Security and Upgrade Review

## Scope

This review treats GitFleet as a local multi-repository operator tool. It is not a credential broker and does not require access to the stec case database.

## Improvements applied

| Area | Improvement |
|---|---|
| Command execution | Replaced the shell-interpreted stale-branch pipeline with native `git` invocations and argument passing. |
| Cancellation | Worker result delivery now observes cancellation rather than blocking indefinitely on a full result channel. |
| Configuration | Config directories use mode `0700`; config files use mode `0600`; writes are atomic. |
| Validation | Worker counts are bounded and ignore-directory entries cannot contain traversal or path-separator components. |
| CI | Default GitHub Actions permissions are read-only; release publication receives write permission only in its tag-gated job. CI now uses Go 1.26.x, race tests, vet, formatting, and module verification. |
| Tests | Added configuration rejection/default tests and a bare-remote stale-branch integration test. |

## Trust boundary

GitFleet may read and mutate repositories selected by the operator. It must not receive case data, database keys, biometric material, or GitHub tokens. Future orchestration should pass explicit repository paths and bounded actions, never shell fragments.

## Validation

Go 1.26.1 `go test ./...`, `go vet ./...`, `go mod verify`, formatting, and `git diff --check` pass locally. Race testing remains a CI responsibility when the runner provides cgo and the race runtime.
