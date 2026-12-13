package main

import (
	"fmt"
	"os"
	"strings"

	impl "cinch/internal/cinch"
	"cinch/internal/output"
)

var Version = "dev"

const helpText = `cinch — check the operational docs that govern a repository

usage:

setup
  cinch init              scaffold a consumer (fills cinch.yml, writes hook shims, activates hooks)
  cinch render            re-render workflows and hook shims from cinch.yml
  cinch upgrade           render + sync require.cinch + run checks after reinstalling cinch

check
  cinch check [MSGFILE]   run all checks (MSGFILE = in-progress commit message)
  cinch check --changed [--only NAMES] [MSGFILE]
                          scope checks to unstaged files; --only restricts which checks run
  cinch check --staged [--only NAMES] [MSGFILE]
                          check the staged content, as the pre-commit hook does
  NAMES (for --only), comma-separated: links, rules, index, plans, generated, commit, core, hooks

inspect
  cinch index             print every doc's path and title
  cinch index --links-to PATH
                          list the docs that link to PATH
  cinch index --links-from PATH
                          list the docs PATH links to
  cinch workflows         print the workflow trigger table
  cinch workflow NAME     print one rendered workflow
  cinch ignores           list every cinch:ignore declaration
  cinch rules --json      print the machine-readable rule inventory
  cinch impact [FILES...] advisory: rule IDs a diff plausibly affects (default: staged)
  cinch owes [--base REF] advisory: rules whose text changed and whose test did not
                          (against the merge-base with commit.protect's branch, or REF)
  cinch next [NAME]       what waits in the live plans; the task to build, in full, when one
                          plan is in progress or NAME picks one (prints to stdout)

move
  cinch mv SRC DST        move a .md file under the docs root and rewrite the links to and in it
  cinch plan archive FILE...
                          move complete or cut plans from plans/ to plans/archive/

plumbing
  cinch hook EVENT [ARGS] git-hook dispatcher the generated shims exec into
  cinch version           print the cinch version
  cinch help              print this list; -h and --help are aliases

exit codes: 0 clean, 1 findings, 2 usage error.
`

const bareSynopsis = `cinch — check the operational docs that govern a repository

run 'cinch help' for the full command list.
`

var commands = []string{"help", "version", "init", "check", "ignores", "render", "upgrade", "hook", "workflows", "workflow", "index", "rules", "impact", "owes", "next", "mv", "plan"}

func main() {
	impl.Version = Version

	if len(os.Args) < 2 {
		os.Exit(bareInvocation())
	}

	switch os.Args[1] {
	case "help", "-h", "--help":
		fmt.Print(helpText)
		os.Exit(0)
	case "version":
		if len(os.Args) > 2 {
			os.Exit(output.UsageError("version: takes no arguments"))
		}
		fmt.Println(Version)
		os.Exit(0)
	case "init":
		if len(os.Args) > 2 {
			os.Exit(output.UsageError("init: takes no arguments"))
		}
		os.Exit(impl.CmdInit("."))
	case "check":
		os.Exit(checkCommand(os.Args[2:]))
	case "ignores":
		if len(os.Args) > 2 {
			os.Exit(output.UsageError("ignores: takes no arguments"))
		}
		docs, err := impl.ResolveDocsRoot(".")
		if err != nil {
			os.Exit(output.Fail("ignores", err))
		}
		os.Exit(impl.CmdIgnores(docs))
	case "render":
		if len(os.Args) > 2 {
			os.Exit(output.UsageError("render: takes no arguments"))
		}
		os.Exit(impl.CmdRender("."))
	case "upgrade":
		if len(os.Args) > 2 {
			os.Exit(output.UsageError("upgrade: takes no arguments"))
		}
		os.Exit(impl.CmdUpgrade("."))
	case "hook":
		if len(os.Args) < 3 {
			os.Exit(output.UsageError("hook: requires an event argument"))
		}
		os.Exit(impl.CmdHook(".", os.Args[2], os.Args[3:]))
	case "workflows":
		if len(os.Args) > 2 {
			os.Exit(output.UsageError("workflows: takes no arguments"))
		}
		// Decided here, once, so the listing code never touches the terminal.
		os.Exit(impl.CmdWorkflows(".", output.IsTerminal(os.Stdout), output.TerminalWidth(os.Stdout)))
	case "workflow":
		if len(os.Args) != 3 {
			os.Exit(output.UsageError("workflow: requires exactly one NAME argument"))
		}
		os.Exit(impl.CmdWorkflow(".", os.Args[2]))
	case "index":
		os.Exit(indexCommand(os.Args[2:]))
	case "rules":
		os.Exit(rulesCommand(os.Args[2:]))
	case "impact":
		os.Exit(impl.CmdImpact(".", os.Args[2:]))
	case "owes":
		os.Exit(owesCommand(os.Args[2:]))
	case "next":
		os.Exit(nextCommand(os.Args[2:]))
	case "mv":
		if len(os.Args) != 4 {
			os.Exit(output.UsageError("mv: requires exactly SRC and DST arguments"))
		}
		os.Exit(impl.CmdMv(".", os.Args[2], os.Args[3]))
	case "plan":
		os.Exit(planCommand(os.Args[2:]))
	default:
		os.Exit(unknownCommand(os.Args[1]))
	}
}

// checkNames is the set of check names runChecks knows how to run, used to
// validate --only so a typo fails loudly instead of silently running nothing.
var checkNames = map[string]bool{
	"links": true, "rules": true, "index": true, "plans": true,
	"generated": true, "commit": true, "core": true, "hooks": true,
}

