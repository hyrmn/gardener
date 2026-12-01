# gardener

A terminal doctor for Obsidian-style Markdown vaults. `gardener` scans a
vault and reports what needs tending:

- **orphaned notes** no other note links to
- **dead ends** — links pointing at notes that do not exist
- **stubs** — notes with no outbound links
- **stale notes**, ranked by how many other notes still depend on them
- **singleton tags** used by exactly one note

## Quick start

```sh
make build
./bin/gardener ~/vault
```

Point it at any folder of Markdown files. With no path it scans the
current directory. `make install` installs the command via `go install`.

## Flags

| Flag | Default | Meaning |
| --- | --- | --- |
| `--json` | off | Emit machine-readable JSON instead of the Markdown report |
| `--stale-months` | 6 | Notes not modified for this many months are stale |
| `--top` | 20 | Maximum stubs and stale notes listed; `0` lists all |

Orphans, dead ends, and singleton tags are always listed in full.

## How scanning works

- Notes are `*.md` files anywhere in the vault (extension matched
  case-insensitively). Hidden dot-directories such as `.git` and
  `.obsidian` are skipped; symlinks are never followed.
- Counted links: `[[wikilinks]]` including aliases (`[[Foo|bar]]`),
  heading and block anchors (`[[Foo#head]]`, `[[Foo#^block]]`), embeds
  (`![[Foo]]`), and relative Markdown links ending in `.md`
  (`[text](notes/foo.md)`, angle-bracket and `%20`-encoded forms included).
- Wikilink targets match note names case-insensitively anywhere in the
  vault. A link is alive if any note of that name exists.
- Markdown links resolve relative to the linking note; a target starting
  with `/` resolves from the vault root. Paths compare case-insensitively.
- Ignored: anything inside fenced code blocks, inline code spans, and
  same-line `%%comments%%`, plus the YAML frontmatter block.
- A note linking to itself does not count, in either direction.
- Dead ends are reported with the file, line number, and target as written.
- Tags come from the frontmatter `tags`/`tag` keys and inline `#tags`.
  Colors (`#fff`), digit-start tags (`#123`), and URL fragments are not tags.
- Titles are the first body H1; notes without one fall back to the
  filename.

## Output

Redirected output is plain Markdown with zero ANSI escapes, so
`gardener --json vault | jq .deadEnds` and `gardener vault > report.md`
both behave. On a terminal the report renders through Glamour with
auto-selected dark or light styling; set `GLAMOUR_STYLE` to override.

Exit status is 0 for a successful scan (even with findings), 1 for
errors such as an unreadable vault, and 2 for usage errors.

## Limitations

- Only same-line `%%comment%%` pairs are masked; multiline comments are
  treated as body text.
- Markdown links must end in `.md`; extensionless links are ignored.
- Tags that look like hex colors (`#bad`, `#feed`) are treated as colors.
- Staleness uses file modification times, which editors and sync tools
  can touch without real edits.

## Development

```sh
make test     # unit + integration tests
make check    # gofmt, vet, tests, build (what CI runs)
make race     # race-enabled tests
make tidy     # after changing imports
```

The integration test builds the real binary and runs it against
`integration/testdata/vault`, asserting exact findings. That fixture
vault is the executable specification: update the fixture and the
expected values together.

Check cross-platform compilation after platform-sensitive changes:

```sh
GOOS=linux GOARCH=amd64 go build ./cmd/gardener
GOOS=windows GOARCH=amd64 go build ./cmd/gardener
GOOS=darwin GOARCH=arm64 go build ./cmd/gardener
```

## GitHub Actions

Pushes run CI: native checks, race tests, and a six-platform cross-build
matrix. Tag `v*` to build archives with `SHA256SUMS` and publish a
GitHub release.

## License

The Unlicense — see [LICENSE](LICENSE).
