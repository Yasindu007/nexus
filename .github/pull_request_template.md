## Summary

<!-- What does this PR do, and why? One or two sentences. -->

## Implementation step / issue

<!-- Which of the 10 implementation steps (see README.md / ARCHITECTURE_VERSION.md)
     does this belong to? Link the issue. -->

Closes #

## What's included

<!-- Bullet list of what actually changed. -->

-

## Explicitly out of scope

<!-- What this PR deliberately does NOT do, and which later step covers it.
     Keeps scope creep visible and reviewable. -->

-

## Governance check

<!-- Only relevant if this PR touches docs/ -->

- [ ] N/A — this PR doesn't touch `docs/`
- [ ] Touches `docs/00_foundation/` — added via a new Decision Log entry (`decision-log-entry` skill), not an in-place edit
- [ ] Touches `docs/01_design/` or `docs/02_services/` — ran `architecture-review-checklist` first (genuine implementation gap, not speculative)

## Verification

<!-- What you actually ran, not just what exists. -->

- [ ] `go build ./...` / `go vet ./...` clean
- [ ] `go test ./...` (unit) green
- [ ] `go test -tags=integration ./...` green, if this touches persistence
- [ ] Manual `verify` pass against the real dependency (Postgres, cluster, etc.), not just automated tests
- [ ] `code-review` skill run on the diff
- [ ] Any open gap logged in `IMPLEMENTATION_NOTES.md` via `log-implementation-note`, not silently fixed or silently ignored
