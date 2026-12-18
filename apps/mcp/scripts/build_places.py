"""Build the embedded city lookup. Pass the original Census ZIP as argv[1].

https://www2.census.gov/geo/tiger/GENZ2024/shp/cb_2024_us_place_500k.zip
Use the national 2024 file. The checksum pins the DBF schema below.
"""
import gzip
import hashlib
import json
import math
from pathlib import Path
import struct
import sys
import zipfile

path = Path(sys.argv[1])
if hashlib.sha256(path.read_bytes()).hexdigest() != '2be68094759b710979f41afd1996cf0132eec78350dfef45566a65478a6944b3':
    sys.exit('Unexpected Census archive. Check the file and column layout.')
with zipfile.ZipFile(path) as z:
    dbf = z.read('cb_2024_us_place_500k.dbf')
    shp = z.read('cb_2024_us_place_500k.shp')
count, start, size = struct.unpack_from('<IHH', dbf, 4)
pos = 100
places = {}
for i in range(count):
    row = dbf[start+i*size:start+(i+1)*size]
    name = row[39:139].decode().strip().lower()
    state = row[239:241].decode()
    record, words = struct.unpack_from('>ii', shp, pos)
    pos += 8
    shape, rings, points = struct.unpack_from('<i32xii', shp, pos)
    assert record == i+1 and shape == 5 and row[0:1] != b'*'
    indices = list(struct.unpack_from(f'<{rings}i', shp, pos+44)) + [points]
    boxes = places.setdefault(f'{name},{state}', [])
    # Keep detached areas separate so islands do not stretch the city inland.
    for a, b in zip(indices, indices[1:]):
        offset = pos+44+4*rings
        x, y = zip(*struct.iter_unpack('<dd', shp[offset+16*a:offset+16*b]))
        box = [math.floor(min(x)*10000), math.floor(min(y)*10000),
               math.ceil(max(x)*10000), math.ceil(max(y)*10000)]
        if not any(w <= box[0] and s <= box[1] and e >= box[2] and n >= box[3] for w,s,e,n in boxes):
            boxes.append(box)
    pos += words*2
assert pos == len(shp)
out = Path(__file__).resolve().parents[1]/'internal/marketplace/us_places.json.gz'
out.write_bytes(gzip.compress(json.dumps(places,sort_keys=True,ensure_ascii=False,separators=(',',':')).encode(),mtime=0))
print(f'{len(places)} place names, {out.stat().st_size} compressed bytes')
