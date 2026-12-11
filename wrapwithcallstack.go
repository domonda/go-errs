// Package errs provides standard-library compatible error wrapping with
// call stacks and function parameters.
//
// This package extends standard error handling with:
//   - Automatic call-stack capture with checkout-independent file paths
//   - Function parameter tracking and secret redaction for detailed debugging
//   - Stripping call stacks and parameters via [MessageWithoutCallStacks] (callers still decide which error classes may be shown to clients)
//   - Helpers for not-found errors, error replacement, context errors, and logging decisions
//   - Panic recovery and conversion to errors
//   - Sentry stack-trace interop without a dependency on sentry-go
//   - Standard library [iter.Seq] and [iter.Seq2] iterator helpers
//
// Basic usage:
//
//	func DoSomething(id string) (err error) {
//	    defer errs.WrapWithFuncParams(&err, id)
//	    // Your code here
//	    return someOperation(id)
//	}
//
// See the documentation of individual functions for more examples.
package errs

import (
	"fmt"
	"runtime"
	"slices"
	"sync/atomic"
)

// New returns a new error with the passed text
// wrapped with the current call stack.
func New(text string) error {
	return WrapWithCallStackSkip(1, Sentinel(text))
}

// Errorf wraps the result of fmt.Errorf with the current call stack.
//
// If the format specifier includes %w verbs with error operands,
// errors.Is and errors.As find each of the operands.
// It is invalid to supply a %w verb with an operand
// that does not implement the error interface.
// The %w verb is otherwise a synonym for %v.
func Errorf(format string, a ...any) error {
	return WrapWithCallStackSkip(1, fmt.Errorf(format, a...))
}

// WrapWithCallStack wraps an error with the current call stack.
func WrapWithCallStack(err error) error {
	return WrapWithCallStackSkip(1, err)
}

// WrapWithCallStackSkip wraps an error with the current call stack
// skipping skip stack frames.
//
// The skip parameter specifies how many stack frames to skip
// before capturing the call stack. Use skip=0 to capture the stack
// from the immediate caller of WrapWithCallStackSkip.
// Increase skip by 1 for each additional function wrapper you add.
//
// Examples:
//
//	// Direct use - skip=1 to show caller of your function
//	func DoSomething() error {
//	    err := someOperation()
//	    if err != nil {
//	        return WrapWithCallStackSkip(1, err)
//	    }
//	    return nil
//	}
//
//	// Wrapper function - skip=1+skip to pass through skip count
//	func myWrapper(skip int, err error) error {
//	    return WrapWithCallStackSkip(1+skip, err)
//	}
//
//	// Helper that wraps - skip=1 so caller of helper appears in stack
//	func wrapDatabaseError(err error) error {
//	    return WrapWithCallStackSkip(1, fmt.Errorf("database error: %w", err))
//	}
func WrapWithCallStackSkip(skip int, err error) error {
	if err == nil {
		return nil
	}
	return &withCallStack{
		err:       err,
		callStack: callStack(1 + skip),
	}
}

type callStackProvider interface {
	Unwrap() error
	CallStack() []uintptr
}

var (
	_ error                               = &withCallStack{}
	_ callStackProvider                   = &withCallStack{}
	_ interface{ StackTrace() []uintptr } = &withCallStack{}
)

// withCallStack is an error wrapper that implements callStackProvider
type withCallStack struct {
	err       error
	callStack []uintptr

	// message caches the first result of Error,
	// see renderedMessage
	message atomic.Pointer[string]
}

func (w *withCallStack) Error() string {
	return w.renderedMessage(w)
}

// renderedMessage returns the message of the error self, which is w or the
// error embedding w, rendered by formatError on the first call and cached.
//
// The message is cached so that it stays identical to the text that
// fmt.Errorf with %w copied into a wrapping error's message, even when
// a function parameter (for example a context.Context that got canceled),
// TrimFilePathPrefix or Printer changed since. MessageWithoutCallStacks
// finds the call stacks of wrapped errors by that text.
func (w *withCallStack) renderedMessage(self error) string {
	if m := w.message.Load(); m != nil {
		return *m
	}
	m := formatError(self)
	// Keep the message of another goroutine that rendered it first
	w.message.CompareAndSwap(nil, &m)
	return *w.message.Load()
}

func (w *withCallStack) Unwrap() error {
	return w.err
}

func (w *withCallStack) CallStack() []uintptr {
	return w.callStack
}

// StackTrace returns the program counters of the captured call stack,
// ordered innermost first as returned by runtime.Callers.
//
// The method exists purely for interoperability with Sentry and other
// tools that discover an error's stack trace through reflection instead
// of a shared interface. sentry-go's ExtractStacktrace probes the error's
// concrete type for a method named StackFrames, StackTrace, or
// GetStackTracer (the pkg/errors, go-errors/errors, and pingcap/errors
// conventions) and reads program counters from the returned slice,
// accepting either a bare uintptr element or a struct with a
// ProgramCounter or PC field. Returning []uintptr under the pkg/errors
// StackTrace name satisfies that probe without importing any of those
// packages.
//
// Because withCallStackFuncParams embeds withCallStack, this method is
// promoted to it as well, so both wrapper types report a stack trace to
// Sentry.
//
// The returned slice is a copy, matching the pkg/errors contract, so a
// consumer that reorders it in place cannot corrupt the error's stored
// call stack.
func (w *withCallStack) StackTrace() []uintptr {
	return slices.Clone(w.callStack)
}

func callStack(skip int) []uintptr {
	c := make([]uintptr, MaxCallStackFrames)
	n := runtime.Callers(skip+2, c)
	return c[:n]
}
