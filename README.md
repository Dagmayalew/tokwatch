# tokwatch

Stop wasting tokens in Claude Code agent sessions — not just measuring the waste, actively preventing it.

Once installed, `tokwatch` hooks into Claude Code and:

1. **Denies repeat reads** — if a file was already read this session, the second `Read` is blocked and the cached content is handed back in the denial reason. No second file-read round-trip.
2. **Hard-blocks oversized reads** — files over 1000 lines / 50KB get denied with instructions to use `Grep` or `Read` with `offset`/`limit` instead of pulling the whole thing into context.
3. **Truncates massive tool output** — `Bash`/`Grep` output over 10,000 chars gets sliced to the last 100 lines before Claude sees it (requires Claude Code v2.1.121+ for `updatedToolOutput`; on older versions this becomes a no-op warning instead).
4. **Injects a live budget status** — every prompt gets a one-line `<tokwatch_status>` note on how full the context window is, so Claude can self-regulate instead of you having to run `status` manually.
5. **`tokwatch suggest`** — scans what's been blocked/deduped across sessions and proposes `CLAUDE.md` rules (as a reviewable diff, never auto-applied) for the worst repeat offenders.

Plus the observability layer:

- **`tokwatch status`** — live context-window usage for your current session
- **`tokwatch report`** — cost and token usage by project and model, over time
- **`tokwatch hogs`** — post-session ranking of what ate the most context

No cloud, no telemetry. Everything is stored locally as JSONL under `~/.tokwatch/`.

## Install

```sh
go install github.com/dagmayalew/tokwatch/cmd/tokwatch@latest
tokwatch install
```

`tokwatch install` merges hooks into `~/.claude/settings.json` (or `./.claude/settings.json` with `--project`) without touching hooks you already have configured. Restart Claude Code afterward.

## Usage

```sh
tokwatch status              # how full is my context window right now?
tokwatch report --days 7     # cost/tokens by project + model, last 7 days
tokwatch hogs                # what ate the most context in the latest session?
tokwatch suggest             # propose CLAUDE.md rules from denial history
```

## How it works

Claude Code writes every session to `~/.claude/projects/<project>/<session-id>.jsonl`, and fires hooks (`SessionStart`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`, `Stop`) with a JSON envelope on stdin. `tokwatch`:

- caches file contents itself (direct filesystem read, no extra API cost) in `~/.tokwatch/state/<session>-cache.json` to power the deny loop
- reads the transcript for token usage (`message.usage`) and tool calls
- writes lightweight summaries to `~/.tokwatch/data/*.jsonl` (`sessions.jsonl`, `tool_calls.jsonl`, `denials.jsonl`)

No SQLite, no cgo — the store is plain JSONL, which keeps this a dependency-free, single static binary that `go install` handles in one line.

### A caveat on the cache-deny loop

Denying a repeat `Read` and handing back the cached content isn't free — it costs roughly the same tokens as a normal read, since the content still has to enter context. The real savings are: avoiding a second live filesystem read + tool round-trip, and (for files still live in context) the option to skip resending content when it clearly wasn't evicted by compaction. Files over `maxCachedReinjectChars` (8000) get truncated in the reinjection with a note, so a single giant cached file doesn't blow the budget on its own.

## Roadmap

- [x] Context status, cost report, context-hog ranking
- [x] Cache-deny loop, hard block, output slicer, budget injection, suggest
- [ ] Heuristic waste labeler over stored denial/tool-call history
- [ ] Lightweight trained model for predictive waste warnings (needs real usage data first — see [docs/ml-plan.md](docs/ml-plan.md))

## License

MIT
