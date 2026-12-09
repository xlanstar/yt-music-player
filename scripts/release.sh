#!/bin/sh
# Releases the app (docs/release.md).
#
#   scripts/release.sh patch|minor|major
#       From a clean main equal to origin/main: runs the checks, moves
#       CHANGELOG.md's Unreleased section under the next version, sets it in
#       mygo.json, commits, tags vX.Y.Z and pushes main and the tag at once.
#       minor and major also push branch X.Y at the version they leave;
#       patch on that branch releases its next patch.
#       The Release workflow builds the tag into a draft GitHub release,
#       then its publish job, once approved, runs publish.
#   scripts/release.sh check vX.Y.Z
#       The workflow's gate: the tag names mygo.json's version, CHANGELOG.md
#       has its section, mygo.json configures updates and main or branch
#       X.Y holds the tagged commit.
#   scripts/release.sh notes X.Y.Z|Unreleased
#       A section of CHANGELOG.md, the release's notes.
#   scripts/release.sh publish X.Y.Z
#       Checks that the draft has every platform's downloads and update
#       manifest, its files against its SHA256SUMS and the manifests
#       against the version, publishes the release, which installed apps
#       then update to, then runs channels; one older than the latest
#       is published without becoming the latest or touching the channels.
#   scripts/release.sh channels X.Y.Z
#       Runs tap, aur and winget, each even when another failed; rerun it,
#       or the one that failed, when publish published.
#   scripts/release.sh tap X.Y.Z
#       Fills packaging/homebrew/yt-music-player.rb with the published disk
#       image's SHA-256 and pushes it to the Homebrew tap: never an older
#       version, no commit when nothing changed. With TAP_TOKEN, as in the
#       workflow, it clones and pushes with it rather than gh's login.
#   scripts/release.sh aur X.Y.Z
#       Fills packaging/aur/PKGBUILD with the published RPM packages'
#       SHA-256s, writes its .SRCINFO and pushes both to the AUR, as tap
#       does. With AUR_SSH_KEY, as in the workflow, it pushes with that
#       key rather than ssh's own.
#   scripts/release.sh winget X.Y.Z
#       Opens the pull request that adds the published Windows installers
#       to winget-pkgs, with komac: nothing when winget-pkgs has the
#       version, or, in the workflow, a pull request for it. With
#       WINGET_TOKEN, as in the workflow, komac uses it.
#   scripts/release.sh packages X.Y.Z
#       Replaces the package repository's packages, which apt and dnf
#       update from, with the published Debian and RPM packages, signed:
#       never an older version, nothing when it has them. On Linux, with
#       apt-ftparchive, createrepo_c and rpmsign. With PACKAGES_TOKEN and
#       PACKAGES_GPG_KEY, as in the workflow, it pushes and signs with
#       them rather than gh's login and gpg's keys.
set -eu

cd "$(dirname "$0")/.."

die() {
	echo "release: $*" >&2
	exit 1
}

usage() {
	awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$0" >&2
	exit 2
}

need() {
	for tool; do
		command -v "$tool" >/dev/null || die "needs $tool"
	done
}

repo=xlanstar/yt-music-player
tap_repo=xlanstar/homebrew-tap
cask=yt-music-player
aur_package=yt-music-player-bin
# aur.archlinux.org's host key, as its home page lists it.
aur_host_key='aur.archlinux.org ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIEuBKrPzbawxA/k2g6NcyV5jmqwJ2s+zpgZGZ7tpLIcN'
winget_package=xlanstar.YTMusicPlayer
# GitHub Pages serves it at packaging/linux/yt-music-player.sources' URIs.
packages_repo=xlanstar/packages

# The update targets of every release, each with its manifest.
platforms='darwin-universal linux-amd64 linux-arm64 windows-amd64 windows-arm64'

semver='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'

valid() { printf '%s\n' "$1" | grep -Eq "$semver"; }

# newer A B: A is a later version than B.
newer() {
	[ "$1" != "$2" ] &&
		[ "$(printf '%s\n%s\n' "$1" "$2" | sort -t . -k 1,1n -k 2,2n -k 3,3n | tail -n 1)" = "$1" ]
}

current() { jq -r .version mygo.json; }

# line X.Y.Z prints X.Y, the name of the version's branch once a minor or
# major release leaves it.
line() { echo "${1%.*}"; }

