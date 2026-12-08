#!/usr/bin/env bash
# Checks a commit message's subject (prek's commit-msg hook): Conventional
# Commits (https://www.conventionalcommits.org), under 72 characters.
set -euo pipefail

subject=$(grep -v '^#' "$1" | grep -m1 . || true)
case $subject in
'Merge '* | 'Revert "'* | 'fixup! '* | 'squash! '* | 'amend! '*) exit 0 ;;
esac

status=0
types='build|chore|ci|docs|feat|fix|perf|refactor|revert|style|test'
if ! grep -qE "^($types)(\([^()]+\))?!?: [^ ]" <<<"$subject"; then
	echo "commit subject not Conventional Commits, <type>(<scope>): <summary>, type one of ${types//|/, }: $subject" >&2
	status=1
fi
# Characters, not bytes: drop UTF-8's continuation bytes before counting.
chars=$(printf %s "$subject" | LC_ALL=C tr -d '\200-\277' | wc -c | tr -d ' ')
if [ "$chars" -ge 72 ]; then
	echo "commit subject of $chars characters (under 72): $subject" >&2
	status=1
fi
exit "$status"
