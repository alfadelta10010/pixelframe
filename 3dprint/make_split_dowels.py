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
