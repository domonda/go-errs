# go-errs Documentation

Structured documentation for `github.com/domonda/go-errs`, organized with the
[Diátaxis](https://diataxis.fr) framework. Each section serves a different need:
learn the basics, get a specific task done, look up an exact detail, or
understand why the library works the way it does.

New here? Start with the [Getting started tutorial](tutorials/getting-started.md).
The project [README](../README.md) has the feature overview and quick start.

## Finding what you need

| You want to… | Go to |
| --- | --- |
| Learn the library from scratch | [Tutorials](#tutorials--learning-oriented) |
| Accomplish a specific task | [How-to guides](#how-to-guides--task-oriented) |
| Look up a function, variable, or flag | [Reference](#reference--information-oriented) |
| Understand a design decision | [Explanation](#explanation--understanding-oriented) |

## Tutorials — learning-oriented

Start-to-finish walk-throughs for newcomers.

- [Getting started](tutorials/getting-started.md) — from install to a real
  multi-frame error trace, plus redacting a secret.

## How-to guides — task-oriented

Step-by-step recipes for specific goals, assuming you know the basics.

- [Wrap errors with function parameters](how-to/wrap-errors-with-function-parameters.md) — capture call stacks and argument values across call layers.
- [Redact sensitive parameters](how-to/redact-sensitive-parameters.md) — keep passwords, tokens, and keys out of error traces.
- [Handle not-found and context errors](how-to/handle-not-found-and-context-errors.md) — detect missing resources and canceled or timed-out contexts uniformly.
- [Recover panics as errors](how-to/recover-panics-as-errors.md) — convert panics into returned or logged errors with stack traces.
- [Return error messages to clients without call stacks](how-to/return-error-messages-to-clients.md) — strip internal call stacks before sending error text in HTTP or JSON responses.
- [Send stack traces to Sentry](how-to/send-stack-traces-to-sentry.md) — report real origin stack traces to `sentry-go` with zero glue code.
- [Manage wrapping with `go-errs-wrap`](how-to/manage-wrapping-with-go-errs-wrap.md) — insert, update, remove, and CI-validate `defer errs.Wrap*` statements automatically.

## Reference — information-oriented

Complete, factual descriptions of the API, configuration, and CLI.

- [Package API](reference/api.md) — every exported function, type, and constant.
- [Configuration](reference/configuration.md) — tunable package variables and defaults.
- [`go-errs-wrap` CLI](reference/go-errs-wrap.md) — commands, flags, file selection, and exit codes.

## Explanation — understanding-oriented

Design rationale, internals, and trade-offs.

- [Call stacks and wrapper types](explanation/call-stacks-and-wrapper-types.md) — how capture, lazy formatting, `skip`, and wrapper reuse work.
- [Sentry stack-trace interop](explanation/sentry-stack-trace-interop.md) — why `StackTrace() []uintptr` exists and how `sentry-go` discovers it.
- [Secret redaction and pretty-printing](explanation/secret-redaction-and-pretty-printing.md) — how `go-pretty` formatting, interface priority, and recursive redaction work.
