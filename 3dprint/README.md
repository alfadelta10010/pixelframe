# Stand

A desk stand for the Waveshare P2 64x64 panel, with room for a Raspberry Pi Zero W, the Adafruit RGB Matrix Bonnet and a power jack.

## Credit and licence

Based on [Tischständer für Waveshare RGB-Matrix-P2-64x64](https://www.printables.com/model/1554595-tischstander-fur-waveshare-rgb-matrix-p2-64x64/) by **Joerg B.** on Printables, licensed under [Creative Commons Attribution-NonCommercial 4.0 (CC BY-NC)](https://creativecommons.org/licenses/by-nc/4.0/).

Everything in this folder, including the changed models, is shared under the same licence, in full in [LICENSE](LICENSE): credit Joerg B., say what you changed, and do not use it commercially.

`rahmenwaveshare64x64-original.stl` (frame and legs) and `deckelwaveshare64x64.stl` (cover) are the original models. The other models are changed versions or test pieces. Changes in `v2/`:

- The legs are separate parts, joined to the frame with glued dowel pins, so the stand packs flat.
- The panel is turned by 90 degrees and all six of its brass inserts are used. The cover screws through the frame into the panel.
- The cover is 3 mm higher, to clear the Pi and its ribbon cable.
- The cover has a mount for a round 5.5 x 2.1 mm power jack (MX 1741; the generator also supports a DC-022).
- Both halves are symmetric, and unused holes, bosses and the old cable slot are gone.

## Print

The v2 fits come from caliper measurements and computer checks; **v2 has not been test printed yet**. The files are already the right way up.

| File in `v2/` | Copies | Supports |
|---|---|---|
| `frame_v2.stl` | 1 | yes, touching the build plate |
| `cover_v2.stl` | 1 | none |
| `leg_v2_print_x2.stl` | 2 | none |
| `dowel_pins_x6_flat.stl` | 1 (four pins used, two spare) | none |

`v2/test_prints/` has small pieces to try the fits first. Do not print `v2/check_only_not_for_print/`.

## Assemble

You also need 2 M3x10 flat-head screws, 4 M3x25 pan-head screws and epoxy.

1. Lay the panel in the frame and fix it with the two M3x10 screws.
2. Screw the power jack into the cover from the inside, against its nut in the back face.
3. Place the Pi and wire everything, then fix the cover with the four M3x25 screws.
4. Glue two pins into each leg. Once dry, glue the pins into the frame, keeping glue off the cover so it can still be opened.

## Change the design

```bash
python3 -m venv .venv
.venv/bin/pip install trimesh manifold3d shapely numpy scipy networkx rtree
.venv/bin/python make_v2.py         # measurements are at the top of the file
.venv/bin/python tools/verify.py    # overlaps, gaps, screw paths and assembly
```
