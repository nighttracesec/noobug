#!/usr/bin/env python3
"""Validate the published, sanitized research outputs in this checkout."""
import csv, hashlib, json, pathlib, subprocess

root=pathlib.Path(__file__).resolve().parents[1]/'results'
for path in root.glob('*.json'):
    json.loads(path.read_text())
for line in (root/'SHA256SUMS').read_text().splitlines():
    digest,name=line.split('  ',1)
    if hashlib.sha256((root/name).read_bytes()).hexdigest()!=digest:
        raise SystemExit(f'checksum mismatch: {name}')
evidence=root.parent/'evidence'
for line in (evidence/'SHA256SUMS').read_text().splitlines():
    digest,name=line.split('  ',1)
    if hashlib.sha256((evidence/name).read_bytes()).hexdigest()!=digest:
        raise SystemExit(f'evidence checksum mismatch: {name}')
with (root/'exit-codes.tsv').open(newline='') as f:
    if len(list(csv.DictReader(f,delimiter='\t')))!=6: raise SystemExit('expected six scenario rows')
with (root/'results.csv').open(newline='') as f:
    if len(list(csv.DictReader(f)))!=24: raise SystemExit('expected 24 tool/scenario rows')
data=json.loads((root/'comparison-results.json').read_text())
if len(data['scenarios'])!=6: raise SystemExit('scenario summary count mismatch')
if any(x['process_observation_count']!=1 for x in data['noobug_storage'].values()):
    raise SystemExit('unexpected NOOBUG process observation count')
repo=pathlib.Path(__file__).resolve().parents[3]
readme=(repo/'README.md').read_text()
for mode,label in [('direct','Direct execution'),('noobug','NOOBUG'),('strace','strace'),('reprozip-trace','ReproZip trace'),('reprozip-pack','ReproZip packaging')]:
    ms=round(data['hyperfine'][mode]['median_seconds']*1000)
    cell=f'| `{label}` |' if label=='strace' else f'| {label} |'
    if f'{cell} {ms:,} ms |' not in readme: raise SystemExit(f'README metric mismatch: {label}')
tested=data['tested_commit']
parent=subprocess.run(['git','rev-parse','2993d9b^'],cwd=repo,capture_output=True,text=True,check=True).stdout.strip()
if parent!=tested: raise SystemExit('study commit parent does not match tested NOOBUG revision')
print('valid: JSON, SHA256SUMS, six scenarios, 24 result rows, NOOBUG observation counts')
