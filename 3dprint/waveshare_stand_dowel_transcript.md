# Transcript: Waveshare 64x64 display stand — split + dowel joint

Export of a claude.ai chat for use as context in Claude Code.
Original attachments (not embedded here — copy them into the working folder):
`rahmenwaveshare64x64.stl`, `testing leg.stl`, a Tinkercad side-view screenshot, `pegs.gcode`, `fit_coupon_4.0-4.5.gcode`.

---

## Turn 1 — User

> [Image: Tinkercad side view of the stand — flat display frame with an angled leg rising from one end; a black horizontal line drawn across at the top face of the frame.]
> [Attached: rahmenwaveshare64x64.stl, testing leg.stl]

I have a complex STL design. the black line is the axis at which I want to split the design into two for easy transport. after transport, I want to be able to stick the upper part (the legs) against the bottom part (the display holder). I managed to split it in half in tinkercad. I now want to put two aligned holes in both the upper and bottom halves, on both sides (the legs are two individual legs when cut on the axis). I want to have some easy method to have both the top and bottom halves connect, and I thought of having two holes in both upper and lower parts of the common rectangle (you can check testing leg.stl as a smaller reference of the joint) which can be joined using a long cylinder serving as a dowel and connect the leg to the display body. how do i do this in an aligned manner without making mistakes and needing multiple test prints like the one i have uploaded?

## Turn 1 — Assistant (work done)

Analysis of `rahmenwaveshare64x64.stl` (trimesh):
- Single watertight body. Bounds x ±69.97, y ±79.49, z 0–122.29 mm.
- Frame occupies z 0–23; frame top face is exactly **z = 23.0** (= the black line).
- Legs: two 10 mm wide bars at x 56–66 and x −66…−56, rising from a foot arc centred near y≈60, z≈23. Leg footprint on the cut plane: right y 37.0–79.5, left y 33.5–79.5 (model is slightly asymmetric).
- Solid depth probes at x ≈ ±61 from z = 23:
  - below (frame): ~11.8 mm for y 40–52, ~20–22.8 mm for y 55–70
  - above (leg): ≥16 mm for y ≥ 40, very deep for y 49–64
- Existing frame screw holes at (±52, 50.5) and (±60, −69.5), Ø4.3 — avoided.
- `testing leg.stl` had a ~4 mm pocket in the frame half and a ~7 mm pocket in the leg half (mismatch).

Approach: **drill first, cut second** — subtract hole cylinders from the intact model so each hole spans the joint plane, then split at z = 23. Implemented with manifold3d booleans (cut upper at z = 23.02 to avoid a coplanar sliver joining the two legs).

Generated script `make_split_dowels.py`:

