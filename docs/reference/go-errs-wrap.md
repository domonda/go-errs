# `go-errs-wrap` CLI Reference

`go-errs-wrap` is a code-transformation CLI that manages `defer errs.Wrap*`
statements in Go source files. It can insert missing wrap statements, replace
outdated ones to match each function's current parameters, validate them in CI,
or remove them.

## Installation

`go-errs-wrap` is a separate module (`github.com/domonda/go-errs/cmd/go-errs-wrap`)
and requires `go-errs` v1.1.0 or newer in your module. Add `go-errs` first:

```bash
go get github.com/domonda/go-errs@latest
go get -tool github.com/domonda/go-errs/cmd/go-errs-wrap@latest
```

Run it with `go tool go-errs-wrap`, or install a standalone binary from within
your module using `go install github.com/domonda/go-errs/cmd/go-errs-wrap`.

> **Why two steps?** Older `go-errs` versions still contained the tool's
> packages (causing ambiguous imports), and direct
> `go install github.com/domonda/go-errs/cmd/go-errs-wrap@latest` fails because
> the tool's `go.mod` uses a local `replace` directive for `go-errs`.

To keep the tool's dependencies (such as `golang.org/x/tools`) out of your main
`go.mod`, track it in a separate tools modfile:

```bash
mkdir tools && (cd tools && go mod init example.com/yourmodule/tools)
go get -modfile=tools/go.mod github.com/domonda/go-errs@latest
go get -modfile=tools/go.mod -tool github.com/domonda/go-errs/cmd/go-errs-wrap@latest
go tool -modfile=tools/go.mod go-errs-wrap insert ./...
```

## Synopsis

```
go-errs-wrap <command> [options] <path>
```

`<command>` must be `insert`, `replace`, or `remove`. All options must appear
**before** `<path>`; any argument after `<path>` is an error.

### Path and file selection

`<path>` can be:

- **A single `.go` file** — processes only that file. Passing a `*_test.go` file
  is an error.
- **A directory** — processes the Go package in that directory (including `main`
  packages), skipping `*_test.go` files, files requiring custom build tags, and
  files starting with `.` or `_` (pass such non-test files explicitly as
  `<path>` to process them).
- **A recursive pattern** (`dir/...`, bare `...`, or `dir\...` on Windows) —
  processes all packages below the directory, also skipping `testdata`,
  `vendor`, `node_modules`, directories starting with `.` or `_`, directories
  ignored by `go.mod`, and nested modules. Unlike the `go` command, `/...` on a
  directory outside any module (such as a multi-module repo root with only
  `go.work`) processes all modules below it; `go.work` is not read.

## Commands

| Command | Description |
| --- | --- |
| `insert` | Insert `defer errs.Wrap*` on the first line of every function with a named error result that does not already have one (followed by a blank line) |
| `replace` | Replace existing `defer errs.Wrap*` statements and `//#wrap-result-err` markers with freshly generated code matching each function's current parameters |
| `remove` | Remove all `defer errs.Wrap*` statements and `//#wrap-result-err` marker comments |

## Options

