#!/usr/bin/env bash
# Builds a static ARMv6 binary (Pi Zero W) on an x86-64 Linux laptop: app/dist/pixelframe
# First run downloads Zig and the matrix library (both pinned) into app/.tools.
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")"

ZIG=zig-x86_64-linux-0.17.1
ZIG_SHA=3581863e3cbcfd0fce0efc682ce7e9e93da96668a977791d356a26d2a7e9b17a
LIB_COMMIT=fed7fad18e333d4914f9e68d7e1fe88cf55397da
TARGET="-target arm-linux-musleabihf -mcpu=arm1176jzf_s"
T=$PWD/.tools

fetch() {
	mkdir -p "$T"
	if [ ! -x "$T/$ZIG/zig" ]; then
		curl -fL -sS -C - --retry 5 --retry-all-errors -o "$T/zig.tar.xz" "https://ziglang.org/download/0.17.1/$ZIG.tar.xz"
		echo "$ZIG_SHA  $T/zig.tar.xz" | sha256sum -c - || { rm -f "$T/zig.tar.xz"; exit 1; }
		tar -C "$T" -xf "$T/zig.tar.xz"
		rm "$T/zig.tar.xz"
	fi
	if [ ! -d "$T/matrix" ]; then
		rm -rf "$T/matrix.tmp"
		git init -q "$T/matrix.tmp"
		git -C "$T/matrix.tmp" fetch -q --depth 1 https://github.com/hzeller/rpi-rgb-led-matrix.git "$LIB_COMMIT"
		git -C "$T/matrix.tmp" checkout -q FETCH_HEAD
		mv "$T/matrix.tmp" "$T/matrix"
	fi
}

lib() {
	[ -f "$T/lib/librgbmatrix.a" ] && return
	rm -rf "$T/lib"; mkdir -p "$T/lib/obj"
	local flags="$TARGET -O3 -I$T/matrix/include -I$T/matrix/lib $(find "$T/matrix/lib/rp1/rp1_pio_vendor" -type d -name include -printf "-I%p ")"
	(cd "$T/matrix/lib" && ls *.cc *.c rp1/*.cc rp1/*.c) | xargs -P4 -I{} sh -ec '
		out="$2/lib/obj/$(echo "$1" | tr / _).o"
		case $1 in
		*.cc) "$3" c++ $4 -std=c++17 -fno-exceptions -Wno-format -c "$2/matrix/lib/$1" -o "$out" ;;
		*)    "$3" cc $4 -c "$2/matrix/lib/$1" -o "$out" ;;
		esac' _ {} "$T" "$T/$ZIG/zig" "$flags"
	"$T/$ZIG/zig" ar rcs "$T/lib/librgbmatrix.a" "$T"/lib/obj/*.o
}

fetch
[ "${1:-}" = fetch ] && exit
lib
mkdir -p dist
CGO_ENABLED=1 GOOS=linux GOARCH=arm GOARM=6 \
	CC="$T/$ZIG/zig cc $TARGET" CXX="$T/$ZIG/zig c++ $TARGET" \
	CGO_CFLAGS="-O2 -I$T/matrix/include" CGO_LDFLAGS="-L$T/lib -lrgbmatrix -lc++ -lm" \
	go build -trimpath -tags matrix,netgo,osusergo -ldflags '-s -w -linkmode external -extldflags "-static"' -o dist/pixelframe .
ls -l dist/pixelframe
