package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/dagmayalew/tokwatch/internal/filecache"
	"github.com/dagmayalew/tokwatch/internal/hookio"
	"github.com/dagmayalew/tokwatch/internal/pricing"
	"github.com/dagmayalew/tokwatch/internal/store"
	"github.com/dagmayalew/tokwatch/internal/transcript"
)

const (
	maxFileBytes            = 50_000 // ~1000 lines of typical source; bigger gets hard-blocked
	maxFileLines            = 1000
	maxCachedReinjectChars  = 8000 // above this, truncate the reinjected copy instead of resending it all
	outputTruncateThreshold = 10_000
	outputTruncateKeepLines = 100
	contextWindowDefault    = 200_000
)

func runHook(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("hook: missing event name (sessionstart|stop|pretooluse|posttooluse|userpromptsubmit)")
	}
	ev, err := hookio.Read()
	if err != nil {
		return err
	}
	switch args[0] {
	case "sessionstart":
		return hookSessionStart(ev)
	case "stop":
		return hookStop(ev)
	case "pretooluse":
		return hookPreToolUse(ev)
	case "posttooluse":
		return hookPostToolUse(ev)
	case "userpromptsubmit":
		return hookUserPromptSubmit(ev)
	default:
		return fmt.Errorf("hook: unknown event %q", args[0])
	}
}

func hookSessionStart(ev *hookio.Event) error {
	s, err := loadState(ev.SessionID)
	if err != nil {
		return err
	}
	s.StartedAt = time.Now()
	s.Project = ev.Cwd
	return saveState(ev.SessionID, s)
}

func hookStop(ev *hookio.Event) error {
	sess, err := transcript.Parse(ev.TranscriptPath)
	if err != nil {
		return hookio.Output{}.Print()
	}
	u := sess.TotalUsage()
	cost := pricing.EstimateCost(sess.Model, u.InputTokens, u.OutputTokens, u.CacheReadInputTokens, u.CacheCreationInputTokens)

	st, _ := loadState(ev.SessionID)
	started := time.Now()
	project := ev.Cwd
	if st != nil {
		if !st.StartedAt.IsZero() {
			started = st.StartedAt
		}
		if st.Project != "" {
			project = st.Project
		}
	}

	rec := store.SessionRecord{
		SessionID:    ev.SessionID,
		Project:      project,
		Model:        sess.Model,
		StartedAt:    started,
		EndedAt:      time.Now(),
		InputTokens:  u.InputTokens,
		OutputTokens: u.OutputTokens,
		CacheRead:    u.CacheReadInputTokens,
		CacheWrite:   u.CacheCreationInputTokens,
		CostUSD:      cost,
	}
	if err := store.AppendSession(rec); err != nil {
		return err
	}
	removeState(ev.SessionID)
	deleteCache(ev.SessionID)
	return hookio.Output{}.Print()
}

// --- Pillar 1 + 2: cache-deny loop and hard block, both on Read's PreToolUse ---

func hookPreToolUse(ev *hookio.Event) error {
	switch ev.ToolName {
	case "Read":
		return preToolUseRead(ev)
	case "Write", "Edit":
		return preToolUseInvalidate(ev) // catches edits that happen without a prior Read too
	default:
		return hookio.Output{}.Print()
	}
}

func preToolUseRead(ev *hookio.Event) error {
	var input struct {
		FilePath string `json:"file_path"`
	}
	_ = json.Unmarshal(ev.ToolInput, &input)
	if input.FilePath == "" {
		return hookio.Output{}.Print()
	}

	cache, err := filecache.Load(ev.SessionID)
	if err != nil {
		return hookio.Output{}.Print() // don't block the user's session over a cache-load error
	}

	// Pillar 1: cache-deny loop.
	if cached, ok := cache.Get(input.FilePath); ok {
		_ = store.AppendDenial(store.DenialRecord{SessionID: ev.SessionID, FilePath: input.FilePath, Reason: "duplicate_read", Timestamp: time.Now()})
		reason := fmt.Sprintf("File already in context (read earlier this session). Do not re-read it.\n\n%s", trimForReinject(cached))
		return hookio.Output{
			HookSpecificOutput: hookio.PermissionDecision{
				HookEventName:            "PreToolUse",
				PermissionDecision:       "deny",
				PermissionDecisionReason: reason,
			},
		}.Print()
	}

	// Pillar 2: hard block on oversized files.
	info, statErr := os.Stat(input.FilePath)
	if statErr == nil && !info.IsDir() {
		if info.Size() > maxFileBytes {
			_ = store.AppendDenial(store.DenialRecord{SessionID: ev.SessionID, FilePath: input.FilePath, Reason: "oversized", Timestamp: time.Now()})
			reason := fmt.Sprintf(
				"Blocked: file is %.0fKB (limit %dKB). Do not read the whole file. Use Grep to find specific patterns, or Read with 'offset'/'limit' parameters to read a smaller slice.",
				float64(info.Size())/1024, maxFileBytes/1024)
			return hookio.Output{
				HookSpecificOutput: hookio.PermissionDecision{
					HookEventName:            "PreToolUse",
					PermissionDecision:       "deny",
					PermissionDecisionReason: reason,
				},
			}.Print()
		}
		if lines, ok := countLines(input.FilePath); ok && lines > maxFileLines {
			_ = store.AppendDenial(store.DenialRecord{SessionID: ev.SessionID, FilePath: input.FilePath, Reason: "oversized", Timestamp: time.Now()})
			reason := fmt.Sprintf(
				"Blocked: file is %d lines (limit %d). Do not read the whole file. Use Grep to find specific patterns, or Read with 'offset'/'limit' parameters to read it in chunks.",
				lines, maxFileLines)
			return hookio.Output{
				HookSpecificOutput: hookio.PermissionDecision{
					HookEventName:            "PreToolUse",
					PermissionDecision:       "deny",
					PermissionDecisionReason: reason,
				},
			}.Print()
		}
	}

	// Allowed through — cache it ourselves now (direct filesystem read,
	// no extra API cost) so a later duplicate Read hits Pillar 1.
	if statErr == nil && !info.IsDir() {
		if content, err := os.ReadFile(input.FilePath); err == nil {
			cache.Put(input.FilePath, string(content))
			_ = cache.Save()
		}
	}

	return hookio.Output{}.Print()
}

