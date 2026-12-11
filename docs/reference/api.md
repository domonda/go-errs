# Package API Reference

Complete reference for the exported surface of `github.com/domonda/go-errs`.
Import the package as `errs`:

```go
import "github.com/domonda/go-errs"
```

Every function that captures a call stack records program counters at the point
it runs, so wrap errors where they are produced. Formatting is lazy: the call
stack and parameter values are rendered only on the first `Error()` call and
cached, so later calls return the same text even if a parameter or formatting
variable changes afterwards.

For tunable package variables (`TrimFilePathPrefix`, `MaxCallStackFrames`,
`FormatParamMaxLen`, `Printer`, `FormatFunctionCall`) see
[configuration.md](configuration.md). For the CLI tool see
[go-errs-wrap.md](go-errs-wrap.md).

## Contents

- [Error creation](#error-creation)
- [Wrapping with a call stack](#wrapping-with-a-call-stack)
- [Wrapping with function parameters](#wrapping-with-function-parameters)
- [Not-found errors](#not-found-errors)
- [Replacing errors](#replacing-errors)
- [Context errors](#context-errors)
- [Panic recovery](#panic-recovery)
- [Logging control](#logging-control)
- [Secrets](#secrets)
- [Unwrapping and inspection](#unwrapping-and-inspection)
- [Iterators](#iterators)
- [Sentry interop](#sentry-interop)

---

## Error creation

### `func New(text string) error`

Returns a new error whose message is `text`, wrapped with the current call
stack. The underlying error is a [`Sentinel`](#type-sentinel-string), so
`errors.Is` and `errors.As` still see the plain string error underneath the
stack wrapper.

```go
func DoSomething() error {
	return errs.New("something went wrong")
}
```

Use `errs.New` instead of `errors.New` to capture a call stack automatically.

### `func Errorf(format string, a ...any) error`

Wraps the result of `fmt.Errorf(format, a...)` with the current call stack.
Supports one or more `%w` verbs: the returned error implements `Unwrap` and
participates in `errors.Is`/`errors.As` for each wrapped operand. Supplying a
`%w` operand that does not implement `error` is invalid (same rules as
`fmt.Errorf`).

```go
return errs.Errorf("failed to read config %s: %w", path, err)
```

Use `errs.Errorf` instead of `fmt.Errorf`.

### `type Sentinel string`

A string type that implements `error`, intended for declaring `const` sentinel
errors (which `errors.New` cannot because it returns a pointer).

```go
const ErrUserNotFound errs.Sentinel = "user not found"
```

```go
func (s Sentinel) Error() string
```

### `const ErrNotFound Sentinel = "not found"`

A universal "not found" sentinel. Return it directly when a function looks up a
single kind of resource, or wrap it to build a resource-specific error. Prefer
[`IsErrNotFound`](#func-iserrnotfounderr-error-bool) over
`errors.Is(err, errs.ErrNotFound)` so `sql.ErrNoRows` and `os.ErrNotExist` are
matched as well.

---

## Wrapping with a call stack

### `func WrapWithCallStack(err error) error`

Wraps `err` with the current call stack. Returns `nil` if `err` is `nil`.

### `func WrapWithCallStackSkip(skip int, err error) error`

Same as `WrapWithCallStack`, skipping `skip` additional stack frames before
capturing. Use `skip=0` to capture from the immediate caller of
`WrapWithCallStackSkip`; add `1` for each extra wrapper function you route the
call through. Returns `nil` if `err` is `nil`.

```go
// Helper that wraps: skip=1 so the helper's caller appears in the stack
func wrapDatabaseError(err error) error {
	return errs.WrapWithCallStackSkip(1, fmt.Errorf("database error: %w", err))
}
```

Only the top frame captured by each wrapper is printed in `Error()`, so wrapping
the same error twice adds two frames to the rendered stack. See
[Call stacks and wrapper types](../explanation/call-stacks-and-wrapper-types.md)
for how skip counts and wrapper reuse interact.

---

## Wrapping with function parameters

These functions take a pointer to a named `error` result and, when `*resultVar`
is non-nil, wrap it with the call stack **and** the function's parameter values.
They are no-ops when `*resultVar == nil`, so they are safe to `defer`
unconditionally.

### `func WrapWithFuncParams(resultVar *error, params ...any)`

The general-purpose entry point. Defer it on the first line of a function with a
named `error` result:

```go
func ProcessUser(userID string, age int) (err error) {
	defer errs.WrapWithFuncParams(&err, userID, age)

	if age < 0 {
		return errors.New("invalid age")
	}
	return database.UpdateUser(userID, age)
}
```

When an error is returned, the message renders as:

```
invalid age
main.ProcessUser(`user-123`, -5)
    main/file.go:45
```

For functions with 0–10 parameters, prefer the numbered variants below to avoid
allocating a variadic parameter slice on the nil-error path.

### `func WrapWithFuncParamsSkip(skip int, resultVar *error, params ...any)`

Same as `WrapWithFuncParams`, skipping `skip` extra stack frames for building
custom wrapper helpers. `skip=0` is the value for a direct `defer`.

### `func WrapWith0FuncParams(resultVar *error)` … `func WrapWith10FuncParams(resultVar *error, p0, …, p9 any)`

Fixed-arity variants that avoid allocating a variadic parameter slice when
`*resultVar == nil`. Note the singular name for one parameter:

| Function | Parameters |
| --- | --- |
| `WrapWith0FuncParams(&err)` | 0 |
| `WrapWith1FuncParam(&err, p0)` | 1 (singular `FuncParam`) |
| `WrapWith2FuncParams(&err, …)` | 2 |
| `WrapWith3FuncParams(&err, …)` | 3 |
| `WrapWith4FuncParams(&err, …)` | 4 |
| `WrapWith5FuncParams(&err, …)` | 5 |
| `WrapWith6FuncParams(&err, …)` | 6 |
| `WrapWith7FuncParams(&err, …)` | 7 |
| `WrapWith8FuncParams(&err, …)` | 8 |
| `WrapWith9FuncParams(&err, …)` | 9 |
| `WrapWith10FuncParams(&err, …)` | 10 |

For 11 or more parameters, use the variadic `WrapWithFuncParams`. The
[`go-errs-wrap`](go-errs-wrap.md) CLI picks the right variant automatically.

---

## Not-found errors

### `func IsErrNotFound(err error) bool`

Reports whether `err` is non-nil and matches (or unwraps to)
[`ErrNotFound`](#const-errnotfound-sentinel--not-found), `sql.ErrNoRows`, or
`os.ErrNotExist`.

### `func IsOtherThanErrNotFound(err error) bool`

Reports whether `err` is non-nil and does **not** match any of those three.
Useful for checking whether a genuine failure occurred when a missing resource
is expected.

### `func ReplaceErrNotFound(err, replacement error) error`

Returns `replacement` if `IsErrNotFound(err)` is true, otherwise returns `err`
unchanged (so `nil` stays `nil`).

---

## Replacing errors

`ReplaceIfIs` and `ReplaceIfIsNot` match a target error with `errors.Is`;
`ReplaceIfType` and `ReplaceIfNotType` match an error type with
`errors.AsType`. Wrapped and joined errors match as well, and all four return a
`nil` `err` unchanged. Each turns a two-return `if` block into a single
`return`.

### `func ReplaceIfIs(err, target, replacement error) error`

Returns `replacement` if `err != nil && errors.Is(err, target)`, otherwise `err`
unchanged. The general form of
[`ReplaceErrNotFound`](#func-replaceerrnotfounderr-replacement-error-error):

```go
return errs.ReplaceIfIs(err, sql.ErrNoRows, ErrUserNotFound)
```

### `func ReplaceIfIsNot(err, target, replacement error) error`

Returns `replacement` if `err != nil && !errors.Is(err, target)`, otherwise
`err` unchanged:

```go
return errs.ReplaceIfIsNot(err, flag.ErrHelp, errUsage)
```

### `func ReplaceIfType[T error](err, replacement error) error`

Returns `replacement` if `errors.AsType[T](err)` finds an error of type `T` in
`err`'s tree, otherwise `err` unchanged:

```go
return errs.ReplaceIfType[*json.SyntaxError](err, ErrInvalidConfig)
```

### `func ReplaceIfNotType[T error](err, replacement error) error`

Returns `replacement` if `err != nil` and `errors.AsType[T](err)` finds no error
of type `T`, otherwise `err` unchanged:

```go
return errs.ReplaceIfNotType[*ValidationError](err, ErrInternal)
```

---

## Context errors

The first three functions inspect `ctx.Done()` without blocking;
`IsContextError` inspects an `error`.

### `func IsContextCanceled(ctx context.Context) bool`

Returns `true` if `ctx.Done()` is closed and `ctx.Err()` unwraps to
`context.Canceled`.

### `func IsContextDeadlineExceeded(ctx context.Context) bool`

Returns `true` if `ctx.Done()` is closed and `ctx.Err()` unwraps to
`context.DeadlineExceeded`.

### `func IsContextDone(ctx context.Context) bool`

Returns `true` if `ctx.Done()` is closed (canceled or deadline exceeded).

### `func IsContextError(err error) bool`

Returns `true` if `err` is non-nil and unwraps to `context.Canceled` or
`context.DeadlineExceeded`. Useful to avoid retrying canceled or timed-out
operations.

---

## Panic recovery

### `func AsError(val any) error`

Converts any value to an `error` without wrapping: `nil` becomes `nil`; an
`error` is returned as-is; `[]error` is joined via `errors.Join`; `string` and
`fmt.Stringer` become `errors.New` with their text; everything else is formatted
with `fmt.Sprint`.

### `func AsErrorWithDebugStack(val any) error`

Like `AsError`, but wraps non-nil results with `debug.Stack()` after a newline.
This captures the full goroutine stack at recovery time.
[`MessageWithoutCallStacks`](#func-messagewithoutcallstackserr-error-string)
strips this debug stack as well (including from the `Recover*` helpers below).

### `func RecoverPanicAsError(result *error)`

Defer this to recover a panic, wrap it with `debug.Stack()`, and store it in
`*result`. If `*result` was already non-nil, the message includes the existing
error's text (`function returning error (…) panicked with: …`), while only the
panic error is wrapped (so `errors.Is`/`errors.As` do not match the earlier
error).

```go
func RiskyOperation() (err error) {
	defer errs.RecoverPanicAsError(&err)
	return doSomethingRisky() // may panic
}
```

### `func RecoverPanicAsErrorWithFuncParams(result *error, params ...any)`

Like `RecoverPanicAsError`, and also wraps the recovered panic with the
function's call stack and parameter values.

### `func LogPanicWithFuncParams(log Logger, params ...any)`

Recovers a panic, builds an error with both `debug.Stack()` and the function's
call stack and parameters, logs it to `log` (which must be non-nil) with prefix
`LogPanicWithFuncParams: `, and then **re-panics** with the original value.

### `func RecoverAndLogPanicWithFuncParams(log Logger, params ...any)`

Same as `LogPanicWithFuncParams`, except it **does not re-panic** — it logs to
`log` (which must be non-nil) with prefix `RecoverAndLogPanicWithFuncParams: `
and lets the function return normally.

---

## Logging control

### `type Logger interface`

```go
type Logger interface {
	Printf(format string, args ...any)
}
```

Minimal logging sink used by the panic-logging helpers and `LogFunctionCall`.
`*log.Logger` satisfies it directly.

### `type LogDecisionMaker interface`

```go
type LogDecisionMaker interface {
	error
	ShouldLog() bool
}
```

Implement this interface on an error type to control whether callers should log
it.

### `func ShouldLog(err error) bool`

Returns `false` for a `nil` error. Otherwise, if `err` unwraps to a
`LogDecisionMaker`, returns that error's `ShouldLog()`; otherwise returns
`true`.

```go
if errs.ShouldLog(err) {
	logger.Error(err)
}
```

### `func DontLog(err error) error`

Wraps `err` so that `ShouldLog` returns `false`. Returns `nil` when `err` is
`nil`. The wrapper implements `Unwrap() error` and preserves the original error.

### `func LogFunctionCall(logger Logger, function string, params ...any)`

If `logger` is non-nil, formats `function` and `params` with
[`FormatFunctionCall`](configuration.md#formatfunctioncall) and logs the result.
A no-op when `logger` is `nil`.

---

## Secrets

### `type Secret interface`

```go
type Secret interface {
	Secret() any    // returns the wrapped secret value
	String() string // returns a redacted placeholder, never the real value
}
```

Represents a wrapped secret value. Note that `PrettyString() string` is not part
of the `Secret` interface itself; the value returned by `KeepSecret` implements
`Secret`, `fmt.GoStringer`, and `pretty.Stringer`. Custom types implementing
`Secret` should also implement `PrettyString() string` if passed to
`WrapWithFuncParams`.

### `func KeepSecret(val any) Secret`

Wraps `val` in a `Secret` whose `String()` and `PrettyString()` return
`***REDACTED***`, whose `GoString()` returns `<type>(***REDACTED***)`, and
whose `Secret()` returns the original value.

```go
func Login(username, password string) (err error) {
	defer errs.WrapWithFuncParams(&err, username, errs.KeepSecret(password))
	// renders: Login(`admin`, ***REDACTED***)
	return authenticate(username, password)
}
```

Prefer `KeepSecret(param)` over omitting a sensitive parameter:
[`go-errs-wrap replace`](go-errs-wrap.md) preserves `KeepSecret` wrappers but
re-adds omitted parameters. See
[How to redact sensitive parameters](../how-to/redact-sensitive-parameters.md).

---

## Unwrapping and inspection

### `func Root(err error) error`

Recursively unwraps `err` to its root cause using both `Unwrap() error` and
`Unwrap() []error`. For a multi-error tree (`errors.Join`), returns the root of
the first non-nil branch.

### `func UnwrapCallStack(err error) error`

Removes only the **outermost** call-stack wrappers (including those carrying
function parameters) and returns the underlying error, stopping at the first
non-stack wrapper.

```go
wrapped := fmt.Errorf("context: %w", sentinel)
err := errs.WrapWithCallStack(wrapped)
clean := errs.UnwrapCallStack(err) // clean == wrapped
```

Useful for comparing errors without call-stack noise (two wraps of the same
sentinel are unequal, while their `UnwrapCallStack` results are equal).

### `func MessageWithoutCallStacks(err error) string`

Returns the message of `err` with every call stack, function parameter block,
and recovered panic `debug.Stack()` added by this package removed at every level
reachable by unwrapping. Returns `""` for a `nil` `err`, and `"<nil>"` for a
typed nil-pointer error (even when wrapped by this package).

```go
err := errs.Errorf("invalid from_date: %w", errs.New("month out of range"))
msg := errs.MessageWithoutCallStacks(err) // "invalid from_date: month out of range"
```

**How it works:**
`fmt.Errorf` and `errs.Errorf` copy each `%w` operand's `Error()` text (call
stack included) into their own message when called. `MessageWithoutCallStacks`
strips the outermost call-stack wrappers, then recursively replaces every
occurrence of each reachable call-stack wrapper's `Error()` text with its
cleaned message. This covers `fmt.Errorf` with one or more `%w` verbs,
`errors.Join`, and recovered panics (`AsErrorWithDebugStack`,
`RecoverPanicAsError`, `RecoverPanicAsErrorWithFuncParams`). Because call-stack
wrappers cache their first rendered message, the text still matches even if a
parameter changes later. Like `fmt`, it recovers if an `Error()` method panics
and uses the text `fmt` renders.

**What stays in the message:**
Call-stack text that cannot be reached by unwrapping stays unchanged:

- Errors formatted with `%v` or `%s` instead of `%w` (such as
  `errs.Errorf("context: %v", err)`): always wrap with `%w`.
- Wrappers whose `Error()` reformats the inner error's message instead of
  including it verbatim, or multi-errors that list errors their `Unwrap()` does
  not return (such as `hashicorp/go-multierror`).

**Comparison:** `UnwrapCallStack` strips only outermost wrappers; `Root` drops
outer context; `MessageWithoutCallStacks` keeps the full message while removing
stacks at every level. See
[How to return error messages to clients](../how-to/return-error-messages-to-clients.md)
for guidance on deciding which errors clients should see.

### `func Has[T error](err error) bool`

Reports whether `err`'s tree contains an error of type `T`, implemented as
`_, ok := errors.AsType[T](err)`.

Kept only for backwards compatibility. Prefer the standard library's
`errors.AsType[T](err) (T, bool)` (Go 1.26+), which also returns the matched
value:

```go
if _, ok := errors.AsType[*DatabaseError](err); ok { /* … */ }
```

### `func As[T error](err error) []T`

Returns **all** errors of type `T` in the full wrapping tree, traversing both
`Unwrap() error` and `Unwrap() []error`. Unlike `errors.AsType` (which stops at
the first match), this collects every match across `errors.Join` branches.

```go
err := errors.Join(
	&ValidationError{Field: "name"},
	&ValidationError{Field: "email"},
)
errs.As[*ValidationError](err) // returns both "name" and "email"
```

An error matches `T` if the type assertion `err.(T)` holds, or if it has an
`As(any) bool` method that returns `true` for a non-nil `*T`.

### `func Type[T error](err error) bool`

Reports whether `err` is non-nil and it, or any unwrapped error, matches type
`T` via type assertion — without assigning a target and without consulting
custom `Is`/`As` methods.

### `func IsType(err, ref error) bool`

Reports whether `err`, or any unwrapped error, has the same concrete type as
`ref` (or `err == ref`). The non-generic counterpart to `Type`.

---

## Iterators

### `func IterSeq(err error) iter.Seq[error]`

Returns an `iter.Seq[error]` that yields `err` once (even if `err` is `nil`).

```go
for err := range errs.IterSeq(myErr) {
	// process err
}
```

### `func IterSeq2[T any](err error) iter.Seq2[T, error]`

Returns an `iter.Seq2[T, error]` that yields the zero value of `T` and `err`
once. Fits the `(value, error)` two-value iterator pattern when an error must be
returned before producing any values.

---

## Sentry interop

Errors wrapped by this package expose a `StackTrace() []uintptr` method (the
`pkg/errors` shape). `sentry-go`'s `sentry.ExtractStacktrace` discovers it via
reflection, so wrapped errors carry their captured call stack into Sentry events
with no import of, or dependency on, `sentry-go`:

```go
hub.CaptureException(err) // err's full captured call stack appears in Sentry
```

`StackTrace()` is a method on the unexported wrapper type rather than a
package-level function, so there is no symbol to call directly. See
[How to send stack traces to Sentry](../how-to/send-stack-traces-to-sentry.md)
and [Sentry stack-trace interop](../explanation/sentry-stack-trace-interop.md).

---

## Related

- [Configuration reference](configuration.md) — tunable package variables
- [`go-errs-wrap` CLI reference](go-errs-wrap.md) — the code-transformation CLI
- [How-to guides](../README.md#how-to-guides--task-oriented) — task-oriented recipes
- [Explanation](../README.md#explanation--understanding-oriented) — design rationale
