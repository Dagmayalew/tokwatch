package main

import (
	"flag"
	"fmt"
	"os"
	"sort"

	"github.com/dagmayalew/tokwatch/internal/store"
)

const minHitsToSuggest = 3 // don't suggest a rule off one-off noise

type fileStats struct {
	path       string
	duplicates int
	oversized  int
}

// runSuggest scans denial history (what tokwatch has already blocked
// or deduped) and proposes CLAUDE.md rules for the worst offenders.
// It's heuristic, not LLM-generated — a future --llm flag could ask a
// cheap model to phrase the rules, but the ranking itself doesn't need
// one. It never writes to CLAUDE.md directly; the developer reviews
// and applies the diff themselves.
func runSuggest(args []string) error {
	fs := flag.NewFlagSet("suggest", flag.ExitOnError)
	claudeMDPath := fs.String("file", "CLAUDE.md", "path to the CLAUDE.md to diff against")
	fs.Parse(args)

	denials, err := store.LoadDenials()
	if err != nil {
		return err
	}
	if len(denials) == 0 {
		fmt.Println("No denial history yet — tokwatch hasn't blocked or deduped any reads. Nothing to suggest.")
		return nil
	}

	byPath := map[string]*fileStats{}
	for _, d := range denials {
		fs := byPath[d.FilePath]
		if fs == nil {
			fs = &fileStats{path: d.FilePath}
			byPath[d.FilePath] = fs
		}
		switch d.Reason {
		case "duplicate_read":
			fs.duplicates++
		case "oversized":
			fs.oversized++
		}
	}

	var candidates []*fileStats
	for _, fs := range byPath {
		if fs.duplicates+fs.oversized >= minHitsToSuggest {
			candidates = append(candidates, fs)
		}
	}
	if len(candidates) == 0 {
		fmt.Printf("Denial history exists but nothing has crossed the %d-hit threshold yet. Keep using tokwatch and check back.\n", minHitsToSuggest)
		return nil
	}
	sort.Slice(candidates, func(i, j int) bool {
		return (candidates[i].duplicates + candidates[i].oversized) > (candidates[j].duplicates + candidates[j].oversized)
	})
	if len(candidates) > 5 {
		candidates = candidates[:5]
	}

	var newLines []string
	for _, c := range candidates {
		switch {
		case c.oversized > 0 && c.duplicates == 0:
			newLines = append(newLines, fmt.Sprintf("- Do not `Read` %s in full (blocked %d times for size) — use Grep or Read with offset/limit.", c.path, c.oversized))
		case c.duplicates > 0 && c.oversized == 0:
			newLines = append(newLines, fmt.Sprintf("- %s gets re-read often (%d times across sessions) — its contents rarely change; check earlier context before reading again.", c.path, c.duplicates))
		default:
			newLines = append(newLines, fmt.Sprintf("- %s: large file that's also read repeatedly (%d size-blocks, %d dupe-blocks) — use Grep for targeted lookups instead of full reads.", c.path, c.oversized, c.duplicates))
		}
	}

	existing := ""
	if data, err := os.ReadFile(*claudeMDPath); err == nil {
		existing = string(data)
	}

	fmt.Printf("Proposed additions to %s, based on %d denial events across your sessions:\n\n", *claudeMDPath, len(denials))
	fmt.Println("--- suggested diff (review before applying) ---")
	if existing == "" {
		fmt.Println("+ # Token-waste rules (from tokwatch suggest)")
	} else {
		fmt.Println("  ... existing content unchanged ...")
		fmt.Println("+")
		fmt.Println("+ ## Token-waste rules (from tokwatch suggest)")
	}
	for _, l := range newLines {
		fmt.Println("+ " + l)
	}
	fmt.Println("--- end diff ---")
	fmt.Printf("\nThese are heuristic suggestions, not applied automatically. Copy the lines you agree with into %s.\n", *claudeMDPath)
	return nil
}