# workdir sets tmp to a directory removed on exit.
workdir() {
	[ -z "${tmp-}" ] || return 0
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
}

# fetch X.Y.Z DIR FILE… downloads the files of the published release, as
# users download them, and its SHA256SUMS into DIR, and checks the files
# against it, which lists the release's other files too.
fetch() {
	v=$1 dir=$2
	shift 2
	mkdir "$dir"
	gh release download "v$v" --repo "$repo" --dir "$dir" --pattern SHA256SUMS
	for f; do
		gh release download "v$v" --repo "$repo" --dir "$dir" --pattern "$f" || die "v$v has no $f"
		sum=$(awk -v f="$f" '$2 == f' "$dir/SHA256SUMS")
		[ -n "$sum" ] || die "SHA256SUMS does not list $f"
		(cd "$dir" && printf '%s\n' "$sum" | shasum -a 256 -c >/dev/null) || die "$f does not match SHA256SUMS"
	done
}

# sha256 FILE prints the file's SHA-256.
sha256() { shasum -a 256 "$1" | cut -d ' ' -f 1; }

# downloads X.Y.Z prints the files people install from, one a line.
downloads() {
	echo "YT-Music-Player-$1-macos-universal.dmg"
	for arch in amd64 arm64; do
		echo "YT-Music-Player-$1-linux-$arch.deb"
		echo "YT-Music-Player-$1-linux-$arch.rpm"
		echo "YT-Music-Player-$1-windows-$arch-setup.exe"
	done
	echo install.sh
}

# feed X.Y.Z DIR PLATFORM checks the platform's update manifest among the
# release's files in DIR, which installed apps read once the release is the
# latest: it names X.Y.Z, and the archive and deltas it links to are files
# of this release.
feed() {
	name=update-$3.json
	manifest=$2/$name
	[ -f "$manifest" ] || die "v$1 has no $name"
	v=$(jq -r .version "$manifest")
	[ "$v" = "$1" ] || die "$name names $v, not $1"
	base=https://github.com/$repo/releases/download/v$1/
	# Path-escaped URLs: no spaces to split.
	for url in $(jq -r '.url, (.deltas // [])[].url' "$manifest"); do
		case $url in
		"$base"*) [ -f "$2/${url#"$base"}" ] || die "v$1 lacks ${url#"$base"}, which $name links to" ;;
		*) die "$name links outside v$1: $url" ;;
		esac
	done
}

# updates fails unless mygo.json configures updates: a release without them
# would leave its users on it.
updates() {
	jq -e '.updates.publicKey and .updates.github' mygo.json >/dev/null ||
		die "mygo.json has no updates.publicKey and updates.github (docs/release.md#updates)"
}

# draft X.Y.Z prints whether the release is a draft, nothing without one.
draft() { gh release view "v$1" --repo "$repo" --json isDraft --jq .isDraft 2>/dev/null || true; }

# notes prints a section without its heading and its surrounding blank lines.
notes() {
	awk -v h="## [$1]" '
		index($0, h) == 1 { found = 1; next }
		found && /^## / { exit }
		found && /^[[:space:]]*$/ { if (started) blank++; next }
		found { while (blank > 0) { print ""; blank-- } print; started = 1 }
	' CHANGELOG.md
}

check() {
	version=${1#v}
	{ [ "$1" = "v$version" ] && valid "$version"; } ||
		die "$1 is not a vX.Y.Z tag"
	[ "$(current)" = "$version" ] || die "$1 but mygo.json has $(current)"
	updates
	[ -n "$(notes "$version")" ] || die "CHANGELOG.md has no section for $version"
	git merge-base --is-ancestor "$1^{commit}" origin/main ||
		git merge-base --is-ancestor "$1^{commit}" "origin/$(line "$version")" 2>/dev/null ||
		die "$1 is neither on main nor on $(line "$version")"
}

bump() {
	IFS=. read -r major minor patch <<EOF
$(current)
EOF
	case $1 in
	major) echo "$((major + 1)).0.0" ;;
	minor) echo "$major.$((minor + 1)).0" ;;
	patch) echo "$major.$minor.$((patch + 1))" ;;
	esac
}

