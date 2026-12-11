package errs

import (
	"github.com/domonda/go-pretty"
)

// Configuration variables
var (
	// TrimFilePathPrefix will be trimmed from the
	// beginning of every call-stack file-path.
	//
	// It is empty by default, in which case call-stack file-paths are shown
	// in a checkout-independent import-path form (e.g.
	// github.com/domonda/go-errs/format.go), reconstructed from the frame's
	// package instead of the local filesystem path. This works in every
	// checkout, whether the module lives under $GOPATH/src, was built with
	// -trimpath, or sits in an arbitrary directory.
	//
	// Set it to a non-empty prefix to instead trim that exact prefix from the
	// raw runtime file-path (the pre-v1.0.4 behavior).
	TrimFilePathPrefix = ""

	// MaxCallStackFrames is the maximum number of frames to include in the call stack.
	MaxCallStackFrames = 32

	// Printer is the pretty.Printer used to format function parameters
	// in error call stacks. It can be configured to customize formatting,
	// mask secrets, or adapt types that don't implement pretty.Printable.
	//
	// Example - Masking sensitive data (unwrap pointers/interfaces first,
	// because go-pretty calls PrintFuncFor before dereferencing):
	//
	//	func init() {
	//	    errs.Printer = errs.Printer.WithPrintFuncFor(func(v reflect.Value) pretty.PrintFunc {
	//	        rv := v
	//	        for (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface) && !rv.IsNil() {
	//	            rv = rv.Elem()
	//	        }
	//	        if rv.Kind() == reflect.String && strings.Contains(rv.String(), "secret") {
	//	            return func(w io.Writer) (int, error) {
	//	                return fmt.Fprint(w, "`***REDACTED***`")
	//	            }
	//	        }
	//	        return pretty.PrintFuncForPrintable(v) // Use default
	//	    })
	//	}
	Printer = &pretty.Printer{
		MaxStringLength: pretty.DefaultPrinter.MaxStringLength,
		MaxErrorLength:  pretty.DefaultPrinter.MaxErrorLength,
		MaxSliceLength:  pretty.DefaultPrinter.MaxSliceLength,
	}

	// FormatParamMaxLen is the maximum length in bytes for a single formatted
	// parameter value in error call stacks. When a parameter's formatted
	// representation exceeds this length, it is truncated on a valid UTF-8
	// boundary and suffixed with "…(TRUNCATED)".
	//
	// Note that Printer applies go-pretty's per-element limits first
	// (by default MaxStringLength: 200, MaxErrorLength: 2000, MaxSliceLength: 20);
	// FormatParamMaxLen caps the total formatted length of a parameter.
	//
	// Default: 5000 bytes
	//
	// Example:
	//
	//	errs.FormatParamMaxLen = 40 // Limit to 40 bytes
	//
	//	func ProcessData(data string) (err error) {
	//	    defer errs.WrapWithFuncParams(&err, data)
	//	    // If formatted data exceeds 40 bytes, error shows:
	//	    // ProcessData(`first 39 bytes…(TRUNCATED))
	//	    return validateData(data)
	//	}
	FormatParamMaxLen = 5000
)
