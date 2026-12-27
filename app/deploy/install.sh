#!/bin/sh
# Runs on the Pi as root, from the folder deploy.sh copied over.
set -eu
cd "$(dirname "$0")"
install -d -o spotify -g spotify -m 0700 /var/lib/pixelframe
if [ ! -e /var/lib/pixelframe/config.env ]; then
	install -o spotify -g spotify -m 0600 config.env.example /var/lib/pixelframe/config.env
	echo "Fill in /var/lib/pixelframe/config.env with the Spotify client ID and secret."
fi
# Stop first: the panel takes so much of the single core that systemd's reload could outlast the
# hardware watchdog, which then reboots the Pi.
running=
for s in pixelframe pixelframe-portal; do
	if systemctl is-active -q $s; then running="$running $s"; fi
done
if [ -n "$running" ]; then systemctl stop $running; fi
install -m 0755 pixelframe /usr/local/bin/pixelframe.new
mv /usr/local/bin/pixelframe.new /usr/local/bin/pixelframe
install -m 0644 pixelframe.service pixelframe-portal.service /etc/systemd/system/
install -D -m 0644 watchdog.conf /etc/systemd/system.conf.d/90-pixelframe-watchdog.conf
systemctl daemon-reexec # also reloads the units
# Leaves enabling and starting to you, until a login exists.
if [ -n "$running" ]; then systemctl start $running; fi
echo "installed"
