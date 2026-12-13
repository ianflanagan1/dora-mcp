`devbox run -- task check` lints and tests, and fails on any problem.

## Moving to the Go preset

This project is still on its own checks, with no `pre-commit` task and outside the agent worktree pool. It moves to the Go preset, `~/projects/go/presets/ianf-strict-2`, in one commit, once two checks it needs exist:

- An exhaustruct that doesn't require a field marked `Deprecated:`. `&mcp.ServerOptions{…}` has 19 fields, 4 of them deprecated: exhaustruct wants every field named and staticcheck's SA1019 reports a deprecated one named, so no literal passes both. The preset then runs it in place of exhaustruct_v5.
- A no-zero-values that allows the zero value beside a false ok that isn't the last result: `Store.Deployment` returns `dora.Deployment{}, false, nil` for no such deployment, and the error only for a database failure.

The other findings under the preset were fixed in 595c404 to a98059b. In the migration, name `http.Server`'s `MaxHeaderValueCount` and `DisableClientPriority`, which are new in Go 1.27, and drop the `//nolint:gosec` comments the old config needed. Link its `go.work` to `~/projects/go/shared.go.work` then too: Go 1.26 refuses that workspace. Copy `~/projects/go/basicimporter` for the layout.
