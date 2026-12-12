#!/usr/bin/env python3
"""Render the final comparison from saved measurements; no benchmarks rerun."""
import json
from pathlib import Path
import re
import statistics

root = Path(__file__).resolve().parent
output = root / 'results/benchmark-audit-2026-12-02'
engines = ['goja', 'moejs', 'ekuma']
resources = json.loads((output/'extensions/resources-summary.json').read_text())
raw = (output/'compile-bench.txt').read_text()
compiled = []
for extension in ['bilibili', 'youtube', 'twitter']:
    for engine in engines:
        samples = [float(x) for x in re.findall(
            r'^BenchmarkCompileBundle/'+extension+'/'+engine+r'\s+\d+\s+([\d.]+) ns/op', raw, re.M)]
        if len(samples) != 5:
            raise RuntimeError(f'Expected five compile samples: {extension}/{engine}')
        compiled.append(dict(extension=extension, engine=engine, samples=5,
                             ns_per_op=statistics.median(samples)))
(output/'compile-summary.json').write_text(json.dumps(compiled, indent=2)+'\n')

table = ['| 场景 | 阶段 / 指标（越低越好） | goja | moejs v0.1.1 | Ekuma v0.3.0 | 最快者相对 goja |',
         '| --- | --- | ---: | ---: | ---: | --- |']
names = {'bilibili':'B 站', 'youtube':'YouTube', 'twitter':'Twitter'}
for mode, title, count in [('cold','冷执行：新环境＋编译加载＋解析，CPU ms/次',20),
                           ('compile','仅编译 bundle，墙钟 ms/次',0),
                           ('cached','缓存 bundle 编译产物＋新环境，CPU ms/次',20),
                           ('warm','复用已加载环境＋预编译调用，CPU ms/次',200)]:
    for ext, name in names.items():
        if mode == 'compile':
            values = {r['engine']:r['ns_per_op']/1e6 for r in compiled if r['extension']==ext}
        else:
            values = {r['engine']:r['cpu_ns_per_op']/1e6 for r in resources
                      if (r['extension'],r['mode'],r['count'])==(ext,mode,count)}
        if set(values) != set(engines):
            raise RuntimeError(f'Missing {ext}/{mode}')
        winner = min(values, key=values.get)
        label = {'goja':'goja','moejs':'moejs','ekuma':'Ekuma'}[winner]
        cells = [f'{values[e]:.3f}' for e in engines]
        table.append(f'| {name} | {title} | '+ ' | '.join(cells)+f' | {label}，{values["goja"]/values[winner]:.2f}× |')

standard = json.loads((output/'standard-summary.json').read_text())
for row in standard['aggregate']:
    values = row['geomean_relative_time_to_ekuma']
    suite = 'V8 v7，10 项' if row['suite']=='V8' else 'QuickJS microbench，共同通过的 73/74 项'
    cells = [f'{values[e]:.2f}' for e in engines]
    table.append(f'| {suite} | 通用 JS 热执行，相对耗时指数 | '+' | '.join(cells)+f' | Ekuma，{values["goja"]:.2f}× |')
text = '\n'.join(table)+'\n'
(output/'comparison.md').write_text(text)
report = root/'BENCHMARKS.md'
if report.exists():
    content = report.read_text()
    content, n = re.subn(r'(?s)<!-- BEGIN comparison -->.*?<!-- END comparison -->',
                         '<!-- BEGIN comparison -->\n'+text+'<!-- END comparison -->', content)
    if n != 1:
        raise RuntimeError('Missing unique report table markers')
    report.write_text(content)
print(text)
