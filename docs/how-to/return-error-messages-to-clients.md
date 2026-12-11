# How to Return Error Messages to Clients Without Call Stacks

Send an error's message to a client (an HTTP response, a JSON error body, or an
MCP tool result) with all its wrapping context intact, while stripping the call
stacks, function parameters, and debug stacks that `errs` adds for your logs.

## Prerequisites

- Go 1.26 or newer, with `github.com/domonda/go-errs` v1.3.0 or newer installed
  (`MessageWithoutCallStacks` was added in v1.3.0).
- Errors created or wrapped with `errs` (`New`, `Errorf`, `WrapWithCallStack`,
  `WrapWithFuncParams`, or the `Recover*` helpers).

## Why `err.Error()` and `UnwrapCallStack` are not enough

`err.Error()` appends the call stack to every `errs` error, and
`WrapWithFuncParams` adds the parameter values. With the functions from step 1
below, `createOrder(Order{Quantity: 0})` produces:

```
create order: invalid order: quantity must be positive, got 0
main.validateOrder(Order{Quantity:0})
    main/order.go:22

main.validateOrder(Order{Quantity:0})
    main/order.go:22
main.createOrder
    main/order.go:29
```

The first stack block comes from the inner error, which
`errs.Errorf("create order: %w", err)` copied into the outer message; the second
block comes from the outer error itself. That is ideal for server logs, but
sending it to a client leaks source paths, line numbers, and argument values.

`UnwrapCallStack` removes only the second (outermost) block.
`errs.MessageWithoutCallStacks(err)` removes both and returns only the clean
message:

```
create order: invalid order: quantity must be positive, got 0
```

## Steps

1. Wrap errors with `%w` — never `%v` or `%s` — so `MessageWithoutCallStacks`
   can reach inner errors and strip their call stacks:

   ```go
   const ErrInvalidOrder errs.Sentinel = "invalid order"

   func validateOrder(o Order) (err error) {
   	defer errs.WrapWithFuncParams(&err, o)

   	if o.Quantity <= 0 {
   		return errs.Errorf("%w: quantity must be positive, got %d", ErrInvalidOrder, o.Quantity)
   	}
   	return nil
   }

   func createOrder(o Order) error {
   	if err := validateOrder(o); err != nil {
   		return errs.Errorf("create order: %w", err)
   	}
   	// ...
   	return nil
   }
   ```

   Using `errs.Errorf("create order: %v", err)` copies the inner call stack into
   plain text that `MessageWithoutCallStacks` cannot distinguish from your own
   message.

2. Log the full error internally, then send `MessageWithoutCallStacks(err)` for
   errors the client caused and can act on:

   ```go
   func writeError(w http.ResponseWriter, err error) {
   	log.Println(err) // full message with call stacks and parameters

   	if errors.Is(err, ErrInvalidOrder) {
   		http.Error(w, errs.MessageWithoutCallStacks(err), http.StatusBadRequest)
   		return
   	}
   	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
   }
   ```

   The client receives `create order: invalid order: quantity must be positive,
   got 0` with HTTP status `400`.

3. Answer all other errors with a generic message, as the `500` branch above
   does. `MessageWithoutCallStacks` removes only what `errs` adds; the text of
   other errors stays as written. For example, an `os.Open` failure wrapped as
   `errs.Errorf("load config: %w", err)` still reads
   `load config: open /etc/app/config.json: no such file or directory`, and
   database driver errors can expose table names or SQL fragments. Decide per
   error class what clients may see, and never return the raw message of an
   unexpected internal error.

4. Use the same approach for JSON error bodies or other structured responses:

   ```go
   w.Header().Set("Content-Type", "application/json")
   w.WriteHeader(http.StatusBadRequest)
   _ = json.NewEncoder(w).Encode(map[string]string{
   	"error": errs.MessageWithoutCallStacks(err),
   })
   ```

5. Treat recovered panics as internal server errors. `MessageWithoutCallStacks`
   removes the `debug.Stack()` dump appended by `RecoverPanicAsError` and
   `AsErrorWithDebugStack`, but the panic value itself (such as
   `runtime error: index out of range [3] with length 0`) describes internal
   code rather than the client's request. Route it through the generic `500`
   branch from step 3.

## Verification

Write a test for every error class you expose to clients:

```go
func TestCreateOrderClientMessage(t *testing.T) {
	err := createOrder(Order{Quantity: 0})

	msg := errs.MessageWithoutCallStacks(err)
	if msg != "create order: invalid order: quantity must be positive, got 0" {
		t.Errorf("unexpected client message: %q", msg)
	}
	if strings.Contains(msg, ".go:") {
		t.Errorf("client message contains a call stack: %q", msg)
	}
}
```

Every rendered call-stack frame includes a `.go:` file and line reference, so
the second check catches any stack that slipped through.

## Troubleshooting

- **The client message still contains a call stack.** An error along the chain
  was formatted with `%v` or `%s` instead of `%w`. Search for
  `Errorf("…: %v", err)` patterns and switch them to `%w`.
- **A call stack survives inside a custom wrapper's text.**
  `MessageWithoutCallStacks` locates a wrapped error's call stack by matching
  that error's exact `Error()` string. A wrapper that reformats the inner
  message (trims, quotes, or upper-cases it) or lists errors that its `Unwrap()`
  does not return (such as `hashicorp/go-multierror`) hides it. Have the wrapper
  include `inner.Error()` verbatim and expose wrapped errors via
  `Unwrap() error` or `Unwrap() []error`, or use `errors.Join`.
- **The message contains `%!v(PANIC=Error method: …)`.** An error's `Error()`
  method panicked (for example, on a nil pointer or nil field).
  `MessageWithoutCallStacks` avoids panicking and uses the same fallback text
  that `fmt` renders. Fix the error value where it is created.
- **The message shows an older parameter value.** Each `errs` wrapper renders
  its message on the first `Error()` call and caches it, so later mutations to a
  parameter (a canceled `context.Context` or a modified struct behind a pointer)
  do not change the cached text. This guarantees the text still matches what
  outer `%w` wrappers copied. See
  [Call stacks and wrapper types](../explanation/call-stacks-and-wrapper-types.md#trade-offs).

## Related

- [Package API reference: `MessageWithoutCallStacks`](../reference/api.md#func-messagewithoutcallstackserr-error-string) — full details and comparison with `UnwrapCallStack` and `Root`
- [How to wrap errors with function parameters](wrap-errors-with-function-parameters.md)
- [How to recover panics as errors](recover-panics-as-errors.md)
- [Call stacks and wrapper types](../explanation/call-stacks-and-wrapper-types.md) — why messages are cached
