import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const source = readFileSync(new URL('../src/features/workspace/international.tsx', import.meta.url), 'utf8');

test('seller international screen uses approved products and role-scoped listing API', () => {
  assert.match(source, /\/seller\/products/);
  assert.match(source, /\/seller\/international\/listings/);
  assert.match(source, /status === 'approved'/);
  assert.match(source, /retail_currency: 'USD'/);
  assert.match(source, /Save for Super Admin review/);
});
