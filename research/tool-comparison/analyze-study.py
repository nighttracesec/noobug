#!/usr/bin/env python3
"""Validate and summarize the frozen NOOBUG/strace/ReproZip WSL study."""
import csv, hashlib, json, pathlib, re, shutil, sqlite3, statistics, subprocess, sys, time

repo = pathlib.Path('/mnt/c/Users/sleyt/Documents/Codex/2026-12-03/bro-x20/noobug')
base = repo / 'research/tool-comparison'
work = pathlib.Path('/root/noobug-comparison')
fixture = work / 'fixtures'
binary = work / 'bin/noobug'
out = pathlib.Path(sys.argv[1]) if len(sys.argv)>1 else (work / 'results-20261217-closed-01')
public = base / 'results'
cases = {'success':0,'missing-file':2,'children':0,'child-fails':7,'env-missing':3,'loopback-refused':4}
for p in (fixture/'fixture.py', fixture/'data.txt', binary, out/'exit-codes.tsv'):
    if not p.exists(): raise SystemExit(f'missing required validated input: {p}')

def sha(p):
    h=hashlib.sha256()
    with p.open('rb') as f:
        for b in iter(lambda:f.read(1024*1024),b''): h.update(b)
    return h.hexdigest()

with (out/'exit-codes.tsv').open(newline='') as f:
    rows=list(csv.DictReader(f,delimiter='\t'))
if len(rows)!=len(cases): raise SystemExit(f'expected {len(cases)} rows; got {len(rows)}')
for r in rows:
    c=r['case']; e=cases[c]
    for k in ('expected','direct','noobug','strace','reprozip_trace'):
        if int(r[k]) != e: raise SystemExit(f'{c} {k} mismatch: {r[k]} expected {e}')
    if int(r['reprozip_pack']) != 0: raise SystemExit(f'{c} ReproZip pack did not pass')

# Validate pass-through output for wrappers that promise it. ReproZip adds its own
# capture notice and warnings, so compare the fixture portion before that notice.
for c in cases:
    for mode in ('noobug','strace'):
        for stream in ('stdout','stderr'):
            a=(out/'direct'/f'{c}.{stream}').read_bytes()
            b=(out/mode/f'{c}.{stream}').read_bytes()
            if a!=b: raise SystemExit(f'output differs: {c} {mode} {stream}')
for c in cases:
    direct_out=(out/'direct'/f'{c}.stdout').read_text()
    repro_out=(out/'reprozip'/c/'trace.stdout').read_text().split('Configuration file written in',1)[0]
    if direct_out != repro_out: raise SystemExit(f'ReproZip fixture stdout mismatch: {c}')
    direct_err=(out/'direct'/f'{c}.stderr').read_text().strip()
    repro_err=(out/'reprozip'/c/'trace.stderr').read_text().split('[REPROZIP]',1)[0].split('Uploading usage statistics',1)[0].strip()
    if direct_err != repro_err: raise SystemExit(f'ReproZip fixture stderr mismatch: {c}')

# Add an explicit same-store history/compare check using the existing two corpus cases.
db=out/'noobug/history-compare.sqlite'
for c in ('success','missing-file'):
    cmd=[str(binary),'capture','--db',str(db),'--','python3','fixture.py',c,'--root',str(fixture)]
    with (out/'noobug'/f'history-{c}.stdout').open('wb') as so, (out/'noobug'/f'history-{c}.stderr').open('wb') as se:
        p=subprocess.run(cmd,cwd=fixture,stdout=so,stderr=se)
    if p.returncode != cases[c]: raise SystemExit(f'history run mismatch: {c}')
r=subprocess.run([str(binary),'runs','--db',str(db),'--limit','2'],capture_output=True,text=True,check=True)
lines=r.stdout.splitlines()
if len(lines)<3: raise SystemExit('NOOBUG did not retain two history records')
ids=[line.split('\t')[0] for line in lines[1:3]]
cmp=subprocess.run([str(binary),'compare','--db',str(db),ids[1],ids[0]],capture_output=True,text=True,check=True)
inspects=[]
for run_id in ids:
    inspect=subprocess.run([str(binary),'inspect','--db',str(db),run_id],capture_output=True,text=True,check=True)
    inspects.append(inspect.stdout)
