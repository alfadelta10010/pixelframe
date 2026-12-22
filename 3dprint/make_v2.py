"""Waveshare P2 64x64 stand, v2 generator.

Inputs (same folder): rahmenwaveshare64x64-original.stl (frame + legs, designer's
assembly coordinates) and deckelwaveshare64x64.stl (back cover, same coordinates).

Coordinates used throughout ("org" frame):
  z = -11 .. 0   front bezel pocket; panel plastic 11.8 + LED PCB 2.9 -> LED face z -14.7
  z =   0        panel back / ledge underside  (= brass insert top if flush)
  z =   0 .. 12  frame ledge + walls
  z =  12        frame top = cover seat = leg joint plane
  z =  12 .. 22  original cover (walls to 20, plate 20..22); v2 raised by COVER_RAISE
  y+             foot edge (bottom of the stand when standing)

Panel is ROTATED 90 deg versus the original design:
  C inserts (centre pair, guide letters A/B) -> (+-C_X, 0): panel -> frame, M3x10 flat head
  S inserts (side four, guide letters C..F)  -> S_POS:      cover -> frame -> panel, M3x25 pan head

Outputs go to ./v2/ in print orientation.
Needs: pip install trimesh manifold3d shapely numpy scipy networkx rtree
"""
import os
import numpy as np
import trimesh
import manifold3d as mf
from shapely.geometry import Polygon, Point, box as sbox
from shapely.ops import unary_union
from shapely.geometry.polygon import orient

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, 'v2')

# ---------------------------------------------------------------- parameters
# Panel inserts, frame coords after the 90 deg rotation. MEASURED by caliper (gap/span avg).
# Panel fitted with the Pi at the FOOT end (y+), i.e. as in position-of-pi-in-display.jpeg
# with the photo's top edge toward the foot. Guide letters -> frame position:
#   A (-C_X, 0)   B (+C_X, 0)
#   D (-Sx, +Sy)  F (+Sx, +Sy)   foot side
#   C (-Sx, -Sy)  E (+Sx, -Sy)   top side
C_X = 113.23 / 2           # M1 A-B
S_X = 87.69 / 2            # M2/M3 C-E, D-F
S_Y = 113.33 / 2           # M4/M5 C-D, E-F
# Pattern centre vs pocket centre, from edge readings (gap+span averaged):
#   -x edge->A 6.54, +x edge->B 6.525 (e6) -> dx +0.008;  -y edge->C 6.46, +y edge->D 6.45 (e5) -> dy +0.005
# -> centred. Readings put the panel edges at +-63.13 (pocket is +-64): consistent caliper/edge bias,
#    so Q1..Q4 below are referenced to EDGE_MEAS, not 64.
PAT_DX, PAT_DY = 0.0, 0.0
EDGE_MEAS = 63.13
S_POS = [(sx * S_X + PAT_DX, sy * S_Y + PAT_DY) for sx in (1, -1) for sy in (1, -1)]
C_POS = [(sx * C_X + PAT_DX, PAT_DY) for sx in (1, -1)]
INSERT_TOP_Z = 0.0         # insert boss top = panel back plane (depth was measured from there)
INSERT_DEPTH = 6.0         # usable thread depth, blind (M3x25 bottomed with 19 protruding)
COVER_ENGAGE = 5.5         # M3x25 thread in insert -> tip 0.5 above the bottom
PANEL_ENGAGE = 5.2         # M3x10 -> ledge 4.8 (designer's original value), tip 0.8 above bottom

# Screws
COVER_SCREW_L = 25.0       # M3x25 pan head (length under head)
COVER_HEAD_D = 6.5
COVER_HEAD_H = 2.3         # measured; only used for the recess report
PANEL_SCREW_L = 10.0       # M3x10 flat head
PANEL_HEAD_D = 5.3

HOLE_D = 3.6               # M3 clearance (printed holes shrink; absorbs small pattern error)
CB_COVER_D = COVER_HEAD_D + 0.7
CB_PANEL_D = PANEL_HEAD_D + 0.7

# Bosses: round columns tied into the 2 mm walls with concave fillets
WALL_IN = 64.0             # inner face of the walls (frame above z 0, cover)
S_BOSS_R, S_FILLET = 5.5, 5.0
C_BOSS_R, C_FILLET = 5.0, 4.0
SIDE_BOSS = 4.0            # original half-round wall boss at (+-64, 0), kept under the C bosses

