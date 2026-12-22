"""Waveshare P2 64x64 stand, v2 generator.

Inputs (same folder): rahmenwaveshare64x64-original.stl (frame + legs, designer's
assembly coordinates) and deckelwaveshare64x64.stl (back cover, same coordinates).

Coordinates used throughout ("org" frame):
  z = -11 .. 0   front bezel pocket (panel LEDs face -z)
  z =   0        panel back / ledge underside  (= brass insert top if flush)
  z =   0 .. 12  frame ledge + walls
  z =  12        frame top = cover seat = leg joint plane
  z =  12 .. 22  cover (walls to 20, plate 20..22)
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
from shapely.geometry import Polygon
from shapely.geometry.polygon import orient

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, 'v2')

# ---------------------------------------------------------------- parameters
# Panel inserts (frame coords, after the 90 deg rotation). MEASURED: C_X from M1.
C_X = 113.235 / 2          # M1 A-B c-c / 2 (measured)
S_POS = [(sx * 44.5, sy * 57.0) for sx in (1, -1) for sy in (1, -1)]  # PLACEHOLDER until M2..M5
INSERT_TOP_Z = 0.0         # 0 = insert flush with panel back; -r if recessed by r  (PLACEHOLDER)
INSERT_DEPTH = 7.0         # usable thread depth in insert                         (PLACEHOLDER)
THREAD_MARGIN = 0.5        # keep screw tip this far above insert bottom
ENGAGE_MAX = 6.0           # no point engaging more than this

# Screws
COVER_SCREW_L = 25.0       # M3x25 pan head (length under head)
COVER_HEAD_D = 6.5
COVER_HEAD_H = 2.2         # assumed; only used for the recess report
PANEL_SCREW_L = 10.0       # M3x10 flat head
PANEL_HEAD_D = 5.3

HOLE_D = 3.4               # M3 clearance
CB_COVER_D = COVER_HEAD_D + 0.7
CB_PANEL_D = PANEL_HEAD_D + 0.7

# Bosses
S_BOSS_R = 5.0
C_BOSS_R = 4.5

# Cover -> frame locating spigots on the S columns
SPIGOT_OD, SPIGOT_H = 6.4, 1.5
SOCKET_D, SOCKET_H = 6.8, 1.8
SOCKET_CH = 0.5

# Legs
LEG_GAP = 0.3              # cover <-> leg clearance
Z_CUT = 12.0
DOWELS = [(sx * 61.0, y) for sx in (1, -1) for y in (59.513, 75.513)]
D_FRAME, D_LEG = 4.1, 4.4  # snug (glued pin) / slip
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


def engage():
    return min(INSERT_DEPTH - THREAD_MARGIN, ENGAGE_MAX)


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


# ---------------------------------------------------------------------- build
def build():
    src = trimesh.load(os.path.join(HERE, 'rahmenwaveshare64x64-original.stl'))
    cov_src = trimesh.load(os.path.join(HERE, 'deckelwaveshare64x64.stl'))
    ORG = to_mf(src)
    COV = to_mf(cov_src)

    e = engage()
    ledge_t = INSERT_TOP_Z + PANEL_SCREW_L - e          # C boss top (panel screw head seat)
    seat_z = INSERT_TOP_Z + COVER_SCREW_L - e           # cover screw head seat
    report = {'engagement': e, 'C ledge top z': ledge_t, 'cover seat z': seat_z,
              'cover head top z': seat_z + COVER_HEAD_H,
              'cover head recess below surface': 22.0 - (seat_z + COVER_HEAD_H)}

    # ---- split original into frame body and legs (drill-first-cut-second for dowels)
    for x, y in DOWELS:
        dn = cyl(x, y, Z_CUT - DOWEL_DEPTH, Z_CUT + 0.01, D_FRAME / 2) + \
            cyl(x, y, Z_CUT - DOWEL_CH, Z_CUT + 0.01, D_FRAME / 2, D_FRAME / 2 + DOWEL_CH)
        up = cyl(x, y, Z_CUT - 0.01, Z_CUT + DOWEL_DEPTH, D_LEG / 2) + \
            cyl(x, y, Z_CUT - 0.01, Z_CUT + DOWEL_CH, D_LEG / 2 + DOWEL_CH, D_LEG / 2)
        ORG = ORG - dn - up
    frame = ORG ^ boxz(-BIG, BIG, -BIG, BIG, -50, Z_CUT)
    legs = ORG ^ boxz(-BIG, BIG, -BIG, BIG, Z_CUT + 0.02, 300)

    # ---- FRAME: fill old features
    fills = []
    fills += [cyl(0, sy * 57.0, 0, Z_CUT, 3.1) for sy in (1, -1)]                 # old centre screw + counterbore
    fills += [cyl(x, y, 0, Z_CUT, 2.25) for x, y in [(60, -60), (-60, -60), (52, 60), (-52, 60)]]  # old cover holes
    fills += [cyl(56, y, 0, 5.2, 0.95) for y in (32.5, 42.5)]                    # old right pad holes
    fills += [boxz(63.9, 66.0, 28.3, 46.7, 2.0, Z_CUT)]                          # old right cable slot
    frame = frame + union(fills)

    # ---- FRAME: S columns (cover screw passes through) + C bosses (panel screw)
    adds, cuts = [], []
    for x, y in S_POS:
        sy = np.sign(y)
        web = boxz(x - S_BOSS_R + 1, x + S_BOSS_R - 1, min(y, sy * 64.5), max(y, sy * 64.5), 0, Z_CUT)
        adds += [cyl(x, y, 0, Z_CUT, S_BOSS_R), web]
        cuts += [cyl(x, y, -1, Z_CUT + 1, HOLE_D / 2),
                 cyl(x, y, Z_CUT - SOCKET_H, Z_CUT + 0.01, SOCKET_D / 2),
                 cyl(x, y, Z_CUT - SOCKET_CH, Z_CUT + 0.01, SOCKET_D / 2, SOCKET_D / 2 + SOCKET_CH)]
    for sx in (1, -1):
        x = sx * C_X
        web = boxz(min(x, sx * 64.5), max(x, sx * 64.5), -C_BOSS_R + 0.5, C_BOSS_R - 0.5, 0, ledge_t)
        adds += [cyl(x, 0, 0, ledge_t, C_BOSS_R), web]
        cuts += [cyl(x, 0, -1, ledge_t + 0.01, HOLE_D / 2),
                 cyl(x, 0, ledge_t, Z_CUT + 1, CB_PANEL_D / 2)]
    frame = (frame + union(adds)) - union(cuts)
    frame = frame ^ boxz(-BIG, BIG, -BIG, BIG, -50, Z_CUT)        # keep everything below the seam

    # ---- COVER: fill old features
    cfills = [cyl(x, y, 12.0, 22.0, 3.15) for x, y in [(60, -60), (-60, -60), (52, 60), (-52, 60)]]
    cfills += [boxz(64.0, 66.0, 28.0, 46.6, 12.0, 20.0)]            # old right slot in cover wall
    COV = COV + union(cfills)

    # ---- COVER: S columns, counterbores (with bridging layers), spigots
    adds, cuts = [], []
    for x, y in S_POS:
        sy = np.sign(y)
        wall_y = sy * 64.5
        web = boxz(x - S_BOSS_R + 1, x + S_BOSS_R - 1, min(y, wall_y), max(y, wall_y), 12.0, 22.0)
        # spigot with a 0.4 mm lead-in chamfer at its tip
        spig = cyl(x, y, 12.0 - SPIGOT_H + 0.4, 12.01, SPIGOT_OD / 2) + \
            cyl(x, y, 12.0 - SPIGOT_H, 12.0 - SPIGOT_H + 0.4, SPIGOT_OD / 2 - 0.4, SPIGOT_OD / 2)
        adds += [cyl(x, y, 12.0, 22.0, S_BOSS_R), web, spig]
        r_cb = CB_COVER_D / 2
        cuts += [cyl(x, y, 12.0 - SPIGOT_H - 1, seat_z - 0.48 + 0.001, HOLE_D / 2),
                 boxz(x - HOLE_D / 2, x + HOLE_D / 2, y - HOLE_D / 2, y + HOLE_D / 2, seat_z - 0.48, seat_z - 0.24 + 0.001),
                 boxz(x - r_cb, x + r_cb, y - HOLE_D / 2, y + HOLE_D / 2, seat_z - 0.24, seat_z + 0.001),
                 cyl(x, y, seat_z - 0.24, seat_z + 0.001, HOLE_D / 2),
                 cyl(x, y, seat_z, 23.0, r_cb)]
    COV = (COV + union(adds)) - union(cuts)

    # ---- COVER: leg clearance (extrude each leg's side profile, grown by LEG_GAP)
    legs_tm = to_tm(legs)
    for sx in (1, -1):
        prof = yz_profile(legs_tm, sx * 57.0)          # x=57: clear of the dowel holes
        prof = Polygon(prof.exterior) if prof.geom_type == 'Polygon' else prof.convex_hull
        prof = prof.buffer(LEG_GAP, join_style=2)
        x0, x1 = (56.0 - LEG_GAP, 70.0) if sx > 0 else (-70.0, -56.0 + LEG_GAP)
        COV = COV - extrude_yz(prof, x0, x1)

    return frame, legs, COV, report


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
    # assembly-coordinate copies for checking
    fr.export(os.path.join(OUT, 'asm_frame.stl')); cv.export(os.path.join(OUT, 'asm_cover.stl'))
    to_tm(legs).export(os.path.join(OUT, 'asm_legs.stl'))


if __name__ == '__main__':
    main()
