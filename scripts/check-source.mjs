import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { copyFileSync, existsSync, mkdirSync, readFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { spawnSync } from 'node:child_process';

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
function run(executable, args, capture = false) {
  const result = spawnSync(executable, args, {
    cwd: root,
    encoding: 'utf8',
    stdio: capture ? 'pipe' : 'inherit',
  });
  if (result.error) throw result.error;
  assert.equal(result.status, 0, `${executable} source check failed`);
  return result.stdout;
}
const files = [
  ...new Set(
    run(
      'git',
      ['ls-files', '--cached', '--others', '--exclude-standard', '-z'],
      true,
    )
      .split('\0')
      .filter(Boolean),
  ),
];
const snapshot = join(
  root,
  '.cache',
  `source-check-${randomBytes(6).toString('hex')}`,
);
mkdirSync(snapshot, { recursive: true });
for (const file of files) {
  if (!existsSync(join(root, file))) continue; // Locally deleted files are not published.
  assert.ok(
    !/(^|\/)(\.env(?:\..+)?|local\.properties|[^/]+\.(?:jks|keystore|p12))$/.test(
      file,
    ) || file === '.env.example',
    `Local configuration/credential file in source: ${file}`,
  );
  const bytes = readFileSync(join(root, file));
  if (!bytes.includes(0)) {
    const source = bytes.toString('utf8');
    assert.ok(
      !/(?<![\w.-])[A-Za-z]:(?:\\{1,2}|\/)(?![\/\\])/.test(source),
      `Absolute Windows path in ${file}`,
    );
    assert.ok(
      !/\/(?:Users|home)\/[^/\s]+\//.test(source),
      `Machine-specific home path in ${file}`,
    );
  }
  const target = join(snapshot, file);
  mkdirSync(dirname(target), { recursive: true });
  copyFileSync(join(root, file), target);
}
run('docker', [
  'run',
  '--rm',
  '--mount',
  `type=bind,source=${snapshot},target=/source,readonly`,
  'ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f',
  'dir',
  '/source',
  '--redact',
  '--no-banner',
]);
console.log(
  `Source audit passed for ${files.length} candidate files: no detected secrets, local credential files, or machine-specific absolute paths.`,
);
