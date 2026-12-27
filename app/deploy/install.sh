#!/bin/sh
# Runs on the Pi as root, from the folder deploy.sh copied over.
set -eu
cd "$(dirname "$0")"
install -d -o spotify -g spotify -m 0700 /var/lib/pixelframe
if [ ! -e /var/lib/pixelframe/config.env ]; then
	install -o spotify -g spotify -m 0600 config.env.example /var/lib/pixelframe/config.env
	echo "Fill in /var/lib/pixelframe/config.env with the Spotify client ID and secret."
fi
# Rename over the old binary, so this also works while the service is running.
install -m 0755 pixelframe /usr/local/bin/pixelframe.new
mv /usr/local/bin/pixelframe.new /usr/local/bin/pixelframe
install -m 0644 pixelframe.service pixelframe-portal.service /etc/systemd/system/
systemctl daemon-reload
# Leaves enabling and starting to you, until a login exists.
for s in pixelframe pixelframe-portal; do
	if systemctl is-active -q $s; then systemctl restart $s; fi
done
echo "installed"
