# How to Redact Sensitive Parameters

Keep passwords, tokens, keys, and other secrets out of error call stacks while
still recording that the parameter was present. Choose the recipe that matches
how local or global the secret is:

| Scope | Approach | Best for |
| --- | --- | --- |
| Single call site | [`errs.KeepSecret`](#recipe-1-redact-one-parameter-at-the-call-site-keepsecret) | Plain strings or values that are sensitive only in specific functions |
| A type you own | [`PrettyString()`](#recipe-2-make-a-type-always-redact-prettystring) | Domain secret types (`APIKey`, `Password`) passed across many layers |
| Global / third-party | [`Printer.WithPrintFuncFor`](#recipe-3-redact-by-global-rule-printfuncfor) | Types you do not own, struct-tag policies, or value patterns |

## Prerequisites

- Go 1.26 or newer, with `github.com/domonda/go-errs` installed.
- A function that wraps errors with parameters (see
  [How to wrap errors with function parameters](wrap-errors-with-function-parameters.md)).

## Recipe 1: Redact one parameter at the call site (`KeepSecret`)

Use this when a parameter is sensitive at a particular call site.

1. Wrap the value with `errs.KeepSecret` in the `defer` call:

   ```go
   func Login(username, password string) (err error) {
   	defer errs.WrapWithFuncParams(&err, username, errs.KeepSecret(password))
   	return authenticate(username, password)
   }
   ```

2. Errors now render the secret as a placeholder:

   ```
   Login(`admin`, ***REDACTED***)
   ```

Prefer `errs.KeepSecret(param)` over omitting the parameter from the wrap call:
[`go-errs-wrap replace`](manage-wrapping-with-go-errs-wrap.md) preserves
`KeepSecret` wrappers, whereas omitted parameters are added back automatically.

## Recipe 2: Make a type always redact (`PrettyString`)

Use this when a type is *always* secret, so you never have to remember to wrap
it at every call site.

1. Implement `PrettyString() string` on the type (satisfying `pretty.Stringer`
   without needing to import `go-pretty`):

   ```go
   type APIKey string

   func (APIKey) PrettyString() string { return "***REDACTED***" }
   ```

2. Pass it normally. It is redacted everywhere it is formatted, including when
   nested inside a struct:

   ```go
   defer errs.WrapWithFuncParams(&err, apiKey) // renders: fn(***REDACTED***)
   ```

## Recipe 3: Redact by global rule (`PrintFuncFor`)

Use this for third-party types you do not own, struct-tag policies, or
value-based patterns.

1. Install a hook on `errs.Printer` at startup. Because `go-pretty` calls
   `PrintFuncFor` **before** dereferencing pointers or interfaces, unwrap
   non-nil pointers and interfaces on a local copy before matching, and always
   fall back to `pretty.PrintFuncForPrintable(v)` for values you do not handle:

   ```go
   import (
   	"io"
   	"reflect"

   	"github.com/domonda/go-errs"
   	"github.com/domonda/go-pretty"
   )

   func init() {
   	errs.Printer = errs.Printer.WithPrintFuncFor(func(v reflect.Value) pretty.PrintFunc {
   		rv := v
   		for (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface) && !rv.IsNil() {
   			rv = rv.Elem()
   		}
   		// Redact any struct (or *struct / interface-wrapped struct) with a `secret:"true"` field.
   		if rv.Kind() == reflect.Struct {
   			t := rv.Type()
   			for i := range t.NumField() {
   				if t.Field(i).Tag.Get("secret") == "true" {
   					return func(w io.Writer) (int, error) {
   						return io.WriteString(w, t.Name()+"{***FIELDS_REDACTED***}")
   					}
   				}
   			}
   		}
   		return pretty.PrintFuncForPrintable(v) // preserve default interface checks
   	})
   }
   ```

2. Tag the sensitive fields:

   ```go
   type User struct {
   	ID       string
   	Password string `secret:"true"`
   }
   // Renders as: User{***FIELDS_REDACTED***}
   ```

> Because this example intercepts the whole struct when any field has
> `secret:"true"`, non-secret fields like `ID` are also hidden. If you only want
> to redact the secret field while keeping `ID` visible, give the field a custom
> type implementing `PrettyString()` (Recipe 2) or store it as `errs.Secret`.

## Verification

Trigger an error path that includes the secret parameter and confirm the output
shows `***REDACTED***` (or your custom placeholder) instead of the real value.
For Recipe 2, also nest the type inside a struct parameter and confirm it is
still redacted.

## Troubleshooting

- **The real value is still printed with `KeepSecret`.** Check that you passed
  `errs.KeepSecret(x)` into the wrap call rather than `x`, and that `x` is not
  also passed unwrapped to an inner function that wraps its own parameters.
- **`PrintFuncFor` broke `KeepSecret` or custom `PrettyString` types.**
  Returning `nil` from `PrintFuncFor` skips `go-pretty`'s `Printable`/`Stringer`
  interface checks. Always return `pretty.PrintFuncForPrintable(v)` as the
  fallback for values your hook does not handle.
- **`go-errs-wrap replace` re-added a parameter I wanted hidden.** `replace`
  preserves `errs.KeepSecret(param)` wrappers, not omitted parameters. Keep the
  parameter in the wrap call wrapped with `errs.KeepSecret`.

## Related

- [Secret redaction and pretty-printing](../explanation/secret-redaction-and-pretty-printing.md) — why this works and the interface priority order
- [Configuration reference: `Printer`](../reference/configuration.md#printer) — `Printer` and `WithPrintFuncFor`
- [Package API reference: Secrets](../reference/api.md#secrets) — `Secret` and `KeepSecret`