func preToolUseInvalidate(ev *hookio.Event) error {
	var input struct {
		FilePath string `json:"file_path"`
	}
	_ = json.Unmarshal(ev.ToolInput, &input)
	if input.FilePath == "" {
		return hookio.Output{}.Print()
	}
	cache, err := filecache.Load(ev.SessionID)
	if err == nil {
		cache.Invalidate(input.FilePath)
		_ = cache.Save()
	}
	return hookio.Output{}.Print()
}

func trimForReinject(content string) string {
	if len(content) <= maxCachedReinjectChars {
		return content
	}
	return content[:maxCachedReinjectChars] + fmt.Sprintf("\n\n[tokwatch: cached content truncated at %d chars — this file is large; if you need a different section, use Grep or Read with offset/limit instead of a full re-read.]", maxCachedReinjectChars)
}

func countLines(path string) (int, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	n := 0
	for scanner.Scan() {
		n++
	}
	if scanner.Err() != nil {
		return 0, false
	}
	return n, true
}

func deleteCache(sessionID string) {
	if home, err := os.UserHomeDir(); err == nil {
		os.Remove(home + "/.tokwatch/state/" + sessionID + "-cache.json")
	}
}

// --- Pillar 3: output slicer + tool-call logging ---

func hookPostToolUse(ev *hookio.Event) error {
	rec := store.ToolCallRecord{
		SessionID:   ev.SessionID,
		ToolName:    ev.ToolName,
		InputChars:  len(ev.ToolInput),
		ResultChars: len(ev.ToolResponse),
		Timestamp:   time.Now(),
	}
	if err := store.AppendToolCall(rec); err != nil {
		return err
	}

	if ev.ToolName != "Bash" && ev.ToolName != "Grep" {
		return hookio.Output{}.Print()
	}
	truncated, did := truncateToolResponse(ev.ToolResponse)
	if !did {
		return hookio.Output{}.Print()
	}
	return hookio.Output{
		HookSpecificOutput: hookio.PostToolUseOutput{
			HookEventName:     "PostToolUse",
			UpdatedToolOutput: truncated,
		},
		SystemMessage: fmt.Sprintf("tokwatch: %s output truncated to the last %d lines (was over %d chars). Use head/tail/grep with specific ranges if you need the rest.", ev.ToolName, outputTruncateKeepLines, outputTruncateThreshold),
	}.Print()
}

// truncateToolResponse handles both plain-string tool_response and the
// common {"stdout": "...", ...} object shape. Returns ok=false if the
// shape isn't recognized or it's under the threshold — callers should
// leave the original output alone in that case.
func truncateToolResponse(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}

	// Plain string case.
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		if len(s) <= outputTruncateThreshold {
			return "", false
		}
		return truncateKeepTail(s), true
	}

	// Object case: find the largest string field (stdout/output/content/text).
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return "", false
	}
	biggestKey := ""
	biggestVal := ""
	for _, key := range []string{"stdout", "output", "content", "text"} {
		rv, ok := m[key]
		if !ok {
			continue
		}
		var v string
		if json.Unmarshal(rv, &v) != nil {
			continue
		}
		if len(v) > len(biggestVal) {
			biggestKey, biggestVal = key, v
		}
	}
	if biggestKey == "" || len(biggestVal) <= outputTruncateThreshold {
		return "", false
	}
	m[biggestKey], _ = json.Marshal(truncateKeepTail(biggestVal))
	out, err := json.Marshal(m)
	if err != nil {
		return "", false
	}
	return string(out), true
}

func truncateKeepTail(s string) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= outputTruncateKeepLines {
		return s
	}
	kept := lines[len(lines)-outputTruncateKeepLines:]
	header := fmt.Sprintf("[tokwatch: output truncated from %d chars to the last %d lines. Use grep/head/tail with specific ranges if you need earlier output.]\n", len(s), outputTruncateKeepLines)
	return header + strings.Join(kept, "\n")
}

// --- Pillar 4: budget injection ---

func hookUserPromptSubmit(ev *hookio.Event) error {
	if ev.TranscriptPath == "" {
		return hookio.Output{}.Print()
	}
	sess, err := transcript.Parse(ev.TranscriptPath)
	if err != nil {
		return hookio.Output{}.Print()
	}
	now := sess.ContextTokensNow()
	if now == 0 {
		return hookio.Output{}.Print() // nothing to report yet (first turn)
	}
	pct := float64(now) / float64(contextWindowDefault) * 100

	advice := ""
	switch {
	case pct >= 90:
		advice = " Very close to autocompact — wrap up the current task rather than starting new large reads."
	case pct >= 70:
		advice = " Getting full — avoid unnecessary large file reads."
	}

	ctx := fmt.Sprintf("<tokwatch_status>Context: %.0f%% full (%s/%s tokens).%s</tokwatch_status>",
		pct, commas(now), commas(contextWindowDefault), advice)

	return hookio.Output{
		HookSpecificOutput: hookio.PromptSubmitOutput{
			HookEventName:     "UserPromptSubmit",
			AdditionalContext: ctx,
		},
	}.Print()
}
