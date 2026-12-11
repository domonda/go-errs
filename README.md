# go-errs

Go error wrapping with call-stack and function parameter capture.

[![Go Reference](https://pkg.go.dev/badge/github.com/domonda/go-errs.svg)](https://pkg.go.dev/github.com/domonda/go-errs)
[![Go Report Card](https://goreportcard.com/badge/github.com/domonda/go-errs)](https://goreportcard.com/report/github.com/domonda/go-errs)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

## Features

- **Automatic call-stack capture** — Every error created or wrapped with this package records the call stack where it happened, with checkout-independent file paths.
- **Function parameter tracking** — Capture and format function arguments in error messages for detailed debugging.
- **Standard error compatibility** — Works seamlessly with `errors.Is`, `errors.As`, `errors.AsType`, `errors.Unwrap`, and `errors.Join`.
- **Messages without call stacks** — `MessageWithoutCallStacks` strips call stacks, function parameters, and panic debug stacks at every level of a `%w`-wrapped error tree (callers still decide which error classes may be exposed to clients).
- **Practical helpers** — Utilities for not-found errors, single-line error replacement, context errors, logging decisions, panic recovery, and Go iterators (`iter.Seq` / `iter.Seq2`).
- **Sensitive data redaction** — Keep secrets out of logs with `KeepSecret`, `go-pretty` interfaces, or global `Printer` hooks.
- **Sentry stack traces** — Wrapped errors expose `StackTrace() []uintptr` to `sentry-go` automatically, with no extra dependency or glue code.
- **Automated wrapping CLI** — `go-errs-wrap` inserts, updates, validates, and removes `defer errs.Wrap*` statements across your codebase.

## Documentation

Full structured documentation lives in [`docs/`](docs/README.md), organized with the [Diátaxis](https://diataxis.fr) framework:

- **Tutorial** — [Getting started](docs/tutorials/getting-started.md): from install to a real multi-frame error trace
- **How-to guides** — [wrap with parameters](docs/how-to/wrap-errors-with-function-parameters.md), [redact secrets](docs/how-to/redact-sensitive-parameters.md), [not-found & context errors](docs/how-to/handle-not-found-and-context-errors.md), [recover panics](docs/how-to/recover-panics-as-errors.md), [client error messages](docs/how-to/return-error-messages-to-clients.md), [Sentry](docs/how-to/send-stack-traces-to-sentry.md), [the `go-errs-wrap` CLI](docs/how-to/manage-wrapping-with-go-errs-wrap.md)
- **Reference** — [package API](docs/reference/api.md), [configuration](docs/reference/configuration.md), [`go-errs-wrap` CLI](docs/reference/go-errs-wrap.md)
- **Explanation** — [call stacks & wrapper types](docs/explanation/call-stacks-and-wrapper-types.md), [Sentry interop](docs/explanation/sentry-stack-trace-interop.md), [secret redaction & pretty-printing](docs/explanation/secret-redaction-and-pretty-printing.md)

## Installation

Requires Go 1.26 or newer.

```bash
go get github.com/domonda/go-errs
```

## Quick Start

### Create an error with a call stack

```go
import "github.com/domonda/go-errs"

func DoSomething() error {
    return errs.New("something went wrong")
}

// Error output:
// something went wrong
// main.DoSomething
//     main/file.go:12
```

### Wrap errors with function parameters

Use a named error result and `defer errs.WrapWithFuncParams` on the first line of a function. It is a no-op when `err == nil`:

```go
func ProcessUser(userID string, age int) (err error) {
    defer errs.WrapWithFuncParams(&err, userID, age)

    if age < 0 {
        return errors.New("invalid age")
    }

    return database.UpdateUser(userID, age)
}

// Error output:
// invalid age
// main.ProcessUser(`user-123`, -5)
//     main/file.go:45
```

### Format and wrap errors with `%w`

```go
func LoadConfig(path string) error {
    data, err := os.ReadFile(path)
    if err != nil {
        return errs.Errorf("failed to read config: %w", err)
    }
    // ... parse data
    return nil
}
```

## Core Functions

| Category | Functions |
| --- | --- |
| **Create** | `errs.New(text)`, `errs.Errorf(format, args...)`, `errs.Sentinel(text)` |
| **Wrap with parameters** | `errs.WrapWithFuncParams(&err, params...)`, `errs.WrapWith0FuncParams(&err)` … `errs.WrapWith10FuncParams(&err, p0, …)` (note singular `WrapWith1FuncParam`), `errs.WrapWithFuncParamsSkip(skip, &err, params...)` |
| **Wrap with call stack only** | `errs.WrapWithCallStack(err)`, `errs.WrapWithCallStackSkip(skip, err)` |
| **Replace errors** | `errs.ReplaceErrNotFound`, `errs.ReplaceIfIs`, `errs.ReplaceIfIsNot`, `errs.ReplaceIfType[T]`, `errs.ReplaceIfNotType[T]` |
| **Unwrap & inspect** | `errs.MessageWithoutCallStacks`, `errs.UnwrapCallStack`, `errs.Root`, `errs.As[T]`, `errs.Type[T]`, `errs.IsType` |

See the [Package API Reference](docs/reference/api.md) for every exported symbol.

## Common Patterns

### Client-Facing Error Messages

`err.Error()` includes call stacks and parameters for your logs, which should not leak to external callers. Choose the right helper for your use case:

- **`MessageWithoutCallStacks(err)`** — Returns the full message with all wrapping context while stripping call stacks, function parameters, and recovered panic debug stacks at every level reached via `%w` or `errors.Join`. It removes only what `errs` adds — underlying messages (such as file paths or database errors) remain intact, so only send it to clients for error classes you explicitly allowlist (for example, domain validation errors).
- **`UnwrapCallStack(err)`** — Removes only the outermost call-stack wrappers; inner call stacks formatted into an outer error's message remain.
- **`Root(err)`** — Returns the innermost error, dropping wrapping context.

```go
if errors.Is(err, ErrInvalidOrder) {
    http.Error(w, errs.MessageWithoutCallStacks(err), http.StatusBadRequest)
} else {
    http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}
```

Always wrap errors with `%w` rather than `%v` or `%s` so `MessageWithoutCallStacks` can reach and strip inner stacks. See [Return error messages to clients](docs/how-to/return-error-messages-to-clients.md) for full details and caveats.

### Protecting Sensitive Data

Three mechanisms keep passwords, tokens, and API keys out of error call stacks, from local to global:

1. **Per call site with `errs.KeepSecret`:**

   ```go
   func Login(username, password string) (err error) {
       defer errs.WrapWithFuncParams(&err, username, errs.KeepSecret(password))
       // Error output includes: Login(`admin`, ***REDACTED***)
       return authenticate(username, password)
   }
   ```

   The value returned by `KeepSecret` implements `Secret`, `fmt.GoStringer`, and `pretty.Stringer`, so it prints as `***REDACTED***` in logs and call stacks while `secret.Secret()` retrieves the original value. Prefer `KeepSecret` over omitting a parameter from `defer errs.WrapWith*`: `go-errs-wrap replace` preserves `KeepSecret` wrappers, whereas omitted parameters are added back.

2. **Per custom type with [`go-pretty`](https://github.com/domonda/go-pretty) interfaces:**

   Implement `pretty.Stringer` (`PrettyString() string`), `pretty.Printable`, or `pretty.PrintableWithResult`. `go-pretty` applies this recursively, even when the type is nested inside a struct:

   ```go
   type Password string

   func (Password) PrettyString() string {
       return "***REDACTED***"
   }
   ```

3. **Globally with `errs.Printer.WithPrintFuncFor`:**

   For third-party types, struct tags, or value patterns, install a custom hook at startup. Unwrap non-nil pointers and interfaces on a local copy (since `go-pretty` calls `PrintFuncFor` before dereferencing) and always fall back to `pretty.PrintFuncForPrintable(v)` so `KeepSecret` and `pretty.Stringer` types keep working:

   ```go
   func init() {
       errs.Printer = errs.Printer.WithPrintFuncFor(func(v reflect.Value) pretty.PrintFunc {
           rv := v
           for (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface) && !rv.IsNil() {
               rv = rv.Elem()
           }
           if rv.IsValid() && rv.Type().String() == "thirdparty.APIKey" {
               return func(w io.Writer) (int, error) {
                   return io.WriteString(w, "***REDACTED***")
               }
           }
           return pretty.PrintFuncForPrintable(v)
       })
   }
   ```

See [How to redact sensitive parameters](docs/how-to/redact-sensitive-parameters.md) and [Secret redaction and pretty-printing](docs/explanation/secret-redaction-and-pretty-printing.md) for more recipes (including struct-tag redaction).

### Not-Found, Replacement, and Context Helpers

```go
// Treat errs.ErrNotFound, sql.ErrNoRows, and os.ErrNotExist uniformly
var ErrUserNotFound = fmt.Errorf("user %w", errs.ErrNotFound)

func GetUser(id string) (*User, error) {
    user, err := db.QueryUser(id)
    if errs.IsErrNotFound(err) {
        return nil, ErrUserNotFound
    }
    return user, err
}

// Or replace in a single return (nil is never replaced)
return errs.ReplaceErrNotFound(err, ErrUserNotFound)
return errs.ReplaceIfIs(err, sql.ErrNoRows, ErrUserNotFound)
return errs.ReplaceIfIsNot(err, flag.ErrHelp, errUsage)
return errs.ReplaceIfType[*json.SyntaxError](err, ErrInvalidConfig)
return errs.ReplaceIfNotType[*ValidationError](err, ErrInternal)
```

Non-blocking context checks and error classification:

```go
if errs.IsContextDone(ctx) { /* canceled or timed out */ }
if errs.IsContextCanceled(ctx) { /* canceled */ }
if errs.IsContextDeadlineExceeded(ctx) { /* timed out */ }

if errs.IsContextError(err) {
    // Don't retry canceled or timed-out operations
}
```

### Panic Recovery

```go
func RiskyOperation() (err error) {
    defer errs.RecoverPanicAsError(&err)
    return doSomethingRisky()
}

func ProcessItem(id string) (err error) {
    defer errs.RecoverPanicAsErrorWithFuncParams(&err, id)
    return processItem(id)
}
```

See [How to recover panics as errors](docs/how-to/recover-panics-as-errors.md) for logging-only (`LogPanicWithFuncParams`, `RecoverAndLogPanicWithFuncParams`) and manual conversion (`AsError`, `AsErrorWithDebugStack`).

### Logging Control

```go
type CustomError struct {
    error
}

func (CustomError) ShouldLog() bool { return false }

if errs.ShouldLog(err) {
    logger.Error(err)
}

// Or wrap any error so ShouldLog returns false
err = errs.DontLog(err)
```

### Unwrapping, Inspection, and Iterators

Since Go 1.26, use the standard library's `errors.AsType[E](err)` when you need the first matching error. `go-errs` provides complementary helpers for full-tree inspection and iterators:

```go
// Collect ALL errors of a type across an entire tree (including errors.Join)
allErrors := errs.As[*ValidationError](err)

// Check concrete type without invoking custom Is/As methods
if errs.Type[*DatabaseError](err) {
    // ...
}

// Convert a single error to an iter.Seq or iter.Seq2 iterator
for err := range errs.IterSeq(myErr) { /* ... */ }
for val, err := range errs.IterSeq2[MyType](myErr) { /* ... */ }
```

> `errs.Has[T](err)` is kept only for backwards compatibility; prefer `_, ok := errors.AsType[T](err)` from the standard library.

## Configuration

Set package-level configuration variables once at startup (for example in `init` or `main`):

```go
// Empty by default (checkout-independent import-path form, e.g. main/file.go).
// Set a prefix to trim from raw runtime paths instead:
errs.TrimFilePathPrefix = "/go/src/"

// Maximum stack frames captured per wrap (default: 32)
errs.MaxCallStackFrames = 64

// Maximum length in bytes of a single formatted parameter before appending …(TRUNCATED) (default: 5000).
// Note: errs.Printer also applies go-pretty's per-element limits first (default MaxStringLength: 200).
errs.FormatParamMaxLen = 500

// Replace global function-call formatting.
// Format parameters via errs.Printer (and enforce FormatParamMaxLen) so
// PrettyString()/PrintFuncFor redaction and truncation stay active:
errs.FormatFunctionCall = func(function string, params ...any) string {
    parts := make([]string, len(params))
    for i, p := range params {
        s := errs.Printer.Sprint(p)
        if len(s) > errs.FormatParamMaxLen {
            s = string(bytes.ToValidUTF8([]byte(s[:errs.FormatParamMaxLen]), nil)) + "…(TRUNCATED)"
        }
        parts[i] = s
    }
    return fmt.Sprintf("%s(%s)", function, strings.Join(parts, ", "))
}
```

See the [Configuration Reference](docs/reference/configuration.md) for full details and defaults.

## `go-errs-wrap` CLI Tool

The `go-errs-wrap` tool inserts, updates, validates, and removes `defer errs.Wrap*` statements across Go files.

### Installation

`go-errs-wrap` lives in its own module (`github.com/domonda/go-errs/cmd/go-errs-wrap`) and requires `go-errs` v1.1.0 or newer in your module. Add `go-errs` first:

```bash
go get github.com/domonda/go-errs@latest
go get -tool github.com/domonda/go-errs/cmd/go-errs-wrap@latest
```

Run it with `go tool go-errs-wrap`, or install the binary from within your module using `go install github.com/domonda/go-errs/cmd/go-errs-wrap`.

> Direct `go install github.com/domonda/go-errs/cmd/go-errs-wrap@latest` does not work because the tool module uses a local `replace` directive for `go-errs`.

To keep the tool's dependencies (such as `golang.org/x/tools`) out of your main `go.mod`, use a separate tools modfile:

```bash
mkdir tools && (cd tools && go mod init example.com/yourmodule/tools)
go get -modfile=tools/go.mod github.com/domonda/go-errs@latest
go get -modfile=tools/go.mod -tool github.com/domonda/go-errs/cmd/go-errs-wrap@latest
go tool -modfile=tools/go.mod go-errs-wrap insert ./...
```

### Commands and Options

| Command | Description |
| --- | --- |
| `insert` | Insert `defer errs.Wrap*` on the first line of functions with a named error result that do not already have one |
| `replace` | Update existing `defer errs.Wrap*` statements and `//#wrap-result-err` markers to match each function's current parameters (preserving `errs.KeepSecret(...)` wrappers) |
| `remove` | Remove all `defer errs.Wrap*` statements and `//#wrap-result-err` markers |

| Option | Description |
| --- | --- |
| `-out <path>` | Write results to `<path>` instead of modifying files in place (ignored with `-validate`) |
| `-minvariadic` | In `replace`, convert existing variadic `WrapWithFuncParams` calls to specialized `WrapWithNFuncParams` (for 0–10 parameters) |
| `-validate` | Dry run for CI: modify nothing, report issues to stderr, and exit `1` if any are found |
| `-verbose` | Print progress to stdout |
| `-help` | Show usage and exit |

### Example

```bash
# Insert wrap statements across a module
go tool go-errs-wrap insert ./...

# Update existing wrap statements after changing function signatures
go tool go-errs-wrap replace ./pkg/...

# Enforce in CI that no function with a named error result is missing a wrap
go tool go-errs-wrap insert -validate ./...
```

Given:

```go
package example

import "context"

func ProcessData(ctx context.Context, id string) (err error) {
	return doWork(ctx, id)
}
```

Running `go-errs-wrap insert example.go` produces:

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

See the [`go-errs-wrap` CLI Reference](docs/reference/go-errs-wrap.md) and [How to manage wrapping with `go-errs-wrap`](docs/how-to/manage-wrapping-with-go-errs-wrap.md) for full details.

## Sentry Stack Traces

Errors wrapped by this package expose `StackTrace() []uintptr` (the `pkg/errors` shape). `sentry-go`'s `sentry.ExtractStacktrace` discovers it via reflection automatically, with no dependency on `sentry-go` or `pkg/errors`:

```go
hub.CaptureException(err) // err's full captured call stack appears in Sentry
```

See [How to send stack traces to Sentry](docs/how-to/send-stack-traces-to-sentry.md) and [Sentry stack-trace interop](docs/explanation/sentry-stack-trace-interop.md).

## Performance

- **Minimal happy-path overhead** — `WrapWith0FuncParams` through `WrapWith10FuncParams` avoid allocating a variadic parameter slice on the nil-error path.
- **Cheap stack capture** — Captures raw program counters via `runtime.Callers` into a slice sized by `MaxCallStackFrames`.
- **Lazy, cached formatting** — Symbol resolution and parameter formatting happen only on the first `Error()` call, and the result is cached for subsequent calls.

## License

MIT License — see [LICENSE](LICENSE) for details.

## Contributing

Contributions are welcome! Please open an issue or submit a pull request.

## Related Packages

- [go-pretty](https://github.com/domonda/go-pretty) — Pretty-printing library used for parameter formatting
