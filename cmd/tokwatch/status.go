package main

import (
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/dagmayalew/tokwatch/internal/transcript"
)

// findLatestTranscript walks ~/.claude/projects looking for the most
// recently modified .jsonl file — i.e. whatever session is (or was
// most recently) active.
func findLatestTranscript() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	root := filepath.Join(home, ".claude", "projects")

	var latestPath string
	var latestMod time.Time
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // skip unreadable entries rather than aborting the walk
		}
		if d.IsDir() || filepath.Ext(path) != ".jsonl" {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if info.ModTime().After(latestMod) {
			latestMod = info.ModTime()
			latestPath = path
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if latestPath == "" {
		return "", fmt.Errorf("no session transcripts found under %s — has Claude Code been run yet?", root)
	}
	return latestPath, nil
}

func runStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	window := fs.Int64("window", 200000, "context window size in tokens (200000 standard; pass 1000000 if you're on a 1M-context model)")
	path := fs.String("transcript", "", "explicit transcript path (defaults to the most recently active session)")
	fs.Parse(args)

	tp := *path
	if tp == "" {
		var err error
		tp, err = findLatestTranscript()
		if err != nil {
			return err
		}
	}

	sess, err := transcript.Parse(tp)
	if err != nil {
		return err
	}

	now := sess.ContextTokensNow()
	pct := float64(now) / float64(*window) * 100

	fmt.Printf("Session:  %s\n", filepath.Base(tp))
	fmt.Printf("Model:    %s\n", orUnknown(sess.Model))
	fmt.Printf("Context:  %s / %s tokens (%.1f%%)\n", commas(now), commas(*window), pct)
	fmt.Println(bar(pct))

	switch {
	case pct >= 90:
		fmt.Println("⚠ very close to autocompact — wrap up or start a fresh session for anything new")
	case pct >= 70:
		fmt.Println("Getting full. Consider finishing the current task before opening more large files.")
	}
	return nil
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

func commas(n int64) string {
	s := fmt.Sprintf("%d", n)
	out := []byte{}
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	return string(out)
}

func bar(pct float64) string {
	if pct > 100 {
		pct = 100
	}
	if pct < 0 {
		pct = 0
	}
	width := 30
	filled := int(pct / 100 * float64(width))
	b := "["
	for i := 0; i < width; i++ {
		if i < filled {
			b += "#"
		} else {
			b += "."
		}
	}
	return b + "]"
}
