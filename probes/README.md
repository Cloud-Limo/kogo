# DEV-1387 probes

Small programs for the investigation of errors and crashes beside
Roc's. Run each with `kogo check probes/<dir>`. No PR; nothing here is
for `main`.

| Dir | Shows | `kogo check` at 3892e75 |
| --- | --- | --- |
| `dropped` | seven places a forgotten `bind` is caught | 7 `either-dropped`, exit 1 |
| `kept` | two places it is not: a `List` of Eithers as a statement, a `val` never read | passes |
| `crash_on_input` | an operation that panics on what its caller sent, four ways | passes |
| `words` | a `String` failure that is a service's text, bound into an operation | passes |
| `words_typed` | the same with the failure kept as `HttpFailure` | `raise-type`, exit 1 |
