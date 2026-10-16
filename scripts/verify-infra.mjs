import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';
import { parseEnv } from 'node:util';
import { setTimeout as delay } from 'node:timers/promises';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
// Every run owns a new Compose project, volume, container and image tag.
// Cleanup must never use the developer's default Compose project or volume.
const project = `lame-verify-${randomBytes(6).toString('hex')}`;
const scratch = join(root, '.cache', project);
mkdirSync(scratch, { recursive: true });
const template = readFileSync(join(root, '.env.example'), 'utf8');
const content = template.replace(
  'replace-with-a-local-random-password',
  randomBytes(24).toString('hex'),
);
const settings = parseEnv(content);
assert.ok(
  settings.POSTGRES_PASSWORD &&
    !settings.POSTGRES_PASSWORD.includes('replace-'),
);
const envFile = join(scratch, '.env');
writeFileSync(envFile, content, { mode: 0o600, flag: 'wx' });
const env = { ...process.env };
// Exercise .env.example without inheriting local connection/Compose overrides.
for (const key of Object.keys(env)) {
  if (
    /^(POSTGRES_|PG|COMPOSE_|DATABASE_URL$|TEST_DATABASE_URL$|HTTP_ADDR$)/.test(
      key,
    )
  )
    delete env[key];
}
// The only template override is an ephemeral loopback port to avoid collisions.
env.POSTGRES_PORT = '0';
const composeArgs = [
  'compose',
  '--project-name',
  project,
  '--env-file',
  envFile,
  '-f',
  join(root, 'compose.yaml'),
];
const image = `lame-api:${project}`;
const container = `${project}-api`;
let databaseStarted = false;
let imageBuilt = false;
let apiStarted = false;
const transitionTarget = `${project}-transition`;
let transitionStarted = false;

function run(
  executable,
  args,
  { capture = false, cwd = root, extraEnv = {} } = {},
) {
  const result = spawnSync(executable, args, {
    cwd,
    env: { ...env, ...extraEnv },
    encoding: 'utf8',
    stdio: capture ? 'pipe' : 'inherit',
    timeout: 600_000,
  });
  if (result.error) throw result.error;
  if (result.status !== 0) {
    if (capture) console.error(result.stderr);
    throw new Error(`${executable} failed (${result.status})`);
  }
  return result.stdout?.trim() ?? '';
}
const compose = (args, options) =>
  run('docker', [...composeArgs, ...args], options);
const sql = (query) =>
  compose(
    [
      'exec',
      '-T',
      'postgres',
      'psql',
      '-U',
      settings.POSTGRES_USER,
      '-d',
      settings.POSTGRES_DB,
      '-At',
      '-v',
      'ON_ERROR_STOP=1',
      '-c',
      query,
    ],
    { capture: true },
  );
const migrate = (...args) => compose(['run', '--rm', 'migrate', ...args]);
async function health(base, path, status, bodyStatus) {
  for (let attempt = 0; attempt < 30; attempt++) {
    try {
      const response = await fetch(`${base}${path}`, {
        signal: AbortSignal.timeout(4_000),
      });
      assert.equal(response.status, status);
      assert.deepEqual(await response.json(), { status: bodyStatus });
      assert.match(response.headers.get('x-request-id'), /^[a-f0-9]{32}$/);
      return;
    } catch (error) {
      if (attempt === 29) throw error;
      await delay(300);
    }
  }
}