# Cover -> frame locating spigots on the S columns
SPIGOT_OD, SPIGOT_H = 6.4, 1.5
SOCKET_D, SOCKET_H = 6.8, 1.8
SOCKET_CH = 0.5

# Cover height. Original: walls z 12..20, plate 20..22 (ceiling 20).
# Panel: plastic frame 11.8 + LED PCB 2.9 -> LED face at z -14.7 (LED PCB juts out of the bezel).
# Pi IDC plug top = 35 mm above LED face = z 20.3 -> touches the original ceiling -> raise cover.
PI_TOP_Z = 35.0 - (11.8 + 2.9)
COVER_RAISE = 3.0          # extra cover height; ceiling = 20 + raise, back face = 22 + raise
COVER_TOP = 22.0 + COVER_RAISE

# Power: DC-022 panel-mount 5.5x2.1 barrel jack through the back plate, right beside the
# bonnet's own barrel jack (photo est. x -38..-20, y 17..31) so the wires are ~2 cm.
# Plan: desolder the bonnet jack, wire its pads to the DC-022 lugs (a plug in the bonnet
# jack would sit inside this keep-out). PLACEHOLDER until Q1..Q4 measured.
# Power jack on the back plate, beside the bonnet's own jack. Two supported parts:
#  'dc022'  : DC-022 (user's drawings): thread Ø11.5-12, front flange Ø13.7-14 x 1.5-2.0, fitted
#             from OUTSIDE, flange sits flush in a recess, nut inside on a boss. Fully defined.
#  'mx1741' : MX "Casio" round chassis socket (mdrelectronics MX 1741, user owns it): thread runs
#             to the front face, no flange; fitted from INSIDE (rear shoulder on the boss), nut
#             screwed on from OUTSIDE, sunk in a round well so the jack face is flush with the back.
#             No published dimensions -> MX_* are PLACEHOLDERS until J1..J6 (measure_guide_3).
JACK_TYPE = 'dc022'
JACK_POS = (-46.0, 24.0)
# dc022
DC_HOLE_D, DC_FLANGE_D, DC_FLANGE_T, DC_BOSS_T = 12.3, 14.0, 1.8, 2.5
# mx1741 (PLACEHOLDERS, photo estimate)
MX_THREAD_D = 12.0         # J1
MX_THREAD_L = 9.0          # J2 front face -> rear shoulder
MX_NUT_AF, MX_NUT_T = 14.0, 2.5   # J3, J4
MX_WALL = 3.0              # plastic the jack clamps through (shoulder inside, nut outside)
JACK_KEEPOUT_R = 9.0       # free radius inside for nut + body (checked, not cut)

# Legs
LEG_GAP = 0.3              # cover <-> leg clearance
Z_CUT = 12.0
DOWELS = [(sx * 61.0, y) for sx in (1, -1) for y in (59.513, 75.513)]
D_FRAME, D_LEG = 4.4, 4.1  # frame slip / leg snug: pins glued into the LEGS (device ships without legs)
DOWEL_DEPTH = 10.0
DOWEL_CH = 0.6

SEG = 64
BIG = 400.0


# ------------------------------------------------------------------- helpers
def to_mf(t):
    return mf.Manifold(mf.Mesh(vert_properties=np.asarray(t.vertices, np.float32),
                               tri_verts=np.asarray(t.faces, np.uint32)))


def to_tm(m):
    g = m.to_mesh()
    return trimesh.Trimesh(g.vert_properties[:, :3], g.tri_verts, process=True)


def cyl(x, y, z0, z1, r, r1=None):
    r1 = r if r1 is None else r1
    return mf.Manifold.cylinder(z1 - z0, r, r1, SEG).translate([x, y, z0])


def boxz(x0, x1, y0, y1, z0, z1):
    return mf.Manifold.cube([x1 - x0, y1 - y0, z1 - z0]).translate([x0, y0, z0])


def union(parts):
    out = None
    for p in parts:
        out = p if out is None else out + p
    return out


def yz_profile(mesh, x):
    """Leg side profile in (y, z) at plane x."""
    s = mesh.section(plane_origin=[x, 0, 0], plane_normal=[1, 0, 0])
    g = None
    for e in s.discrete:
        q = Polygon(e[:, [1, 2]]).buffer(0)
        g = q if g is None else g.symmetric_difference(q)
    return g


