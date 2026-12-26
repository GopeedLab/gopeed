#!/usr/bin/env python3
"""Fetch the fixed real player input and build the locked extraction libraries."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import urllib.request

root = Path(__file__).resolve().parent
parser = argparse.ArgumentParser()
parser.add_argument('--extension-dir', required=True, type=Path)
args = parser.parse_args()
upstream = args.extension_dir.resolve()
manifest = json.loads((root/'results/player-ast-2026-12-02/sources.json').read_text())
revision = subprocess.check_output(['git','rev-parse','HEAD'],cwd=upstream,text=True).strip()
if revision!=manifest['extension_commit']:
    raise RuntimeError('Checkout the pinned extension commit first: '+manifest['extension_commit'])
lock = upstream/'package-lock.json'
if hashlib.sha256(lock.read_bytes()).hexdigest()!=manifest['extension_lock_sha256']:
    raise RuntimeError('Extension lock file checksum mismatch')
for name, expected in manifest['packages'].items():
    actual = json.loads((upstream/'node_modules'/name/'package.json').read_text())
    if actual['version']!=expected['version']:
        raise RuntimeError('Run npm ci --ignore-scripts in the extension checkout: '+name)
data = root/'testdata/player'
data.mkdir(parents=True,exist_ok=True)
source = data/'base.js'
if not source.exists() or hashlib.sha256(source.read_bytes()).hexdigest()!=manifest['sha256']:
    req = urllib.request.Request(manifest['url'],headers={'User-Agent':'Mozilla/5.0'})
    body = urllib.request.urlopen(req,timeout=60).read()
    if hashlib.sha256(body).hexdigest()!=manifest['sha256']:
        raise RuntimeError('Player checksum changed; do not silently benchmark a different workload')
    source.write_bytes(body)
env = {**os.environ,'GOPEED_YOUTUBE_SOURCE':str(upstream)}
subprocess.run(['node',str(upstream/'node_modules/webpack-cli/bin/cli.js'),
                '--config',str(root/'player_ast_webpack.cjs')],cwd=root,env=env,check=True)
metadata = dict(extension_commit=revision,
                node=subprocess.check_output(['node','--version'],text=True).strip(),
                library_sha256=hashlib.sha256((data/'ast.js').read_bytes()).hexdigest(),
                player_sha256=hashlib.sha256(source.read_bytes()).hexdigest())
(root/'results/player-ast-2026-12-02/build.json').write_text(json.dumps(metadata,indent=2)+'\n')
print(json.dumps(metadata,indent=2))
