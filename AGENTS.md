# Agent instructions

For the project layout, development commands, and how the web UI is built and styled, read the [Project structure](README.md#project-structure), [Commands](README.md#commands), and [Web UI](README.md#web-ui) sections of README.md. The rest of the README is written for people; skip it unless the task needs it.

## Architecture

- `internal/board` is the dashboard's own model of a board.
  `internal/jira` builds it from Jira's responses (`BoardSource`, mapped in `epics.go`), and `internal/web` renders it, knowing Jira only through its `BoardSource` interface: keep Jira's types out of `web` and `views`.
- The dashboard mirrors the board as it is set up in Jira. When a feature has a counterpart in the board's settings, such as columns or quick filters, take it from Jira rather than designing a dashboard-only version.
- Jira returns only the issue fields a request names: to show a new field, also add it to `boardFields` in `internal/jira/board.go`.
- Custom field IDs differ on every Jira site: look them up by schema type, as `CustomFields` in `internal/jira/endpoints.go` does, and never hard-code a `customfield_NNNNN` ID.

## CI

<!-- LINT.IfChange(checks) -->
CI also runs checks that `mise run lint` does not: `typos`, `ifttt-lint`, and `gitleaks`. Their tools are pinned in `mise.ci.toml`, which mise loads only when `MISE_ENV=ci` is set, so prefix every command with it: install with `MISE_ENV=ci mise install`, then run `MISE_ENV=ci typos` and `MISE_ENV=ci ifttt-lint --vcs git --diff main...HEAD` before pushing.
<!-- LINT.ThenChange(//mise.toml:lint_task) -->
In a jj repository, keep `--vcs git` as CI does, since ifttt-lint's jj mode reports a file as missing when one commit renames it and a later one changes it.
Git's `HEAD` is `@-` there, so when `@` holds the work to check, replace `HEAD` with `$(jj log -r @ --no-graph -T commit_id)`.
CI runs tests on Linux.

GitHub requires the `CI`, `Audit`, and `Lint Commits` checks, and the `golangci-lint` and `zizmor` code scanning results. `CI` and `Audit` are aggregate jobs, so add any new job to the `needs` list of its workflow's aggregate job, and don't rename those three jobs. zizmor audits the workflows in CI, so follow the existing jobs: pin actions to a commit SHA with a version comment, and check out with `persist-credentials: false`.

## Configuration

The settings, their environment variables, and where they are stored are described under [Configuration](README.md#configuration).
`internal/configure/` holds the prompts of `dashboard-for-jira configure` and `start`; both check the settings with Jira before saving them.
The API token is read and saved through `github.com/zalando/go-keyring`.
Tests must not touch the real password store or settings file: call `keyring.MockInit()` in any test that reads or saves a token, and keep `config.json` under `t.TempDir()`.
Tests that load settings must also clear `JIRA_SITE`, `JIRA_EMAIL`, `JIRA_API_TOKEN`, `JIRA_BOARD_ID`, and `PORT` with `t.Setenv`, because variables set in the developer's shell override the file.

## Conventions

<!-- LINT.IfChange(commit_subject) -->
- Write commit messages as Conventional Commits with a capitalized subject of at most 50 characters (e.g. `feat: Add login`). Check them with `mise run check-commits`.
<!-- LINT.ThenChange(//committed.toml:commit_subject) -->
- Use narrow `LINT.IfChange` / `LINT.ThenChange` directives when duplicated cross-file content must stay in sync and cannot be eliminated.
  Write targets as repository-root paths starting with `//` (e.g. `//mise.toml:go_version`); ifttt-lint enforces them in CI.
  Put them inside the declaration they guard, around only the lines that must stay in sync; placed directly above a declaration, Go reads them as its doc comment.
- Don't repeat README.md in AGENTS.md. When agents need something from the README, link the specific sections rather than the whole file, since most of the README is written for people.
- Prefer building strings from parts with `fmt.Sprintf`, and errors with `fmt.Errorf`, over joining them with `+`; this includes expressions in `.templ` files.
  Appending a piece to a string with `+=` is fine.
  Prefer building URLs with `net/url` (`url.URL`, `JoinPath`, `url.Values`).
- Take optional per-call settings as an exported options struct whose zero value means the defaults (e.g. `RequestOptions{}`), not as variadic functional options.
  The zero value should be the safe choice: `RequestOptions{}` always asks Jira, and a caller gets a cached response only by setting `CacheTTL`.
- Ask before adding a `//nolint` directive, and only for a finding that `mise run lint` actually reports and that cannot be fixed.
- Separate the steps of a long function with blank lines.
- Write a comment only where a reader would otherwise misread the code; most choices need no explanation.
- Change only what the task asks for; propose extra tests, checks, or safeguards instead of adding them.

## Decisions

Before changing architecture, dependencies, or how the app talks to Jira, read the records in `docs/decisions/`.
Do not go against an accepted record silently: propose a new record that supersedes it.
Add a record only for a decision that shapes the whole project and is costly to reverse, such as the stack, how the app authenticates, where it keeps data, or how it is distributed; most changes need none.
Write records following `docs/decisions/README.md`, and never rewrite one that has been pushed: amend or supersede it with a new record.

## Version control

If a `.jj` directory exists in the repository root, default to using `jj` (Jujutsu) for version control; otherwise, use `git`.

- Every commit on `main` must pass CI. Pull requests land as a squash or a merge commit, so a PR's own commits need not each pass.
- Keep commits atomic: one responsibility each, with code, tests, and docs updated together. Put file renames in their own commit.
- Squash pull requests by default. Use a merge commit only when the history is worth keeping, such as what was tried or how a bug was tracked down.
- A release is a semantic version tag on `main`, such as `v0.1.0`, which `go install` resolves. Never move or delete a pushed tag: the Go module proxy keeps the first version it saw.
