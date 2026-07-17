// Package transcript reads Claude Code's session transcript files
// (~/.claude/projects/<project>/<session-id>.jsonl) and extracts the
// token usage and tool-call data tokwatch needs.
//
// The format is one JSON object per line: user turns, assistant turns
// (with content blocks that can be text/thinking/tool_use), and tool
// results. It is not officially documented as a stable schema, so this
// parser is deliberately lenient — unknown fields are ignored rather
// than causing a hard failure.
package transcript

import (
	"bufio"
	"encoding/json"
	"os"
)

type Usage struct {
	InputTokens              int64 `json:"input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
}

type contentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"` // tool_result content: string or []block
}

type message struct {
	Role    string          `json:"role"`
	Model   string          `json:"model"`
	Content json.RawMessage `json:"content"` // string or []contentBlock
	Usage   *Usage          `json:"usage"`
}

type line struct {
	Type      string   `json:"type"`
	Message   *message `json:"message"`
	Timestamp string   `json:"timestamp"`
}

// ToolCall is one tool_use + its matching tool_result (if found later
// in the file), sized in characters as a cheap proxy for tokens
// (roughly chars/4 — good enough for ranking, not for billing).
type ToolCall struct {
	ID          string
	Name        string
	InputChars  int
	ResultChars int
	Timestamp   string
	FilePath    string // populated for Read/Edit/Write, used to spot repeat reads
}

func extractFilePath(input json.RawMessage) string {
	var v struct {
		FilePath string `json:"file_path"`
	}
	_ = json.Unmarshal(input, &v)
	return v.FilePath
}

type Session struct {
	Model      string
	Usages     []Usage
	ToolCalls  []ToolCall
	TotalChars int // rough size of everything that passed through context
}

func contentBlocks(raw json.RawMessage) []contentBlock {
	if len(raw) == 0 {
		return nil
	}
	// content can be a plain string
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return []contentBlock{{Type: "text", Text: s}}
	}
	var blocks []contentBlock
	if err := json.Unmarshal(raw, &blocks); err == nil {
		return blocks
	}
	return nil
}

func blockChars(b contentBlock) int {
	n := len(b.Text) + len(b.Input)
	if len(b.Content) > 0 {
		if inner := contentBlocks(b.Content); inner != nil {
			for _, ib := range inner {
				n += blockChars(ib)
			}
		} else {
			n += len(b.Content)
		}
	}
	return n
}

// Parse reads a transcript JSONL file and extracts usage + tool calls.
func Parse(path string) (*Session, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	sess := &Session{}
	pending := map[string]*ToolCall{} // tool_use id -> call, filled in as tool_use seen

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 1024*1024), 64*1024*1024) // transcript lines can be large
	for scanner.Scan() {
		raw := scanner.Bytes()
		if len(raw) == 0 {
			continue
		}
		var l line
		if err := json.Unmarshal(raw, &l); err != nil {
			continue // skip malformed lines rather than aborting the whole parse
		}
		sess.TotalChars += len(raw)
		if l.Message == nil {
			continue
		}
		if l.Message.Model != "" {
			sess.Model = l.Message.Model
		}
		if l.Message.Usage != nil {
			sess.Usages = append(sess.Usages, *l.Message.Usage)
		}
		for _, b := range contentBlocks(l.Message.Content) {
			switch b.Type {
			case "tool_use":
				tc := &ToolCall{ID: b.ID, Name: b.Name, InputChars: len(b.Input), Timestamp: l.Timestamp, FilePath: extractFilePath(b.Input)}
				pending[b.ID] = tc
				sess.ToolCalls = append(sess.ToolCalls, *tc)
			case "tool_result":
				if tc, ok := pending[b.ToolUseID]; ok {
					tc.ResultChars = blockChars(b)
					// reflect back into the slice (pending holds a copy's address, slice holds value)
					for i := range sess.ToolCalls {
						if sess.ToolCalls[i].ID == tc.ID {
							sess.ToolCalls[i].ResultChars = tc.ResultChars
							break
						}
					}
				}
			}
		}
	}
	return sess, scanner.Err()
}

// TotalUsage sums every usage entry seen in the transcript. Cache reads
// are cheap but still count toward the context window, so callers that
// care about context-window occupancy (not cost) should add
// InputTokens + CacheReadInputTokens + CacheCreationInputTokens.
func (s *Session) TotalUsage() Usage {
	var u Usage
	for _, x := range s.Usages {
		u.InputTokens += x.InputTokens
		u.OutputTokens += x.OutputTokens
		u.CacheCreationInputTokens += x.CacheCreationInputTokens
		u.CacheReadInputTokens += x.CacheReadInputTokens
	}
	return u
}

// ContextTokensNow approximates current context-window occupancy using
// the most recent usage entry (each assistant turn reports cumulative
// input for that turn, which is the best live proxy Claude Code gives us).
func (s *Session) ContextTokensNow() int64 {
	if len(s.Usages) == 0 {
		return 0
	}
	last := s.Usages[len(s.Usages)-1]
	return last.InputTokens + last.CacheReadInputTokens + last.CacheCreationInputTokens + last.OutputTokens
}
