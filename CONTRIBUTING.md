# Contributing

Français : [CONTRIBUTING.fr.md](CONTRIBUTING.fr.md)

## Before writing code

Open an issue first for anything beyond a fix. The design is written down in
[`docs/conception.md`](docs/conception.md) (French) and is authoritative:
changing it is a discussion, not a patch.

## No game file

**No model, table, texture or character mesh enters this repository**, not even
in an issue. A defect is reproduced with a file identifier and a game version, or
with a file fabricated by a test.

A `.json` sheet carries a character's name and realm: remove both before
attaching it to an issue.

## What a contribution is judged against

Code conventions and the test doctrine are in [`docs/go.md`](docs/go.md)
(French). What follows is the enforceable summary.

- `make lint && make test && make race && make vulncheck && make sec` pass.
- The written mesh is closed, oriented, and every edge is shared by exactly two
  triangles.
- No dependency: neither a Go module nor an external program.
- Every declaration has documentation. Comments say *why*, never restate the next
  line.
- No banners, no decorative emoji, in code or in messages.

## Delivery

**One change, one branch, one commit.** The branch starts from an up-to-date
`master` and is named `<type>/<subject>`, the type being the conventional prefix
of its commit: `feat/`, `fix/`, `docs/`, `chore/`, `test/`, `refactor/`. It goes
back to `master` through a pull request.

**Documentation ships with the change**, and so does the
[`CHANGELOG.md`](CHANGELOG.md) section: it is reviewed in the pull request, when
it matters.

**A message says what changes and why**, in a few lines. The title alone is the
default: a body only exists if it carries something the title does not say and the
diff does not show.

## Language

Identifiers are in English. Documentation is in French: godoc, comments, error
messages. Command-line options and the keys of the `.json` sheet are in French
too, and do not change without a reason: saved sheets depend on them.

Contributions in English are welcome and are not subject to the bilingual commit
rule.
