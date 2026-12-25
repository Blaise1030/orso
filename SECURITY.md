<!-- repo-conventions v2 -->
# Security policy

How a security review of this repo judges a change: what must always hold, what to report, and how severe it is. Read by the code review agent, `review-loop` and anyone reviewing a change for security. The threat model below says what the system is; this file says how to judge it.

## Threat model

- The chat agent runs as the user, with the user's files and a shell, and no OS sandbox. orso guards the assistant's normal path, not a hostile one.
- Accepted risk: the git shim is a guardrail, not a security boundary (#326). It only answers `git` found on `PATH`. An assistant with a shell can run a git binary by its absolute path (`/usr/bin/git`, the managed launcher, `$ORSO_REAL_GIT`), or edit `.git` directly, and so skip the allowlist. Hiding the path would not help: the same files and commands stay reachable. Closing this needs an OS sandbox around the agent, which orso does not have.

## Invariants

Rules that must hold on every change. A change that breaks one is a finding, whatever else it does.

- Every daemon route except `GET /api/health` requires the token (`Authorization: Bearer`, the `wb_session` cookie, or `?t=` on first visit) and passes the Host-header allowlist (`wails/platform/auth.go`).
- Chat agents' `git` on `PATH` stays default-deny: only the allowlist in `wails/gitshim/gitshim.go` reaches the real git. A git run by absolute path is the accepted risk above, not a finding.
- orso never pushes a draft's new changes under `.github/workflows/` until the writer confirms them (`unsentWorkflows` in `wails/changes/remote.go`, which compares with the commits GitHub reports, not the clone's copies, and pushes the commit it checked): once on GitHub they can run with the repository's secrets. The confirmation covers the draft, not one version of the files.
- Tokens and secrets never appear in logs or in the web client bundle.
- File paths from requests and agents stay inside the project folder.

## Report

The kinds of violation a review reports.

- Authentication bypass (token or Host allowlist).
- Token or secret leaks (logs, bundle, URLs beyond first visit, CI output).
- Path traversal out of the project folder.
- Agent sandbox escape (git on `PATH` reaching commands outside the allowlist, shell escapes). Not a git run by absolute path (see Threat model).
- Secrets exposed in CI workflows.

## Severity

What sets the rating, so two reviews rate the same finding the same way.

- Critical: another site or process on the machine can call the daemon without the token, or an agent can escape its sandbox.
- High: a token or secret leaks, or files outside the project can be read or written.
- Medium: information leak that needs another bug to exploit.
- Low: hardening with no known exploit.

## Out of scope

- The marketing site in `site/`.
- Documentation in `docs/`.
- Test fixtures.

## Reporting a vulnerability

- Report suspected vulnerabilities privately through GitHub: the repository's **Security** tab → **Report a vulnerability**. Don't open a public issue.