def extrude_yz(poly, x0, x1):
    """Extrude a (y, z) shapely polygon along x from x0 to x1."""
    polys = list(poly.geoms) if hasattr(poly, 'geoms') else [poly]
    loops = []
    for p in polys:
        p = orient(p, 1.0)                   # exterior CCW, holes CW (Positive fill rule)
        loops.append(np.asarray(p.exterior.coords)[:-1])
        loops += [np.asarray(r.coords)[:-1] for r in p.interiors]
    cs = mf.CrossSection(loops)
    m = mf.Manifold.extrude(cs, x1 - x0)          # (u, v, w) = (y, z, x - x0)
    M = [[0, 0, 1, x0], [1, 0, 0, 0], [0, 1, 0, 0]]
    return m.transform(M)


def extrude_xy(poly, z0, z1):
    """Extrude an (x, y) shapely polygon from z0 to z1."""
    polys = list(poly.geoms) if hasattr(poly, 'geoms') else [poly]
    loops = []
    for p in polys:
        p = orient(p, 1.0)
        loops.append(np.asarray(p.exterior.coords)[:-1])
        loops += [np.asarray(r.coords)[:-1] for r in p.interiors]
    return mf.Manifold.extrude(mf.CrossSection(loops), z1 - z0).translate([0.0, 0.0, z0])


def wall_boss_2d(cx, cy, r, fillet, wall, extra=()):
    """Round boss joined to the nearest wall ('x' or 'y') by concave fillets of radius `fillet`."""
    reach = r + 2 * fillet + 2
    if wall == 'y':
        sy = np.sign(cy)
        strip = sbox(cx - reach, min(sy * WALL_IN, sy * (WALL_IN + 1)), cx + reach, max(sy * WALL_IN, sy * (WALL_IN + 1)))
    else:
        sx = np.sign(cx)
        strip = sbox(min(sx * WALL_IN, sx * (WALL_IN + 1)), cy - reach, max(sx * WALL_IN, sx * (WALL_IN + 1)), cy + reach)
    shape = unary_union([Point(cx, cy).buffer(r, 64), strip] + list(extra))
    shape = shape.buffer(fillet, 64).buffer(-fillet, 64)       # morphological closing = fillets
    lim = WALL_IN + 1.0                                        # never past mid-wall: outside stays flush
    return shape.intersection(sbox(-lim, -lim, lim, lim))


