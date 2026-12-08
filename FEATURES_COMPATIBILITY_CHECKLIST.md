# Features backward compatibility

Goal: Support legacy `features` alongside CEL `requirements` in `topo projects`.

## Progress

- [x] Inspect the current branch and identify the compatibility gap.
- [x] Agree on behavior: requirements take precedence; otherwise use legacy features.
- [x] Agree to preserve legacy any-feature matching and new all-requirements matching.
- [x] Step 1: Make catalog types accept both fields.
- [x] Step 2: Add legacy feature compatibility evaluation using target facts.
- [x] Step 3: Connect the fallback to project compatibility annotation.
- [x] Step 4: Support legacy feature display and both fields in JSON output.
- [x] Step 5: Manually verify compatibility behavior (user confirmed).
- [x] Step 6: Run relevant tests and formatting/lint checks.
- [x] Step 7: Review the complete diff together.

## Current position

Steps 1–7 are complete. The user requested a commit after reviewing the implementation.

Feature results now determine project compatibility, and nonempty requirements override them.
Legacy matching accepts any supported feature. Projects with neither list are supported when target facts are supplied.
Legacy features display with or without a target. The user manually checked the behavior and confirmed it seems fine.
No additional legacy-feature tests are planned, as requested, because the feature is being deprecated.

## Latest checks

- The new no-target feature rendering test and formatting checks for the view files pass.
- Catalog tests pass; legacy compatibility behavior was checked manually rather than through additional tests.
- Formatting checks pass for both modified Go files.
- Full `go test ./...` passes after reverting the unrelated generator changes; the untracked generator test file is no longer present.
- Full `golangci-lint run` passes with zero issues; the intentional caller-selected env output path has a documented G703 suppression.

## Working agreement

- Work through one reviewable change at a time, at most 30 changed lines per batch.
- Explain implementation details only when requested.
- Update this checklist as stages are completed and verified.
- Pause for review before proceeding to the next change.
- Commit only when requested.
