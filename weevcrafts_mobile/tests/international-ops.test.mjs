import assert from 'node:assert/strict';
import fs from 'node:fs';

const screen = fs.readFileSync(new URL('../src/features/workspace/international-ops.tsx', import.meta.url), 'utf8');
const roles = fs.readFileSync(new URL('../src/features/workspace/roles.ts', import.meta.url), 'utf8');
const router = fs.readFileSync(new URL('../src/app/workspace/[section].tsx', import.meta.url), 'utf8');

assert.match(screen, /\/ops\/international\/listings/);
assert.match(screen, /\/ops\/international\/handover/);
assert.match(screen, /\/ops\/international\/settings/);
assert.match(screen, /US launch controls/);
assert.match(screen, /Approve/);
assert.match(screen, /Verify handover/);
assert.match(roles, /internationalCommerce/);
assert.match(router, /internationalCommerce: InternationalCommerceScreen/);
