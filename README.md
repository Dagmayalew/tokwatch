# tokwatch

Stop wasting tokens in Claude Code agent sessions.

`tokwatch` hooks into Claude Code and gives you:

- **`tokwatch status`** — live context-window usage for your current session
- **`tokwatch report`** — cost and token usage by project and model, over time
- **`tokwatch hogs`** — post-session ranking of what ate the most context (repeat file reads, huge tool outputs, etc.)
- **Non-blocking warnings** — a heads-up when you're about to re-read a file you've already read this session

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
```

## How it works

Claude Code writes every session to `~/.claude/projects/<project>/<session-id>.jsonl`, and fires hooks (`SessionStart`, `PreToolUse`, `PostToolUse`, `Stop`) with a JSON envelope on stdin. `tokwatch` reads the transcript for token usage (`message.usage`) and tool calls, and writes lightweight summaries to `~/.tokwatch/data/*.jsonl`.

No SQLite, no cgo — the store is plain JSONL, which keeps this a dependency-free, single static binary that `go install` handles in one line.

## Roadmap

- [x] Context status, cost report, context-hog ranking
- [x] Non-blocking duplicate-read warnings
- [ ] `PreToolUse` blocking mode (opt-in, once heuristics are proven)
- [ ] Heuristic waste labeler over stored tool-call history
- [ ] Lightweight trained model for predictive waste warnings (needs real usage data first — see [docs/ml-plan.md](docs/ml-plan.md))

## License

MIT
