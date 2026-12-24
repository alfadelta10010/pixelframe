"""Checks on v2 parts. Run after make_v2.py:  .venv/bin/python tools/verify.py"""
import os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from common import *

fr, cv, lg = asm()
F, C, L = M(fr), M(cv), M(lg)
print('overlap mm3  cover∩frame %.3f  cover∩legs %.3f  frame∩legs %.3f' % ((C ^ F).volume(), (C ^ L).volume(), (F ^ L).volume()))
print('cover-leg min gap:', ' '.join('z%.1f=%.3f' % (z, sec(cv, z).distance(sec(lg, z))) for z in (12.2, 15, 19, 22, 24.8)))

# screw paths: S (cover->frame->insert) must be clear top to bottom; C (frame->insert) clear in the frame
S = [(sx * 87.69 / 2, sy * 113.33 / 2) for sx in (1, -1) for sy in (1, -1)]
Cc = [(sx * 113.23 / 2, 0) for sx in (1, -1)]
bad = 0
for pts, meshes in ((S, (cv, fr)), (Cc, (fr,))):
    for x, y in pts:
        for dx, dy in ((0, 0), (1.7, 0), (0, 1.7), (-1.7, 0), (0, -1.7)):
            for m in meshes:
                loc = m.ray.intersects_location(np.array([[x + dx, y + dy, 30.0]]), np.array([[0, 0, -1.0]]))[0]
                hit = [round(l[2], 2) for l in loc if l[2] > -0.5]
                if hit:
                    bad += 1; print('  BLOCKED', (x, y), (dx, dy), hit)
print('screw paths', 'clear' if not bad else f'{bad} blocked')

# legs fitted later (z-slide onto pins): no overlap over the slide
blk = [d for d in np.arange(0.5, 30.5, 0.5) if (L.translate([0, 0, d]) ^ (C + F)).volume() > 0.01]
print('legs slide on along z:', 'clear' if not blk else f'blocked at {blk[:3]}')

# cover removable with legs glued: lift >= 10 then slide toward the head end (-y)
def boxm(x0, x1, y0, y1, z0, z1): return mf.Manifold.cube([x1 - x0, y1 - y0, z1 - z0]).translate([x0, y0, z0])
inside = boxm(-34.0, 31.0, 21.5, 51.5, -6, 20.3) + boxm(-36.5, -22.5, 28.5, 37.9, 0, 20.3)   # Pi stack, bonnet jack
obst = F + L + inside
blk = [d for d in np.arange(0, 10.5, 0.5) if (C.translate([0, 0, d]) ^ L).volume() > 0.01]
blk += [d for d in np.arange(0, 40.5, 0.5) if (C.translate([0, -d, 10.0]) ^ obst).volume() > 0.01]
print('cover off with legs glued (lift 10, slide 40 to head end):', 'clear' if not blk else f'blocked {blk[:3]}')

# down-facing overhangs in print orientation (frame front down, cover back face down)
def overhang(m, flip=False):
    m = m.copy()
    if flip: m.apply_transform(trimesh.transformations.rotation_matrix(np.pi, [1, 0, 0]))
    m.apply_translation([0, 0, -m.bounds[0, 2]])
    s = (m.face_normals[:, 2] < -0.707) & (m.triangles_center[:, 2] > 0.05)
    return m.area_faces[s].sum()
print('overhang mm2: frame %.0f (original 1856, same kind), cover %.0f (= bridging layers only)' % (overhang(fr), overhang(cv, True)))
