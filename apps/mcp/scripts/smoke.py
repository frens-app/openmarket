"""Run a small live MCP check. Usage: python3 scripts/smoke.py https://HOST/mcp.
Reads MCP_API_KEY from the environment or ../.env.local; never prints the key.
"""
import json
import math
import os
from pathlib import Path
import sys
import time
from urllib.parse import urlsplit
import urllib.request

endpoint = sys.argv[1]
url = urlsplit(endpoint)
local_http = url.scheme == 'http' and url.hostname in {'localhost', '127.0.0.1', '::1'}
if not url.hostname or url.username is not None or (url.scheme != 'https' and not local_http):
    sys.exit('Use HTTPS for the MCP endpoint or HTTP on loopback only.')

key = os.environ.get('MCP_API_KEY')
if not key:
    for line in (Path(__file__).resolve().parents[1] / '.env.local').read_text().splitlines():
        if line.startswith('MCP_API_KEY='):
            key = line.split('=', 1)[1]
assert key, 'MCP_API_KEY required'
serial = 0
protocol = '2025-11-25'
def rpc(method, params):
    global serial
    serial += 1
    request = urllib.request.Request(endpoint, data=json.dumps({
        'jsonrpc': '2.0', 'id': serial, 'method': method, 'params': params,
    }).encode(), headers={
        'X-OpenMarket-Smoke': '1', 'Content-Type': 'application/json',
        'Accept': 'application/json, text/event-stream', 'MCP-Protocol-Version': protocol,
    })
    request.add_unredirected_header('Authorization', 'Bearer ' + key)
    start = time.monotonic()
    with urllib.request.urlopen(request, timeout=60) as response:
        value = json.load(response)
    assert 'error' not in value, value.get('error')
    return value['result'], round((time.monotonic() - start) * 1000)

init, _ = rpc('initialize', {'protocolVersion': protocol, 'capabilities': {}, 'clientInfo': {'name': 'openmarket-smoke', 'version': '1'}})
protocol = init['protocolVersion']
tools, _ = rpc('tools/list', {})
assert {t['name'] for t in tools['tools']} == {'search_listings', 'get_listing'}
print(json.dumps({'check': 'initialize', 'protocol': protocol, 'tools': [t['name'] for t in tools['tools']]}))
first = None
coordinate_result = None
queries = [
    ('city', {'query': 'desk', 'location': 'San Francisco, CA, United States', 'radius': 5, 'limit': 3}),
    ('coordinates', {'query': 'bicycle', 'latitude': 37.7793, 'longitude': -122.419, 'radius': 2, 'radius_unit': 'miles', 'limit': 3}),
]
for label, args in queries + [('warm_coordinates', queries[1][1])]:
    result, ms = rpc('tools/call', {'name': 'search_listings', 'arguments': args})
    if result.get('isError'):
        print(json.dumps({'check': label, 'duration_ms': ms, 'error': result['content']}))
        sys.exit(1)
    data = result['structuredContent']
    reasons = ('outside_radius', 'unknown_location', 'unavailable', 'price_excluded',
               'shipping_excluded', 'relevance_excluded')
    assert data['filter_summary']
    assert sum(data[field] for field in reasons) == data['filtered_out']
    assert data['filtered_out'] + len(data['listings']) == data['candidates_scanned']
    assert data['radius_checked'] == data['outside_radius'] + len(data['listings'])
    expected_radius = args['radius'] * (1.609344 if args.get('radius_unit') == 'miles' else 1)
    assert math.isclose(data['radius_km'], expected_radius)
    if 'latitude' in args:
        assert data['origin']['source'] == 'coordinates'
        assert all(data['origin'][k] == args[k] for k in ['latitude', 'longitude'])
    else:
        assert data['origin']['source'] == 'city_center'
        assert 'San Francisco' in data['origin']['name']
    if label == 'coordinates':
        coordinate_result = data
    elif label == 'warm_coordinates':
        assert data == coordinate_result, 'repeat did not return the same cached observation'
    for listing in data['listings']:
        a, b = data['origin'], listing['approximate_location']
        lat1, lat2 = math.radians(a['latitude']), math.radians(b['latitude'])
        h = math.sin((lat2-lat1)/2)**2 + math.cos(lat1)*math.cos(lat2)*math.sin(math.radians(b['longitude']-a['longitude'])/2)**2
        distance = 6371.0088 * 2 * math.asin(math.sqrt(min(1, h)))
        assert distance <= data['radius_km'] + 1e-9
        assert abs(distance - listing['distance_km']) < 1e-6
    if data['listings'] and first is None:
        first = data['listings'][0]['id']
    print(json.dumps({'check': label, 'duration_ms': ms, 'returned': len(data['listings']), 'scanned': data['candidates_scanned'], 'filtered_out': data['filtered_out'], 'outside_radius': data['outside_radius'], 'unknown_location': data['unknown_location'], 'radius_km': data['radius_km'], 'max_distance_km': max((l['distance_km'] for l in data['listings']), default=None), 'stop_reason': data['stop_reason'], 'origin': data['origin']}))
if first is None:
    sys.exit('No listings returned, cannot verify detail or any distances')
result, ms = rpc('tools/call', {'name': 'get_listing', 'arguments': {'listing_id': first}})
assert not result.get('isError'), result['content']
listing = result['structuredContent']['listing']
assert listing['id'] == first
print(json.dumps({'check': 'detail', 'duration_ms': ms, 'has_location': 'approximate_location' in listing, 'photos': len(listing.get('photos', []))}))