try {
  console.log(`Fresh infrastructure verification: ${project}`);
  compose(['config', '--quiet']);
  assert.equal(
    run(
      'docker',
      [
        'volume',
        'ls',
        '--filter',
        `label=com.docker.compose.project=${project}`,
        '--format',
        '{{.Name}}',
      ],
      { capture: true },
    ),
    '',
  );
  databaseStarted = true;
  compose(['up', '-d', '--wait', '--wait-timeout', '90', 'postgres']);
  assert.equal(
    sql("SELECT count(*) FROM pg_tables WHERE schemaname='public'"),
    '0',
    'database must start empty',
  );
  console.log(
    `PostgreSQL ${sql('SHOW server_version')}: fresh empty database confirmed.`,
  );
  migrate('up');
  const version = sql('SELECT version FROM schema_migrations WHERE NOT dirty');
  assert.match(version, /^\d+$/);
  assert.equal(
    sql(
      "SELECT string_agg(tablename, ',' ORDER BY tablename) FROM pg_tables WHERE schemaname='public' AND tablename <> 'schema_migrations'",
    ),
    'businesses,customer_payment_operations,customer_receivable_cutovers,customer_receivable_effects,customer_receivable_entries,inventory_cutovers,inventory_device_grants,inventory_excluded_versions,inventory_movements,inventory_operation_audit,inventory_operations,inventory_security_events,inventory_sources,memberships,purchase_adjustment_assignments,purchase_adjustment_lines,purchase_adjustments,purchase_audit_events,purchase_device_grants,purchase_draft_lines,purchase_entry_assignments,purchase_operations,purchase_price_segments,purchase_price_versions,purchase_security_events,purchase_source_entries,purchase_source_versions,purchase_version_entries,purchase_version_lines,purchase_versions,purchases,sales,sales_api_operations,sales_customer_versions,sales_customers,sales_device_grants,sales_draft_segments,sales_drafts,sales_final_receipts,sales_finals,sales_reviews,sales_security_events,supplier_finance_device_grants,supplier_finance_operations,supplier_finance_security_events,supplier_financial_cutovers,supplier_financial_effects,supplier_financial_history,supplier_ledger_entries,supplier_opening_positions,users,weighing_catalog,weighing_corrections,weighing_devices,weighing_entries,weighing_operations,weighing_sessions',
  );
  const address = compose(['port', 'postgres', '5432'], { capture: true });
  const credentials = `${encodeURIComponent(settings.POSTGRES_USER)}:${encodeURIComponent(settings.POSTGRES_PASSWORD)}`;
  const databaseName = encodeURIComponent(settings.POSTGRES_DB);
  const testURL = `postgres://${credentials}@${address}/${databaseName}?sslmode=disable`;
  const integration = () =>
    process.argv.includes('--race')
      ? run(
          'docker',
          [
            'run',
            '--rm',
            '--network',
            `${project}_default`,
            '--mount',
            `type=bind,src=${root},dst=/workspace,readonly`,
            '-w',
            '/workspace/backend',
            '-e',
            'TEST_DATABASE_URL',
            '-e',
            'GOTOOLCHAIN=local',
            readFileSync(join(root, 'backend', 'Dockerfile'), 'utf8').match(
              /^FROM (\S+)/,
            )[1],
            'go',
            'test',
            '-race',
            '-tags=integration',
            '-count=1',
            './...',
          ],
          {
            extraEnv: {
              TEST_DATABASE_URL: `postgres://${credentials}@postgres:5432/${databaseName}?sslmode=disable`,
            },
          },
        )
      : run('go', ['test', '-tags=integration', '-count=1', './...'], {
          cwd: join(root, 'backend'),
          extraEnv: { TEST_DATABASE_URL: testURL },
        });
  integration();
  migrate('down', '-all');
  assert.equal(
    sql(
      "SELECT count(*) FROM pg_tables WHERE schemaname='public' AND tablename <> 'schema_migrations'",
    ),
    '0',
  );
  migrate('up');
  migrate('up');
  assert.equal(
    sql('SELECT version FROM schema_migrations WHERE NOT dirty'),
    version,
  );
  integration();
  // Rehearse the operator's database copy on isolated containers, including exact
  // integer values and retry refusal. Never use a developer's existing volume.
  sql(
    'CREATE TABLE brand_transition_probe (id uuid PRIMARY KEY, grams bigint, rupiah bigint, payload jsonb); INSERT INTO brand_transition_probe VALUES (\'00000000-0000-0000-0000-000000000001\', 9223372036854775807, 9007199254740993, \'{"operation_id":"retained"}\')',
  );
  // Read the resolved service image without printing Compose credentials.
  const serviceImage = compose(['config', '--images'], { capture: true })
    .split(/\r?\n/)
    .find((name) => name.startsWith('postgres:'));
  assert.ok(serviceImage);
  run(
    'docker',
    [
      'run',
      '-d',
      '--name',
      transitionTarget,
      '--network',
      `${project}_default`,
      '-e',
      'POSTGRES_USER=lame',
      '-e',
      'POSTGRES_DB=lame',
      '-e',
      'POSTGRES_PASSWORD',
      serviceImage,
    ],
    {
      capture: true,
      extraEnv: { POSTGRES_PASSWORD: settings.POSTGRES_PASSWORD },
    },
  );
  transitionStarted = true;
  for (let attempt = 0; ; attempt++) {
    const ready = spawnSync(
      'docker',
      [
        'exec',
        transitionTarget,
        'pg_isready',
        '-h',
        '127.0.0.1',
        '-U',
        'lame',
        '-d',
        'lame',
      ],
      { stdio: 'ignore' },
    );
    if (ready.status === 0) break;
    assert.ok(attempt < 60, 'transition target must become ready');
    await delay(500);
  }
  const sourceContainer = compose(['ps', '-q', 'postgres'], { capture: true });
  const transitionArgs = [
    'scripts/transition-postgres.mjs',
    '--source-container',
    sourceContainer,
    '--source-user',
    settings.POSTGRES_USER,
    '--source-db',
    settings.POSTGRES_DB,
    '--target-container',
    transitionTarget,
    '--target-user',
    'lame',
    '--target-db',
    'lame',
    '--output',
    join(scratch, 'transition.dump'),
  ];
  run(process.execPath, transitionArgs);
  const retry = spawnSync(process.execPath, transitionArgs, {
    cwd: root,
    encoding: 'utf8',
  });
  assert.notEqual(
    retry.status,
    0,
    'must refuse a nonempty destination on repeat',
  );
  assert.match(retry.stderr, /Target must have no user tables/);
  assert.equal(
    sql('SELECT rupiah FROM brand_transition_probe'),
    '9007199254740993',
  );
  sql('DROP TABLE brand_transition_probe');
  console.log(
    'PASS: brand database copy preserves exact values and refuses a nonempty destination.',
  );
  run('docker', ['build', '-t', image, 'backend']);
  imageBuilt = true;
  run(
    'docker',
    [
      'run',
      '-d',
      '--name',
      container,
      '--network',
      `${project}_default`,
      '-p',
      '127.0.0.1::8080',
      '-e',
      'DATABASE_URL',
      image,
    ],
    {
      capture: true,
      extraEnv: {
        DATABASE_URL: `postgres://${credentials}@postgres:5432/${databaseName}?sslmode=disable`,
      },
    },
  );
  apiStarted = true;
  const port = run(
    'docker',
    [
      'inspect',
      '--format',
      '{{(index (index .NetworkSettings.Ports "8080/tcp") 0).HostPort}}',
      container,
    ],
    { capture: true },
  );
  const base = `http://127.0.0.1:${port}`;
  assert.equal(
    run('docker', ['inspect', '--format', '{{.Config.User}}', container], {
      capture: true,
    }).split(':')[0],
    '65532',
  );
  await health(base, '/healthz', 200, 'ok');
  await health(base, '/livez', 200, 'ok');
  assert.equal((await fetch(`${base}/purchases`)).status, 404);
  assert.equal((await fetch(`${base}/v1/purchases`)).status, 401);
  assert.equal(
    (await fetch(`${base}/v1/supplier-finance/capabilities`)).status,
    401,
  );
  compose(['stop', 'postgres']);
  await health(base, '/healthz', 503, 'unavailable');
  await health(base, '/livez', 200, 'ok');
  compose(['up', '-d', '--wait', '--wait-timeout', '90', 'postgres']);
  await health(base, '/healthz', 200, 'ok');
  run('docker', ['stop', '--time', '15', container], { capture: true });
  assert.equal(
    run('docker', ['inspect', '--format', '{{.State.ExitCode}}', container], {
      capture: true,
    }),
    '0',
    'graceful API shutdown',
  );
  console.log(
    'PASS: fresh Compose startup, migration round trip/idempotency, integration, container build, health outage/recovery and graceful shutdown.',
  );
} finally {
  // All names above are generated here, never taken from user input or .env.
  const failures = [];
  for (const [needed, cleanup] of [
    [
      transitionStarted,
      () =>
        run('docker', ['rm', '-f', '-v', transitionTarget], { capture: true }),
    ],
    [
      apiStarted,
      () => run('docker', ['rm', '-f', container], { capture: true }),
    ],
    [databaseStarted, () => compose(['down', '--volumes', '--remove-orphans'])],
    [
      imageBuilt,
      () => run('docker', ['image', 'rm', image], { capture: true }),
    ],
  ]) {
    if (needed) {
      try {
        cleanup();
      } catch (error) {
        failures.push(error.message);
      }
    }
  }
  if (failures.length)
    throw new Error(`Cleanup failed for ${project}: ${failures.join('; ')}`);
}
