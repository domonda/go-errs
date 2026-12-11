# How to Handle Not-Found and Context Errors

Detect "resource missing" and "context canceled / timed out" conditions
uniformly — including standard-library variants — without scattering
`errors.Is` chains through your code.

## Prerequisites

- Go 1.26 or newer, with `github.com/domonda/go-errs` installed.

## Not-found errors

The not-found helpers treat `errs.ErrNotFound`, `sql.ErrNoRows`, and
`os.ErrNotExist` as the same "not found" condition, so database misses and
filesystem misses are handled the same way.

1. Return `errs.ErrNotFound` directly when a function looks up one kind of
   resource, or wrap it to create a domain-specific not-found error:

   ```go
   var ErrUserNotFound = fmt.Errorf("user %w", errs.ErrNotFound)

   func GetUser(id string) (*User, error) {
   	user, err := db.QueryUser(id)
   	if errs.IsErrNotFound(err) {
   		return nil, ErrUserNotFound
   	}
   	return user, err
   }
   ```

2. Check for any not-found variant with `IsErrNotFound`:

   ```go
   if errs.IsErrNotFound(err) {
   	// handle the missing resource (e.g. return HTTP 404)
   }
   ```

3. Distinguish a *real* failure from an expected miss with
   `IsOtherThanErrNotFound`:

   ```go
   if errs.IsOtherThanErrNotFound(err) {
   	return err // a genuine error, not nil and not "not found"
   }
   ```

4. Swap any not-found variant for a domain error in a single line with
   `ReplaceErrNotFound` (a `nil` error is returned as `nil`):

   ```go
   return errs.ReplaceErrNotFound(err, ErrUserNotFound)
   ```

   For other target errors or types, use the general replacement helpers
   `ReplaceIfIs`, `ReplaceIfIsNot`, `ReplaceIfType`, and `ReplaceIfNotType`
   (see [Replacing errors](../reference/api.md#replacing-errors)).

### Defining custom sentinel errors

Use `errs.Sentinel` when you want a `const` sentinel error:

```go
const ErrInvalidState errs.Sentinel = "invalid state"
```

> A standalone `errs.Sentinel` does **not** match `errs.IsErrNotFound`. If a
> custom error should match `IsErrNotFound`, either wrap `errs.ErrNotFound`
> (like `ErrUserNotFound` above) or define a custom error type with an
> `Is(target error) bool` method that returns `true` for
> `target == errs.ErrNotFound`.

## Context errors

The first three helpers check `ctx.Done()` without blocking, so they are safe to
call anywhere.

1. Before or after a cancelable operation, branch on the specific condition:

   ```go
   if errs.IsContextCanceled(ctx) {
   	return // caller canceled
   }
   if errs.IsContextDeadlineExceeded(ctx) {
   	return // deadline exceeded
   }
   ```

   Use `errs.IsContextDone(ctx)` when you only care whether `ctx` is done,
   regardless of the reason.

2. Avoid retrying on a context error you already hold:

   ```go
   if errs.IsContextError(err) {
   	return err // do not retry a canceled or timed-out operation
   }
   ```

## Verification

- **Not-found:** Call your lookup with an ID you know is absent and confirm
  `IsErrNotFound` returns `true`; call it with a valid ID and confirm
  `IsOtherThanErrNotFound` returns `false` for the `nil` error.
- **Context:** Cancel a `context.WithCancel` and confirm `IsContextCanceled(ctx)`
  returns `true`; let a `context.WithTimeout` expire and confirm
  `IsContextDeadlineExceeded(ctx)` returns `true`.

## Troubleshooting

- **`errors.Is(err, errs.ErrNotFound)` misses `sql.ErrNoRows`.** That is
  expected — plain `errors.Is` checks only the single target. Use
  `errs.IsErrNotFound(err)`, which checks `errs.ErrNotFound`, `sql.ErrNoRows`,
  and `os.ErrNotExist`.
- **`errs.IsErrNotFound` returns `false` for my custom `errs.Sentinel`.** Wrap
  `errs.ErrNotFound` (e.g. `fmt.Errorf("order %w", errs.ErrNotFound)`) or
  implement `Is(target error) bool` returning `target == errs.ErrNotFound`.
- **A context helper does not compile or returns the wrong result.**
  `IsContextError(err)` takes an `error`, whereas `IsContextCanceled(ctx)`,
  `IsContextDeadlineExceeded(ctx)`, and `IsContextDone(ctx)` take a
  `context.Context`.

## Related

- [Package API reference: Not-found errors](../reference/api.md#not-found-errors)
- [Package API reference: Replacing errors](../reference/api.md#replacing-errors)
- [Package API reference: Context errors](../reference/api.md#context-errors)
