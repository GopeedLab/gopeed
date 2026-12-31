#!/usr/bin/env python3
"""Build interpreter probes and real CLI coexistence; never fake a replacement."""
import argparse
import gzip
import json
import os
from pathlib import Path
import subprocess
import tempfile

root = Path(__file__).resolve().parent
os.chdir(root)
parser = argparse.ArgumentParser()
parser.add_argument('--output-dir',type=Path,default=Path('results'))
parser.add_argument('--engines',nargs='+',choices=['goja','moejs','ekuma'],default=['goja','moejs','ekuma'])
args = parser.parse_args()
results = root/args.output_dir
results.mkdir(parents=True,exist_ok=True)
output = root/'bin'
output.mkdir(exist_ok=True)
rows = []

def record(path,scope,target,engine):
    data=path.read_bytes()
    rows.append(dict(scope=scope,target=f'{target[0]}/{target[1]}',engine=engine,
                     bytes=len(data),gzip_bytes=len(gzip.compress(data,mtime=0))))
    (results/'size.json').write_text(json.dumps(rows,indent=2)+'\n')
    print(rows[-1],flush=True)

for target in [('darwin','arm64'),('linux','amd64'),('windows','amd64'),('android','arm64')]:
    env={**os.environ,'GOOS':target[0],'GOARCH':target[1],'CGO_ENABLED':'0'}
    engines=list(args.engines)
    if target==('darwin','arm64') and 'ekuma' in engines:
        engines.append('ekuma-intl')
    for engine in engines:
        path=output/f'{target[0]}-{target[1]}-{engine}'
        cmd=['go','build','-trimpath','-pgo=off','-ldflags=-s -w','-o',str(path)]
        tags={'moejs':'moejs','ekuma':'ekuma','ekuma-intl':'ekuma,intl'}.get(engine)
        if tags:cmd += ['-tags='+tags]
        subprocess.run(cmd+['./cmd/engine-size'],env=env,check=True)
        record(path,'interpreter-only',target,engine)

moe_source='''package main
import (
 "github.com/MoeForge/moejs"
 "github.com/MoeForge/moejs/eventloop"
 "github.com/MoeForge/moejs/webapi"
)
func init() {
 rt:=moejs.NewRuntime(moejs.Options{MutableIntrinsics:true})
 l,e:=eventloop.New(rt,eventloop.Options{});if e!=nil{panic(e)}
 api,e:=webapi.Install(l,webapi.Options{});if e!=nil{panic(e)}
 s,e:=moejs.CompileScript("probe","1+1");if e!=nil{panic(e)}
 _,e=rt.RunScript(s);if e!=nil{panic(e)}
 api.Close();l.Terminate()
}
'''
ekuma_source='''package main
import (
 "context"
 "github.com/hajimehoshi/ekuma"
)
func init(){
 var vm ekuma.VM
 s,e:=vm.ParseScript("probe","1+1");if e!=nil{panic(e)}
 _,e=s.Evaluate(context.Background());if e!=nil{panic(e)}
}
'''
# Overlay only adds reachable code. Default production extension execution stays
# goja. Ekuma's CLI addition is core-only, excluding the unfinished host bridge.
with tempfile.TemporaryDirectory(prefix='gopeed-engine-size-') as temp:
    temp=Path(temp)
    overlays={}
    for name,source in [('moejs',moe_source),('ekuma',ekuma_source)]:
        extra=temp/(name+'.go');extra.write_text(source)
        overlay=temp/(name+'.json')
        overlay.write_text(json.dumps({'Replace':{str(root.parent.parent/'cmd/gopeed/engine_eval_link.go'):str(extra)}}))
        overlays[name]=overlay
    for target in [('darwin','arm64'),('linux','amd64'),('windows','amd64')]:
        env={**os.environ,'GOOS':target[0],'GOARCH':target[1],'CGO_ENABLED':'0'}
        variants=[('goja-production',None)]
        if 'moejs' in args.engines:variants.append(('goja-plus-moejs-webapi','moejs'))
        if 'ekuma' in args.engines:variants.append(('goja-plus-ekuma-core','ekuma'))
        for name,engine in variants:
            path=output/f'cli-{target[0]}-{target[1]}-{name}'
            cmd=['go','build','-mod=mod','-trimpath','-pgo=off','-tags=nosqlite','-ldflags=-s -w','-o',str(path)]
            if engine:cmd += ['-overlay',str(overlays[engine])]
            subprocess.run(cmd+['github.com/GopeedLab/gopeed/cmd/gopeed'],env=env,check=True)
            record(path,'real-cli',target,name)
subprocess.run(['go','mod','tidy'],check=True)
