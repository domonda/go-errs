# How to Recover Panics as Errors

Turn a panic into a returned `error` (or a logged one) so a single bad path does
not crash the process, while keeping the goroutine stack trace and function
parameters.

## Choosing a helper

| Function | Sets `*result` | Logs to `Logger` | Captures params | Re-panics |
| --- | --- | --- | --- | --- |
| `RecoverPanicAsError(&err)` | Yes | No | No | No |
| `RecoverPanicAsErrorWithFuncParams(&err, params…)` | Yes | No | Yes | No |
| `LogPanicWithFuncParams(log, params…)` | No | Yes | Yes | Yes |
| `RecoverAndLogPanicWithFuncParams(log, params…)` | No | Yes | Yes | No |

## Prerequisites

- Go 1.26 or newer, with `github.com/domonda/go-errs` installed.
- A function with a **named** error result (`(err error)`) when recovering into
  an error result.

## Recover a panic into the error result

1. Defer `errs.RecoverPanicAsError(&err)` at the top of a function that might
   panic:

   ```go
   func RiskyOperation() (err error) {
   	defer errs.RecoverPanicAsError(&err)
   	return doSomethingRisky() // may panic
   }
   ```

   If the function panics, `err` is set to the panic value converted to an
   `error` and wrapped with `debug.Stack()`. If `*err` was already non-nil when
   the panic happened, the message includes both:
   `function returning error (…) panicked with: …`. Only the panic error is
   wrapped, so `errors.Is`/`errors.As` do not match the earlier error.

2. To also record the function's parameters and call-stack frame, use
   `RecoverPanicAsErrorWithFuncParams`:

   ```go
   func ProcessItem(id string) (err error) {
   	defer errs.RecoverPanicAsErrorWithFuncParams(&err, id)
   	return processItem(id) // may panic
   }
   ```

   As with `WrapWithFuncParams`, Go evaluates the deferred arguments when the
   `defer` statement runs, so the logged values are the ones present at the
   `defer` line.

## Log a panic instead of returning it

1. **Log and re-panic** — add observability at a boundary without swallowing the
   panic:

   ```go
   defer errs.LogPanicWithFuncParams(logger, id) // logs, then re-panics
   ```

2. **Log and recover** — log the panic and let the function return normally:

   ```go
   defer errs.RecoverAndLogPanicWithFuncParams(logger, id) // logs, does not re-panic
   ```

Both require a **non-nil** [`Logger`](../reference/api.md#type-logger-interface)
(any type with `Printf(format string, args ...any)`, such as `*log.Logger`) and
record both `debug.Stack()` and the function's parameters.

## Convert an arbitrary recovered value yourself

If you call `recover()` directly, convert the value with `AsError` (no stack) or
`AsErrorWithDebugStack` (appends `debug.Stack()`):

```go
if p := recover(); p != nil {
	err = errs.AsErrorWithDebugStack(p)
}
```

`AsError` converts `nil` to `nil`, returns an `error` as-is, joins `[]error`
with `errors.Join`, turns `string` and `fmt.Stringer` into their text, and falls
back to `fmt.Sprint` for everything else.

## Verification

Write a function that triggers a panic (for example, writing to a `nil` map),
guard it with `defer errs.RecoverPanicAsError(&err)`, and confirm the caller
receives a non-nil `error` whose message includes the panic value and a
goroutine stack trace — while the process keeps running.

## Troubleshooting

- **The panic still crashes the program.** `recover()` only catches panics
  inside a deferred call in the panicking function or one of its callers, and
  cannot catch panics from a different goroutine. Confirm the
  `defer errs.Recover…` line runs before the panic in the same goroutine.
- **`err` is `nil` after a panic.** The error result must be *named*
  (`(err error)`) so `&err` points to the actual return variable.
- **`LogPanicWithFuncParams` crashed my service.** It re-panics by design. Use
  `RecoverAndLogPanicWithFuncParams` to log and stop the panic, or
  `RecoverPanicAsErrorWithFuncParams` to return it as an error.
- **Panicked inside `LogPanicWithFuncParams`.** Ensure the `Logger` argument is
  non-nil before deferring.

## Related

- [Package API reference: Panic recovery](../reference/api.md#panic-recovery)
- [How to wrap errors with function parameters](wrap-errors-with-function-parameters.md)
- [How to return error messages to clients without call stacks](return-error-messages-to-clients.md)
