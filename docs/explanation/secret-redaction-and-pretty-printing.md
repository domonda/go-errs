# Secret Redaction and Pretty-Printing

This explains how `errs` keeps sensitive values out of error call stacks, the
interface priority order used to format parameters, and why redaction survives
struct nesting. For practical recipes, see
[How to redact sensitive parameters](../how-to/redact-sensitive-parameters.md).

## The problem

The feature that makes `errs` useful — recording function parameters in error
messages — can also become a security liability. A
`defer errs.WrapWithFuncParams(&err, …)` inside `Login` or `ProcessPayment`
will write a password, API key, or card number directly into your logs and error
tracker unless prevented. You need a way to record *that a parameter was
present* without revealing *its value*, including when the secret is nested
inside a struct.

## The approach

Parameters are formatted with a `github.com/domonda/go-pretty`
[`Printer`](../reference/configuration.md#printer) rather than `fmt`. By
default, the printer checks each value against three interfaces in priority
order and uses the first match:

```
1. pretty.PrintableWithResult   PrettyPrint(io.Writer) (n int, err error)
2. pretty.Printable             PrettyPrint(io.Writer)
3. pretty.Stringer              PrettyString() string
```

Any type can control its rendering by implementing one of these interfaces.
Redaction is simply rendering a placeholder instead of the real value. Three
mechanisms support this, from most local to most global:

### 1. `KeepSecret` at the call site

`errs.KeepSecret(val)` wraps a value in a `Secret` whose `String()` and
`PrettyString()` return `***REDACTED***`, whose `GoString()` returns
`<type>(***REDACTED***)`, and whose `Secret()` returns the original value when
you need it:

```go
defer errs.WrapWithFuncParams(&err, username, errs.KeepSecret(password))
// renders: Login(`admin`, ***REDACTED***)
```

Use this when a value is sensitive at a specific call site.

### 2. A `PrettyString()` method on your own type

If a type is *always* secret, make redaction part of the type itself:

```go
type APIKey string

func (APIKey) PrettyString() string { return "***REDACTED***" }
```

Every `APIKey` is then redacted wherever it is formatted, with no extra work at
each call site and no dependency on `go-pretty`.

### 3. A `PrintFuncFor` hook on `errs.Printer`

For third-party types you do not own, or for global rules (struct tags, value
patterns), install a hook on `errs.Printer`:

```go
errs.Printer = errs.Printer.WithPrintFuncFor(func(v reflect.Value) pretty.PrintFunc {
	rv := v
	for (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface) && !rv.IsNil() {
		rv = rv.Elem()
	}
	if rv.Kind() == reflect.String && looksSensitive(rv.String()) {
		return func(w io.Writer) (int, error) {
			return io.WriteString(w, "`***REDACTED***`")
		}
	}
	return pretty.PrintFuncForPrintable(v) // preserve Printable/Stringer checks
})
```

The hook runs for *every* value once **before** `go-pretty` dereferences
pointers or interfaces and before the interface checks — which is why redaction
hooks must unwrap non-nil pointers and interfaces on a local copy (`rv`) before
inspecting `Kind()` or `Type()` (otherwise `*User`, `*string`, or values inside
`any`/`map[string]any` would bypass the hook). Always return
`pretty.PrintFuncForPrintable(v)` with the original `v` for values your hook
does not handle — returning `nil` skips `pretty.Printable*` and
`pretty.Stringer` checks, which would break `errs.KeepSecret` and custom
`PrettyString` types.

### Why nesting is covered

`go-pretty` walks composite values recursively and applies the same interface
checks (and any `PrintFuncFor` hook) to every field. A secret nested inside a
struct parameter is still redacted automatically:

```
ProcessData(User{Name:`ann`;Password:***REDACTED***})
                                     └─ redacted even though User was passed whole
```

You do not need to intercept the outer struct — redaction follows the sensitive
leaf wherever it appears.

## Trade-offs

- **Opt-in, not opt-out.** Nothing is redacted by default; a value is printed
  unless wrapped with `KeepSecret`, given a `PrettyString` (or `PrettyPrint`)
  method, or matched by a `PrintFuncFor` hook. Use `PrintFuncFor` when you want
  defense-in-depth global rules.
- **`KeepSecret` marks the call site, not the type.** It is explicit, which is
  why [`go-errs-wrap replace`](../reference/go-errs-wrap.md) preserves
  `KeepSecret` wrappers across regenerations. An omitted parameter, by contrast,
  is re-added — which is why wrapping beats omitting.
- **The hook runs on every formatted value.** Keep `PrintFuncFor` predicates
  fast and fall back to `pretty.PrintFuncForPrintable(v)` for everything else.
- **Redaction is formatting, not encryption.** `Secret()` still returns the
  original value in memory, and the real value is still passed to the wrapped
  function. Redaction protects logs and error trackers, not process memory.

## Related

- [How to redact sensitive parameters](../how-to/redact-sensitive-parameters.md) — step-by-step recipes
- [Configuration reference: `Printer`](../reference/configuration.md#printer) — `Printer` and `WithPrintFuncFor`
- [Package API reference: Secrets](../reference/api.md#secrets) — `Secret` and `KeepSecret`
