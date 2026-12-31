#!/usr/bin/env python3
"""Run the actual YouTube.js AST extraction in isolated, bounded processes."""
import argparse
import json
import os
from pathlib import Path
import re
import statistics
import subprocess
import time

root = Path(__file__).resolve().parent
os.chdir(root)
parser = argparse.ArgumentParser()
parser.add_argument('--rounds', type=int, default=3)
parser.add_argument('--report-only', action='store_true')
args = parser.parse_args()
output = root/'results/player-ast-2026-12-02'
output.mkdir(parents=True, exist_ok=True)
engines = ['goja', 'moejs', 'ekuma', 'wkwebview']
if not args.report_only:
    records = []
    for repeat in range(args.rounds):
        for engine in engines[repeat:]+engines[:repeat]:
            result = output/f'{engine}-{repeat+1}.json'
            result.unlink(missing_ok=True)
            env = {**os.environ, 'GOMAXPROCS':'1','GOGC':'100','GOMEMLIMIT':'off',
                   'GOPEED_PLAYER_WORKER':'1','PLAYER_ENGINE':engine,'PLAYER_OUTPUT':str(result)}
            command = (['bin/player-webview','--output',str(result)] if engine=='wkwebview' else
                       ['bin/player-ast.test','-test.run=^TestPlayerASTWorker$','-test.v','-test.timeout=180s'])
            status = 'ok'
            with (output/f'{engine}-{repeat+1}.txt').open('w') as log:
                p = subprocess.Popen(command, env=env, stdout=log, stderr=subprocess.STDOUT)
                started = time.monotonic()
                while p.poll() is None:
                    time.sleep(.2)
                    ps = subprocess.run(['ps','-o','rss=','-p',str(p.pid)],capture_output=True,text=True)
                    rss = int(ps.stdout.strip() or '0')*1024
                    if engine!='wkwebview' and rss>2*1024**3:
                        status='rss-limit-2GiB';p.kill();break
                    if time.monotonic()-started>185:
                        status='timeout';p.kill();break
                code = p.wait()
            record = dict(engine=engine,round=repeat+1,status=status,exit_code=code)
            if status=='ok' and code==0 and result.exists():
                record.update(json.loads(result.read_text()))
            else:
                if status=='ok':record['status']='failed'
            records.append(record)
            (output/'runs.json').write_text(json.dumps(records,indent=2)+'\n')
            print(f'{engine} round={repeat+1}: {record["status"]}, seconds={record.get("wall_seconds")}',flush=True)
else:
    records = json.loads((output/'runs.json').read_text())

if len(records)!=args.rounds*len(engines):
    raise RuntimeError('Incomplete run set; do not publish partial medians')
reference = json.loads((output/'player-create-reference.json').read_text())
for record in records:
    if record['status']=='ok':
        for key in ['output_sha256','output_bytes','signature_timestamp','exported']:
            if record['result'][key]!=reference[key]:
                raise RuntimeError(f'Player.create reference mismatch: {record["engine"]}/{key}')
hashes = {r['result']['output_sha256'] for r in records if r['status']=='ok'}
if len(hashes)!=1:
    raise RuntimeError(f'Extraction output mismatch: {hashes}')
rows = []
for engine in engines:
    group = [r for r in records if r['engine']==engine and r['status']=='ok']
    row = dict(engine=engine,successful_runs=len(group),attempted_runs=sum(r['engine']==engine for r in records))
    if group:
        for key in ['setup_seconds','wall_seconds','total_seconds','parse_seconds','analyze_seconds','extract_seconds','cpu_seconds','peak_rss_bytes']:
            if all(key in r for r in group):row[key]=statistics.median(r[key] for r in group)
        row['wall_min_seconds']=min(r['wall_seconds'] for r in group)
        row['wall_max_seconds']=max(r['wall_seconds'] for r in group)
        row['setup_plus_ast_seconds']=statistics.median(r['setup_seconds']+r['wall_seconds'] for r in group)
        row['clone_implementation']=group[0]['clone_implementation']
    rows.append(row)
summary=dict(results=rows,output_sha256=next(iter(hashes)),failures=[r for r in records if r['status']!='ok'])
(output/'summary.json').write_text(json.dumps(summary,indent=2)+'\n')
by_engine = {row['engine']:row for row in rows}
table = ['| 阶段，单位：秒 | goja | moejs v0.1.1 | Ekuma v0.3.0 | 原生 WKWebView |',
         '| --- | ---: | ---: | ---: | ---: |']
for label,key in [('构建 AST','parse_seconds'),('分析依赖及匹配目标','analyze_seconds'),
                  ('生成提取代码','extract_seconds'),('AST 与提取总耗时','wall_seconds'),
                  ('工具库及环境准备','setup_seconds'),('环境准备＋AST','setup_plus_ast_seconds')]:
    cells = [f'{by_engine[e][key]:.3f}' if key in by_engine[e] else '未完成' for e in engines]
    table.append('| '+label+' | '+' | '.join(cells)+' |')
markdown = '\n'.join(table)+'\n'
(output/'comparison.md').write_text(markdown)
report = root/'PLAYER_AST.md'
content,n = re.subn(r'(?s)<!-- BEGIN player-table -->.*?<!-- END player-table -->',
                   '<!-- BEGIN player-table -->\n'+markdown+'<!-- END player-table -->',report.read_text())
if n!=1:raise RuntimeError('Missing unique player table marker')
report.write_text(content)
print(json.dumps(summary,indent=2))
