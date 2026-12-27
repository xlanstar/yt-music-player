#!/bin/sh
# Renders the repository's images, 2560×1280 JPEGs, from the pages in
# assets/repo-images/ into build/repo-images/ (docs/brand.md#applications):
#
#   social-preview.jpg      the link card: upload it in the repository's
#                           Settings → General → Social preview; not committed
#   readme-hero-light.jpg   README's top image, GitHub's light mode
#   readme-hero-dark.jpg    README's top image, GitHub's dark mode
#
#   scripts/repo-images.sh [-readme] [-website] [-again]
#
#   -readme   copy readme-hero-*.jpg to docs/images/, which README shows
#   -website  write the website's images: public/og.jpg, the social preview
#             at 1280×640, and the two captures as WebP into src/assets/
#             (needs cwebp: brew install webp)
#   -again    render from the last run's captures, kept in build/repo-images/:
#             for changes to the pages alone
#
# The captures are of a placeholder Desktop, its Lyrics tab open, and a
# placeholder ytm in kitty (assets/repo-images/kitty.conf), one after the
# other over the same placeholder ytmd, with a fresh home and late at night,
# each 1:24 into the song. The pages count on their sizes (window, columns)
# to set the line sung on the horizon. Leave the mouse and keyboard alone
# meanwhile: the windows show focused.
#
# macOS only (screencapture, sips), with Google Chrome and kitty. The
# brand's faces are fetched once into build/fonts/. Capture on a Retina
# display: the pages draw at twice their size.
set -eu

cd "$(dirname "$0")/.."

usage() {
	sed -n '2,/^set -eu/s/^# \{0,1\}//p' "$0" >&2
	exit 2
}

out=build/repo-images
readme=
website=
again=
while [ $# -gt 0 ]; do
	case $1 in
	-readme) readme=1 ;;
	-website) website=1 ;;
	-again) again=1 ;;
	*) usage ;;
	esac
	shift
done

chrome="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
[ -x "$chrome" ] || {
	echo "repo-images.sh: needs Google Chrome in /Applications" >&2
	exit 1
}
[ -z "$website" ] || command -v cwebp >/dev/null || {
	echo "repo-images.sh: -website needs cwebp (brew install webp)" >&2
	exit 1
}
kitty=/Applications/kitty.app/Contents/MacOS
if [ -n "$again" ]; then
	[ -f "$out/app-window.png" ] && [ -f "$out/app-terminal.png" ] || {
		echo "repo-images.sh: no captures in $out: run it without -again" >&2
		exit 1
	}
elif [ ! -x "$kitty/kitty" ]; then
	echo "repo-images.sh: needs kitty in /Applications" >&2
	exit 1
fi

# fonts fetches the brand's faces (docs/brand.md#type), both under the SIL
# Open Font License, so the images never fall back to whatever is installed.
fonts=build/fonts
fetch() { # url, then the files to keep from its zip
	url=$1
	shift
	curl -fsSL -o "$fonts/font.zip" "$url"
	unzip -jqo "$fonts/font.zip" "$@" -d "$fonts"
	rm "$fonts/font.zip"
}
mkdir -p "$fonts"
[ -f "$fonts/InterDisplay-SemiBold.woff2" ] ||
	fetch https://github.com/rsms/inter/releases/download/v4.1/Inter-4.1.zip \
		'extras/woff-hinted/InterDisplay-Light.woff2' \
		'extras/woff-hinted/InterDisplay-Medium.woff2' \
		'extras/woff-hinted/InterDisplay-SemiBold.woff2'
[ -f "$fonts/JetBrainsMono-Regular.woff2" ] ||
	fetch https://github.com/JetBrains/JetBrainsMono/releases/download/v2.304/JetBrainsMono-2.304.zip \
		'fonts/webfonts/JetBrainsMono-Light.woff2' \
		'fonts/webfonts/JetBrainsMono-Regular.woff2' \
		'fonts/webfonts/JetBrainsMono-Medium.woff2'

