# AGENTS.md

Rules for coding agents working in this repository.

## Checks

Run before finishing a change:

- `make lint`: golangci-lint (configured in `.golangci.yml`) and the frontend type-check
- `make test`: Go tests with the race detector

## Go rules

### No global variables

Do not declare package-level variables. Keep state in a struct and pass it
in, or create it inside a function. For fixed values, use:

- a `const`, for strings, numbers and other constant values;
- a function that returns a new value, for slices, maps and structs
  (e.g. `func DefaultSkipDirs() []string`);
- a constant pattern compiled where it is used, for regular expressions.

Exceptions, only where Go offers no alternative:

- `//go:embed` variables, which Go requires at package level;
- sentinel errors, named `Err...` and created with `errors.New`, so callers
  can match them with `errors.Is`;
- `version` in `internal/app`, which builds set with `-ldflags -X`.

The `gochecknoglobals` linter enforces this rule in `make lint`. Do not
silence it with `//nolint`; change the code instead.
