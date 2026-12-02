#!/usr/bin/env python3
"""Same-source hot JS benchmarks in isolated, rotated, memory-bounded processes."""
import argparse
import json
import math
import os
from pathlib import Path
import re
import statistics
import subprocess
import tempfile
import time

root=Path(__file__).resolve().parent
os.chdir(root)
parser=argparse.ArgumentParser()
parser.add_argument('--rounds',type=int,default=3)
parser.add_argument('--suite',nargs='+',choices=['V8','Micro'],default=['V8','Micro'])
parser.add_argument('--v8-time',default='250ms')
parser.add_argument('--micro-time',default='100ms')
parser.add_argument('--report-only',action='store_true')
parser.add_argument('--output-dir',type=Path,default=Path('results/benchmark-audit-2026-12-02'))
args=parser.parse_args()
output=root/args.output_dir
output.mkdir(parents=True,exist_ok=True)
engines=['goja','moejs','ekuma']
manifest=json.loads((output/'suite-cases.json').read_text()) if args.report_only else None
if not args.report_only:
    (root/'bin').mkdir(exist_ok=True)
    binary=root/'bin/standard.test'
    subprocess.run(['go','test','-pgo=off','-c','-o',str(binary)],check=True)
    micro=(root/'testdata/standard/microbench/microbench.js').read_text()
    block=re.search(r'var test_list = \[(.*?)\];',micro,re.S).group(1)
    names=[x.strip() for x in block.split(',') if x.strip()]
    names+=re.findall(r'test_list\.push\((\w+)\);',micro)
    names=[x for x in names if x!='sort_bench']
    manifest={'V8':['Richards','DeltaBlue','Encrypt','Decrypt','RayTrace','Earley','Boyer','RegExp','Splay','NavierStokes'],'Micro':names}
    assert len(names)==74
    (output/'suite-cases.json').write_text(json.dumps(manifest,indent=2)+'\n')
    records=[]
    with (output/'standard-raw.txt').open('w') as raw:
        for suite in args.suite:
            for round_id in range(args.rounds):
                for case_id,name in enumerate(manifest[suite]):
                    rotation=(round_id+case_id)%len(engines)
                    for engine in engines[rotation:]+engines[:rotation]:
                        env={**os.environ,'GOMAXPROCS':'1','GOGC':'100','GOMEMLIMIT':'off','GOPEED_STANDARD_ENGINE':engine}
                        duration=args.v8_time if suite=='V8' else args.micro_time
                        command=[str(binary),'-test.run=^$','-test.bench=^BenchmarkStandard'+suite+'$/^'+name+'$',
                                 '-test.benchtime='+duration,'-test.timeout=55s']
                        status='ok'
                        with tempfile.TemporaryFile(mode='w+') as capture:
                            p=subprocess.Popen(command,env=env,stdout=capture,stderr=subprocess.STDOUT)
                            started=time.monotonic()
                            peak=0
                            while p.poll() is None:
                                time.sleep(0.2)
                                ps=subprocess.run(['ps','-o','rss=','-p',str(p.pid)],capture_output=True,text=True)
                                if ps.returncode==0 and ps.stdout.strip():
                                    peak=max(peak,int(ps.stdout.strip())*1024)
                                if peak>1024**3:
                                    status='rss-limit';p.kill();break
                                if time.monotonic()-started>65:
                                    status='timeout';p.kill();break
                            p.wait()
                            capture.seek(0);text=capture.read()
                        raw.write(f'\n{suite}/{name}/{engine} round={round_id+1} status={status}\n{text}')
                        raw.flush()
                        match=re.search(r'^BenchmarkStandard'+suite+'/'+re.escape(name)+r'(?:-\d+)?\s+(\d+)\s+([\d.]+) ns/op',text,re.M)
                        if p.returncode!=0 or not match:
                            if status=='ok':status='failed'
                        record=dict(suite=suite,case=name,engine=engine,round=round_id+1,status=status,peak_rss_bytes=peak)
                        if match and status=='ok':record.update(iterations=int(match[1]),ns_per_op=float(match[2]))
                        else:record['error']=text[-4000:]
                        records.append(record)
                        (output/'standard.json').write_text(json.dumps(records,indent=2)+'\n')
                        message=f'{suite}/{name}/{engine} round={round_id+1}: {status}'
                        if match:message+=f' {float(match[2]):g} ns/op'
                        print(message,flush=True)
else:
    records=json.loads((output/'standard.json').read_text())

summary=[]
aggregate=[]
for suite in args.suite:
    successful={}
    for name in manifest[suite]:
        groups={e:[r for r in records if(r['suite'],r['case'],r['engine'],r['status'])==(suite,name,e,'ok')] for e in engines}
        if any(len(groups[e])!=args.rounds for e in engines):continue
        medians={e:statistics.median(r['ns_per_op'] for r in groups[e]) for e in engines}
        ratios={e:statistics.median(next(r['ns_per_op'] for r in groups[e] if r['round']==i)/next(r['ns_per_op'] for r in groups['ekuma'] if r['round']==i) for i in range(1,args.rounds+1)) for e in engines}
        summary.append(dict(suite=suite,case=name,median_ns=medians,relative_time_to_ekuma=ratios))
        successful[name]=ratios
    if successful:
        geo={e:math.exp(statistics.mean(math.log(g[e]) for g in successful.values())) for e in engines}
        aggregate.append(dict(suite=suite,paired_cases=len(successful),total_cases=len(manifest[suite]),geomean_relative_time_to_ekuma=geo))
pairwise=[]
for suite in args.suite:
    ratios=[]
    for name in manifest[suite]:
        groups={e:[r for r in records if(r['suite'],r['case'],r['engine'],r['status'])==(suite,name,e,'ok')] for e in ['moejs','ekuma']}
        if any(len(v)!=args.rounds for v in groups.values()):continue
        ratios.append(statistics.median(next(r['ns_per_op'] for r in groups['moejs'] if r['round']==i)/next(r['ns_per_op'] for r in groups['ekuma'] if r['round']==i) for i in range(1,args.rounds+1)))
    if ratios:pairwise.append(dict(suite=suite,paired_cases=len(ratios),moejs_time_over_ekuma=math.exp(statistics.mean(math.log(x) for x in ratios))))
(output/'standard-summary.json').write_text(json.dumps(dict(aggregate=aggregate,cases=summary,moejs_ekuma_pairwise=pairwise,failures=[r for r in records if r['status']!='ok']),indent=2)+'\n')
print(json.dumps(aggregate,indent=2),flush=True)
