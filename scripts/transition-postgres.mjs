import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { closeSync, mkdirSync, openSync } from 'node:fs';
import { dirname, isAbsolute, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { parseArgs } from 'node:util';

// Operator-only copy into an empty, isolated destination. Never drops source data,
// changes .env, or switches clients. Quiesce writers before invoking this command.
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const { values } = parseArgs({
  options: Object.fromEntries(
    [
      'source-container',
      'source-user',
      'source-db',
      'target-container',
      'target-user',
      'target-db',
      'output',
    ].map((key) => [key, { type: 'string' }]),
  ),
});
for (const key of [
  'source-container',
  'source-user',
  'source-db',
  'target-container',
  'target-user',
  'target-db',
]) {
  assert.match(
    values[key] ?? '',
    /^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/,
    `Explicit valid --${key} required`,
  );
}
assert.notEqual(
  values['source-container'],
  values['target-container'],
  'Use separate source and target containers',
);
assert.ok(
  values.output,
  '--output required: new private dump file under .cache/',
);
const output = resolve(root, values.output);
const within = relative(resolve(root, '.cache'), output);
assert.ok(
  within && !within.startsWith('..') && !isAbsolute(within),
  'Dump must be under ignored .cache/',
);

function docker(args, stdio) {
  const result = spawnSync('docker', args, {
    encoding: 'utf8',
    maxBuffer: 64 * 1024 * 1024,
    stdio,
  });
  if (result.error) throw result.error;
  // Do not print database contents, credentials or SQL error context.
  assert.equal(
    result.status,
    0,
    `Docker ${args[0]} failed; source retained, do not switch clients`,
  );
  return result.stdout?.trim() ?? '';
}
const connection = (side) => [
  '-U',
  values[`${side}-user`],
  '-d',
  values[`${side}-db`],
];
const sql = (side, query) =>
  docker([
    'exec',
    values[`${side}-container`],
    'psql',
    ...connection(side),
    '-XAt',
    '-v',
    'ON_ERROR_STOP=1',
    '-c',
    query,
  ]);
function snapshot(side) {
  const names = sql(
    side,
    "SELECT tablename FROM pg_tables WHERE schemaname='public' ORDER BY tablename",
  )
    .split('\n')
    .filter(Boolean);
  return Object.fromEntries(
    names.map((name) => {
      assert.match(name, /^[a-z_]+$/);
      return [
        name,
        sql(
          side,
          `SELECT count(*) || ':' || md5(coalesce(string_agg(row_hash, '' ORDER BY row_hash), '')) FROM (SELECT md5(to_jsonb(t)::text) row_hash FROM public."${name}" t) rows`,
        ),
      ];
    }),
  );
}

assert.equal(
  sql(
    'target',
    "SELECT count(*) FROM pg_tables WHERE schemaname NOT IN ('pg_catalog','information_schema')",
  ),
  '0',
  'Target must have no user tables; never merge two databases',
);
const before = snapshot('source');
assert.ok(
  before.schema_migrations,
  'Source must be a migrated application database',
);
assert.equal(
  sql('source', 'SELECT count(*) FROM schema_migrations WHERE dirty'),
  '0',
  'Source migration must be clean',
);
mkdirSync(dirname(output), { recursive: true, mode: 0o700 });
const dump = openSync(output, 'wx', 0o600);
try {
  docker(
    [
      'exec',
      values['source-container'],
      'pg_dump',
      ...connection('source'),
      '--format=custom',
      '--no-owner',
      '--no-acl',
    ],
    ['ignore', dump, 'pipe'],
  );
} finally {
  closeSync(dump);
}
assert.deepEqual(
  snapshot('source'),
  before,
  'Source changed during dump; keep clients stopped and start again with a new dump',
);
const input = openSync(output, 'r');
try {
  docker(
    [
      'exec',
      '-i',
      values['target-container'],
      'pg_restore',
      ...connection('target'),
      '--single-transaction',
      '--exit-on-error',
      '--no-owner',
      '--no-acl',
    ],
    [input, 'pipe', 'pipe'],
  );
} finally {
  closeSync(input);
}
assert.deepEqual(
  snapshot('target'),
  before,
  'Restored data differs; do not switch clients',
);
assert.deepEqual(
  snapshot('source'),
  before,
  'Source changed during restore; do not switch clients',
);
console.log(
  `PASS: copied and verified ${Object.keys(before).length} tables, including migration history. Source and private dump retained. Client cutover is a separate operator step.`,
);