# ---------------------------------------------------------------------- build
def build():
    src = trimesh.load(os.path.join(HERE, 'rahmenwaveshare64x64-original.stl'))
    cov_src = trimesh.load(os.path.join(HERE, 'deckelwaveshare64x64.stl'))
    # raise the cover: stretch everything above mid-wall (walls are vertical there)
    v = cov_src.vertices.copy()
    v[v[:, 2] > 16.0, 2] += COVER_RAISE
    cov_src.vertices = v
    # make both parts symmetric from their LEFT halves: drops the right micro-USB pad,
    # the right cable slot (frame + cover) and the flat-cut right leg front
    def mirror_left(m):
        half = m ^ boxz(-BIG, 0.0, -BIG, BIG, -BIG, BIG)
        return half + half.mirror([1.0, 0.0, 0.0])
    ORG = mirror_left(to_mf(src))
    COV = mirror_left(to_mf(cov_src))

    assert max(COVER_ENGAGE, PANEL_ENGAGE) <= INSERT_DEPTH - 0.4, 'screw would bottom in insert'
    ledge_t = INSERT_TOP_Z + PANEL_SCREW_L - PANEL_ENGAGE   # C boss top (panel screw head seat)
    seat_z = INSERT_TOP_Z + COVER_SCREW_L - COVER_ENGAGE    # cover screw head seat
    report = {'cover engagement': COVER_ENGAGE, 'panel engagement': PANEL_ENGAGE,
              'C ledge top z': ledge_t, 'cover seat z': seat_z,
              'cover head top z': seat_z + COVER_HEAD_H,
              'cover head recess below surface': COVER_TOP - (seat_z + COVER_HEAD_H),
              'cover ceiling z': 20.0 + COVER_RAISE,
              'Pi clearance under ceiling': 20.0 + COVER_RAISE - PI_TOP_Z}

    # ---- split original into frame body and legs (drill-first-cut-second for dowels)
    for x, y in DOWELS:
        dn = cyl(x, y, Z_CUT - DOWEL_DEPTH, Z_CUT + 0.01, D_FRAME / 2) + \
            cyl(x, y, Z_CUT - DOWEL_CH, Z_CUT + 0.01, D_FRAME / 2, D_FRAME / 2 + DOWEL_CH)
        up = cyl(x, y, Z_CUT - 0.01, Z_CUT + DOWEL_DEPTH, D_LEG / 2) + \
            cyl(x, y, Z_CUT - 0.01, Z_CUT + DOWEL_CH, D_LEG / 2 + DOWEL_CH, D_LEG / 2)
        ORG = ORG - dn - up
    frame = ORG ^ boxz(-BIG, BIG, -BIG, BIG, -50, Z_CUT)
    legs = ORG ^ boxz(-BIG, BIG, -BIG, BIG, Z_CUT + 0.02, 300)

    # ---- FRAME: clear every old boss inside the walls (old centre panel-screw bosses + arcs,
    #      old cover-screw corner bosses, side half-rounds); keep the solid leg bases
    inside = boxz(-WALL_IN, WALL_IN, -WALL_IN, WALL_IN, -0.5, Z_CUT + 1)
    keep = union([boxz(56.0, 70.0, 40.0, 100.0, -50, 50), boxz(-70.0, -56.0, 40.0, 100.0, -50, 50)])
    frame = frame - (inside - keep)

    # ---- FRAME: S columns (cover screw passes through) + C bosses (panel screw)
    adds, cuts = [], []
    for x, y in S_POS:
        adds += [extrude_xy(wall_boss_2d(x, y, S_BOSS_R, S_FILLET, 'y'), 0, Z_CUT)]
        cuts += [cyl(x, y, -1, Z_CUT + 1, HOLE_D / 2),
                 cyl(x, y, Z_CUT - SOCKET_H, Z_CUT + 0.01, SOCKET_D / 2),
                 cyl(x, y, Z_CUT - SOCKET_CH, Z_CUT + 0.01, SOCKET_D / 2, SOCKET_D / 2 + SOCKET_CH)]
    for x, y in C_POS:
        sx = np.sign(x)
        side = Point(sx * WALL_IN, 0).buffer(SIDE_BOSS, 64)
        adds += [extrude_xy(wall_boss_2d(x, y, C_BOSS_R, C_FILLET, 'x', [side]), 0, Z_CUT)]
        cuts += [cyl(x, y, -1, ledge_t + 0.01, HOLE_D / 2),
                 cyl(x, y, ledge_t, Z_CUT + 1, CB_PANEL_D / 2)]
    frame = (frame + union(adds)) - union(cuts)
    frame = frame ^ boxz(-BIG, BIG, -BIG, BIG, -50, Z_CUT)        # keep everything below the seam

    # ---- COVER: clear every old boss/arc under the plate, then plug the old holes in the plate
    ceil_z = 20.0 + COVER_RAISE
    COV = COV - boxz(-WALL_IN, WALL_IN, -WALL_IN, WALL_IN, 11.0, ceil_z)
    COV = COV + union([cyl(x, y, ceil_z - 0.01, COVER_TOP, 3.15)
                       for x, y in [(60, -60), (-60, -60), (52, 60), (-52, 60)]])

    # ---- COVER: S columns, counterbores (with bridging layers), spigots
    adds, cuts = [], []
    for x, y in S_POS:
        web = extrude_xy(wall_boss_2d(x, y, S_BOSS_R, S_FILLET, 'y'), 12.0, ceil_z + 0.01)
        # spigot with a 0.4 mm lead-in chamfer at its tip
        spig = cyl(x, y, 12.0 - SPIGOT_H + 0.4, 12.01, SPIGOT_OD / 2) + \
            cyl(x, y, 12.0 - SPIGOT_H, 12.0 - SPIGOT_H + 0.4, SPIGOT_OD / 2 - 0.4, SPIGOT_OD / 2)
        adds += [web, spig]
        r_cb = CB_COVER_D / 2
        cuts += [cyl(x, y, 12.0 - SPIGOT_H - 1, seat_z - 0.48 + 0.001, HOLE_D / 2),
                 boxz(x - HOLE_D / 2, x + HOLE_D / 2, y - HOLE_D / 2, y + HOLE_D / 2, seat_z - 0.48, seat_z - 0.24 + 0.001),
                 boxz(x - r_cb, x + r_cb, y - HOLE_D / 2, y + HOLE_D / 2, seat_z - 0.24, seat_z + 0.001),
                 cyl(x, y, seat_z - 0.24, seat_z + 0.001, HOLE_D / 2),
                 cyl(x, y, seat_z, COVER_TOP + 1, r_cb)]
    jx, jy = JACK_POS
    if JACK_TYPE == 'dc022':
        adds += [cyl(jx, jy, ceil_z - DC_BOSS_T, ceil_z + 0.01, 10.0)]
        cuts += [cyl(jx, jy, ceil_z - DC_BOSS_T - 1.0, COVER_TOP + 1.0, DC_HOLE_D / 2),
                 cyl(jx, jy, COVER_TOP - DC_FLANGE_T, COVER_TOP + 1.0, DC_FLANGE_D / 2 + 0.25)]
        report['jack'] = 0.0
    else:
        well_d = MX_NUT_AF / np.cos(np.pi / 6) + 4.0      # nut corners + finger/pliers room
        well_h = max(0.0, MX_THREAD_L - MX_WALL)           # jack front ends flush with the back face
        total = well_h + MX_WALL                           # plastic thickness at the jack
        boss_t = max(0.0, total - (COVER_TOP - ceil_z))
        boss_r = max(10.0, well_d / 2 + 3.0)
        adds += [cyl(jx, jy, ceil_z - boss_t, ceil_z + 0.01, boss_r)]
        cuts += [cyl(jx, jy, ceil_z - boss_t - 1.0, COVER_TOP + 1.0, (MX_THREAD_D + 0.3) / 2),
                 cyl(jx, jy, COVER_TOP - well_h, COVER_TOP + 1.0, well_d / 2)]
        report['jack'] = 1.0
        report['MX well dia'] = well_d
        report['MX well depth'] = well_h
        report['MX shoulder face z (inside)'] = COVER_TOP - total
    COV = (COV + union(adds)) - union(cuts)

    # ---- COVER: leg clearance. Legs slide onto the pins along -z, so the slot must be a
    #      VERTICAL prism of everything the leg occupies over the cover height (its rounded
    #      front is widest at the base), grown by LEG_GAP. Gap = LEG_GAP at the seam, wider
    #      higher up where the leg front curves away.
    legs_tm = to_tm(legs)
    foot = []
    for z in np.arange(Z_CUT + 0.05, COVER_TOP + 0.6, 0.25):
        sct = legs_tm.section(plane_origin=[0, 0, z], plane_normal=[0, 0, 1])
        if sct is None:
            continue
        foot += [Polygon(e[:, :2]).buffer(0) for e in sct.discrete if len(e) > 2]
    foot = unary_union([Polygon(g.exterior) for g in foot])      # drop dowel-hole rings
    slot = foot.buffer(LEG_GAP, join_style=2)
    for sx in (1, -1):
        fx0, fx1 = (56.0 - LEG_GAP, 66.0) if sx > 0 else (-66.0, -56.0 + LEG_GAP)
        COV = COV + boxz(fx0, fx1, 38.0, 66.0, 12.0, COVER_TOP)   # fill the old notch first
    COV = COV - extrude_xy(slot, 11.0, COVER_TOP + 1.0)

    return frame, legs, COV, report