# In /tmp, short: the placeholder ytmd's socket, under a home in it, must
# fit in 103 bytes.
tmp=$(mktemp -d /tmp/repo-images.XXXXXX)
pid=
cleanup() {
	if [ -n "$pid" ]; then
		kill "$pid" 2>/dev/null || true
		wait "$pid" 2>/dev/null || true
	fi
	# The app leaves ytmd playing: stop the one it started.
	pkill -f "^$tmp/ytmd\$" || true
	rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 1' INT TERM

# lateZone is a time zone where it is past one at night: the home page
# greets by the hour.
lateZone() {
	awk -v h="$(date -u +%H)" 'BEGIN { o = h - 1; if (o > 12) o -= 24; printf "Etc/GMT%+d", o }'
}

# isolated runs a command in the capture's own home, with its ytmd.
isolated() {
	env HOME="$tmp/home" TMPDIR="$tmp" YTMD_PATH="$tmp/ytmd" "$@"
}

# launch runs a command as isolated does, in the background, its pid in
# pid: backgrounding isolated would give a subshell's, which owns no window.
launch() {
	env HOME="$tmp/home" TMPDIR="$tmp" YTMD_PATH="$tmp/ytmd" TZ="$(lateZone)" \
		MYGO_AUTOMATION="$tmp/app.sock" "$@" >/dev/null 2>&1 &
	pid=$!
}

# waitFor waits, 20 s at most, for a command to succeed; name says what for.
waitFor() { # name, command
	name=$1
	shift
	for _ in $(seq 40); do
		if "$@" >/dev/null 2>&1; then return; fi
		sleep 0.5
	done
	echo "repo-images.sh: never $name" >&2
	exit 1
}

# windowOf prints the ID of pid's normal window, if it has one on screen,
# and brings pid to the front: the windows show focused.
windowOf() {
	osascript -l JavaScript -e "ObjC.import('AppKit'); ObjC.import('CoreGraphics');
		const ws = ObjC.deepUnwrap(ObjC.castRefToObject(
			\$.CGWindowListCopyWindowInfo(\$.kCGWindowListOptionOnScreenOnly, 0)));
		const w = ws.find(w => w.kCGWindowOwnerPID === $1 && w.kCGWindowLayer === 0);
		if (w) \$.NSRunningApplication.runningApplicationWithProcessIdentifier($1)
			.activateWithOptions(\$.NSApplicationActivateIgnoringOtherApps);
		w ? String(w.kCGWindowNumber) : ''"
}

# capture saves pid's window to file as the song plays 1:24, then quits it.
capture() { # file
	isolated "$tmp/ytm" pause >/dev/null
	isolated "$tmp/ytm" seek 82 >/dev/null
	# Let the covers draw and the lyrics glide to the line.
	sleep 2
	isolated "$tmp/ytm" play >/dev/null
	sleep 1.8
	id=$(windowOf "$pid")
	# macOS draws the window's controls in color once it is in front.
	sleep 0.3
	# -o: no shadow, the pages add their own. -a: without attached windows,
	# such as the Caps Lock badge macOS shows by a terminal's cursor.
	screencapture -o -a -x -l"$id" "$1"
	at=$(isolated "$tmp/ytm" status | awk '/ of / { print $1 }')
	[ "$at" = 1:24 ] || echo "repo-images.sh: $1 may show another time than 1:24 ($at after it)" >&2
	kill "$pid" 2>/dev/null || true
	wait "$pid" 2>/dev/null || true
	pid=
}

hasWindow() { [ -n "$(windowOf "$pid")" ]; }

automate() { isolated "$tmp/mygo-automation" "$@"; }

# showsHome reports the Desktop's home feed loaded.
showsHome() { automate open --socket "$tmp/app.sock" && automate snapshot | grep -q 'My Supermix'; }

mkdir -p "$out"
if [ -z "$again" ]; then
	go build -tags placeholder -o "$tmp/ytmd" ./cmd/ytmd
	go build -tags placeholder -o "$tmp/ytm" ./cmd/ytm
	go build -tags placeholder,automation -o "$tmp/yt-music-player" ./cmd/desktop
	go build -o "$tmp/mygo-automation" github.com/egoist/mygo/plugins/automation/cmd/mygo-automation

	# A home of its own: the user's theme, window size, caches and ytmd
	# stay out. The panel is wide enough for the line sung.
	config="$tmp/home/Library/Application Support/yt-music-player"
	mkdir -p "$config"
	echo '{"main": {"x": 76, "y": 56, "width": 1360, "height": 852}}' >"$config/window-state.json"
	echo '{"panelWidth": 376}' >"$config/settings.json"

	launch "$tmp/yt-music-player"
	waitFor "a window of the Desktop's" hasWindow
	waitFor "the Desktop's home page" showsHome
	automate press key=lyrics >/dev/null
	capture "$out/app-window.png"

	launch "$kitty/kitty" --config assets/repo-images/kitty.conf --title ytm \
		-o allow_remote_control=socket-only --listen-on "unix:$tmp/kitty" "$tmp/ytm"
	waitFor "a window of kitty's" hasWindow
	waitFor "the queue in ytm" sh -c '"$1/kitten" @ --to "unix:$2/kitty" get-text | grep -q "Midnight Arcade"' sh "$kitty" "$tmp"
	"$kitty/kitten" @ --to "unix:$tmp/kitty" send-text L
	capture "$out/app-terminal.png"
fi

cp assets/repo-images/*.html assets/repo-images/*.css assets/repo-images/*.js "$tmp/"
cp -R "$fonts" "$tmp/fonts"
cp "$out/app-window.png" "$out/app-terminal.png" "$tmp/"

# render renders page (with its query) at 1280×640 and twice the scale, as
# a JPEG: GitHub takes images up to 1 MB. The pages draw with scripts, so
# Chrome waits for them and for the fonts before it shoots.
render() {
	"$chrome" --headless=new --disable-gpu --hide-scrollbars \
		--force-device-scale-factor=2 --window-size=1280,640 \
		--virtual-time-budget=4000 \
		--screenshot="$tmp/$2.png" "file://$tmp/$1" 2>/dev/null
	sips -s format jpeg -s formatOptions 90 "$tmp/$2.png" --out "$out/$2.jpg" >/dev/null
	echo "$out/$2.jpg"
}

render social-preview.html social-preview
render readme-hero.html readme-hero-light
render 'readme-hero.html?theme=dark' readme-hero-dark

if [ -n "$readme" ]; then
	mkdir -p docs/images
	cp "$out/readme-hero-light.jpg" "$out/readme-hero-dark.jpg" docs/images/
	echo "docs/images/readme-hero-{light,dark}.jpg updated"
fi

if [ -n "$website" ]; then
	mkdir -p website/src/assets
	# The captures at twice the width the home page shows them at, or more,
	# in sRGB: WebP leaves out the display's profile.
	webp() { # name, width
		sips --matchTo '/System/Library/ColorSync/Profiles/sRGB Profile.icc' \
			"$tmp/$1.png" --out "$tmp/$1-srgb.png" >/dev/null
		cwebp -quiet -q 82 -resize "$2" 0 "$tmp/$1-srgb.png" -o "website/src/assets/$1.webp"
	}
	webp app-window 1600
	webp app-terminal 900
	echo "website/public/og.jpg and website/src/assets/app-{window,terminal}.webp updated"
fi
