# How to Send Stack Traces to Sentry

Report the real origin call stack of a `go-errs`-wrapped error to Sentry with no
adapter code and no dependency on `sentry-go` inside `go-errs`.

## Prerequisites

- Go 1.26 or newer, with `github.com/domonda/go-errs` installed.
- `sentry-go` configured in your service (`github.com/getsentry/sentry-go`),
  with `sentry.Init(...)` already called.
- Errors created or wrapped through `errs` (`New`, `Errorf`,
  `WrapWithCallStack`, `WrapWithCallStackSkip`, or any `WrapWith*FuncParams`).
  Plain `errors.New` errors do not carry a call stack.

## Steps

1. Create or wrap errors with `errs` as usual:

   ```go
   func ProcessUser(userID string) (err error) {
   	defer errs.WrapWithFuncParams(&err, userID)
   	return db.Update(userID) // wrapped with a call stack on failure
   }
   ```

2. Capture the error with Sentry directly — no conversion or wrapper needed:

   ```go
   if err := ProcessUser(id); err != nil {
   	hub.CaptureException(err) // or sentry.CaptureException(err)
   }
   ```

   `sentry.ExtractStacktrace` inspects the error via reflection, finds the
   `StackTrace() []uintptr` method exposed by every `errs` call-stack wrapper,
   and attaches the captured frames (up to
   [`MaxCallStackFrames`](../reference/configuration.md#maxcallstackframes)) to
   the Sentry event.

3. Open the issue in Sentry and verify the stack trace points to the wrap site
   (`ProcessUser` and its callers) rather than only the `CaptureException` call
   site.

## Verification

Trigger a wrapped error on a code path reported to Sentry and check that the
event's stack trace shows your function, file, and line where the error was
created or wrapped. With `Debug: true` in `sentry.ClientOptions`, `sentry-go`
also logs whether a stack trace was extracted.

## Troubleshooting

- **The Sentry event has no stack trace, or only the SDK call site.** The error
  was not wrapped by `go-errs`, or a downstream helper replaced it with a plain
  error. Ensure the error passes through `New`, `Errorf`, `WrapWithCallStack`,
  or `WrapWith*FuncParams`. (`errors.Is` and `errors.As` still work through the
  wrappers.)
- **Outer caller frames are missing from the Sentry stack trace.** Each wrap
  captures up to `errs.MaxCallStackFrames` frames (default `32`) via
  `runtime.Callers`. Increase `errs.MaxCallStackFrames` at startup if your call
  stacks are deeper. (Unlike `err.Error()`, which renders one frame per wrapper,
  `StackTrace()` already returns the full captured goroutine call stack up to
  that limit; adding `defer errs.WrapWith*FuncParams` to intermediate functions
  adds their parameter values to `err.Error()`.)
- **You want to keep `sentry-go` out of shared libraries.** Nothing extra is
  needed — `go-errs` imports nothing from `sentry-go`; interoperability relies
  solely on the reflection-discovered `StackTrace() []uintptr` method.

## Related

- [Sentry stack-trace interop](../explanation/sentry-stack-trace-interop.md) — why `StackTrace() []uintptr` works and its trade-offs
- [Package API reference: Sentry interop](../reference/api.md#sentry-interop)
- [Call stacks and wrapper types](../explanation/call-stacks-and-wrapper-types.md) — how program counters are captured
