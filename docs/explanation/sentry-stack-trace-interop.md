# Sentry Stack-Trace Interop

This explains why the wrapper types expose a `StackTrace() []uintptr` method,
how `sentry-go` discovers it, and what the design deliberately avoids. For setup
instructions, see
[How to send stack traces to Sentry](../how-to/send-stack-traces-to-sentry.md).

## The problem

`errs` already captures a full call stack (up to `MaxCallStackFrames` frames)
for every wrapped error (see
[Call stacks and wrapper types](call-stacks-and-wrapper-types.md)). Internally,
that stack is stored on an unexported wrapper type and accessed via a
`CallStack() []uintptr` method — which is not a convention `sentry-go` looks
for. Without a matching method, calling `hub.CaptureException(err)` reports only
the error message (or the shallow stack of the Sentry SDK call site) instead of
the error's true origin.

Sentry cannot import `go-errs` to check for `CallStack()`, and requiring every
service to write adapter code to translate stacks into Sentry's format is
exactly the boilerplate this library aims to eliminate.

## How `sentry-go` discovers a stack

`sentry.ExtractStacktrace` does not depend on any single error library. It
reflects on the error's concrete type and looks for a method matching one of
three names established by widely used Go error packages:

| Method name | Convention from |
| --- | --- |
| `StackTrace()` | `pkg/errors` |
| `StackFrames()` | `go-errors/errors` |
| `GetStackTracer()` | `pingcap/errors` |

It then reads program counters from the returned slice, accepting either bare
`uintptr` elements or struct elements with a `ProgramCounter` or `PC` field.

## The approach

`errs` implements the simplest of those shapes — the `pkg/errors` convention:

```go
func (w *withCallStack) StackTrace() []uintptr {
	return slices.Clone(w.callStack)
}
```

It returns the full slice of raw program counters captured at wrap time (up to
`MaxCallStackFrames`), ordered innermost first as returned by `runtime.Callers`.
Notice that while `Error()` prints only the top frame of each wrapper,
`StackTrace()` hands Sentry the complete captured stack. The returned slice is a
copy — matching the `pkg/errors` contract — so a consumer that reorders it in
place cannot mutate the error's stored stack.

Because `withCallStackFuncParams` embeds `withCallStack`, the method is
promoted automatically, so both wrapper types satisfy Sentry's probe. Every
error produced by `New`, `Errorf`, `WrapWithCallStack`, `WrapWithCallStackSkip`,
and the `WrapWith*FuncParams` family works out of the box:

```
errs.New / Errorf / WrapWith*  ──►  *withCallStack(FuncParams)
                                          │  StackTrace() []uintptr
                                          ▼
                          sentry.ExtractStacktrace (reflection)
                                          │
                                          ▼
                            Sentry event with the real call stack
```

No import of `sentry-go`, `pkg/errors`, or any other third-party package is
added to `go-errs`. The entire integration is one method matching a name Sentry
already probes for.

## Trade-offs

- **Reflection contract, not a compile-time interface.** The link between
  `go-errs` and `sentry-go` is a method name discovered via reflection. If
  `sentry-go` ever dropped `StackTrace` probing, this would stop working
  silently. A compile-time check
  (`var _ interface{ StackTrace() []uintptr } = &withCallStack{}`) guards *our*
  side of the contract, though not Sentry's.
- **Two accessor names.** `StackTrace() []uintptr` exists purely for external
  interop while `CallStack() []uintptr` remains the package's internal accessor.
  That small redundancy buys a zero-dependency integration.
- **Bare `uintptr` slice rather than resolved frames.** Returning raw program
  counters is the minimum Sentry needs and keeps capture cheap; Sentry resolves
  them in-process while symbols are available.
- **In-process resolution only.** Program counters are only meaningful inside
  the running binary, so they are not portable across builds or machines.

## Related

- [Call stacks and wrapper types](call-stacks-and-wrapper-types.md) — how program counters are captured
- [How to send stack traces to Sentry](../how-to/send-stack-traces-to-sentry.md) — usage and troubleshooting
- [Package API reference: Sentry interop](../reference/api.md#sentry-interop)
