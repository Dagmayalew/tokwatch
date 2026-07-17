package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// runInstall merges tokwatch's hooks into Claude Code's settings.json
// without clobbering hooks the user already has configured.
func runInstall(args []string) error {
	fs := flag.NewFlagSet("install", flag.ExitOnError)
	project := fs.Bool("project", false, "install into ./.claude/settings.json instead of the global ~/.claude/settings.json")
	fs.Parse(args)

	settingsPath, err := settingsPath(*project)
	if err != nil {
		return err
	}

	settings, err := loadSettings(settingsPath)
	if err != nil {
		return err
	}

	hooksRaw, _ := settings["hooks"].(map[string]interface{})
	if hooksRaw == nil {
		hooksRaw = map[string]interface{}{}
	}

	addSimpleHook(hooksRaw, "SessionStart", "tokwatch hook sessionstart")
	addSimpleHook(hooksRaw, "Stop", "tokwatch hook stop")
	addSimpleHook(hooksRaw, "UserPromptSubmit", "tokwatch hook userpromptsubmit")
	addMatchedHook(hooksRaw, "PreToolUse", "Read|Write|Edit", "tokwatch hook pretooluse")
	addMatchedHook(hooksRaw, "PostToolUse", "Read|Bash|Grep|Task|Write|Edit", "tokwatch hook posttooluse")

	settings["hooks"] = hooksRaw

	out, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(settingsPath, out, 0o644); err != nil {
		return err
	}

	fmt.Printf("tokwatch: hooks installed into %s\n", settingsPath)
	fmt.Println("Restart Claude Code (or start a new session) for hooks to take effect.")
	return nil
}

func settingsPath(project bool) (string, error) {
	if project {
		return filepath.Join(".claude", "settings.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "settings.json"), nil
}

func loadSettings(path string) (map[string]interface{}, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return map[string]interface{}{}, nil
	}
	if err != nil {
		return nil, err
	}
	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parsing existing %s: %w", path, err)
	}
	return m, nil
}

// alreadyInstalled checks whether any hook entry in the list already
// runs a tokwatch command, so re-running install is idempotent.
func alreadyInstalled(entries []interface{}, command string) bool {
	for _, e := range entries {
		em, ok := e.(map[string]interface{})
		if !ok {
			continue
		}
		if inner, ok := em["hooks"].([]interface{}); ok {
			for _, h := range inner {
				hm, ok := h.(map[string]interface{})
				if !ok {
					continue
				}
				if cmd, _ := hm["command"].(string); strings.Contains(cmd, "tokwatch hook") {
					return true
				}
			}
		}
	}
	_ = command
	return false
}

func addSimpleHook(hooks map[string]interface{}, event, command string) {
	entries, _ := hooks[event].([]interface{})
	if alreadyInstalled(entries, command) {
		return
	}
	entries = append(entries, map[string]interface{}{
		"hooks": []interface{}{
			map[string]interface{}{"type": "command", "command": command},
		},
	})
	hooks[event] = entries
}

func addMatchedHook(hooks map[string]interface{}, event, matcher, command string) {
	entries, _ := hooks[event].([]interface{})
	if alreadyInstalled(entries, command) {
		return
	}
	entries = append(entries, map[string]interface{}{
		"matcher": matcher,
		"hooks": []interface{}{
			map[string]interface{}{"type": "command", "command": command},
		},
	})
	hooks[event] = entries
}