release() {
	need git jq prek
	from=$(current)
	valid "$from" || die "mygo.json's version $from is not X.Y.Z"
	version=$(bump "$1")
	tag=v$version

	branch=$(git symbolic-ref --short -q HEAD) || die "not on a branch"
	case $branch in
	main) ;;
	"$(line "$from")")
		[ "$1" = patch ] || die "$branch releases only patches; minor and major come from main"
		;;
	*) die "not on main or $(line "$from")" ;;
	esac
	[ -z "$(git status --porcelain)" ] || die "the working tree has changes"
	git fetch --quiet --tags origin "$branch"
	[ "$(git rev-parse HEAD)" = "$(git rev-parse "origin/$branch")" ] ||
		die "$branch differs from origin/$branch: pull or push first"
	! git rev-parse -q --verify "refs/tags/$tag" >/dev/null || die "$tag exists"
	changes=$(notes Unreleased)
	[ -n "$changes" ] || die "CHANGELOG.md's Unreleased section is empty"
	updates

	# Leaving a version's line keeps it on branch X.Y, at its last release,
	# for its patches (docs/release.md#older-versions).
	keep=
	if [ "$1" != patch ] && [ "$from" != 0.0.0 ]; then
		keep=$(line "$from")
		keep_at=$(git rev-parse -q --verify "refs/tags/v$from^{commit}") || die "no tag v$from, $from's release"
		remote=$(git ls-remote --heads origin "refs/heads/$keep") || die "cannot list origin's branches"
		if [ -n "$remote" ]; then
			git fetch --quiet origin "refs/heads/$keep:refs/remotes/origin/$keep"
			{
				git merge-base --is-ancestor "$keep_at" "origin/$keep" &&
					[ "$(line "$(git show "origin/$keep:mygo.json" | jq -r .version)")" = "$keep" ]
			} || die "origin/$keep exists but is not $from's line: v$from and its patches"
			keep=
		fi
	fi
	kept=
	[ -z "$keep" ] || kept=", branch $keep at v$from"

	printf '%s → %s\n\n%s\n\nRun the checks, commit, tag %s%s and push? [y/N] ' \
		"$from" "$version" "$changes" "$tag" "$kept"
	read -r answer
	[ "$answer" = y ] || die "stopped, nothing changed"

	prek run --all-files

	awk -v v="$version" -v d="$(date +%Y-%m-%d)" '
		!done && $0 == "## [Unreleased]" { print; print ""; print "## [" v "] - " d; done = 1; next }
		{ print }
	' CHANGELOG.md >CHANGELOG.md.tmp
	mv CHANGELOG.md.tmp CHANGELOG.md
	jq --indent 2 --arg v "$version" '.version = $v' mygo.json >mygo.json.tmp
	mv mygo.json.tmp mygo.json
	git add mygo.json CHANGELOG.md
	if ! git commit --quiet -m "chore(release): $tag"; then
		git checkout HEAD -- mygo.json CHANGELOG.md
		die "the commit failed, mygo.json and CHANGELOG.md are restored"
	fi
	git tag -a "$tag" -m "$tag"
	set -- "$branch" "$tag"
	[ -z "$keep" ] || set -- "$@" "$keep_at:refs/heads/$keep"
	git push --atomic origin "$@" ||
		die "the push failed; commit and tag are local: git push --atomic origin $*"

	echo "Pushed $tag. The Release workflow builds it into a draft release (gh run watch);"
	echo "check the draft, then approve the run's publish job, which publishes it."
	[ -z "$keep" ] || echo "Branch $keep keeps $from's line for its patches: git switch $keep"
}