// checkCommand parses os.Args by hand, matching indexCommand's convention:
// --changed, --staged and --only NAMES may appear in any order around the
// optional MSGFILE positional.
func checkCommand(args []string) int {
	var messageFile string
	var changed, staged bool
	var only []string
	haveMessageFile := false

	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--changed":
			changed = true
		case "--staged":
			staged = true
		case "--only":
			if i+1 >= len(args) {
				return output.UsageError("check: --only requires a comma-separated NAMES argument")
			}
			i++
			for _, name := range strings.Split(args[i], ",") {
				name = strings.TrimSpace(name)
				if !checkNames[name] {
					return output.UsageError(fmt.Sprintf("check: --only: unknown check %q", name))
				}
				only = append(only, name)
			}
		default:
			if haveMessageFile {
				return output.UsageError("check: too many arguments")
			}
			messageFile = args[i]
			haveMessageFile = true
		}
	}

	// --changed scopes to unstaged paths, which a snapshot of the index
	// doesn't contain by definition.
	if changed && staged {
		return output.UsageError("check: --changed and --staged can't be combined")
	}

	if haveMessageFile {
		if _, err := os.Stat(messageFile); err != nil {
			return output.UsageError("check: cannot read message file: " + messageFile)
		}
	}

	return impl.CmdCheck(messageFile, changed, staged, only)
}

// indexCommand parses os.Args by hand rather than reaching for the flag
// package, because every other command here does and a lone flag set on one
// command would be the only one.
func indexCommand(args []string) int {
	if len(args) == 0 {
		return impl.CmdIndex(".", output.IsTerminal(os.Stdout))
	}

	flag := args[0]
	if flag != "--links-to" && flag != "--links-from" {
		return output.UsageError(fmt.Sprintf("index: unknown argument %q (want --links-to PATH or --links-from PATH)", flag))
	}
	if len(args) == 1 {
		return output.UsageError("index: " + flag + " requires a PATH argument")
	}
	if len(args) > 2 {
		return output.UsageError("index: " + flag + " takes exactly one PATH argument")
	}

	if flag == "--links-to" {
		return impl.CmdIndexLinksTo(".", args[1])
	}
	return impl.CmdIndexLinksFrom(".", args[1])
}

// owesCommand parses os.Args by hand, matching indexCommand's convention:
// no arguments, or --base REF.
func owesCommand(args []string) int {
	switch {
	case len(args) == 0:
		return impl.CmdOwes(".", "")
	case args[0] != "--base":
		return output.UsageError(fmt.Sprintf("owes: unknown argument %q (want --base REF)", args[0]))
	case len(args) == 1:
		return output.UsageError("owes: --base requires a REF argument")
	case len(args) > 2:
		return output.UsageError("owes: --base takes exactly one REF argument")
	}
	return impl.CmdOwes(".", args[1])
}

// nextCommand parses os.Args by hand, matching owesCommand's convention:
// no arguments, or one plan NAME.
func nextCommand(args []string) int {
	switch {
	case len(args) == 0:
		return impl.CmdNext(".", "")
	case len(args) > 1:
		return output.UsageError("next: takes at most one NAME argument")
	case strings.HasPrefix(args[0], "-"):
		return output.UsageError(fmt.Sprintf("next: unknown argument %q (want a plan NAME)", args[0]))
	}
	return impl.CmdNext(".", args[0])
}

// rulesCommand parses os.Args by hand, matching indexCommand's convention:
// this is the second command with a flag, and it should stay hand-parsed
// rather than tipping the balance toward introducing the flag package.
func rulesCommand(args []string) int {
	if len(args) != 1 || args[0] != "--json" {
		return output.UsageError("rules: requires --json (no other flags or arguments)")
	}
	return impl.CmdRules(".", true)
}

func planCommand(args []string) int {
	if len(args) == 0 || args[0] != "archive" {
		return output.UsageError("plan: requires a subcommand (archive FILE...)")
	}
	if len(args) == 1 {
		return output.UsageError("plan archive: requires at least one FILE argument")
	}
	return impl.CmdPlanArchive(".", args[1:])
}

func unknownCommand(name string) int {
	msg := fmt.Sprintf("%q is not a command", name)
	if guess, dist := closestCommand(name); guess != "" && dist <= 2 {
		msg += fmt.Sprintf(" (did you mean %q?)", guess)
	}
	return output.UsageError(msg)
}

func bareInvocation() int {
	if impl.ManifestExists(".") {
		fmt.Print(bareSynopsis)
		return 2
	}

	fmt.Println("this doesn't look like an initialized cinch project (no cinch.yml found in the current directory).")

	if impl.IsGitRepo(".") && output.IsInteractiveStdin(os.Stdin) {
		if output.AskYesNo("run 'cinch init' now?") {
			return impl.CmdInit(".")
		}
	}

	fmt.Println("run 'cinch init' to get started, or 'cinch help' for the full command list.")
	return 2
}

func closestCommand(name string) (string, int) {
	best, bestDist := "", -1
	for _, c := range commands {
		d := levenshtein(name, c)
		if bestDist == -1 || d < bestDist {
			best, bestDist = c, d
		}
	}
	return best, bestDist
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	curr := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		curr[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := curr[j-1] + 1
			sub := prev[j-1] + cost
			curr[j] = min(del, ins, sub)
		}
		prev, curr = curr, prev
	}
	return prev[len(rb)]
}
