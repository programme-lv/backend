# Submission deduplication

Creating a submission returns HTTP 409 with code `duplicate_submission` when
the same author has already submitted the same source for the same canonical
task and language. This includes submissions created before this check. Source
is compared exactly or, where supported and unambiguous, as language tokens
with formatting and ordinary comments ignored. Ambiguous forms fall back to
exact comparison; in particular, C++ containing preprocessor directives is
compared exactly because included macros may depend on argument whitespace.

The duplicate check and creation of both submission and initial evaluation
share a transaction, serialized per author, task, and language across backend
instances. Submissions whose current evaluation has an internal or
tester-unavailable error do not block a retry; compilation errors do. Dispatch
failures are persisted as finished internal errors, and tester-unavailable
events finish and persist the evaluation. If persisting an infrastructure
failure itself fails, the old pending evaluation can still block a retry and
requires operator investigation.
