#!/usr/bin/env bash
# Prints: <model> <effort> <branch> (<ctx%>) · <session name>

input=$(cat)
model=$(jq -r '.model.display_name' <<<"$input")
effort=$(jq -r '.effort.level // empty' <<<"$input")
cwd=$(jq -r '.workspace.current_dir' <<<"$input")
used=$(jq -r '.context_window.used_percentage // empty' <<<"$input")
name=$(jq -r '.session_name // empty' <<<"$input")
branch=$(GIT_OPTIONAL_LOCKS=0 git -C "$cwd" rev-parse --abbrev-ref HEAD 2>/dev/null)

yellow=$'\e[33m' green=$'\e[32m' purple=$'\e[35m' gray=$'\e[90m' reset=$'\e[0m'

out="${yellow}${model}${reset}"
[ -n "$effort" ] && out="$out $effort"
[ -n "$branch" ] && out="$out ${green}${branch}${reset}"
[ -n "$used" ] && out="$out ${purple}($(printf '%.0f' "$used")%)${reset}"
[ -n "$name" ] && out="$out ${gray}· ${name}${reset}"
printf '%s' "$out"