publish() {
	need gh git jq shasum
	valid "$1" || die "$1 is not X.Y.Z"
	[ "$(draft "$1")" = true ] ||
		die "v$1 has no draft release: is the workflow's draft job done, and can gh's account write $repo (gh auth status)?"
	workdir
	mkdir "$tmp/draft"
	gh release download "v$1" --repo "$repo" --dir "$tmp/draft"
	(cd "$tmp/draft" && shasum -a 256 -c SHA256SUMS >/dev/null) || die "v$1's files do not match SHA256SUMS"
	# shasum checks only the files listed: a file left out goes unchecked.
	for f in "$tmp/draft"/*; do
		f=${f##*/}
		[ "$f" = SHA256SUMS ] || awk -v f="$f" '$2 == f { found = 1 } END { exit !found }' "$tmp/draft/SHA256SUMS" ||
			die "SHA256SUMS does not list $f"
	done
	for f in $(downloads "$1"); do
		[ -f "$tmp/draft/$f" ] || die "v$1 has no $f"
	done
	for platform in $platforms; do
		feed "$1" "$tmp/draft" "$platform"
	done
	# Installed apps update to the latest release and the channels hold it:
	# an older version's patch must not take them back.
	latest=$(gh release view --repo "$repo" --json tagName --jq .tagName 2>/dev/null || true)
	if [ -n "$latest" ] && ! newer "$1" "${latest#v}"; then
		gh release edit "v$1" --repo "$repo" --draft=false --latest=false >/dev/null
		echo "Published v$1, older than $latest, which stays the latest: installed apps and the channels stay on it."
		return
	fi
	gh release edit "v$1" --repo "$repo" --draft=false --latest >/dev/null
	echo "Published v$1. Should a channel fail now: scripts/release.sh channels $1"
	channels "$1"
}

# Each channel runs as a script of its own, so that its die and set -e
# stop only it.
channels() {
	valid "$1" || die "$1 is not X.Y.Z"
	failed=
	for channel in tap aur winget; do
		scripts/release.sh "$channel" "$1" || failed="$failed $channel"
	done
	[ -z "$failed" ] || die "failed:$failed; fix, then rerun each: scripts/release.sh <channel> $1"
}

# clone OWNER/REPO DIR [TOKEN] clones the GitHub repository to push to,
# with the token, else with gh's login.
clone() {
	if [ -n "${3-}" ]; then
		# A header, as actions/checkout sets it, keeps the token out of URLs.
		auth="AUTHORIZATION: basic $(printf 'x-access-token:%s' "$3" | base64 | tr -d '\n')"
		git -c http.extraHeader="$auth" clone --quiet --depth 1 "https://github.com/$1.git" "$2"
		git -C "$2" config http.extraHeader "$auth"
	else
		gh repo clone "$1" "$2" -- --quiet --depth 1
	fi
}

# published X.Y.Z fails unless the release is published: the channels
# point only to published files.
published() {
	valid "$1" || die "$1 is not X.Y.Z"
	[ "$(draft "$1")" = false ] || die "v$1 is not published"
}

tap() {
	need gh git shasum
	published "$1"
	workdir
	dmg=YT-Music-Player-$1-macos-universal.dmg
	fetch "$1" "$tmp/published" "$dmg"
	sha=$(sha256 "$tmp/published/$dmg")
	clone "$tap_repo" "$tmp/tap" "${TAP_TOKEN-}"
	file=$tmp/tap/Casks/$cask.rb
	if [ -f "$file" ]; then
		cur=$(sed -n 's/^  version "\(.*\)"$/\1/p' "$file")
		! newer "$cur" "$1" || die "the tap has $cur, newer than $1"
	fi
	mkdir -p "$tmp/tap/Casks"
	sed -e "s/@VERSION@/$1/g" -e "s/@SHA256@/$sha/g" "packaging/homebrew/$cask.rb" >"$file"
	! grep -n '@[A-Z0-9_]*@' "$file" || die "packaging/homebrew/$cask.rb has a placeholder left"
	# Cask rules apply to files in a Casks directory.
	if command -v brew >/dev/null; then
		brew style "$file" >/dev/null || die "brew style: fix packaging/homebrew/$cask.rb"
	else
		echo "release: no Homebrew, brew style skipped" >&2
	fi
	git -C "$tmp/tap" add Casks
	if git -C "$tmp/tap" diff --cached --quiet; then
		echo "The tap already has $cask $1."
		return
	fi
	git -C "$tmp/tap" commit --quiet -m "$cask $1"
	git -C "$tmp/tap" push --quiet origin HEAD
	echo "Updated $tap_repo: brew install --cask xlanstar/tap/$cask"
}

