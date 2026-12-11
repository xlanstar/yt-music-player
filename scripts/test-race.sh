#!/bin/sh
# The go-test-race hook: the module's tests under the race detector
# (docs/testing.md#race-detector).
#
#   scripts/test-race.sh       every package
#   scripts/test-race.sh i/n   part i of n, as CI's race jobs run them: every
#                              n-th of the Desktop's tests from the i-th, and
#                              in part 1 the other packages too
set -eu

race() { go test -race -timeout 30m "$@"; }

if [ $# -eq 0 ]; then
	race ./...
	exit
fi

usage() {
	echo "usage: scripts/test-race.sh [i/n], 1 <= i <= n" >&2
	exit 2
}
[ $# -eq 1 ] || usage
part=${1%/*} parts=${1#*/}
case $part/$parts in
*[!0-9/]* | /* | */ | */*/* | 0* | */0*) usage ;;
esac
[ "$part" -le "$parts" ] || usage

desktop=yt-music-player/cmd/desktop
if [ "$part" = 1 ]; then
	# shellcheck disable=SC2046 # import paths hold no spaces
	race $(go list ./... | grep -vx "$desktop")
fi
tests=$(race -list '^Test' "$desktop" |
	awk -v i="$part" -v n="$parts" '/^Test/ && (++k - i) % n == 0' | paste -sd '|' -)
[ -z "$tests" ] || race -run "^($tests)\$" "$desktop"
