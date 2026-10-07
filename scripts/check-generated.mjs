import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const output = join(root, 'backend', 'internal', 'platform', 'dbgen');
function snapshot() {
  return Object.fromEntries(
    readdirSync(output)
      .sort()
      .map((name) => [
        name,
        readFileSync(join(output, name), 'utf8').replaceAll('\r\n', '\n'),
      ]),
  );
}
const before = snapshot();
const result = spawnSync(process.execPath, ['scripts/dev.mjs', 'generate'], {
  cwd: root,
  stdio: 'inherit',
});
if (result.error) throw result.error;
assert.equal(result.status, 0, 'sqlc generation failed');
assert.deepEqual(
  snapshot(),
  before,
  'sqlc output changed; review and commit regenerated files',
);
console.log('sqlc generation is reproducible.');
