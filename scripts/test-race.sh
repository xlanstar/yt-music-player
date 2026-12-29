#!/bin/sh
# The go-test-race hook: the module's tests under the race detector, the
# Desktop's shared between processes (docs/testing.md#race-detector).
#
#   scripts/test-race.sh       every package
#   scripts/test-race.sh i/n   part i of n, as CI's race jobs run them: every
#                              n-th of the Desktop's tests from the i-th, and
#                              in part 1 the other packages too
set -eu

usage() {
	echo "usage: scripts/test-race.sh [i/n], 1 <= i <= n" >&2
	exit 2
}
[ $# -le 1 ] || usage
arg=${1-1/1}
part=${arg%/*} parts=${arg#*/}
case $part/$parts in
*[!0-9/]* | /* | */ | */*/* | 0* | */0*) usage ;;
esac
[ "$part" -le "$parts" ] || usage

race() { go test -race -timeout 30m "$@"; }

desktop=yt-music-player/cmd/desktop

# desktop_tests <i> <n> runs every n-th of the Desktop's tests from the i-th.
desktop_tests() {
	run=$(echo "$tests" | awk -v i="$1" -v n="$2" '/^Test/ && (++k - i) % n == 0' | paste -sd '|' -)
	[ -z "$run" ] || race -run "^($run)\$" "$desktop"
}

tests=$(race -list '^Test' "$desktop") || {
	echo "$tests"
	exit 1
}

pids=
if [ "$part" = 1 ]; then
	# shellcheck disable=SC2046 # import paths hold no spaces
	race $(go list ./... | grep -vx "$desktop") &
	pids=$!
fi
# A process keeps little more than one core busy.
processes=$((($(getconf _NPROCESSORS_ONLN) + 1) / 2))
i=$part
while [ "$i" -le $((parts * processes)) ]; do
	desktop_tests "$i" $((parts * processes)) &
	pids="$pids $!"
	i=$((i + parts))
done

status=0
for pid in $pids; do
	wait "$pid" || status=1
done
exit $status
