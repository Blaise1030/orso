# CI scripts

Helpers run by `.github/workflows/*`. Node built-ins and shell only: no npm packages.

- `ci-select.mjs` picks which tests to run (`just test-affected`, and the manual CI) from the files a change touches. What it does and how to keep it accurate: [docs/conventions/testing.md](../../docs/conventions/testing.md#which-tests-are-picked). When unsure, make it run more, never less.
- `test-affected.mjs` runs that pick locally (`just test-affected`).
- `homebrew-formula.sh` is a release helper used by `release.yml`; `release-cli.sh` (`release.yml`) and `release-dmg.sh` (`desktop-release.yml`) build and name the release assets. `release-check.sh` runs them locally and checks the result (there is no release dry run).
- `check-update-zip.sh` (`desktop-release.yml`) fails the build when a Mac update zip is one the app would refuse. Test, on a Mac: `.github/scripts/check-update-zip.test.sh`.
- `release-notes.mjs` (used by `release-pr.yml`) moves `.github/release-notes.md` and thanks for bug reporters into the release's `CHANGELOG.md` section, and prints the social post. Test: `node --test .github/scripts/release-notes.test.mjs`.

## Autonomous workflow
1. Change `ci-select.mjs` together with `ci-select.test.mjs`, and run `node --test .github/scripts/ci-select.test.mjs`.
2. Check the result on a real diff: `node .github/scripts/ci-select.mjs origin/main HEAD`.
3. Never commit/push/PR unless asked in this session.