def tolerance_comb():
    """60 x 40 x 4 plate, 3 rows of 5, smallest size at the chamfered corner, growing along +x."""
    rows = [(7.0, [3.3, 3.4, 3.5, 3.6, 3.8], 'through'),     # M3 clearance
            (19.0, [4.1, 4.2, 4.3, 4.4, 4.5], 'through'),    # dowel pin: snug / slip
            (32.0, [6.6, 6.7, 6.8, 6.9, 7.0], 'socket')]     # spigot socket, 1.8 deep + chamfer
    plate = boxz(0, 60, 0, 40, 0, 4)
    plate = plate - mf.Manifold.cube([8, 8, 10], center=True).rotate([0, 0, 45]).translate([0, 0, 2])
    cuts = []
    for y, ds, kind in rows:
        for i, dd in enumerate(ds):
            x = 6 + 12 * i
            if kind == 'through':
                cuts.append(cyl(x, y, -1, 5, dd / 2))
            else:
                cuts += [cyl(x, y, 4 - SOCKET_H, 5, dd / 2),
                         cyl(x, y, 4 - SOCKET_CH, 4.01, dd / 2, dd / 2 + SOCKET_CH)]
    key = cyl(0, 0, 0, 3, 6) + cyl(0, 0, 3, 3 + SPIGOT_H - 0.4, SPIGOT_OD / 2) + \
        cyl(0, 0, 3 + SPIGOT_H - 0.4, 3 + SPIGOT_H, SPIGOT_OD / 2, SPIGOT_OD / 2 - 0.4)
    return plate - union(cuts), key


