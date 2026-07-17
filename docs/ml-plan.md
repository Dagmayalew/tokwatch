# Predictive waste warnings — plan

Goal: warn *before* a tool call happens if it's likely to waste context, not just report on it afterward.

## Why this is phase 3, not phase 1

There's no labeled ground truth for "this tool call was wasteful" out of the box. This has to be bootstrapped in two steps.

## Step 1 — heuristic labeling (uses data `tokwatch` already logs)

After each session, a labeler scans `~/.tokwatch/data/tool_calls.jsonl` and flags calls as wasteful using rules:

- file read but never referenced again in the session
- duplicate read of the same file/range
- large Bash output that never gets referenced in a later turn
- `Task` subagent spawned for something resolved in under 3 turns

Output: `labels.jsonl` with `{tool_call_id, wasteful: bool, source: "heuristic"}`.

## Step 2 — the actual model

- **Features**: tool name, input size, file extension, repeat-read flag, position in session, cumulative tokens so far, project.
- **Model**: logistic regression or a small gradient-boosted tree — not a neural net. `PreToolUse` needs a verdict in milliseconds, and early data volume will be in the hundreds-to-low-thousands of examples, not millions.
- **Training**: `tokwatch train` retrains on demand from local JSONL data, writes weights to `~/.tokwatch/model/weights.json`.
- **Inference**: `PreToolUse` hook loads weights, scores the pending call, surfaces a warning (or, once trusted, blocks via `permissionDecision: ask`) above a probability threshold.

## Feedback loop

When a warning fires and the user overrides or confirms it, that becomes a `user_feedback` label — higher quality than heuristic ones. The model should be retrained periodically incorporating these.

## Cold start

Don't turn on predictions until there's a few hundred labeled tool calls. Before that, `tokwatch` is log-only — which is still useful on its own (see `status`, `report`, `hogs`).
