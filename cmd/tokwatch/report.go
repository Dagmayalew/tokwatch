package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"text/tabwriter"
	"time"

	"github.com/dagmayalew/tokwatch/internal/store"
)

type aggKey struct {
	Project string
	Model   string
}

type agg struct {
	Sessions int
	Input    int64
	Output   int64
	CacheR   int64
	CacheW   int64
	Cost     float64
}

func runReport(args []string) error {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	days := fs.Int("days", 7, "only include sessions from the last N days (0 = all time)")
	fs.Parse(args)

	sessions, err := store.LoadSessions()
	if err != nil {
		return err
	}
	if len(sessions) == 0 {
		fmt.Println("No sessions recorded yet. Run `tokwatch install`, then use Claude Code as normal.")
		return nil
	}

	cutoff := time.Time{}
	if *days > 0 {
		cutoff = time.Now().AddDate(0, 0, -*days)
	}

	byKey := map[aggKey]*agg{}
	var total agg
	for _, s := range sessions {
		if !cutoff.IsZero() && s.EndedAt.Before(cutoff) {
			continue
		}
		k := aggKey{Project: shortenPath(s.Project), Model: s.Model}
		a := byKey[k]
		if a == nil {
			a = &agg{}
			byKey[k] = a
		}
		a.Sessions++
		a.Input += s.InputTokens
		a.Output += s.OutputTokens
		a.CacheR += s.CacheRead
		a.CacheW += s.CacheWrite
		a.Cost += s.CostUSD

		total.Sessions++
		total.Input += s.InputTokens
		total.Output += s.OutputTokens
		total.Cost += s.CostUSD
	}

	if len(byKey) == 0 {
		fmt.Println("No sessions in that window.")
		return nil
	}

	keys := make([]aggKey, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return byKey[keys[i]].Cost > byKey[keys[j]].Cost })

	w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "PROJECT\tMODEL\tSESSIONS\tIN TOK\tOUT TOK\tCOST")
	for _, k := range keys {
		a := byKey[k]
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\t$%.2f\n", k.Project, orUnknown(k.Model), a.Sessions, commas(a.Input), commas(a.Output), a.Cost)
	}
	w.Flush()

	label := "all time"
	if *days > 0 {
		label = fmt.Sprintf("last %d days", *days)
	}
	fmt.Printf("\nTotal (%s): %d sessions, $%.2f\n", label, total.Sessions, total.Cost)
	return nil
}

func shortenPath(p string) string {
	if p == "" {
		return "unknown"
	}
	if len(p) > 40 {
		return "..." + p[len(p)-37:]
	}
	return p
}