| Option | Description |
| --- | --- |
| `-out <path>` | Write results to `<path>` instead of modifying source files in place (see [Output behavior (`-out`)](#output-behavior--out) below). Ignored when `-validate` is set. |
| `-minvariadic` | In `replace`, convert existing variadic `WrapWithFuncParams` calls (with 0–10 parameters) to specialized `WrapWithNFuncParams` variants instead of preserving them as variadic. (`insert` and `//#wrap-result-err` markers always emit specialized variants for 0–10 parameters.) |
| `-validate` | Dry run: modify nothing, report issues to stderr, and exit `1` if any are found. Intended for CI. |
| `-verbose` | Print progress to stdout. |
| `-help` | Show usage and exit `0`. |

### Output behavior (`-out`)

- An empty path (`-out ""`) is an error (preventing accidental in-place edits
  from unset shell variables).
- **Directory source:** produces a copy of the directory (or the full directory
  tree with `/...`) where only rewritten Go files differ. Version-control
  metadata (`.git`, `.hg`, `.svn`), symlinks to directories, and special files
  are skipped. `<path>` must not be, lie inside, or contain the source
  directory, and symlinks inside an existing `<path>` must not point outside it.
- **File source:** writes to `<path>` if it ends in `.go` (and is not an
  existing directory), otherwise writes the file into the directory `<path>`
  (creating it if needed). The output file must not be the source file.

### What `-validate` checks per command

| Command | `-validate` fails if it finds |
| --- | --- |
| `insert` | Any function with a named error result that lacks a wrap statement |
| `replace` | Any wrap statement whose parameters are out of date, any unexpanded `//#wrap-result-err` marker inside a function with a named error result (misplaced markers outside a function or without a named error result only warn to stderr), or (with `-minvariadic`) any 0–10 parameter variadic call |
| `remove` | Any remaining `defer errs.Wrap*` statement or `//#wrap-result-err` marker |

## Exit codes

| Code | Meaning |
| --- | --- |
| `0` | Success — operation completed, or `-validate` found no issues |
| `1` | Error — validation found issues, bad argument, or file/rewrite error |
| `2` | Invalid option (unknown flag or flag missing its value) |

## Generated statement selection and imports

`insert` and `replace` pick the wrap function from the number of named (non-`_`)
parameters:

- 0 parameters → `defer errs.WrapWith0FuncParams(&err)`
- 1 parameter → `defer errs.WrapWith1FuncParam(&err, p0)`
- 2–10 parameters → `defer errs.WrapWithNFuncParams(&err, …)`
- 11+ parameters → `defer errs.WrapWithFuncParams(&err, …)`

`&err` uses the function's actual named error result (the last one if there are
multiple).

**Import management:**

- A missing `github.com/domonda/go-errs` import is added automatically and
  imports are grouped with `goimports`. When no import is added, rewritten files
  are formatted like `gofmt`, keeping existing import groups intact.
- Any `go-errs` import that becomes unused after a rewrite is removed.
- Generated statements reuse the file's existing `go-errs` import name (and
  `replace` preserves the name used by an existing statement). If a receiver,
  type parameter, parameter, result, or local declaration shadows that name — or
  the file does not yet import `go-errs` — the tool picks one unshadowed name
  free across all new statements, other imports, and package-level declarations
  (including test files): `errs`, then `goerrs`, `goerrs2`, and so on.

## The `//#wrap-result-err` marker

Instead of writing a `defer errs.Wrap*` line by hand, place a marker comment on
its own line inside a function:

```go
func LoadFile(path string) (data []byte, err error) {
	//#wrap-result-err
	return nil, nil
}
```

`replace` expands each marker into the matching `defer errs.Wrap*` statement,
and `remove` deletes markers alongside wrap statements. A marker outside a
function (or inside a function without a named error result) is left in place
with a warning to stderr.

## Secret preservation

`replace` preserves parameters wrapped in `errs.KeepSecret(...)` by matching the
parameter's identifier name, so secrets marked once stay redacted across
regenerations as long as the parameter keeps its name. If you rename a secret
parameter, `replace` emits the new name unwrapped — re-wrap it with
`errs.KeepSecret(...)` and audit the diff. Omitting a sensitive parameter does
**not** survive (`replace` re-adds it), so wrap it with `KeepSecret` instead.
See [How to redact sensitive parameters](../how-to/redact-sensitive-parameters.md).

## Examples

```bash
# Insert wrap statements into every function missing one
go tool go-errs-wrap insert ./pkg/...

# Update existing wrap statements in one file
go tool go-errs-wrap replace ./pkg/mypackage/file.go

# Convert existing variadic calls to fixed-arity variants
go tool go-errs-wrap replace -minvariadic ./pkg/...

# Remove all wrap statements recursively
go tool go-errs-wrap remove ./pkg/...

# Write results to a separate directory tree instead of editing in place
go tool go-errs-wrap insert -out ./output ./pkg/...

# CI: fail the build if any function is missing a wrap statement
go tool go-errs-wrap insert -validate ./pkg/...
```

### Example transformation (`insert`)

Input (`example.go`):

```go
package example

import "context"

func ProcessData(ctx context.Context, id string) (err error) {
	return doWork(ctx, id)
}
```

After `go-errs-wrap insert example.go`:

```go
package example

import (
	"context"

	"github.com/domonda/go-errs"
)

func ProcessData(ctx context.Context, id string) (err error) {
	defer errs.WrapWith2FuncParams(&err, ctx, id)

	return doWork(ctx, id)
}
```

`insert` skips functions without a named error result and functions that already
have a `defer errs.Wrap*` statement.

## Related

- [How to manage wrapping with `go-errs-wrap`](../how-to/manage-wrapping-with-go-errs-wrap.md) — task recipes and CI setup
- [Package API reference](api.md) — the `WrapWith*FuncParams` functions emitted by the tool
