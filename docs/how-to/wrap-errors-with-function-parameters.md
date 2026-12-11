# How to Wrap Errors with Function Parameters

Capture the call stack and argument values of a function every time it returns
an error, so failures carry their context straight into your logs.

## Prerequisites

- Go 1.26 or newer.
- The package installed: `go get github.com/domonda/go-errs`.
- A function whose error return is a **named** result (`(err error)`), because
  the wrap functions take a pointer to it (`&err`).

## Steps

1. Give the function a named error result and `defer` the wrap on its first
   line, passing every parameter you want recorded:

   ```go
   import (
   	"errors"

   	"github.com/domonda/go-errs"
   )

   func ProcessUser(userID string, age int) (err error) {
   	defer errs.WrapWithFuncParams(&err, userID, age)

   	if age < 0 {
   		return errors.New("invalid age")
   	}
   	return database.UpdateUser(userID, age)
   }
   ```

   The wrap is a no-op when the function returns `nil`, so it is safe to leave
   on every path.

2. Return errors normally. Any non-nil error is wrapped with the stack frame and
   parameter values. Because Go evaluates deferred call arguments when the
   `defer` statement runs, the error shows the values the parameters had at the
   `defer` line, not values reassigned later in the function. A returned error
   renders as:

   ```
   invalid age
   main.ProcessUser(`user-123`, -5)
       main/file.go:45
   ```

3. For hot functions with a fixed parameter count (0–10), switch to the
   numbered variant to avoid allocating a variadic parameter slice on the
   nil-error path:

   ```go
   defer errs.WrapWith2FuncParams(&err, userID, age)
   ```

   Use `WrapWith0FuncParams(&err)` for zero parameters and
   `WrapWith1FuncParam(&err, p0)` for one (note the singular `FuncParam`). For
   11 or more parameters, stay on `WrapWithFuncParams`.

4. Let wrapping stack across call layers. Each wrapped function contributes one
   frame, innermost first:

   ```
   error in funcC
   main.funcC()
       main/wrapping.go:25
   main.funcB([`Hello World!`])
       main/wrapping.go:19
   main.funcA(666, `Hello World!`)
       main/wrapping.go:13
   ```

## Verification

Run the bundled example, which wraps three nested calls:

```bash
go run github.com/domonda/go-errs/examples/wrapping@latest
```

You should see the three-frame trace above. In your own code, trigger the error
path and confirm the log output shows `FunctionName(params…)` followed by
`package/file.go:line`.

## Troubleshooting

- **Parameters do not appear, only a bare message.** The error was not wrapped.
  Check that the `defer` is present and that the result is *named*
  (`(err error)`, not `error`). An unnamed result cannot be taken by pointer.
- **The stack points to a helper instead of the real function.** When wrapping
  through a helper function, call `WrapWithFuncParamsSkip(skip, &err, …)` with
  `skip=1` inside the helper (and add 1 for each additional wrapper layer). See
  [Call stacks and wrapper types](../explanation/call-stacks-and-wrapper-types.md).
- **A sensitive value is printed.** Wrap it with `errs.KeepSecret(...)`. See
  [How to redact sensitive parameters](redact-sensitive-parameters.md).
- **Writing these by hand across a package is tedious.** Generate and maintain
  them with [`go-errs-wrap insert`](manage-wrapping-with-go-errs-wrap.md).

## Related

- [Package API reference](../reference/api.md#wrapping-with-function-parameters) — the full function list
- [Getting started tutorial](../tutorials/getting-started.md)
