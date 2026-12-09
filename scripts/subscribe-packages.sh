#!/bin/sh
# Adds the package repository's source to Debian and RPM packages, in
# place, so that installing one subscribes to its updates and removing it
# unsubscribes (docs/release.md#the-package-repository). mygo.json can
# add neither files outside /opt nor scripts, so this repacks them, as
# plain files: no maintainer scripts. Linux only: dpkg-deb, rpmbuild,
# rpm2cpio.
#
#   scripts/subscribe-packages.sh <file.deb|file.rpm>…
set -eu

cd "$(dirname "$0")/.."

die() {
	echo "subscribe-packages: $*" >&2
	exit 1
}

[ $# -gt 0 ] || die "usage: scripts/subscribe-packages.sh <file.deb|file.rpm>…"
key=packaging/linux/yt-music-player.asc
[ -f "$key" ] || die "no $key, the package repository's public key (docs/release.md#the-package-repository)"
for tool in dpkg-deb md5sum rpm rpmbuild rpm2cpio cpio; do
	command -v "$tool" >/dev/null || die "needs $tool"
done

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# subscribe_deb FILE: the source and the key it names, as files dpkg removes with
# the package; files in /etc outside DEBIAN/conffiles are not kept.
subscribe_deb() {
	root=$tmp/deb
	rm -rf "$root"
	dpkg-deb -R "$1" "$root"
	install -Dm644 packaging/linux/yt-music-player.sources "$root/etc/apt/sources.list.d/yt-music-player.sources"
	install -Dm644 "$key" "$root/usr/share/keyrings/yt-music-player.asc"
	(cd "$root" && md5sum etc/apt/sources.list.d/yt-music-player.sources usr/share/keyrings/yt-music-player.asc) >>"$root/DEBIAN/md5sums"
	dpkg-deb --root-owner-group -Zxz -b "$root" "$1" >/dev/null
}

# subscribe_rpm FILE: the .repo and the key it names, so that dnf trusts
# the packaged key, not the site's; rpmbuild repacks MyGo's files,
# dependencies and fields with them.
subscribe_rpm() {
	top=$tmp/rpm
	rm -rf "$top"
	mkdir -p "$top"
	q() { rpm -qp --qf "$1" "$pkg"; }
	pkg=$(realpath "$1")
	arch=$(q '%{ARCH}')
	{
		printf 'Name: %s\nVersion: %s\nRelease: %s\nSummary: %s\nLicense: %s\nPackager: %s\n' \
			"$(q '%{NAME}')" "$(q '%{VERSION}')" "$(q '%{RELEASE}')" "$(q '%{SUMMARY}')" "$(q '%{LICENSE}')" "$(q '%{PACKAGER}')"
		echo 'AutoReqProv: no'
		rpm -qp --requires "$pkg" | grep -v '^rpmlib(' | sed 's/^/Requires: /'
		printf '\n%%description\n%s\n' "$(q '%{DESCRIPTION}')"
		printf '\n%%install\ncd %%{buildroot}\nrpm2cpio %s | cpio -idm --quiet\n' "$pkg"
		echo 'install -Dm644 %{_sourcedir}/yt-music-player.repo etc/yum.repos.d/yt-music-player.repo'
		echo 'install -Dm644 %{_sourcedir}/yt-music-player.asc etc/pki/rpm-gpg/RPM-GPG-KEY-yt-music-player'
		printf '\n%%files\n'
		q '[%{FILEMODES:perms} %{FILENAMES}\n]' | while read -r mode path; do
			case $mode in
			d*) printf '%%dir "%s"\n' "$path" ;;
			*) printf '"%s"\n' "$path" ;;
			esac
		done
		echo /etc/yum.repos.d/yt-music-player.repo
		echo /etc/pki/rpm-gpg/RPM-GPG-KEY-yt-music-player
	} >"$top/package.spec"
	# The executables as built, as the Debian package has them: no
	# stripping, debug packages or build-id links.
	rpmbuild -bb --quiet --target "$arch" \
		--define "_topdir $top" \
		--define "_sourcedir $PWD/packaging/linux" \
		--define '__spec_install_post %{nil}' \
		--define 'debug_package %{nil}' \
		--define '_build_id_links none' \
		--define '_binary_payload w9.gzdio' \
		"$top/package.spec"
	mv "$top/RPMS/$arch/$(basename "$pkg")" "$1"
}

for f; do
	case $f in
	*.deb) subscribe_deb "$f" ;;
	*.rpm) subscribe_rpm "$f" ;;
	*) die "$f is neither a .deb nor a .rpm" ;;
	esac
done
