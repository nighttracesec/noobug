#!/usr/bin/env python3
"""Validate the published, sanitized research outputs in this checkout."""
import csv, hashlib, json, pathlib

root=pathlib.Path(__file__).parent/'results'
for path in root.glob('*.json'):
    json.loads(path.read_text())
for line in (root/'SHA256SUMS').read_text().splitlines():
    digest,name=line.split('  ',1)
    if hashlib.sha256((root/name).read_bytes()).hexdigest()!=digest:
        raise SystemExit(f'checksum mismatch: {name}')
with (root/'exit-codes.tsv').open(newline='') as f:
    if len(list(csv.DictReader(f,delimiter='\t')))!=6: raise SystemExit('expected six scenario rows')
with (root/'results.csv').open(newline='') as f:
    if len(list(csv.DictReader(f)))!=24: raise SystemExit('expected 24 tool/scenario rows')
data=json.loads((root/'comparison-results.json').read_text())
if len(data['scenarios'])!=6: raise SystemExit('scenario summary count mismatch')
if any(x['process_observation_count']!=1 for x in data['noobug_storage'].values()):
    raise SystemExit('unexpected NOOBUG process observation count')
print('valid: JSON, SHA256SUMS, six scenarios, 24 result rows, NOOBUG observation counts')