def export_tests(frame, legs, cover):
    T = os.path.join(OUT, 'test_prints')
    os.makedirs(T, exist_ok=True)

    def save(m, name, flip=False):
        t = to_tm(m)
        if flip:
            t.apply_transform(trimesh.transformations.rotation_matrix(np.pi, [1, 0, 0]))
        t.apply_translation([-t.bounds[:, 0].mean(), -t.bounds[:, 1].mean(), -t.bounds[0, 2]])
        t.export(os.path.join(T, name + '.stl'))
        print(f'  test {name:22s} watertight={t.is_watertight} bodies={len(t.split(only_watertight=False))} '
              f'{t.volume / 1000 * 1.24:.1f} g  size {np.ptp(t.bounds, axis=0).round(1).tolist()}')

    print('--- test prints (v2/test_prints)')
    comb, key = tolerance_comb()
    save(comb, '1_tolerance_comb')
    save(key, '1_spigot_key')
    # panel pocket fit + all 6 screw positions (frame slice z -4..1.5, foot removed)
    save(frame ^ boxz(-BIG, BIG, -BIG, 66.0, -4.0, 1.5), '2_panel_fit_ring')
    # left foot corner, assembles like the real thing: frame + leg stub on pins + cover
    save(frame ^ boxz(-66.5, -30.0, 44.0, 80.0, 0.0, Z_CUT), '3_corner_frame')
    save(legs ^ boxz(-BIG, 0.0, -BIG, BIG, Z_CUT, 26.0), '3_corner_leg_stub')
    save(cover ^ boxz(-66.5, -30.0, 12.0, 66.5, 0.0, 40.0), '3_corner_cover', flip=True)
    # side boss: panel screw M3x10 flat into insert A/B
    save(frame ^ boxz(-66.5, -44.0, -12.0, 12.0, 0.0, Z_CUT), '4_side_boss')


def main():
    os.makedirs(OUT, exist_ok=True)
    frame, legs, cover, report = build()
    print('--- screw report')
    for k, v in report.items():
        print(f'  {k}: {v:.2f}')

    fr = to_tm(frame)
    cv = to_tm(cover)
    print('frame', fr.is_watertight, round(fr.volume, 1), fr.bounds.round(2).tolist())
    print('cover', cv.is_watertight, round(cv.volume, 1), cv.bounds.round(2).tolist())

    # print orientation
    f = fr.copy(); f.apply_translation([0, 0, -f.bounds[0, 2]]); f.export(os.path.join(OUT, 'frame_v2.stl'))
    c = cv.copy(); c.apply_transform(trimesh.transformations.rotation_matrix(np.pi, [1, 0, 0]))
    c.apply_translation([0, 0, -c.bounds[0, 2]]); c.export(os.path.join(OUT, 'cover_v2.stl'))
    for leg in to_tm(legs).split(only_watertight=False):
        side = 'right' if leg.centroid[0] > 0 else 'left'
        print('leg', side, leg.is_watertight, round(leg.volume, 1))
        leg.apply_translation([0, 0, -leg.bounds[0, 2]])
        leg.export(os.path.join(OUT, f'leg_{side}_v2.stl'))
    # dowel pins: separate parts, Ø4 x 19, 0.5 chamfers, printed upright (as in phase 1). 4 + 2 spare.
    pin = cyl(0, 0, 0, 0.5, 1.5, 2.0) + cyl(0, 0, 0.5, 18.5, 2.0) + cyl(0, 0, 18.5, 19.0, 2.0, 1.5)
    pins = union([pin.translate([8.0 * (i % 3), 8.0 * (i // 3), 0]) for i in range(6)])
    to_tm(pins).export(os.path.join(OUT, 'dowel_pins_x6.stl'))
    export_tests(frame, legs, cover)
    # assembly-coordinate copies for checking only (NOT for printing)
    chk = os.path.join(OUT, 'check_only_not_for_print')
    os.makedirs(chk, exist_ok=True)
    fr.export(os.path.join(chk, 'asm_frame.stl')); cv.export(os.path.join(chk, 'asm_cover.stl'))
    to_tm(legs).export(os.path.join(chk, 'asm_legs.stl'))


if __name__ == '__main__':
    main()
