"""Build the embedded city lookup from the Census and USGS ZIPs, in order.

https://www2.census.gov/geo/tiger/GENZ2024/shp/cb_2024_us_place_500k.zip
https://prd-tnm.s3.amazonaws.com/StagedProducts/GeographicNames/Topical/PopulatedPlaces_National_Text.zip
Use the national 2024 file. The checksum pins the DBF schema below.
"""
from collections import defaultdict
import csv
import gzip
import hashlib
import io
import json
import math
from pathlib import Path
import struct
import sys
import zipfile


def inside_ring(x, y, xs, ys):
    """Crossing parity. Census polygon rings are closed."""
    inside = False
    for i in range(1, len(xs)):
        a, b = ys[i-1], ys[i]
        if (a > y) != (b > y) and x < xs[i-1] + (y-a)*(xs[i]-xs[i-1])/(b-a):
            inside = not inside
    return inside


gnis = Path(sys.argv[2])
if hashlib.sha256(gnis.read_bytes()).hexdigest() != '31c835c0512e4f1079f5ae6218aefa948743c61832dc5a21c656c9d2b71e9599':
    sys.exit('Unexpected USGS archive. Check the release and column layout.')
points_by_name = defaultdict(list)
with zipfile.ZipFile(gnis) as z, z.open('Text/PopulatedPlaces_National.txt') as raw:
    for feature in csv.DictReader(io.TextIOWrapper(raw, encoding='utf-8-sig'), delimiter='|'):
        if feature['feature_class'] == 'Populated Place':
            key = (feature['feature_name'].lower(), feature['state_numeric'])
            points_by_name[key].append((float(feature['prim_lat_dec']), float(feature['prim_long_dec'])))

path = Path(sys.argv[1])
if hashlib.sha256(path.read_bytes()).hexdigest() != '2be68094759b710979f41afd1996cf0132eec78350dfef45566a65478a6944b3':
    sys.exit('Unexpected Census archive. Check the file and column layout.')
with zipfile.ZipFile(path) as z:
    dbf = z.read('cb_2024_us_place_500k.dbf')
    shp = z.read('cb_2024_us_place_500k.shp')
count, start, size = struct.unpack_from('<IHH', dbf, 4)
pos = 100
places = {}
centers = {}
for i in range(count):
    row = dbf[start+i*size:start+(i+1)*size]
    name = row[39:139].decode().strip().lower()
    state = row[239:241].decode()
    record, words = struct.unpack_from('>ii', shp, pos)
    pos += 8
    shape, rings, points = struct.unpack_from('<i32xii', shp, pos)
    assert record == i+1 and shape == 5 and row[0:1] != b'*'
    indices = list(struct.unpack_from(f'<{rings}i', shp, pos+44)) + [points]
    key = f'{name},{state}'
    candidates = points_by_name.get((name, row[1:3].decode()), [])
    # Both datasets must agree on a single place. Never guess which
    # same-name community the caller meant, or use a rectangle midpoint.
    if key in places:
        centers.pop(key, None)
        candidates = []
    boxes = places.setdefault(key, [])
    inside = False
    # Keep detached areas separate so islands do not stretch the city inland.
    for a, b in zip(indices, indices[1:]):
        offset = pos+44+4*rings
        x, y = zip(*struct.iter_unpack('<dd', shp[offset+16*a:offset+16*b]))
        if len(candidates) == 1:
            lat, lon = candidates[0]
            inside ^= inside_ring(lon, lat, x, y)
        box = [math.floor(min(x)*10000), math.floor(min(y)*10000),
               math.ceil(max(x)*10000), math.ceil(max(y)*10000)]
        if not any(w <= box[0] and s <= box[1] and e >= box[2] and n >= box[3] for w,s,e,n in boxes):
            boxes.append(box)
    if inside:
        centers[key] = dict(name=row[39:139].decode().strip(), latitude=round(lat, 6), longitude=round(lon, 6))
    pos += words*2
assert pos == len(shp)
out = Path(__file__).resolve().parents[1]/'internal/marketplace/us_places.json.gz'
out.write_bytes(gzip.compress(json.dumps(places,sort_keys=True,ensure_ascii=False,separators=(',',':')).encode(),mtime=0))
print(f'{len(places)} place names, {out.stat().st_size} compressed bytes')
out = out.with_name('us_centers.json.gz')
out.write_bytes(gzip.compress(json.dumps(centers, sort_keys=True, ensure_ascii=False, separators=(',', ':')).encode(), mtime=0))
print(f'{len(centers)} city points, {out.stat().st_size} compressed bytes')
