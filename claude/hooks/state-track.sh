#!/usr/bin/env bash
# Marks a session as blocked on the user for bin/claudes, via
# ~/.claude/sessions/<session_id>.pending. $1 = set | clear; hook JSON on stdin.
# Which events count as blocking is decided by the hook matchers in settings.json.

sid=$(jq -r '.session_id // empty' 2>/dev/null)
[[ -n $sid ]] || exit 0
marker=~/.claude/sessions/$sid.pending

case $1 in
    set) : >"$marker" ;;
    clear) rm -f "$marker" ;;
esac
exit 0