# srcinfo prints the .SRCINFO of the PKGBUILD in the current directory, as
# makepkg --printsrcinfo, which needs Arch Linux, does for a package with
# no package() overrides: its lists, in its order.
srcinfo() {
	bash -ec '
		. ./PKGBUILD
		sums="cksums md5sums sha1sums sha224sums sha256sums sha384sums sha512sums b2sums"
		attr() {
			local ref="$1[@]" v
			for v in "${!ref}"; do
				[ -z "$v" ] || printf "\t%s = %s\n" "$1" "$v"
			done
		}
		printf "pkgbase = %s\n" "$pkgname"
		for a in pkgdesc pkgver pkgrel epoch url install changelog arch groups license \
			checkdepends makedepends depends optdepends provides conflicts replaces \
			noextract options backup source validpgpkeys $sums; do
			attr "$a"
		done
		for arch in "${arch[@]}"; do
			for a in source provides conflicts depends replaces optdepends makedepends checkdepends $sums; do
				attr "${a}_$arch"
			done
		done
		printf "\npkgname = %s\n" "$pkgname"
	'
}

aur() {
	need gh git shasum bash ssh
	published "$1"
	workdir
	rpm=YT-Music-Player-$1-linux
	fetch "$1" "$tmp/published" "$rpm-amd64.rpm" "$rpm-arm64.rpm"
	gh api "repos/$repo/contents/LICENSE?ref=v$1" -H 'Accept: application/vnd.github.raw' >"$tmp/LICENSE"
	printf '%s\n' "$aur_host_key" >"$tmp/known_hosts"
	# git runs it with the shell: mktemp's paths have no spaces.
	GIT_SSH_COMMAND="ssh -o UserKnownHostsFile=$tmp/known_hosts"
	if [ -n "${AUR_SSH_KEY-}" ]; then
		printf '%s\n' "$AUR_SSH_KEY" >"$tmp/aur.key"
		chmod 600 "$tmp/aur.key"
		GIT_SSH_COMMAND="$GIT_SSH_COMMAND -i $tmp/aur.key -o IdentitiesOnly=yes"
	fi
	export GIT_SSH_COMMAND
	# A package the AUR has not clones empty, and the push creates it.
	git clone --quiet "ssh://aur@aur.archlinux.org/$aur_package.git" "$tmp/aur"
	if [ -f "$tmp/aur/.SRCINFO" ]; then
		cur=$(awk '$1 == "pkgver" { print $3 }' "$tmp/aur/.SRCINFO")
		! newer "$cur" "$1" || die "the AUR has $cur, newer than $1"
	fi
	sed -e "s/@VERSION@/$1/g" \
		-e "s/@SHA256_LICENSE@/$(sha256 "$tmp/LICENSE")/g" \
		-e "s/@SHA256_AMD64@/$(sha256 "$tmp/published/$rpm-amd64.rpm")/g" \
		-e "s/@SHA256_ARM64@/$(sha256 "$tmp/published/$rpm-arm64.rpm")/g" \
		packaging/aur/PKGBUILD >"$tmp/aur/PKGBUILD"
	! grep -n '@[A-Z0-9_]*@' "$tmp/aur/PKGBUILD" || die "packaging/aur/PKGBUILD has a placeholder left"
	(cd "$tmp/aur" && srcinfo >.SRCINFO)
	git -C "$tmp/aur" add PKGBUILD .SRCINFO
	if git -C "$tmp/aur" diff --cached --quiet; then
		echo "The AUR already has $aur_package $1."
		return
	fi
	git -C "$tmp/aur" commit --quiet -m "$aur_package $1"
	# The AUR takes only master.
	git -C "$tmp/aur" push --quiet origin HEAD:master
	echo "Updated the AUR: yay -S $aur_package"
}

winget() {
	need gh komac
	published "$1"
	workdir
	# Each version's manifests are in a directory of the package's.
	if ! versions=$(gh api "repos/microsoft/winget-pkgs/contents/manifests/x/xlanstar/YTMusicPlayer" \
		--jq '.[] | select(.type == "dir") | .name' 2>"$tmp/err"); then
		grep -q 'HTTP 404' "$tmp/err" || die "cannot list winget-pkgs' $winget_package: $(cat "$tmp/err")"
		# Until its first version is merged, which komac update needs.
		echo "winget-pkgs has no $winget_package yet: submit its first version by hand (docs/release.md#winget)." >&2
		return
	fi
	if printf '%s\n' "$versions" | grep -qx "$1"; then
		echo "winget-pkgs already has $winget_package $1."
		return
	fi
	url=https://github.com/$repo/releases/download/v$1/YT-Music-Player-$1-windows
	# In CI, komac skips a version with a pull request already; elsewhere it asks.
	set -- update "$winget_package" --version "$1" --urls "$url-amd64-setup.exe" "$url-arm64-setup.exe" --submit
	if [ -n "${WINGET_TOKEN-}" ]; then
		GITHUB_TOKEN=$WINGET_TOKEN komac "$@"
	else
		komac "$@"
	fi
}

