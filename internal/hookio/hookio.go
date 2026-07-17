// Package hookio reads the JSON envelope Claude Code sends on stdin to
// every hook invocation. Fields not needed by a given hook type are
// simply left zero-valued.
package hookio

import (
	"encoding/json"
	"io"
	"os"
)

type Event struct {
	SessionID      string          `json:"session_id"`
	TranscriptPath string          `json:"transcript_path"`
	Cwd            string          `json:"cwd"`
	HookEventName  string          `json:"hook_event_name"`
	ToolName       string          `json:"tool_name"`
	ToolInput      json.RawMessage `json:"tool_input"`
	ToolResponse   json.RawMessage `json:"tool_response"`
}

// Read parses the hook event from stdin.
func Read() (*Event, error) {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return nil, err
	}
	var e Event
	if err := json.Unmarshal(data, &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// Output is the structured JSON a hook can print on stdout (exit 0
// only — see hooks reference for exit-code semantics).
type Output struct {
	Continue           *bool  `json:"continue,omitempty"`
	StopReason         string `json:"stopReason,omitempty"`
	SuppressOutput     bool   `json:"suppressOutput,omitempty"`
	SystemMessage      string `json:"systemMessage,omitempty"`
	HookSpecificOutput any    `json:"hookSpecificOutput,omitempty"`
}

func (o Output) Print() error {
	return json.NewEncoder(os.Stdout).Encode(o)
}

// PermissionDecision is the hookSpecificOutput shape PreToolUse uses to
// allow/deny/ask about a pending tool call.
type PermissionDecision struct {
	HookEventName            string `json:"hookEventName"`
	PermissionDecision       string `json:"permissionDecision"` // "allow" | "deny" | "ask"
	PermissionDecisionReason string `json:"permissionDecisionReason,omitempty"`
	AdditionalContext        string `json:"additionalContext,omitempty"`
}

// PostToolUseOutput lets a PostToolUse hook append context or (on
// Claude Code v2.1.121+) rewrite the tool's output before the model
// sees it via UpdatedToolOutput. On older versions the field is simply
// ignored, so it's safe to always set it.
type PostToolUseOutput struct {
	HookEventName     string `json:"hookEventName"`
	AdditionalContext string `json:"additionalContext,omitempty"`
	UpdatedToolOutput string `json:"updatedToolOutput,omitempty"`
}

// PromptSubmitOutput injects a note into the model's context right
// after a user prompt, before Claude processes it.
type PromptSubmitOutput struct {
	HookEventName     string `json:"hookEventName"`
	AdditionalContext string `json:"additionalContext,omitempty"`
}
