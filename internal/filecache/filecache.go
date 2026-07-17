// Package filecache persists a per-session map of file_path -> content
// so PreToolUse can deny a repeat Read and hand back what Claude
// already has, instead of paying for the file twice.
//
// Hooks are separate process invocations (no shared memory across
// calls), so this lives on disk at
// ~/.tokwatch/state/<session_id>-cache.json.
package filecache

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type entry struct {
	Content string `json:"content"`
	ModTime int64  `json:"mod_time"` // file's mtime (unix) when cached, to detect external edits
}

type Cache struct {
	path    string
	entries map[string]entry
}

func dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	d := filepath.Join(home, ".tokwatch", "state")
	if err := os.MkdirAll(d, 0o755); err != nil {
		return "", err
	}
	return d, nil
}

// Load opens (or initializes) the cache file for a session.
func Load(sessionID string) (*Cache, error) {
	d, err := dir()
	if err != nil {
		return nil, err
	}
	c := &Cache{
		path:    filepath.Join(d, sessionID+"-cache.json"),
		entries: map[string]entry{},
	}
	data, err := os.ReadFile(c.path)
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(data, &c.entries) // corrupt cache -> start fresh rather than fail the hook
	return c, nil
}

func (c *Cache) Save() error {
	data, err := json.Marshal(c.entries)
	if err != nil {
		return err
	}
	return os.WriteFile(c.path, data, 0o644)
}

// Get returns the cached content for path if present AND the file's
// mtime hasn't changed since it was cached (so an external edit — not
// made through Claude Code's own Edit/Write, which we invalidate on
// explicitly — doesn't serve stale content).
func (c *Cache) Get(path string) (content string, ok bool) {
	e, exists := c.entries[path]
	if !exists {
		return "", false
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", false
	}
	if info.ModTime().Unix() != e.ModTime {
		return "", false // changed on disk since we cached it — treat as a miss
	}
	return e.Content, true
}

// Put caches content for path, reading the file's current mtime so
// later external edits are detected. Call this after a Read has been
// allowed through, not after a deny.
func (c *Cache) Put(path, content string) {
	modTime := int64(0)
	if info, err := os.Stat(path); err == nil {
		modTime = info.ModTime().Unix()
	}
	c.entries[path] = entry{Content: content, ModTime: modTime}
}

// Invalidate drops a cached entry — call on Write/Edit so the next
// Read isn't served stale content.
func (c *Cache) Invalidate(path string) {
	delete(c.entries, path)
}
