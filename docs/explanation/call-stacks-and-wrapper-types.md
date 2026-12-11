# Call Stacks and Wrapper Types

This explains how `errs` captures a call stack, why it uses two wrapper types,
and how the `skip` parameter and wrapper reuse fit together. For the API itself,
see [api.md](../reference/api.md).

## The problem

A bare Go error is a string. When one surfaces in a log five layers deep, you
know *what* went wrong, but not *where* or *with which inputs*. The manual
answer is to annotate every return by hand:

```go
if err != nil {
	return fmt.Errorf("ProcessUser(%q, %d): %w", userID, age, err)
}
```

That is verbose, easy to forget, and drifts out of sync as function signatures
change. What you actually want is the file and line where each error was
produced, the chain of functions it passed through, and the argument values at
each hop — captured automatically and cheaply enough to leave enabled in
production.

## The approach

`errs` captures the call stack at the moment an error is wrapped and defers
rendering the call stack and parameters until the first `Error()` call. (The
message of the wrapped error itself, such as the string `Errorf` passes to
`fmt.Errorf`, is formatted when the error is created.) Two choices keep capture
cheap:

- **Program counters, not text.** Capture stores a `[]uintptr` from
  `runtime.Callers`. Resolving PCs to function names, files, and line numbers
  via `runtime.CallersFrames` happens only when the error is rendered, so an
  error that is handled without printing costs almost nothing.
- **A single fixed-size buffer.** Capture allocates one slice of length
  [`MaxCallStackFrames`](../reference/configuration.md#maxcallstackframes)
  (default `32`) and slices it down to the frames actually filled.

```
error created/wrapped                 first Error() call
─────────────────────                 ───────────────────────
runtime.Callers  ──►  []uintptr  ──►  runtime.CallersFrames  ──►  "func\n    file:line"
   (cheap, eager)     (stored)             (lazy, once)               (cached)
```

### Two wrapper types

There are two unexported wrapper types, layered by embedding:

```
withCallStack                             withCallStackFuncParams
├── err        error                      ├── withCallStack   (embedded)
├── callStack  []uintptr                  │   ├── err        error
└── message    atomic.Pointer[string]     │   ├── callStack  []uintptr
                                          │   └── message    atomic.Pointer[string]
                                          └── params  []any
```

- `withCallStack` carries only the call stack. It backs `New`, `Errorf`,
  `WrapWithCallStack`, and `WrapWithCallStackSkip`. Its `message` field caches
  the text of the first `Error()` call (see [Trade-offs](#trade-offs)).
- `withCallStackFuncParams` embeds `withCallStack` and adds the captured
  parameter values. It backs the `WrapWith*FuncParams` family.

Because `withCallStackFuncParams` embeds `withCallStack`, every method on the
stack wrapper (including `Unwrap`, `CallStack`, and `StackTrace`) is promoted to
it. Both wrappers behave identically for unwrapping and
[Sentry discovery](sentry-stack-trace-interop.md); the params wrapper simply
adds argument formatting on top.

### Rendering order

`formatError` walks the `errors.Unwrap` chain from outer to inner, records the
**first (outermost) non-stack error** it encounters, and collects one formatted
frame per stack wrapper. It then prints that error's message followed by the
collected frames in reverse order — innermost first, matching how you read a
stack trace:

```
error in funcC                  ← outermost non-stack error message
main.funcC()                    ← innermost wrap
    main/wrapping.go:25
main.funcB([`Hello World!`])    ← middle wrap, with its parameter
    main/wrapping.go:19
main.funcA(666, `Hello World!`) ← outermost wrap, with its parameters
    main/wrapping.go:13
```

Each wrapper contributes only the **top** frame it captured — the line where
that function produced or returned the error — rather than dumping its entire
`runtime.Callers` slice into `Error()`. The chain of wrap sites *is* the
formatted trace. (In contrast, `StackTrace()` returns the full captured
`[]uintptr` slice for tools like Sentry.)

### The `skip` parameter

`runtime.Callers` reports the stack from wherever it runs — which is inside
`errs`, not inside your code. `skip` counts how many extra frames to drop so the
first captured frame is your call site. The direct entry points supply the right
offset automatically (`WrapWithFuncParams` uses `skip=0` relative to its
caller), while the `*Skip` variants expose it for building your own wrapper
helpers:

```go
// One extra frame of indirection → increase skip by 1 to compensate.
func myWrapper(skip int, err error) error {
	return errs.WrapWithCallStackSkip(1+skip, err)
}
```

If `skip` is off by one, the stack points to the helper (or to its caller)
instead of the real error site.

### Reusing a stack-only wrapper

When a `WrapWith*FuncParams` function runs on an error that is already a
**stack-only** wrapper (`*withCallStack`, without parameters — for example, one
just returned by `errs.New` or `errs.Errorf` inside the same function), it does
not capture a second stack or add a duplicate frame. Instead, it replaces the
`*withCallStack` with a `*withCallStackFuncParams` that reuses the existing
program counters and attaches the function's parameters.

If the error is already a `*withCallStackFuncParams` (from an inner function's
`defer errs.WrapWith*FuncParams`) or is not wrapped by `errs` yet, it captures a
fresh stack and wraps the error:

```
err is *withCallStack            ──►  replaces it with *withCallStackFuncParams reusing err's callStack + your params
err is *withCallStackFuncParams  ──►  wraps it in a new *withCallStackFuncParams with a fresh stack + your params
err is not wrapped by errs       ──►  wraps it in a new *withCallStackFuncParams with a fresh stack + your params
```

This keeps the innermost capture (closest to the failure) without duplicating
frames when a function uses both `defer errs.WrapWith*FuncParams` and
`errs.New`/`errs.Errorf`, while still recording a separate frame and parameter
list for every wrapped function up the call chain.

## Trade-offs

- **Fixed-size capture buffer.** Every fresh capture allocates a `[]uintptr` of
  length `MaxCallStackFrames`, even for a shallow stack, avoiding a second stack
  walk. Tune `MaxCallStackFrames` to match your call depth.
- **Program counters are build-specific.** Stored PCs are only meaningful inside
  the running binary and cannot be serialized across builds. `StackTrace()`
  exists so in-process tools like Sentry can resolve them before exit.
- **One rendered frame per wrapper.** In `Error()`, the trace is only as
  detailed as your wrapping density — a function without `defer errs.Wrap*`
  contributes no frame to `Error()`, which is what
  [`go-errs-wrap`](../reference/go-errs-wrap.md) automates.
- **Lazy formatting defers cost until print time.** Symbol resolution and
  `go-pretty` formatting happen only when `Error()` is called, so handled errors
  that are never logged stay fast.
- **The first rendering is final.** Each wrapper caches the result of its first
  `Error()` call. Because `fmt.Errorf("…: %w", err)` copies `err.Error()` into
  its message immediately, caching ensures both texts stay identical even if a
  parameter changes later (such as a canceled `context.Context` or a mutated
  pointer target), allowing `MessageWithoutCallStacks` to find and strip the
  inner stack reliably. The trade-off: changing `TrimFilePathPrefix`, `Printer`,
  or a parameter after the first `Error()` call does not change that error's
  message, and two otherwise identical errors are no longer `reflect.DeepEqual`
  (testify's `assert.Equal`) if only one has rendered its message.

## Related

- [Package API reference](../reference/api.md) — the wrapping functions
- [Configuration reference](../reference/configuration.md) — `MaxCallStackFrames`, `TrimFilePathPrefix`
- [Sentry stack-trace interop](sentry-stack-trace-interop.md) — how stored PCs reach Sentry