```python
import trimesh, numpy as np, manifold3d as mf
src = trimesh.load('/mnt/user-data/uploads/rahmenwaveshare64x64.stl')
def to_mf(t): return mf.Manifold(mf.Mesh(vert_properties=np.asarray(t.vertices,np.float32), tri_verts=np.asarray(t.faces,np.uint32)))
def to_tm(M):
    g=M.to_mesh(); return trimesh.Trimesh(g.vert_properties[:,:3], g.tri_verts)

Z_CUT = 23.0          # top face of frame = black line
D_FRAME = 4.1         # snug: pin is glued/pressed into frame
D_LEG   = 4.4         # slip fit: legs slide on/off
DEPTH_FRAME = 10.0
DEPTH_LEG   = 10.0
CH = 0.6              # chamfer at hole mouth
HOLES = [(sx*61.0, y) for sx in (1,-1) for y in (50.0, 66.0)]

def hole(x,y,d,depth,up):
    seg=64
    body = mf.Manifold.cylinder(depth, d/2, d/2, seg)
    cham = mf.Manifold.cylinder(CH, d/2+CH, d/2, seg)   # cone at mouth
    h = body + cham
    if not up: h = h.mirror([0,0,1])
    return h.translate([x,y,Z_CUT + (-0.01 if up else 0.01)])

M = to_mf(src)
for x,y in HOLES:
    M = M - hole(x,y,D_FRAME,DEPTH_FRAME,False) - hole(x,y,D_LEG,DEPTH_LEG,True)

big=500
lower = M ^ mf.Manifold.cube([big,big,Z_CUT],False).translate([-big/2,-big/2,0])
upper = M ^ mf.Manifold.cube([big,big,200],False).translate([-big/2,-big/2,Z_CUT+0.02])

frame = to_tm(lower); frame.export('out/frame_with_holes.stl')
legs = to_tm(upper).split(only_watertight=False)
for leg in legs:
    side = 'right' if leg.centroid[0]>0 else 'left'
    leg.apply_translation([0,0,-leg.bounds[0,2]])   # cut face on the bed
    leg.export(f'out/leg_{side}.stl')
    print(side, leg.bounds.round(2), leg.is_watertight, round(leg.volume,1))
print('frame', frame.bounds.round(2), frame.is_watertight, round(frame.volume,1))

# pin: 4.0 mm, 19 mm long (1 mm total end clearance), chamfered ends
L=19.0; c=0.5; r=2.0
pin = mf.Manifold.cylinder(c, r-c, r, 64) + mf.Manifold.cylinder(L-2*c, r, r, 64).translate([0,0,c]) \
    + mf.Manifold.cylinder(c, r, r-c, 64).translate([0,0,L-c])
pins = pin
for i in range(1,5): pins = pins + pin.translate([8*i,0,0])   # 4 + 1 spare
to_tm(pins).export('out/pins_4x19_x5.stl')

# tolerance coupon: one plate, holes 4.0..4.5 to check fit before the big print
plate = mf.Manifold.cube([44,10,8],False)
for i,d in enumerate([4.0,4.1,4.2,4.3,4.4,4.5]):
    plate = plate - mf.Manifold.cylinder(10,d/2,d/2,64).translate([4+7.2*i,5,-1])
to_tm(plate).export('out/fit_coupon_4.0-4.5.stl')
```

Dependencies: `pip install trimesh manifold3d shapely scipy networkx rtree`

Verification results:
- `leg_left.stl`: x −66…−56, watertight, vol 26503 mm³
- `leg_right.stl`: x 56…66, watertight, vol 26214 mm³
- `frame_with_holes.stl`: watertight, single body, vol 53638 mm³ (original 107527)
- Hole centres in frame top and leg cut faces both at (±60.98…61.0, 50.0) and (±61, 66.0) — aligned.

## Turn 1 — Assistant (reply)

I did the split and the holes for you, working from your original unsplit STL.

**How alignment is guaranteed:** drill first, cut second. I subtracted the dowel holes from the *intact* model, so each hole runs straight through the joint plane. Then I split at z = 23 mm, which is the frame's top face (your black line). Both halves get their half of the same hole, so they can't be misaligned. Your test piece had a 4 mm pocket in the frame and a ~7 mm one in the leg, which is the kind of mismatch you get when you place the holes on each half separately.

**Joint geometry (per leg, both sides identical)**

