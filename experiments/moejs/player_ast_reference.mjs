// Correctness reference: unmodified Player.create, same real source, no network.
import { readFileSync, writeFileSync } from 'node:fs';
import { createHash } from 'node:crypto';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const root = path.dirname(fileURLToPath(import.meta.url));
const upstream = process.argv[2];
if (!upstream) throw new Error('Pass the pinned extension checkout directory');
const manifest = JSON.parse(readFileSync(path.join(root, 'results/player-ast-2026-12-02/sources.json')));
const { Player } = await import(pathToFileURL(path.resolve(upstream, 'node_modules/youtubei.js/dist/src/platform/web.js')).href);
const source = readFileSync(path.join(root, 'testdata/player/base.js'), 'utf8');
if (createHash('sha256').update(source).digest('hex') !== manifest.sha256) throw new Error('Player source mismatch');
const player = await Player.create(undefined, async () => new Response(source), undefined, manifest.player_id);
const result = {
  player_id: player.player_id,
  signature_timestamp: player.signature_timestamp,
  exported: player.data.exported,
  output_bytes: Buffer.byteLength(player.data.output),
  output_sha256: createHash('sha256').update(player.data.output).digest('hex'),
};
writeFileSync(path.join(root, 'results/player-ast-2026-12-02/player-create-reference.json'), JSON.stringify(result, null, 2) + '\n');
console.log(JSON.stringify(result, null, 2));
