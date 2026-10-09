import { spawnSync } from 'node:child_process';

export function needsDatabaseTransition(project, volumes) {
  return (
    project === 'lame' &&
    volumes.includes('pengepul_postgres_data') &&
    !volumes.includes('lame_postgres_data')
  );
}

export function guardDatabaseStart(env) {
  if (env.LAME_ALLOW_EMPTY_DATABASE === 'true') return;
  const result = spawnSync(
    'docker',
    ['volume', 'ls', '--format', '{{.Name}}'],
    { encoding: 'utf8', env },
  );
  if (result.error) throw result.error;
  if (result.status !== 0)
    throw new Error('Cannot inspect database volumes; refusing to start.');
  if (
    needsDatabaseTransition(
      env.COMPOSE_PROJECT_NAME || 'lame',
      result.stdout.trim().split(/\r?\n/),
    )
  ) {
    throw new Error(
      'Legacy PostgreSQL volume found. Follow docs/BRAND_TRANSITION.md before creating the Lame database. Existing data was not changed.',
    );
  }
}