| Item | Value |
|---|---|
| Hole centres | x = ±61 (centre of the 10 mm leg), y = 50 and y = 66 → 16 mm apart |
| Frame holes | Ø4.1, 10 mm deep (snug, so the pin stays in the frame) |
| Leg holes | Ø4.4, 10 mm deep (slip fit, so legs slide on and off for transport) |
| Mouth chamfer | 0.6 mm on all holes (cancels elephant foot on the leg's bed face) |
| Pin | Ø4.0 × 19 mm, chamfered ends (1 mm total end clearance) |
| Min. material | Frame floor under the y=50 hole is ~1.8 mm; leg side walls are ~2.8 mm |

I checked these positions against the model's solid regions. They avoid the existing screw holes at (±52, 50.5), and the y=50 hole stays inside the shallower part of the frame, which is only 11.8 mm deep there.

**Files**
- `frame_with_holes.stl`: print as before.
- `leg_left.stl` / `leg_right.stl`: already placed with the cut face on the bed. That's the best orientation for a flat, accurate mating face.
- `pins_4x19_x5.stl`: 4 pins plus a spare.
- `fit_coupon_4.0-4.5.stl`: a 44×10×8 mm plate with holes from 4.0 to 4.5. It takes about 10 minutes to print. Push a pin through it to confirm your printer's snug and slip sizes before committing to the big print. If your best sizes differ, change `D_FRAME` / `D_LEG` in `make_split_dowels.py` and rerun it (it needs `trimesh` and `manifold3d`).

**Recommendations**
- **Pins:** use 4×20 mm steel dowel pins (ISO 2338) or 4 mm rod cut to length if you can. A printed 4 mm pin printed upright is weak in shear, and the legs act as a lever on it. If you do print the pins, use 100% infill and PETG.
- **Glue:** put the pins into the frame holes with CA glue. The legs then simply drop onto them.
- **Asymmetry:** your original model is slightly asymmetric. The left leg footprint starts at y = 33.5 and the right at y = 37. The holes sit within both footprints, so this doesn't affect anything, but don't be surprised that the legs aren't perfect mirror images.
- **Doing it manually in Tinkercad:** the same principle applies. Place hole cylinders spanning ±10 mm across z = 23 on the *unsplit* model, group them, and only then do the split with two box holes.

---

## Turn 2 — User

> [Attached: pegs.gcode, fit_coupon_4.0-4.5.gcode]

the testing piece was actually a corner that i generated from the split model. the snug fit is perfect. should both leg and body have same tightness? also what glue can i use, printing it in PLA

## Turn 2 — Assistant

No, keep them different. Each side has a different job:

| Side | Fit | Why |
|---|---|---|
| Frame (body) | Snug + glued | The pin should become part of the frame permanently |
| Leg | Slip, about 0.2–0.3 mm larger than your snug size | You take the legs on and off for transport |

If both sides are snug, a few things go wrong:
- Pulling a leg off loads the glue joint, so a pin can eventually come out of the frame or stay stuck in the leg.
- PLA holes wear with each assembly, so the fit changes over time.
- Two tight pins per leg must line up perfectly at once, so slight warp makes assembly fight you.

A slip fit doesn't mean the leg wobbles. With two pins 16 mm apart plus the flat mating face, the legs stay located, and gravity keeps them seated on a stand like this.

Check this with the coupon. The leg hole should slide over the pin by hand with only a faint drag. If the coupon hole one or two steps above your snug one feels like that, use it for the leg. If you tell me which coupon sizes gave you snug and slip, I'll regenerate the parts with those exact numbers.

**Glue for PLA**
- **Gel super glue** (cyanoacrylate, e.g. Fevikwik Gel or Loctite Super Glue Gel): the easiest choice for printed PLA pins. Gel doesn't run into gaps or drip into the hole bottom.
- **2-part epoxy** (e.g. Araldite): the strongest option. It fills gaps, bonds well to steel pins, and gives you a few minutes to straighten the pin. Use this if you go with metal dowels.
- **Avoid:** Fevicol and other PVA glues, plus hot glue. They don't bond well to PLA.

**Gluing tips**
- Put the glue on the pin, not into the hole. A blind hole traps air and excess glue, which can push the pin back out.
- Lightly roughen a printed pin with sandpaper first so the glue grips better.
- Check that each pin stands straight up before the glue sets. Don't seat the legs to align them while it's wet, or you'll glue them on.
- Let it cure fully before fitting the legs: about an hour for super glue, or the full cure time on the epoxy pack.

---

## Open items for Claude Code
- User confirmed the snug fit is good; exact coupon hole sizes for snug/slip not yet reported. Update `D_FRAME` (snug) and `D_LEG` (snug + 0.2–0.3 mm) once known, then rerun the script.
- Script paths assume `/mnt/user-data/uploads/` input and an existing `out/` folder — adjust for the local repo.
