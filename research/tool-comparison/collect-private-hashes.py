#!/usr/bin/env python3
"""Create a sanitized hash index for private strace/ReproZip raw artifacts."""
import hashlib, pathlib

root=pathlib.Path(__import__('sys').argv[1]) if len(__import__('sys').argv)>1 else pathlib.Path('/root/noobug-comparison/results-20261217-closed-01')
dest=pathlib.Path('/mnt/c/Users/sleyt/Documents/Codex/2026-12-03/bro-x20/noobug/research/tool-comparison/results/raw-artifact-hashes.tsv')
files=[]
for p in root.rglob('*'):
    if not p.is_file(): continue
    if p.name.startswith('success.trace.') or p.name.startswith('missing-file.trace.') or p.name.startswith('children.trace.') or p.name.startswith('child-fails.trace.') or p.name.startswith('env-missing.trace.') or p.name.startswith('loopback-refused.trace.') or p.name.endswith('.rpz') or p.name=='trace.sqlite3': files.append(p)
rows=['artifact\tbytes\tsha256']
for p in sorted(files):
    h=hashlib.sha256(p.read_bytes()).hexdigest()
    rel=p.relative_to(root).as_posix()
    rows.append(f'{rel}\t{p.stat().st_size}\t{h}')
dest.write_text('\n'.join(rows)+'\n')
result_dir=dest.parent
sum_lines=[]
for p in sorted(result_dir.iterdir()):
    if p.is_file() and p.name!='SHA256SUMS':
        sum_lines.append(f'{hashlib.sha256(p.read_bytes()).hexdigest()}  {p.name}')
(result_dir/'SHA256SUMS').write_text('\n'.join(sum_lines)+'\n')
print(f'indexed {len(files)} raw artifacts; manifest={dest.name}')
