#!/bin/bash
# harness-template v4
# SessionStart hook: print a quick orientation snapshot -- the current branch and the plans: the
# status of any active plan files or, in a repo on plans.lifecycle: tasks, the first paragraph of
# `cinch next` -- so a session knows where it is without being told. AGENTS.md is not injected
# here: CLAUDE.md is `@AGENTS.md`, so Claude Code already loads it. The final confirmation line is
# the health signal that the hook ran: it is printed here by the hook (observable by the user), not
# emitted by the model, so it costs zero model tokens and can't be faked by a model that ignored the
# docs.

echo "=== Repo orientation (auto-injected) ==="
branch=$(git branch --show-current 2>/dev/null)
echo "branch: ${branch:-<detached or not a git repo>}"

# paths.docs now lives nested (paths: { docs: ... }) since cinch's manifest
# moved to YAML — a flat `paths.docs = ...` grep matches nothing there and
# silently falls through to .docs, which is exactly the "globs nothing,
# active plans: none forever" failure this is meant to prevent. Match docs:
# only within the paths: block, not anywhere else that key could appear.
docs_root=$(awk '
    /^[^[:space:]#]/ { in_paths = ($0 ~ /^paths:/) }
    in_paths && /^[[:space:]]+docs:[[:space:]]*/ {
        sub(/^[[:space:]]*docs:[[:space:]]*/, ""); sub(/[[:space:]]*(#.*)?$/, "")
        print; exit
    }
' cinch.yml 2>/dev/null)
docs_root="${docs_root:-.docs}"

# plans.lifecycle, read the same way: only within the plans: block, so the word in a comment or
# under another key does not count.
lifecycle=$(awk '
    /^[^[:space:]#]/ { in_plans = ($0 ~ /^plans:/) }
    in_plans && /^[[:space:]]+lifecycle:[[:space:]]*/ {
        sub(/^[[:space:]]*lifecycle:[[:space:]]*/, ""); sub(/[[:space:]]*(#.*)?$/, "")
        gsub(/["\047]/, "")
        print; exit
    }
' cinch.yml 2>/dev/null)

if [ "$lifecycle" = tasks ]; then
	# Task-format repo: the plans are what `cinch next` lists. Print its first paragraph only (one
	# header per live plan with its commit / yours / build lines, or the nothing-live line). The task
	# block after the first blank line is the brief of the one session that builds, which gets it by
	# running `cinch next`. The hook never fails a session: no cinch, or cinch exiting non-zero, is
	# one plain line, and nothing cinch wrote is shown then.
	if ! command -v cinch >/dev/null 2>&1; then
		echo "cinch next: cinch is not on PATH"
	else
		# Bounded by timeout (coreutils) when there is one, so a hung cinch can't hang session
		# start; $CINCH_NEXT_TIMEOUT is for the test. Exit 124 is timeout's own.
		limit=()
		command -v timeout >/dev/null 2>&1 && limit=(timeout "${CINCH_NEXT_TIMEOUT:-5}")
		next_rc=0
		next_out=$("${limit[@]}" cinch next 2>/dev/null) || next_rc=$?
		if [ "$next_rc" -eq 124 ] && [ "${#limit[@]}" -gt 0 ]; then
			echo "cinch next: timed out"
		elif [ "$next_rc" -ne 0 ]; then
			echo "cinch next: exited with code $next_rc (cinch older than 0.20.0 or a broken cinch.yml; run it to see)"
		else
			# The fixed line follows only when the paragraph has a `build` line: it is false when
			# nothing is to build (only commit / yours lines, a finished plan, no live plans).
			printf '%s\n' "$next_out" | awk '
				/^[[:space:]]*$/ { exit }
				/^build[[:space:]]/ { has_build = 1 }
				{ print }
				END { if (has_build) print "`cinch next` prints the task to build in full." }'
		fi
	fi
else
	# Plan-level status of any active plans. Scan only the top of each file so per-task
	# '**Status:** [x]' checkboxes deeper in a decomposed plan aren't mistaken for the plan's own
	# status. The fix/ subdir may not exist yet — the -e guard skips the unexpanded glob.
	found_plan=false
	for f in "$docs_root/plans"/*.md "$docs_root/plans/fix"/*.md; do
		[ -e "$f" ] || continue
		n=0
		while IFS= read -r line; do
			n=$((n + 1))
			[ "$n" -gt 15 ] && break
			case "$line" in
			Status:* | '**Status:**'* | '## Status'*)
				if [ "$found_plan" = false ]; then
					echo "active plans:"
					found_plan=true
				fi
				printf '  %s — %s\n' "${f#"$docs_root"/plans/}" "$line"
				break
				;;
			esac
		done <"$f"
	done
	[ "$found_plan" = false ] && echo "active plans: none with a status line"
fi

echo
echo "[session-start hook ✓ repo orientation injected]"
