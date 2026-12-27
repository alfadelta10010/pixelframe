#!/usr/bin/env bash
# Copies the built binary to the Pi and installs it: ./deploy.sh [user@host]
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")"
host=${1:-spotify@pixelframe.local}
[ -f dist/pixelframe ] || { echo "run ./build.sh first" >&2; exit 1; }
tar -cf - -C dist pixelframe -C ../deploy pixelframe.service pixelframe-portal.service watchdog.conf install.sh config.env.example |
	ssh "$host" 'mkdir -p ~/pixelframe-install && tar -xf - -C ~/pixelframe-install'
ssh -t "$host" 'sudo sh ~/pixelframe-install/install.sh'