(out/'noobug/history-compare.txt').write_text(r.stdout+'\n'+cmp.stdout+'\nINSPECT RECORDS\n'+'\n'.join(inspects))

# Hyperfine pack-only measurement; the destination is a known generated artifact.
packdest=out/'bench-reprozip'/'pack-only.rpz'
trace_dir=out/'reprozip'/'success'/'trace'
bench_pack=out/'bench-reprozip-pack.json'
cmd=['hyperfine','--warmup','2','--runs','10','--prepare',f'rm -f {packdest}','--export-json',str(bench_pack),f'reprozip pack -d {trace_dir} {packdest}']
subprocess.run(cmd,check=True)

# Record one resource sample per mode using GNU time. These are directional single-run samples.
resource={}
resource_commands={
 'direct':['python3','fixture.py','success','--root',str(fixture)],
 'noobug':[str(binary),'capture','--db',str(out/'resource-noobug.sqlite'),'--','python3','fixture.py','success','--root',str(fixture)],
 'strace':['strace','-qq','-f','-o',str(out/'resource-strace.trace'),'python3','fixture.py','success','--root',str(fixture)],
 'reprozip_trace':['reprozip','trace','--overwrite','-d',str(out/'resource-reprozip-trace'),'python3','fixture.py','success','--root',str(fixture)],
}
for name,cmd in resource_commands.items():
    p=subprocess.run(['/usr/bin/time','-v','--']+cmd,cwd=fixture,capture_output=True,text=True)
    if p.returncode: raise SystemExit(f'resource sample failed for {name}: {p.stderr[-500:]}')
    text=p.stderr
    def field(pattern):
        m=re.search(pattern,text,re.M)
        return m.group(1).strip() if m else None
    resource[name]={
      'user_seconds':field(r'User time \(seconds\):\s*(.*)'),
      'system_seconds':field(r'System time \(seconds\):\s*(.*)'),
      'max_rss_kib':field(r'Maximum resident set size \(kbytes\):\s*(.*)'),
      'elapsed':field(r'Elapsed \(wall clock\) time \(h:mm:ss or m:ss\):\s*(.*)'),
      'exit_code':p.returncode,
    }

paired_path=out/'bench-paired.json'
if not paired_path.exists(): raise SystemExit(f'missing paired benchmark {paired_path}')
paired=json.loads(paired_path.read_text())
paired_names={r['command']:r for r in paired['results']}
if set(paired_names) != {'direct','noobug','strace','reprozip-trace'}: raise SystemExit('paired benchmark labels differ')
(public/'bench-paired.json').write_text(json.dumps(paired,indent=2)+'\n')
benchmarks={}
for name in ('direct','noobug','strace','reprozip-trace','reprozip-pack'):
    source=(out/'bench-reprozip-pack.json') if name=='reprozip-pack' else paired_path
    if not source.exists(): raise SystemExit(f'missing benchmark JSON {source}')
    raw=json.loads(source.read_text())
    data=raw['results'][0] if name=='reprozip-pack' else paired_names[name]
    selected=json.loads(json.dumps(data)); selected['command']=name
    (public/f'bench-{name}.json').write_text(json.dumps({'results':[selected]},indent=2)+'\n')
    xs=sorted(data['times'])
    rank=max(1,int((.95*len(xs)+.999999)))
    benchmarks[name]={
      'runs':len(xs),'warmups':5 if len(xs)==30 else 2,
      'median_seconds':statistics.median(xs),'p95_seconds':xs[min(rank-1,len(xs)-1)],
      'mean_seconds':data['mean'],'stddev_seconds':data['stddev'],
      'mean_user_seconds':data.get('user'),'mean_system_seconds':data.get('system'),
      'max_observed_seconds':max(xs),'range_min_seconds':min(xs),
    }

# Inspect SQLite table names/counts and ReproZip trace/package byte sizes; do not export raw trace contents.
def sqlite_summary(p):
    con=sqlite3.connect(f'file:{p}?mode=ro',uri=True)
    names=[x[0] for x in con.execute("select name from sqlite_master where type='table' order by name")]
    counts={}
    for n in names:
        safe=n.replace('"','""')
        try: counts[n]=con.execute(f'SELECT count(*) FROM "{safe}"').fetchone()[0]
        except sqlite3.Error: pass
    con.close(); return {'bytes':p.stat().st_size,'tables':counts}

