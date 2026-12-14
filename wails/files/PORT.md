# files: port status (src/files)

| Rust | Go | Status |
|---|---|---|
| `GET /api/tree?project=&path=` | `Register` → `tree` | ported (sandbox is `platform.Tree`) |
| `GET /api/file?project=&path=[&raw=true]` | `Register` → `file` | ported; raw sets `Content-Type`, `nosniff`, CSP `sandbox` |

Not wired into `main.go`/`daemon.go` (not this package's file): call `files.Register(mux, projects)`.

## Tests
The files routes have no tests of their own in Rust; they live in tests/checkpoints/checkpoints.rs.
Those 4 (tree_and_file_reads, file_apis_are_sandboxed, nested_vcs_dirs_are_blocked_and_hidden_at_any_depth,
oversized_files_are_rejected_with_413) are ported here and pass; they are counted under checkpoints.
`TestFileAPIsAreReadOnly` is the "no write verbs" half of endpoints_require_auth_and_are_read_only.

## Differences
- The tests seed a small git repo instead of the scaffolded starter (no project registry in Go yet).
- `raw` accepts only `true`/`false` like serde; anything else is 400 BADREQ.
