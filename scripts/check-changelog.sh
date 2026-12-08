#!/usr/bin/env bash
# Checks CHANGELOG.md's sections: a version's changes go only under Added,
# Changed or Fixed.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

awk '
	/^### / && !/^### (Added|Changed|Fixed)$/ {
		printf "CHANGELOG.md:%d: %s: only Added, Changed or Fixed\n", FNR, $0
		bad = 1
	}
	END { exit bad }
' CHANGELOG.md >&2