reprozip_artifacts={}
reprozip_environment={}
for c in cases:
    d=out/'reprozip'/c
    dbp=d/'trace'/'trace.sqlite3'; rpz=d/f'{c}.rpz'
    if not dbp.exists() or not rpz.exists(): raise SystemExit(f'missing ReproZip artifact for {c}')
    reprozip_artifacts[c]={'trace_db':sqlite_summary(dbp),'rpz_bytes':rpz.stat().st_size,'rpz_sha256':sha(rpz)}
    cfg=(d/'trace'/'config.yml').read_text().splitlines()
    begin=next(i for i,x in enumerate(cfg) if x.strip()=='environ:')
    end=next(i for i,x in enumerate(cfg[begin+1:],begin+1) if x.strip().startswith('inputs_outputs:'))
    reprozip_environment[c]={'environment_section_present':True,'serialized_entry_count':sum(1 for x in cfg[begin+1:end] if re.match(r'^ {4}[^ :][^:]*:',x))}

noobug_summary={}
for c in cases:
    p=out/'noobug'/f'{c}.sqlite'
    con=sqlite3.connect(f'file:{p}?mode=ro',uri=True)
    tables=[x[0] for x in con.execute("select name from sqlite_master where type='table' order by name")]
    status,exit_code,coverage,certainty=con.execute('select status,exit_code,process_coverage,result_certainty from runs').fetchone()
    observations=con.execute('select name,certainty from process_observations').fetchall()
    noobug_summary[c]={'db_bytes':p.stat().st_size,'tables':tables,'status':status,'exit_code':exit_code,'process_coverage':coverage,'result_certainty':certainty,'process_observation_count':len(observations),'observed_process_names':sorted({x[0] for x in observations})}
    con.close()

meta={
 'status':'completed_minimal_comparison',
 'tested_commit':'6d521fadecb4ff4a5bb7900db619ff4643d08619',
 'platform':'Ubuntu 26.04.1 in WSL2; Linux kernel 6.18.58.1-microsoft-standard-WSL2; x86_64; AMD Ryzen 3 7320U',
 'versions':{'python':'3.14.4','noobug':'0.1.0-dev linux/amd64','strace':'6.19','reprozip':'1.3.2','hyperfine':'1.19.0'},
 'provenance':{'strace':'Ubuntu apt package 6.19+ds-0ubuntu5','hyperfine':'Ubuntu apt package 1.19.0-2ubuntu1','reprozip':'Python package in /usr/lib/python3/dist-packages; version 1.3.2; originating installer/package could not be confirmed'},
 'sha256':{'fixture.py':sha(fixture/'fixture.py'),'data.txt':sha(fixture/'data.txt'),'noobug':sha(binary)},
 'scenarios':rows,'hyperfine':benchmarks,'resource_single_run':resource,
 'noobug_storage':noobug_summary,'reprozip_artifacts':reprozip_artifacts,'reprozip_environment_capture':reprozip_environment,
 'notes':['All six expected exit codes matched for direct, NOOBUG, strace, and ReproZip trace; ReproZip pack returned zero for each.','Direct, NOOBUG, and strace stdout/stderr were byte-identical; ReproZip fixture output matched after stripping tool notices.','Primary mode timing is a 30-run interleaved Hyperfine comparison; ReproZip pack was measured separately.','Hyperfine reported outliers; CPU and memory values are single-run GNU time samples, directional rather than robust.','Full raw captures remain in private WSL storage and are indexed by hashes.']
}
(public/'comparison-results.json').write_text(json.dumps(meta,indent=2)+'\n')
(public/'exit-codes.tsv').write_text((out/'exit-codes.tsv').read_text())
(public/'results.csv').write_text((out/'results.csv').read_text())
sum_lines=[]
for p in sorted(public.iterdir()):
    if p.is_file() and p.name!='SHA256SUMS': sum_lines.append(f'{sha(p)}  {p.name}')
(public/'SHA256SUMS').write_text('\n'.join(sum_lines)+'\n')
print(json.dumps({'rows':len(rows),'benchmarks':benchmarks,'reprozip_pack_bytes':{k:v['rpz_bytes'] for k,v in reprozip_artifacts.items()},'resource_single_run':resource,'public_results':str(public/'comparison-results.json')},indent=2))
