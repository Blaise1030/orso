# review: port status (src/review)

| Rust | Go | Status |
|---|---|---|
| mod.rs fetch_head / diff / prune_refs / untranslated | `FetchHead`, `Diff(dir, sha, scope)`, `PruneRefs`, `untranslated` | ported; `Diff` takes the site prefix instead of reading settings |
| shots.rs validate / decode_image / validate_uploads / markdown / asset paths / new_id | shots.go | ported |
| image_type::image_mime | `ImageMime` | ported (copy; infrastructure module has no Go port) |
| http.rs preview_state | `previewState` | ported |
| `GET /api/projects/{id}/reviews` (list, ?state=closed) | http.go `list` | ported; prunes review refs and tidies the assets branch (5 min throttle) |
| `GET /api/projects/{id}/reviews/assets?path=&sha=` | `asset` | ported |
| `GET /api/projects/{id}/reviews/{n}` (detail + canDecide/reason) | `detail` | ported |
| `POST …/reviews/{n}/decision` | `decide` | ported (204) |
| `GET …/reviews/{n}/diff` (X-Head-Sha header) | `diff` | ported |
| `GET …/reviews/{n}/preview` | `preview` | ported |
| `GET …/reviews/{n}/conversation` | `conversation` | ported |
| `POST …/reviews/{n}/comments` (body limit `MaxCommentBodyBytes`, 413) | `comment` | ported |
| `POST …/reviews/{n}/review-with-shots` (body limit `MaxBodyBytes`, 413) | `reviewWithShots` | ported |
| clean_assets_on_merge (change.merged subscriber) | `CleanAssetsOnMerge(bus, gh)` | ported |

`Register(mux, Deps{Projects, GitHub, Labels, Scope})` wires the routes; daemon auth is the
caller's. Not wired into `daemon.go` (integrator).

## Interfaces declared here (the integrator supplies them)
- `GitHub` (src/github `GithubAuth`): `SignedInLogin`, `CanPush`, `GitEnv`, `ReviewInbox`,
  `ClosedReviews`, `ReviewDetail`, `Conversation`, `AddComment`, `EnsureHead`,
  `SubmitReviewEvent`, `CommitFilesToBranch`, `RawBlobURL`, `RawFile`, `CleanReviewAssets`,
  `PreviewURL`, `DeployState`, `LiveURL`, `WorkerName` (= `project_worker_name`). Wire types:
  `Detail` (gating fields + `View`, the serialised ReviewDetail), `Inbox`, `Closed`, `File`.
  `Conversation`/`AddComment` return their github values as `any` for encoding. `submit_review`
  is not needed: `decide` maps greenlight/send_back to APPROVE/REQUEST_CHANGES itself.
- `Deps.Labels` = `settings::pr_labels`; `Deps.Scope` = settings' site prefix.

## Tests
Rust tests in scope: 44 (mod.rs 6, shots.rs 10, http.rs 28). Ported and passing: 44.
The http.rs tests run through the routes against a fake `GitHub` holding the Rust mock's data
(pulls 7/8/9/11/12/13, deployments, check runs); the REST-to-value mapping those mocks also
exercised (labels filter, `mine`, comment counts, merged state) is the github port's to test.
Extras: `TestImageTypesComeFromTheBytes` (image_type.rs), `TestShotsBodyNeedsSerdesRequiredFields`,
`TestListPrunesRefsOfClosedChangesAndTidiesAssets`, `TestAMergedChangeTidiesItsImages`.

## Differences
- Detail JSON: `canDecide`/`reason` are appended to the object `View` encodes to.
- 413 bodies are the JSON error envelope; axum answers plain text. Same status.
- JSON field names match case-insensitively in Go; serde is exact.

## Managed git (403d4989)

Git failures keep `git_not_ready` (`platform.AsGitErr`) instead of turning it into GIT_ERR.

## Default branch (26d8cc42)

`FetchHead` refreshes `origin/<default>` and `Diff` takes the merge base with it
(`platform.DefaultBranch`); the preview's `LiveURL` gets the live branch too. Test:
default_branch_test.go (`reviewing_a_change_fetches_and_diffs_against_origin_master` of
tests/changes/default_branch.rs).
