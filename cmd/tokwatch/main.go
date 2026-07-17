// Command tokwatch helps Claude Code users see and cut down wasted
// tokens: live context usage, post-session waste reports, and
// rule-based warnings before an expensive tool call runs.
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	var err error
	switch os.Args[1] {
	case "install":
		err = runInstall(os.Args[2:])
	case "status":
		err = runStatus(os.Args[2:])
	case "report":
		err = runReport(os.Args[2:])
	case "hogs":
		err = runHogs(os.Args[2:])
	case "suggest":
		err = runSuggest(os.Args[2:])
	case "hook":
		err = runHook(os.Args[2:])
	case "-h", "--help", "help":
		printUsage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "tokwatch:", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprint(os.Stderr, `tokwatch — stop wasting tokens in Claude Code agent sessions

Usage:
  tokwatch install          register tokwatch hooks in Claude Code settings
  tokwatch status            show current session's context-window usage
  tokwatch report [--days N] cost/token summary by project and model
  tokwatch hogs [session]    rank what ate the most context in a session
  tokwatch suggest           propose CLAUDE.md rules from denial history
  tokwatch hook <event>      internal: invoked by Claude Code hooks

Once installed, tokwatch actively intervenes during sessions:
  - denies a repeat Read, handing back the cached content instead
  - hard-blocks reads of files over 1000 lines / 50KB, with guidance
    to use Grep or offset/limit instead
  - truncates huge Bash/Grep output to the last 100 lines
  - injects a one-line context-budget status before each prompt

Run "tokwatch install" first, then use Claude Code normally.
`)
}
