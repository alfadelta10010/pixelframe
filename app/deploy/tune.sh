#!/bin/sh
# Optional, on the Pi as root: frees the Zero's single core for the panel. Takes effect after a reboot.
set -eu

# cloud-init only matters on the first boot. Undo: rm /etc/cloud/cloud-init.disabled
touch /etc/cloud/cloud-init.disabled

# Power saving makes the Wi-Fi slow to answer.
printf "[connection]\nwifi.powersave=2\n" > /etc/NetworkManager/conf.d/90-pixelframe-powersave.conf

# Unused here. Undo: systemctl enable bluetooth
systemctl disable bluetooth.service

# pixelframe retries until it is online. Undo: systemctl enable NetworkManager-wait-online
systemctl disable NetworkManager-wait-online.service

# These load the core at random times; run apt update by hand. Undo: systemctl enable <name>
systemctl disable apt-daily.timer apt-daily-upgrade.timer man-db.timer

# Raspberry Pi firmware turns these off, and MemoryMax in the service then does nothing.
if ! grep -q cgroup_enable=memory /boot/firmware/cmdline.txt; then
	cp /boot/firmware/cmdline.txt /boot/firmware/cmdline.txt.bak
	sed -i "1s/\$/ cgroup_enable=memory/" /boot/firmware/cmdline.txt
fi