packages() {
	need gh git shasum gpg gzip apt-ftparchive createrepo_c rpmsign
	published "$1"
	workdir
	key=packaging/linux/yt-music-player.asc
	[ -f "$key" ] || die "no $key, the package repository's public key (docs/release.md#the-package-repository)"
	name=YT-Music-Player-$1-linux
	fetch "$1" "$tmp/published" "$name-amd64.deb" "$name-arm64.deb" "$name-amd64.rpm" "$name-arm64.rpm"
	site=$tmp/packages
	clone "$packages_repo" "$site" "${PACKAGES_TOKEN-}"
	# What subscribing by hand downloads (README), beside apt/ and rpm/.
	setup="$key packaging/linux/yt-music-player.sources packaging/linux/yt-music-player.repo"
	if [ -f "$site/apt/Packages" ]; then
		cur=$(awk '$1 == "Version:" { print $2; exit }' "$site/apt/Packages")
		! newer "$cur" "$1" || die "the package repository has $cur, newer than $1"
		same=
		[ "$cur" != "$1" ] || same=true
		for f in $setup; do
			cmp -s "$f" "$site/${f##*/}" || same=
		done
		if [ -n "$same" ]; then
			echo "The package repository already has $1."
			return
		fi
	fi

	if [ -n "${PACKAGES_GPG_KEY-}" ]; then
		GNUPGHOME=$tmp/gnupg
		export GNUPGHOME
		mkdir -m 700 "$GNUPGHOME"
		printf '%s\n' "$PACKAGES_GPG_KEY" | gpg --batch --quiet --import
	fi
	# The key the packages trust, whose secret half must be here.
	fpr=$(gpg --show-keys --with-colons "$key" | awk -F: '$1 == "fpr" { print $10; exit }')
	sign() { gpg --batch --yes --quiet --local-user "$fpr!" "$@"; }

	# Only the latest version, in a commit of its own that replaces the
	# last: the repository stays a release's size, and older versions are
	# on GitHub Releases.
	git -C "$site" checkout --quiet --orphan latest
	find "$site" -mindepth 1 -maxdepth 1 ! -name .git -exec rm -rf {} +
	mkdir "$site/apt" "$site/rpm"
	cp "$tmp/published/$name"-*.deb "$site/apt/"
	cp "$tmp/published/$name"-*.rpm "$site/rpm/"
	for f in $setup; do
		cp "$f" "$site/"
	done
	: >"$site/.nojekyll"
	printf '%s\n' "The package repository of [YT Music Player](https://github.com/$repo#install), written by its \`scripts/release.sh packages\`." >"$site/README.md"

	(
		cd "$site/apt"
		apt-ftparchive packages . >Packages
		gzip -9nk Packages
		apt-ftparchive release . >"$tmp/Release"
	)
	mv "$tmp/Release" "$site/apt/Release"
	sign --clearsign -o "$site/apt/InRelease" "$site/apt/Release"
	sign --armor --detach-sign -o "$site/apt/Release.gpg" "$site/apt/Release"

	# Some rpm builds look for gpg2.
	rpmsign --addsign --define "__gpg $(command -v gpg)" --define "_gpg_name $fpr" "$site/rpm"/*.rpm >/dev/null
	createrepo_c --quiet --no-database "$site/rpm"
	sign --armor --detach-sign "$site/rpm/repodata/repomd.xml"

	git -C "$site" add -A
	git -C "$site" commit --quiet -m "yt-music-player $1"
	git -C "$site" push --quiet --force origin HEAD:main
	echo "Updated $packages_repo: apt and dnf update to $1."
}

case ${1-} in
patch | minor | major)
	[ $# -eq 1 ] || usage
	release "$1"
	;;
check | notes | publish | channels | tap | aur | winget | packages)
	[ $# -eq 2 ] || usage
	"$1" "$2"
	;;
*) usage ;;
esac
