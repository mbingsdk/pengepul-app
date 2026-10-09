import assert from 'node:assert/strict';
import { test } from 'node:test';
import { needsDatabaseTransition } from './database-transition-guard.mjs';

test('blocks silent replacement of the legacy volume; permits fresh installs and explicit legacy project', () => {
  assert.equal(
    needsDatabaseTransition('lame', ['pengepul_postgres_data']),
    true,
  );
  assert.equal(needsDatabaseTransition('lame', []), false);
  assert.equal(
    needsDatabaseTransition('pengepul', ['pengepul_postgres_data']),
    false,
  );
  assert.equal(
    needsDatabaseTransition('lame', [
      'pengepul_postgres_data',
      'lame_postgres_data',
    ]),
    false,
  );
});
