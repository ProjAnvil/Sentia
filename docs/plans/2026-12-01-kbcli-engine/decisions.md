# Owner decisions

Asked once on 2026-12-01.

1. Index location: inside the knowledge base directory configured in Sentia. Each directory owns its `.kbvec`.
2. Cross-KB result order: kbcli owns global ranking. Verified in `github.com/ProjAnvil/kbcli/engine@v0.5.0`: `Search` returns one globally ordered `Hits` list. Sentia displays that list and does not sort it.
3. Changed material with a stale index: kbcli owns continued search. Verified in `engine@v0.5.0`: `Status` reports changed files; `Search` still returns evidence. Sentia shows the build-time marker from `SearchOutcome.KBs`.

All other design choices stay as written in the approved spec.

## S3 implementation seam ruling

The S3 plan used two placeholders that do not match the current code shape. These are implementation corrections, not product decisions:

1. `agenttools.Deps.KB` is an `agenttools.KBSearcher` interface, not `*kb.Service`. A concrete `kb.Service` in `internal/kb` implements it. The interface gives the handler a fake seam and avoids coupling agenttools to a concrete engine type.
2. Production wiring opens one `kbengine.Service` in `cmd/sentia/main.go`, creates one `kb.Service`, assigns it to `Server.KB` for status/sync/rebuild and to `Server.KBSearch` / `Bot.KB` for search, starts its scheduler with the process lifetime context, and closes the engine on exit.
3. `project_id` and `language` are added to the `/api/chat` request body and sent by `useChatStream`. If `project_id` is zero, `kbcli_search` returns an actionable failure that tells the user to select a project. The tool never guesses a project.
4. Language comes from the app locale in `localStorage('sentia_lang')`; the server maps it to `engine.LangZh` or `engine.LangEn`.
5. Stage reports go in the existing `tool_end` card and the persisted event log. Evidence goes through the existing `citations` SSE event and the persisted event log. No SSE event name changes.
6. `kb.Service.Search` sets `PolicyStrict`, fixed deep RAG intent, the resolved project KB list, the masked model, and host history. It may call `engine.Status` to attach a changed-material marker. It never sorts evidence and never refuses a changed-material search; that refusal would contradict the owner ruling.
