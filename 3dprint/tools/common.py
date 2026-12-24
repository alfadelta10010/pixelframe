"""Shared helpers for the check scripts (run with ../.venv/bin/python)."""
import os
import numpy as np
import trimesh
import manifold3d as mf
from shapely.geometry import Polygon, box, Point

HERE = os.path.dirname(os.path.abspath(__file__))
PROJ = os.path.dirname(HERE)
V = os.path.join(PROJ, 'v2', 'check_only_not_for_print')


def asm():
    """Assembly-coordinate frame, cover, legs (written by make_v2.py)."""
    return [trimesh.load(os.path.join(V, f'asm_{n}.stl')) for n in ('frame', 'cover', 'legs')]


def M(t):
    return mf.Manifold(mf.Mesh(vert_properties=np.asarray(t.vertices, np.float32),
                               tri_verts=np.asarray(t.faces, np.uint32)))


def sec(m, z, axis=2):
    """Planar section of a trimesh as a shapely (Multi)Polygon, holes via XOR of loops."""
    n = [0, 0, 0]; n[axis] = 1
    o = [0, 0, 0]; o[axis] = z
    s = m.section(plane_origin=o, plane_normal=n)
    if s is None:
        return None
    keep = [i for i in range(3) if i != axis]
    g = None
    for e in s.discrete:
        if len(e) < 3:
            continue
        q = Polygon(e[:, keep]).buffer(0)
        g = q if g is None else g.symmetric_difference(q)
    return g


def plist(g):
    if g is None:
        return []
    return list(g.geoms) if hasattr(g, 'geoms') else [g]
