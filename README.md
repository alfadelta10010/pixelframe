# Spotify Matrix

Shows the album art playing on Spotify as a spinning record on a 64x64 RGB LED panel, on a Raspberry Pi Zero W with
the Adafruit RGB Matrix Bonnet. The record stops at its current angle when playback is paused.

| Folder / file | What it is |
|---|---|
| `app/` | The program for the Pi, in Go (one static ARMv6 binary) |
| `3dprint/` | The stand: models, generator and checks |

## Parts and wiring

- Raspberry Pi Zero W with a 40-pin header, and a microSD card
- [Adafruit RGB Matrix Bonnet](https://learn.adafruit.com/adafruit-rgb-matrix-bonnet-for-raspberry-pi)
- 64x64 HUB75 panel with an E address line (built with a Waveshare P2)
- 5 V supply with a 5.5 x 2.1 mm plug, centre positive (built with a 6 A one)

With the power off:

1. On the bonnet, solder the E jumper to the side the panel needs (`8` for the Waveshare P2), and a wire from GPIO4 to GPIO18.
2. Put the bonnet on the Pi.
3. Run the ribbon cable from the bonnet to the panel's input connector.
4. Connect the panel's power cable to the bonnet's `5V Out` terminals: red to +, black to -.
5. Plug the 5 V supply into the bonnet's jack. It powers the Pi too.

## Build and install

The Pi needs Raspberry Pi OS Lite with NetworkManager, SSH, and a user called `spotify` with sudo. Building needs an x86-64 Linux computer with Go. Create your own app in the [Spotify developer dashboard](https://developer.spotify.com/dashboard) for the client ID and secret, and add the account that will log in under its User Management.

```bash
cd app
go test ./...
./build.sh             # first run downloads the pinned compiler and matrix library into app/.tools
./deploy.sh spotify@<address of the Pi>   # copies and installs; asks for the sudo password
```

Then on the Pi, once:

```bash
nano /var/lib/pixelframe/config.env                    # Spotify client ID and secret
pixelframe auth                                        # log in; works from a browser on any machine
sudo systemctl enable --now pixelframe
```

The Spotify app (developer dashboard) must list this redirect URI exactly: `http://127.0.0.1:8888/callback`

## On the panel

| Picture | Meaning |
|---|---|
| Spinning / still record | Playing / paused |
| Grey ring | Nothing playing |
| Blue ring | No contact with Spotify for 90 seconds |
| Amber ring | Spotify login needed: run `pixelframe auth` |
| QR code | The Wi-Fi has a login page: scan to join the network `pixelframe`, then log in on the phone |

Brightness follows the time of day: `BRIGHTNESS` by day, `NIGHT_BRIGHTNESS` during `NIGHT` in `TIMEZONE`, all set in `/var/lib/pixelframe/config.env`. After a change: `sudo systemctl restart pixelframe`.

`sudo pixelframe pattern` shows a wiring test: red, green / blue, grey, white border. `sudo pixelframe demo` spins a sample record without Spotify. Stop the service first.

The bonnet has GPIO4 and GPIO18 joined by a soldered wire, so the Pi's hardware times each line; without it, lines flash at random. Refresh is held at 65 Hz because the Pi cannot keep a steady rate near its limit, which shows as brightness dips. On a bonnet without the wire, pass `-mapping adafruit-hat`.

For Wi-Fi with a login page, also run `sudo systemctl enable --now pixelframe-portal`. The phone's traffic goes out through the Pi, so logging in on the phone logs in the Pi. If the page does not pop up, open any `http://` address.

`app/deploy/tune.sh` is optional and speeds up a Pi used only for this. **It turns off HDMI, the camera, Bluetooth, the local login screen, USB disk mounting and automatic package updates**, so check that SSH works first and install updates by hand. Read it before running it as root, then reboot. It says how to undo most changes, and keeps the original boot files as `.bak`.

Logs: `journalctl -u pixelframe`. All settings: `pixelframe -h`.
