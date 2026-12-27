# Spotify Matrix

Shows the album art playing on Spotify as a spinning record on a 64x64 RGB LED panel, on a Raspberry Pi Zero W with
the Adafruit RGB Matrix Bonnet. The record stops at its current angle when playback is paused.

| Folder / file | What it is |
|---|---|
| `app/` | The program for the Pi, in Go (one static ARMv6 binary) |
| `3dprint/` | The stand: models, generator and checks |
| `PIXELFRAME.md` | The Pi itself: access, network, OS, hardware |

## Build and install

```bash
cd app
go test ./...
./build.sh             # first run downloads the pinned compiler and matrix library into app/.tools
./deploy.sh            # copies to spotify@pixelframe (over Tailscale) and installs; asks for the sudo password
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

`deploy/tune.sh` turns off system jobs that slow the Pi down; run it once as root and reboot.

Logs: `journalctl -u pixelframe`. All settings: `pixelframe -h`.
