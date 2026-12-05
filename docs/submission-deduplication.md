# Submission deduplication

Creating a submission returns HTTP 409 with code `duplicate_submission` when
the same author has already submitted the same source for the same canonical
task and language. This includes submissions created before this check. Source
is compared exactly or, where supported and unambiguous, as language tokens
with formatting and ordinary comments ignored. Ambiguous forms fall back to
exact comparison. For C++, common standard includes are normalized, while
other headers, other directives, and location-sensitive constructs fall back
to exact comparison. Because standard headers can define stringifying macros,
whitespace presence inside possible call arguments is preserved when a
directive is present.

The duplicate check and creation of both submission and initial evaluation
share a transaction, serialized per author, task, and language across backend
instances. Submissions whose current evaluation has an internal or
tester-unavailable error do not block a retry; compilation errors do. Dispatch
failures are persisted as finished internal errors, and tester-unavailable
events finish and persist the evaluation. If persisting an infrastructure
failure itself fails, the old pending evaluation can still block a retry and
requires operator investigation.
