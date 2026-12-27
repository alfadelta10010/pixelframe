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

# No screen is ever attached. Undo for all config.txt changes: restore config.txt.bak
boot=/boot/firmware/config.txt
[ -e $boot.bak ] || cp $boot $boot.bak
sed -i -e "s/^dtoverlay=vc4-kms-v3d/#&/" -e "s/^display_auto_detect=1/display_auto_detect=0/" $boot

sed -i "s/^camera_auto_detect=1/camera_auto_detect=0/" $boot
printf "blacklist bcm2835_codec\nblacklist bcm2835_v4l2\nblacklist bcm2835_isp\n" > /etc/modprobe.d/pixelframe-no-camera.conf

grep -q "^dtoverlay=disable-bt" $boot || printf "\n[all]\ndtoverlay=disable-bt\n" >> $boot

systemctl disable getty@tty1.service keyboard-setup.service console-setup.service

systemctl disable udisks2.service

# The Zero has no such chip.
systemctl disable rpi-eeprom-update.service

systemctl disable e2scrub_reap.service e2scrub_all.timer

# Only provides pixelframe.local; Tailscale gives the name pixelframe everywhere.
systemctl disable --now avahi-daemon.service avahi-daemon.socket
