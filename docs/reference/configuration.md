# Configuration Reference

`errs` exposes five package-level variables that control how call stacks and
function parameters are captured and rendered. Set them once at startup (for
example in `init` or early in `main`) before creating errors. Each error renders
its message on its first `Error()` call and caches it, so changing a formatting
variable afterwards does not change already-rendered errors.

All variables live in the `errs` package:

```go
import "github.com/domonda/go-errs"
```

## Overview

| Variable | Type | Default | Purpose |
| --- | --- | --- | --- |
| [`TrimFilePathPrefix`](#trimfilepathprefix) | `string` | `""` | Prefix trimmed from raw runtime file paths (empty = import-path form) |
| [`MaxCallStackFrames`](#maxcallstackframes) | `int` | `32` | Maximum stack frames captured per wrap |
| [`FormatParamMaxLen`](#formatparammaxlen) | `int` | `5000` | Maximum byte length of a single formatted parameter |
| [`Printer`](#printer) | `*pretty.Printer` | `pretty.DefaultPrinter` limits | `go-pretty` printer used to format parameters |
| [`FormatFunctionCall`](#formatfunctioncall) | `func(string, ...any) string` | `go-pretty` + truncation | Formats `fn(p0, p1, …)` lines in call stacks and `LogFunctionCall` |

---

## `TrimFilePathPrefix`

```go
var TrimFilePathPrefix = ""
```

Prefix trimmed from the start of every file path shown in a rendered call stack.

By default it is empty (`""`), which renders call-stack file paths in a
checkout-independent import-path form (for example
`github.com/domonda/go-errs/format.go` or `main/main.go`), reconstructed from
each frame's package and filename. The output is identical regardless of where
the repository is checked out, whether it lives under `$GOPATH/src`, or whether
the binary was built with `-trimpath`.

Set it to a non-empty string to trim that exact prefix from the raw runtime file
path instead (the pre-v1.0.4 behavior):

```go
errs.TrimFilePathPrefix = "/go/src/"
```

- **Type:** `string`
- **Default:** `""` (checkout-independent import-path form)

---

## `MaxCallStackFrames`

```go
var MaxCallStackFrames = 32
```

Maximum number of stack frames captured per wrap. Each capture allocates a
`[]uintptr` of this length and fills it via `runtime.Callers`, so larger values
trade memory for deeper stacks (which also affects how many frames `StackTrace()`
reports to Sentry).

```go
errs.MaxCallStackFrames = 64
```

- **Type:** `int`
- **Default:** `32`

---

## `FormatParamMaxLen`

```go
var FormatParamMaxLen = 5000
```

Maximum length, in bytes, of a single formatted parameter value in a rendered
call stack. If a parameter's formatted output exceeds `FormatParamMaxLen` bytes,
it is truncated on a valid UTF-8 boundary and suffixed with `…(TRUNCATED)`.

> **Interaction with `Printer`:** `errs.Printer` formats each parameter first
> using `go-pretty`'s per-element limits (by default `MaxStringLength: 200`,
> `MaxErrorLength: 2000`, `MaxSliceLength: 20`). `FormatParamMaxLen` caps the
> total formatted output of the parameter — most relevant for large structs or
> slices, when `FormatParamMaxLen` is set below `Printer.MaxStringLength`, or
> when `Printer`'s limits are raised or disabled (`<= 0`).

```go
errs.FormatParamMaxLen = 40

func ProcessOrder(o Order) (err error) {
	defer errs.WrapWithFuncParams(&err, o)
	// A large formatted struct is truncated at 40 bytes:
	// ProcessOrder(Order{A:`alpha-value`;B:`beta-value…(TRUNCATED))
	return saveOrder(o)
}
```

- **Type:** `int`
- **Default:** `5000` (bytes)

---

## `Printer`

```go
var Printer = &pretty.Printer{
	MaxStringLength: pretty.DefaultPrinter.MaxStringLength, // 200
	MaxErrorLength:  pretty.DefaultPrinter.MaxErrorLength,  // 2000
	MaxSliceLength:  pretty.DefaultPrinter.MaxSliceLength,  // 20
}
```

The `github.com/domonda/go-pretty` printer used to format each function
parameter. By default, it checks each value against these interfaces in priority
order:

1. `pretty.PrintableWithResult` — `PrettyPrint(io.Writer) (int, error)`
2. `pretty.Printable` — `PrettyPrint(io.Writer)`
3. `pretty.Stringer` — `PrettyString() string`

This applies recursively to nested struct fields, so a type implementing any of
these interfaces formats cleanly wherever it appears.

Replace `errs.Printer` via `WithPrintFuncFor` to intercept formatting globally —
for example, to redact secrets by type, struct tag, or value pattern. Because
`go-pretty` calls `PrintFuncFor` **before** dereferencing pointers or
interfaces, unwrap non-nil pointers and interfaces on a local copy before
inspecting `Kind()` or `Type()`:

```go
func init() {
	errs.Printer = errs.Printer.WithPrintFuncFor(func(v reflect.Value) pretty.PrintFunc {
		rv := v
		for (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface) && !rv.IsNil() {
			rv = rv.Elem()
		}
		if rv.Kind() == reflect.String && strings.Contains(rv.String(), "secret") {
			return func(w io.Writer) (int, error) {
				return io.WriteString(w, "`***REDACTED***`")
			}
		}
		return pretty.PrintFuncForPrintable(v) // fall back to default interface checks
	})
}
```

`WithPrintFuncFor` returns a **new** `*pretty.Printer` with the hook installed.
Always return `pretty.PrintFuncForPrintable(v)` as the fallback: returning `nil`
disables `pretty.Printable*` and `pretty.Stringer` checks (which breaks
`errs.KeepSecret` and custom `PrettyString` types).

- **Type:** `*pretty.Printer`
- **Default:** `MaxStringLength: 200`, `MaxErrorLength: 2000`, `MaxSliceLength: 20`

See [Secret redaction and pretty-printing](../explanation/secret-redaction-and-pretty-printing.md)
and [How to redact sensitive parameters](../how-to/redact-sensitive-parameters.md).

---

## `FormatFunctionCall`

```go
var FormatFunctionCall = func(function string, params ...any) string { … }
```

Function variable that renders a function call as pseudo-syntax
(`functionName(param1, param2, …)`) for call-stack frames with parameters. The
default implementation formats each parameter with [`Printer`](#printer) and
truncates results exceeding [`FormatParamMaxLen`](#formatparammaxlen) bytes.

Reassign it to replace formatting globally. Format parameters through
[`Printer`](#printer) and enforce [`FormatParamMaxLen`](#formatparammaxlen) so
`PrettyString()`/`PrintFuncFor` secret redaction and parameter truncation stay
active — bypassing `errs.Printer` (for example with `fmt.Sprintf`) silently
disables `go-pretty` redaction and truncation:

```go
errs.FormatFunctionCall = func(function string, params ...any) string {
	parts := make([]string, len(params))
	for i, p := range params {
		s := errs.Printer.Sprint(p)
		if len(s) > errs.FormatParamMaxLen {
			s = string(bytes.ToValidUTF8([]byte(s[:errs.FormatParamMaxLen]), nil)) + "…(TRUNCATED)"
		}
		parts[i] = s
	}
	return fmt.Sprintf("%s(%s)", function, strings.Join(parts, ", "))
}
```

`FormatFunctionCall` is also used by
[`LogFunctionCall`](api.md#func-logfunctioncalllogger-logger-function-string-params-any).

- **Type:** `func(function string, params ...any) string`
- **Default:** `go-pretty`-based formatter with `FormatParamMaxLen` truncation

---

## Related

- [Package API reference](api.md) — every exported symbol
- [Secret redaction and pretty-printing](../explanation/secret-redaction-and-pretty-printing.md)
