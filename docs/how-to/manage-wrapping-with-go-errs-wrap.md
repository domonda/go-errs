# How to Manage Wrapping with `go-errs-wrap`

Add, update, validate, or remove `defer errs.Wrap*` statements across a whole
codebase mechanically instead of editing functions by hand.

## Prerequisites

- Go 1.26 or newer.
- `go-errs` (v1.1.0+) and `go-errs-wrap` added to your module (see
  [Installation](../reference/go-errs-wrap.md#installation)):

  ```bash
  go get github.com/domonda/go-errs@latest
  go get -tool github.com/domonda/go-errs/cmd/go-errs-wrap@latest
  ```

  Run commands with `go tool go-errs-wrap …`, or install a standalone binary from
  inside your module with
  `go install github.com/domonda/go-errs/cmd/go-errs-wrap`.
- A clean version-controlled working tree — commands modify files in place by
  default, so commit or stash first.

## Insert wrap statements into functions that lack them

1. Run `insert` over a package (or recursively with `/...`):

   ```bash
   go tool go-errs-wrap insert ./...
   ```

   For every function with a named error result and no existing wrap statement,
   `insert` adds the matching `defer errs.WrapWith*FuncParams(&err, …)` on the
   first line (followed by a blank line) and imports `github.com/domonda/go-errs`
   if needed.

2. Review the diff and verify the build:

   ```bash
   git diff
   go build ./...
   ```

## Replace outdated wrap statements

When you add, rename, or remove function parameters, existing wrap statements
drift out of date. Regenerate them with `replace`:

```bash
go tool go-errs-wrap replace ./...
```

`replace` also expands `//#wrap-result-err` marker comments into wrap statements
and **preserves** any parameter already wrapped in `errs.KeepSecret(...)` by
matching its parameter name. If you rename a sensitive parameter (for example
`password` → `pwd`), `replace` cannot match the old name and emits the renamed
parameter unwrapped — audit the diff and re-wrap renamed secrets with
`errs.KeepSecret(...)`. Drop a marker comment on its own line inside a function
when you want `replace` to generate the defer line for you:

```go
func LoadFile(path string) (data []byte, err error) {
	//#wrap-result-err
	return nil, nil
}
```

## Remove all wrap statements

```bash
go tool go-errs-wrap remove ./...
```

This deletes every `defer errs.Wrap*` statement and `//#wrap-result-err` marker,
and removes the `go-errs` import if nothing else in the file uses it.

## Useful flags

- `-out <path>` — write results to `<path>` instead of editing files in place
  (copies the directory, or the whole tree with `/...`; ignored with
  `-validate`).
- `-minvariadic` — in `replace`, convert existing variadic `WrapWithFuncParams`
  calls (with 0–10 parameters) to specialized `WrapWithNFuncParams` calls
  instead of keeping them variadic. (`insert` always emits specialized variants
  for 0–10 parameters.)
- `-verbose` — print each change to stdout as it is made.

## Enforce wrapping in CI with `-validate`

`-validate` modifies nothing; it reports issues to stderr and exits `1` if any
are found. Add a step to your CI workflow:

```bash
# Fail if any function with a named error result is missing a wrap statement
go tool go-errs-wrap insert -validate ./...
```

The other commands support `-validate` as well:

- `replace -validate` fails if any wrap statement is out of date, any
  `//#wrap-result-err` marker inside a function with a named error result
  remains unexpanded (markers outside a function or without a named error result
  emit a stderr warning instead of failing validation), or (with `-minvariadic`)
  any 0–10 parameter call is still variadic.
- `remove -validate` fails if any `defer errs.Wrap*` statement or
  `//#wrap-result-err` marker still exists.

## Verification

- After `insert` or `replace`, run `go build ./...` and `go vet ./...`. Because
  the tool manages imports automatically, everything should compile cleanly.
- Run the matching `-validate` command and confirm it exits with status `0`.

## Troubleshooting

- **A function was skipped by `insert`.** It either has no named error result or
  already has a `defer errs.Wrap*` statement — both are skipped by design. Name
  the result (`(err error)`) to opt it in.
- **`replace` re-added a parameter I removed on purpose.** The tool cannot tell
  whether an omitted parameter was sensitive or forgotten. Wrap sensitive
  parameters with `errs.KeepSecret(...)` (which `replace` preserves) instead of
  omitting them. See
  [How to redact sensitive parameters](redact-sensitive-parameters.md).
- **A `//#wrap-result-err` marker was left untouched with a warning.** The
  marker was outside a function body or inside a function with no named error
  result. Move it onto its own line inside a function with a named error result.
- **`_test.go` files were not changed.** Test files are never processed:
  directory scans skip them, and passing one directly is an error.
- **A non-test file was not changed.** Following `go` command conventions, a
  directory skips files requiring custom build tags and files starting with `.`
  or `_` (pass such a file directly as `<path>` to process it). With `/...`,
  the tool also skips `testdata`, `vendor`, `node_modules`, directories starting
  with `.` or `_`, directories ignored by `go.mod`, and nested modules. Run the
  tool inside a nested module's directory to process it.

## Related

- [`go-errs-wrap` CLI reference](../reference/go-errs-wrap.md) — complete commands, flags, file selection, and exit codes
- [How to wrap errors with function parameters](wrap-errors-with-function-parameters.md) — what the generated statements do
