import { randomBytes } from 'node:crypto';
import { existsSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';
import { parseEnv } from 'node:util';
import { guardDatabaseStart } from './database-transition-guard.mjs';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const command = process.argv[2];
const local = existsSync(join(root, '.env'))
  ? parseEnv(readFileSync(join(root, '.env'), 'utf8'))
  : {};
const env = { ...local, ...process.env };
const backend = join(root, 'backend');
const windows = process.platform === 'win32';

function run(executable, args, cwd = root, capture = false) {
  const result = spawnSync(executable, args, {
    cwd,
    env,
    stdio: capture ? 'pipe' : 'inherit',
    encoding: 'utf8',
    shell: windows && executable.endsWith('.bat'),
  });
  if (result.error) throw result.error;
  if (result.status !== 0) {
    if (capture) console.error(result.stdout, result.stderr);
    throw new Error(`${executable} failed (${result.status})`);
  }
  return result.stdout?.trim() ?? '';
}

function databaseURL() {
  if (env.DATABASE_URL) return env.DATABASE_URL;
  if (!env.POSTGRES_PASSWORD)
    throw new Error('Run npm run setup first or set DATABASE_URL.');
  const user = encodeURIComponent(env.POSTGRES_USER || 'lame');
  const password = encodeURIComponent(env.POSTGRES_PASSWORD);
  const database = encodeURIComponent(env.POSTGRES_DB || 'lame');
  return `postgres://${user}:${password}@127.0.0.1:${env.POSTGRES_PORT || '5433'}/${database}?sslmode=disable`;
}

function configureAndroid() {
  const localJdk = join(root, '.tools', 'jdk17');
  if (!env.JAVA_HOME && existsSync(localJdk)) {
    env.JAVA_HOME = join(
      localJdk,
      readdirSync(localJdk).find((name) => name.startsWith('jdk-')),
    );
  }
  const localSdk = join(root, '.tools', 'android-sdk');
  if (!env.ANDROID_HOME && existsSync(localSdk)) env.ANDROID_HOME = localSdk;
}

function runAndroid(tasks) {
  configureAndroid();
  run(
    windows ? '.\\gradlew.bat' : 'sh',
    [...(!windows ? ['./gradlew'] : []), ...tasks, '--console=plain'],
    join(root, 'android'),
  );
}

try {
  switch (command) {
    case 'setup':
      if (!existsSync(join(root, '.env'))) {
        const template = readFileSync(join(root, '.env.example'), 'utf8');
        writeFileSync(
          join(root, '.env'),
          template.replace(
            'replace-with-a-local-random-password',
            randomBytes(24).toString('hex'),
          ),
          { mode: 0o600, flag: 'wx' },
        );
      }
      console.log(
        'Local environment ready. Existing .env values were preserved.',
      );
      break;
    case 'db-up':
      guardDatabaseStart(env);
      run('docker', ['compose', 'up', '-d', '--wait', 'postgres']);
      break;
    case 'db-down':
      run('docker', ['compose', 'down']);
      break;
    case 'migrate-up':
      guardDatabaseStart(env);
      run('docker', ['compose', 'run', '--rm', 'migrate', 'up']);
      break;
    case 'migrate-down':
      guardDatabaseStart(env);
      run('docker', ['compose', 'run', '--rm', 'migrate', 'down', '1']);
      break;
    case 'backend':
      env.DATABASE_URL = databaseURL();
      run('go', ['run', './cmd/api'], backend);
      break;
    case 'provision-weighing':
    case 'provision-finance':
    case 'provision-inventory':
    case 'provision-sales':
    case 'provision-purchase':
      env.DATABASE_URL = databaseURL();
      run('go', ['run', `./cmd/${command}`, ...process.argv.slice(3)], backend);
      break;
    case 'generate':
      run(
        'go',
        ['run', 'github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1', 'generate'],
        backend,
      );
      break;
    case 'check-backend':
      run('go', ['vet', './...'], backend);
      run('go', ['test', './...'], backend);
      run(
        'go',
        ['build', '-o', 'build/api' + (windows ? '.exe' : ''), './cmd/api'],
        backend,
      );
      break;
    case 'integration':
      env.TEST_DATABASE_URL = env.TEST_DATABASE_URL || databaseURL();
      run('go', ['test', '-tags=integration', '-count=1', './...'], backend);
      break;
    case 'check-android':
      runAndroid([
        ...process.argv.slice(3),
        'assembleDebug',
        'assembleRelease',
        'testDebugUnitTest',
        'lintDebug',
        'assembleDebugAndroidTest',
      ]);
      break;
    case 'android-device-test':
      runAndroid(['connectedDebugAndroidTest', ...process.argv.slice(3)]);
      break;
    case 'format-go':
      run('gofmt', ['-w', 'cmd', 'internal'], backend);
      break;
    case 'check-format-go': {
      const files = run('gofmt', ['-l', 'cmd', 'internal'], backend, true);
      if (files)
        throw new Error(`Run npm run format; unformatted Go files:\n${files}`);
      break;
    }
    default:
      throw new Error(`Unknown command: ${command}`);
  }
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}
