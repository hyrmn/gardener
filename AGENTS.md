# AGENTS.md

## Project overview

`gardener` is a Go CLI that reports the health of an Obsidian-style
Markdown vault: orphaned notes, dead links, stubs, stale notes ranked by
inbound links, and singleton tags. One static binary, no CGO, no
network, no TUI. It must stay cross-platform and cross-shell: absolute
or relative paths, no shell commands, no terminal graphics protocols.

The module path is `gardener`. Use the Go version declared in `go.mod`.

## Common commands

Run from the repository root:

```sh
make fmt
make test
make race
make vet
make check
make build
```

`make check` runs gofmt, vet, tests, and a native build (what CI runs).
Useful smoke tests:

```sh
go run ./cmd/gardener integration/testdata/vault
go run ./cmd/gardener --json integration/testdata/vault
```

Run `make tidy` (or `go mod tidy`) after changing imports. Check
cross-platform compilation after platform-sensitive changes:

```sh
GOOS=linux GOARCH=amd64 go build ./cmd/gardener
GOOS=windows GOARCH=amd64 go build ./cmd/gardener
GOOS=darwin GOARCH=arm64 go build ./cmd/gardener
```

## Project layout

```text
cmd/gardener/          Thin CLI entry point: flags, terminal detection, wiring
internal/vault/        Vault walking, frontmatter parsing, note model
internal/scan/         Content scanning: wikilinks, embeds, Markdown links, inline tags
internal/analyze/      Link resolution, graph metrics, JSON report model
internal/report/       Markdown report, JSON output, Glamour rendering
integration/           Black-box test: builds the binary and runs it on the fixture vault
integration/testdata/  The fixture vault (the executable specification)
.github/workflows/     CI and tag-triggered release automation
Makefile               Build, test, and release-package targets
```

Keep reusable logic in `internal`, not in the command package. Prefer
focused, table-driven tests alongside the package being changed.

## Design notes and invariants

### Vault walking (`internal/vault`)

- `Note.Content` is LF-normalized, BOM-stripped, and includes the
  frontmatter; `Frontmatter.BodyStart` is the 0-based index of the first
  body line. Scan skips lines before it.
- Frontmatter is parsed with `gopkg.in/yaml.v3`; malformed YAML degrades
  to no frontmatter tags but the region is still consumed.
- `Note.Title` (first body H1, filename-stem fallback) is model metadata
  for future output formats; no report or JSON field surfaces it yet.
- Dot-directories are skipped except the root the user passed. Symlinks
  are never followed (WalkDir default plus an explicit check). The `.md`
  extension matches case-insensitively. Walk and read errors are fatal
  (non-zero exit); parsing quirks never are.

### Content scanning (`internal/scan`)

- Line-based scanning with fenced-block tracking: fences open at >=3
  backticks or tildes (info strings allowed) and close at the same
  character with a run at least as long.
- Inline code spans (backtick runs closed by an equal-length run on the
  same line) and same-line `%%comment%%` pairs mask link and tag
  detection.
- Wikilinks: alias split at the first pipe, anchor cut at the first `#`
  or `^`. `Link.Raw` keeps the anchor, `Link.Target` does not; empty
  targets are skipped entirely. `![[x]]` embeds are links with kind
  `LinkEmbed`.
- Markdown links: destination captured, angle brackets stripped, title
  cut at whitespace, `%XX` decoded, anchor cut for `Target`. Links with
  a URL scheme (this covers Windows drive letters), bare `#anchors`, and
  non-`.md` destinations are dropped.
- Inline tags: `#` + body of `[A-Za-z][A-Za-z0-9_/-]*`, stored bare,
  lowercased, unique, in order. Three- or six-character hex bodies are
  colors, not tags; the preceding rune must be line start, whitespace,
  or one of `{'",;:` or a backtick — `(` and `[` are excluded so link
  anchors such as `[[#heading]]` and `](#frag)` never become tags.

### Analysis (`internal/analyze`)

- `Run` is a thin orchestrator (Walk, then Scan per note); the graph
  logic lives in the unexported `analyze` seam so tests construct notes
  and scan results directly.
- Wikilink targets match note stems case-insensitively vault-wide; a
  link is alive when any note matches. Markdown links resolve relative
  to the linking note, or from the vault root when the target starts
  with `/`.
- Self-links are skipped entirely: no outbound, no inbound, not dead.
  Inbound counts distinct source notes. Dead ends carry the file, line,
  and `Link.Raw`.
- Sorting: orphans by path; dead ends by file then line; stubs and
  stale by inbound desc then path, capped by `Top` (`<= 0` means
  unlimited); singleton tags ascending.
- Every `Report` slice is non-nil so JSON emits `[]`, never `null`, and
  `Ranked.ModTime` uses the `omitzero` json tag (stubs omit it).

### Report (`internal/report`)

- `Markdown` sections are fixed: Summary, Orphaned notes, Dead ends,
  Stubs, Stale notes, Singleton tags — heading `# Garden Health` first,
  trailing newline last.
- Redirected (non-TTY) output is the raw Markdown with zero ANSI
  escapes; it never passes through Glamour. TTY output renders via
  `charm.land/glamour/v2` with `GLAMOUR_STYLE` respected and auto
  dark/light selection otherwise.

### CLI (`cmd/gardener`)

- Keep the command package thin: flags (`--json`, `--stale-months`,
  `--top`), terminal detection via `github.com/charmbracelet/x/term`,
  dark-background detection via `charm.land/lipgloss/v2`, then
  `analyze.Run` and `report`. Exit 0 after a successful scan (findings
  are not errors), 1 on scan errors, 2 on usage errors.

### Integration tests (`integration`)

- `integration/gardener_test.go` builds the real binary
  (`go build`, `CGO_ENABLED=0`) and runs it against a temp copy of
  `integration/testdata/vault` with pinned modification times. It
  asserts the exact findings, `--top` capping, ANSI-free redirected
  output, and the non-zero exit for a missing vault.
- The fixture vault is the executable specification: update fixture
  files and expected values together, in the same change.
- Tests skip under `go test -short`.

### Build and release automation

- `make build` honors `GOOS`/`GOARCH`; Windows builds gain an `.exe`
  suffix. `make release VERSION=x.y.z` runs native checks and packages
  the binary, `README.md`, and `LICENSE` for each entry in
  `RELEASE_PLATFORMS`. Unix uses `.tar.gz`, Windows `.zip`, and
  `SHA256SUMS` covers every archive. Packaging requires a POSIX shell,
  `tar`, `zip`, and `sha256sum`.
- `.github/workflows/ci.yml` runs native checks and race tests, then
  cross-builds the six-platform matrix. `.github/workflows/release.yml`
  runs only for `v*` tags and publishes a release with generated notes.
  Keep `contents: write` limited to the release workflow.

## Development guidelines

- Make minimal, idiomatic changes and follow existing package
  boundaries. No unnecessary comments; short package docs and
  one-line doc comments on non-obvious exported behavior only.
- Keep the dependency set small: `yaml.v3` for frontmatter, the
  Charm stack for terminal rendering. No CGO, no network access at
  runtime or in tests.
- Add or update tests for behavior changes. Run the full test suite,
  vet, and relevant builds before finishing.
- Update `README.md` whenever user-facing behavior, installation,
  options, or limitations change.
- Update this file whenever architecture, commands, dependencies, or
  invariants change.
- The project is released under The Unlicense; see `LICENSE`.
