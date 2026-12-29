# Pixelframe

A 64x64 LED panel that shows what is playing on Spotify as a spinning record, with the album art as its face. Pause the music and the record stops where it is.

It is built to be plugged in and left alone, even in someone else's home:

- **Smooth:** a steady 65 frames per second on a Raspberry Pi Zero W, using about 25 MB of memory.
- **Starts by itself** at power-on, and recovers from Wi-Fi and Spotify outages.
- **Wi-Fi with a login page:** the panel shows a QR code, you log in on your phone, and it can log in again by itself.
- **Dims at night**, on a schedule you choose.
- **Has its own stand**, 3D-printed, that packs flat for shipping.

| Folder / file | What it is |
|---|---|
| `app/` | The program for the Pi, in Go |
| `3dprint/` | The [3D-printed stand](3dprint/README.md) |

## Parts

- Raspberry Pi Zero W with a 40-pin header, and a microSD card
- [Adafruit RGB Matrix Bonnet](https://learn.adafruit.com/adafruit-rgb-matrix-bonnet-for-raspberry-pi)
- 64x64 HUB75 panel with an E address line (built with a Waveshare P2)
- 5 V supply with a 5.5 x 2.1 mm plug, centre positive (built with a 6 A one)
- Optional: the [stand](3dprint/README.md)

The program is written for one 64x64 panel; other sizes need code changes.

## Wiring

With the power off:

1. On the bonnet, solder the E jumper to the side the panel needs (`8` for the Waveshare P2), and a wire from GPIO4 to GPIO18.
2. Put the bonnet on the Pi.
3. Run the ribbon cable from the bonnet to the panel's input connector.
4. Connect the panel's power cable to the bonnet's `5V Out` terminals: red to +, black to -.
5. Plug the 5 V supply into the bonnet's jack. It powers the Pi too.

The GPIO4-GPIO18 wire lets the Pi's hardware time each line. Without it, lines flash at random; to run that way, add `-mapping adafruit-hat` before `run` in `app/deploy/pixelframe.service`.

## Set up Spotify

1. Create an app in the [Spotify developer dashboard](https://developer.spotify.com/dashboard).
2. Add this redirect URI exactly: `http://127.0.0.1:8888/callback`
3. Under User Management, add the Spotify account whose music the panel will show.
4. Note the client ID and client secret. Keep the secret private.

## Install

The Pi needs Raspberry Pi OS Lite with SSH, NetworkManager, and a user called `spotify` with sudo.

On an x86-64 Linux computer with Go:

```bash
cd app
go test ./...
./build.sh                                 # the first run downloads a compiler and the matrix library into app/.tools
./deploy.sh spotify@<address of the Pi>    # copies and installs; asks for the sudo password
```

Then on the Pi, once:

```bash
nano /var/lib/pixelframe/config.env        # Spotify client ID and secret, brightness, time zone
pixelframe auth                            # prints a login link that works in a browser on any device
sudo systemctl enable --now pixelframe
```

After approving the login on another device, the browser ends on a page that does not load. That is expected: copy its full address and paste it into `pixelframe auth` straight away.

### Optional

- **Wi-Fi with a login page:** `sudo systemctl enable --now pixelframe-portal`. When the Wi-Fi wants a login, the panel shows a QR code; scan it to join the Pi's own network.
  - If the page is a plain name and password form, such as FortiGate's, the phone shows the Pi's own form. The Pi then logs in, and if you leave **Save** ticked, it logs in again by itself whenever the Wi-Fi throws it out. The login is stored unencrypted in `/var/lib/pixelframe-portal/login.json`, readable by root only, and is only sent to the same page address on a Wi-Fi with the same name. Delete the file to forget it.
  - For any other page, log in on the phone as usual. Its traffic goes out through the Pi, so that logs in the Pi. If the page does not open, visit any `http://` address.
- **Faster Pi:** `app/deploy/tune.sh`, for a Pi used only for this. **It turns off HDMI, the camera, Bluetooth, the local login screen, USB disk mounting and automatic package updates.** Check that SSH works and read the script before running it as root, then reboot and install updates by hand from then on. It says how to undo most changes, and keeps the original boot files as `.bak`.

## On the panel

| Picture | Meaning |
|---|---|
| Spinning record | Playing |
| Still record | Paused, or stopped in the last five minutes |
| Grey ring | Nothing playing |
| Blue ring | No contact with Spotify for 90 seconds |
| Amber ring | Spotify login needed: run `pixelframe auth` |
| QR code | The Wi-Fi has a login page: scan to log in |

## Settings

In `/var/lib/pixelframe/config.env`. After a change: `sudo systemctl restart pixelframe`.

| Setting | Default | Meaning |
|---|---|---|
| `BRIGHTNESS` | `40` | Percent by day. Brighter draws more current: check that the plug and wires stay cool |
| `NIGHT_BRIGHTNESS` | `15` | Percent at night |
| `NIGHT` | `22:00-08:00` | When night is |
| `TIMEZONE` | `Europe/Paris` | Time zone name |

`pixelframe -h` lists the other options, such as the record's speed.

## If something is wrong

- **Logs:** `journalctl -u pixelframe`
- **Wrong colours or missing lines:** `sudo systemctl stop pixelframe`, then `sudo pixelframe pattern` shows red, green, blue and grey areas in a white border. `sudo pixelframe demo` spins a sample record without Spotify.
- **Brightness wavers:** the refresh rate is held at 65 Hz because the Pi Zero cannot keep a steady rate near its limit. Do not raise it.

## Credits and licences

- **Idea:** inspired by [spotify-matrix](https://github.com/tnarla/spotify-matrix) by tnarla, a Python script that spins the album art. This is a separate program, written from scratch in Go.
- **Stand:** based on [Tischständer für Waveshare RGB-Matrix-P2-64x64](https://www.printables.com/model/1554595-tischstander-fur-waveshare-rgb-matrix-p2-64x64/) by **Joerg B.**, CC BY-NC. Everything in `3dprint/` is for non-commercial use only; see its [licence and list of changes](3dprint/README.md).
- **LED panel driver:** [rpi-rgb-led-matrix](https://github.com/hzeller/rpi-rgb-led-matrix) by Henner Zeller, GPL. `build.sh` downloads it.

Everything outside `3dprint/` is Copyright (C) 2026 Abhiram Dasika and free software: you can redistribute it and/or modify it under the terms of the [GNU General Public License](LICENSE), version 2 or (at your option) any later version. It comes without any warranty.
