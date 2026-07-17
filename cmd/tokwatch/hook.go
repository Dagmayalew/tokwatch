package main

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/dagmayalew/tokwatch/internal/hookio"
	"github.com/dagmayalew/tokwatch/internal/pricing"
	"github.com/dagmayalew/tokwatch/internal/store"
	"github.com/dagmayalew/tokwatch/internal/transcript"
)

func runHook(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("hook: missing event name (sessionstart|stop|pretooluse|posttooluse)")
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
		// don't fail the user's session over a parse error — log and exit clean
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
	return hookio.Output{}.Print()
}

// hookPreToolUse never blocks in v1 — it only surfaces non-blocking
// warnings via systemMessage, since a hard block on a false positive
// is more annoying than a missed warning. Flip to permissionDecision
// "ask" once the heuristics have proven themselves.
func hookPreToolUse(ev *hookio.Event) error {
	if ev.ToolName != "Read" {
		return hookio.Output{}.Print()
	}
	var input struct {
		FilePath string `json:"file_path"`
	}
	_ = json.Unmarshal(ev.ToolInput, &input)
	if input.FilePath == "" {
		return hookio.Output{}.Print()
	}

	s, err := loadState(ev.SessionID)
	if err != nil {
		return hookio.Output{}.Print()
	}

	out := hookio.Output{}
	if s.ReadFiles[input.FilePath] {
		out.SystemMessage = fmt.Sprintf("tokwatch: %s was already read this session — consider referencing the earlier read instead of re-reading it.", input.FilePath)
	}
	s.ReadFiles[input.FilePath] = true
	_ = saveState(ev.SessionID, s)

	return out.Print()
}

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
	return hookio.Output{}.Print()
}
