package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"text/tabwriter"

	"github.com/dagmayalew/tokwatch/internal/transcript"
)

func runHogs(args []string) error {
	fs := flag.NewFlagSet("hogs", flag.ExitOnError)
	top := fs.Int("top", 10, "how many entries to show")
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
	if len(sess.ToolCalls) == 0 {
		fmt.Println("No tool calls found in this session.")
		return nil
	}

	fmt.Printf("Session: %s (model: %s)\n\n", filepath.Base(tp), orUnknown(sess.Model))

	// Biggest individual calls by total chars moved through context.
	calls := make([]transcript.ToolCall, len(sess.ToolCalls))
	copy(calls, sess.ToolCalls)
	sort.Slice(calls, func(i, j int) bool {
		return (calls[i].InputChars + calls[i].ResultChars) > (calls[j].InputChars + calls[j].ResultChars)
	})

	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "TOOL\tTARGET\tIN CHARS\tRESULT CHARS\tEST TOKENS")
	n := *top
	if n > len(calls) {
		n = len(calls)
	}
	for _, c := range calls[:n] {
		target := c.FilePath
		if target == "" {
			target = "-"
		}
		estTok := (c.InputChars + c.ResultChars) / 4
		fmt.Fprintf(w, "%s\t%s\t%d\t%d\t~%d\n", c.Name, target, c.InputChars, c.ResultChars, estTok)
	}
	w.Flush()

	// Repeat reads — the single most fixable waste pattern.
	seen := map[string]int{}
	for _, c := range sess.ToolCalls {
		if c.Name == "Read" && c.FilePath != "" {
			seen[c.FilePath]++
		}
	}
	var repeats []string
	for path, n := range seen {
		if n > 1 {
			repeats = append(repeats, fmt.Sprintf("  %s (read %d times)", path, n))
		}
	}
	if len(repeats) > 0 {
		fmt.Println("\nRepeat reads (candidates to fix first):")
		sort.Strings(repeats)
		for _, r := range repeats {
			fmt.Println(r)
		}
	}

	return nil
}
