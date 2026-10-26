import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import {
  existsSync,
  mkdirSync,
  readFileSync,
  writeFileSync,
  unlinkSync,
} from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';
import { parseEnv } from 'node:util';
import { createServer } from 'node:net';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
assert.match(
  process.env.ANDROID_SERIAL ?? '',
  /^emulator-\d+$/,
  'Set ANDROID_SERIAL to a disposable emulator',
);
const sdk = process.env.ANDROID_HOME || join(root, '.tools', 'android-sdk');
const adb = join(
  sdk,
  'platform-tools',
  process.platform === 'win32' ? 'adb.exe' : 'adb',
);
assert.ok(existsSync(adb), 'Android platform-tools required');
const project = `lame-purchase-android-${randomBytes(6).toString('hex')}`;
const scratch = join(root, '.cache', project);
mkdirSync(scratch, { recursive: true });
const content = readFileSync(join(root, '.env.example'), 'utf8').replace(
  'replace-with-a-local-random-password',
  randomBytes(24).toString('hex'),
);
const settings = parseEnv(content);
const envFile = join(scratch, '.env');
writeFileSync(envFile, content, { mode: 0o600, flag: 'wx' });
const env = { ...process.env };
const reliability = process.argv.includes('--reliability');
const finance = process.argv.includes('--finance');
const financeUi = process.argv.includes('--finance-ui');
const inventory = process.argv.includes('--inventory');
const sales = process.argv.includes('--sales');
const documents = process.argv.includes('--documents');
const ownerDaily = process.argv.includes('--owner-daily');
const volume = process.argv.includes('--volume');
const ui = process.argv.includes('--ui') || reliability || volume;
if (reliability) env.PURCHASE_RELIABILITY = '1';
if (volume) env.PURCHASE_VOLUME = '1';
if (ui) {
  const reservation = createServer();
  await new Promise((resolve, reject) => {
    reservation.once('error', reject);
    reservation.listen(0, '127.0.0.1', resolve);
  });
  env.ANDROID_API_PORT = String(reservation.address().port);
  env.PURCHASE_UI_API_PORT = env.ANDROID_API_PORT;
  await new Promise((resolve) => reservation.close(resolve));
}
for (const key of Object.keys(env))
  if (/^(POSTGRES_|PG|COMPOSE_|DATABASE_URL$|TEST_DATABASE_URL$)/.test(key))
    delete env[key];
env.POSTGRES_PORT = '0';
env.PURCHASE_TEST_ADB = adb;
function run(executable, args, cwd = root, capture = false) {
  const result = spawnSync(executable, args, {
    cwd,
    env,
    encoding: 'utf8',
    stdio: capture ? 'pipe' : 'inherit',
    timeout: ui ? 960_000 : 660_000,
  });
  if (result.error) throw result.error;
  if (result.status !== 0) {
    if (capture) console.error(result.stderr);
    throw new Error(`${executable} failed (${result.status})`);
  }
  return result.stdout?.trim() ?? '';
}
const compose = (args, capture = false) =>
  run(
    'docker',
    [
      'compose',
      '--project-name',
      project,
      '--env-file',
      envFile,
      '-f',
      join(root, 'compose.yaml'),
      ...args,
    ],
    root,
    capture,
  );
try {
  if (ownerDaily || documents) {
    // Daily smoke uses the already verified APKs; do not repeat unrelated suites.
    for (const apk of [
      'debug/app-debug.apk',
      'androidTest/debug/app-debug-androidTest.apk',
    ])
      assert.ok(
        existsSync(join(root, 'android/app/build/outputs/apk', apk)),
        'Build debug and test APKs first',
      );
  } else run(process.execPath, ['scripts/dev.mjs', 'check-android']);
  compose(['up', '-d', '--wait', '--wait-timeout', '90', 'postgres']);
  const address = compose(['port', 'postgres', '5432'], true);
  env.TEST_DATABASE_URL = `postgres://${encodeURIComponent(settings.POSTGRES_USER)}:${encodeURIComponent(settings.POSTGRES_PASSWORD)}@${address}/${encodeURIComponent(settings.POSTGRES_DB)}?sslmode=disable`;
  run(
    'go',
    [
      'test',
      '-tags=integration,androidacceptance',
      '-run',
      documents
        ? '^TestAndroidDocumentSmoke$'
        : ownerDaily
          ? '^TestAndroidOwnerDailySmoke$'
          : sales
            ? '^TestAndroidSalesAcceptance$'
            : inventory
              ? '^TestAndroidInventoryAcceptance$'
              : financeUi
                ? '^TestAndroidFinanceUIAcceptance$'
                : finance
                  ? '^TestAndroidFinanceAcceptance$'
                  : ui
                    ? '^TestAndroidPurchaseUIAcceptance$'
                    : '^TestAndroidPurchaseAcceptance$',
      '-count=1',
      ui ? '-timeout=15m' : '-timeout=10m',
      '-v',
      sales || ownerDaily || documents
        ? './internal/salesapi'
        : './internal/purchase',
    ],
    join(root, 'backend'),
  );
} finally {
  compose(['down', '--volumes', '--remove-orphans']);
  unlinkSync(envFile);
}
