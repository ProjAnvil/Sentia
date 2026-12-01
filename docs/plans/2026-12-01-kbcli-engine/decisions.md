# Owner decisions

Asked once on 2026-12-01.

1. Index location: inside the knowledge base directory configured in Sentia. Each directory owns its `.kbvec`.
2. Cross-KB result order: kbcli owns global ranking. Verified in `github.com/ProjAnvil/kbcli/engine@v0.5.0`: `Search` returns one globally ordered `Hits` list. Sentia displays that list and does not sort it.
3. Changed material with a stale index: kbcli owns continued search. Verified in `engine@v0.5.0`: `Status` reports changed files; `Search` still returns evidence. Sentia shows the build-time marker from `SearchOutcome.KBs`.

All other design choices stay as written in the approved spec.
