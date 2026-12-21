import assert from 'node:assert/strict';
import { test } from 'node:test';
import { caseAge, inventoryPreview } from '../src/api/queue.ts';
test('stock preview respects server limits and rejects partial integers', () => {
  for (const delta of ['1.5','-9','3abc','0','100001','-100001']) assert.equal(inventoryPreview(8,delta),null);
  assert.deepEqual(inventoryPreview(8,'-8'),{delta:-8,after:0});
  assert.deepEqual(inventoryPreview(8,'+5'),{delta:5,after:13});
});
test('case age ignores missing and future times', () => {
  const now=Date.parse('2026-12-19T08:00:00Z');
  assert.equal(caseAge('2026-12-18T13:30:00+05:30',now),'1 d');
  for(const t of [undefined,'','invalid','2026-12-20']) assert.equal(caseAge(t,now),null);
});
import { indiaDate } from '../src/api/queue.ts';
test('reconciliation day starts at India midnight', () => {
  assert.equal(indiaDate(Date.parse('2026-06-30T18:29:59Z')), '2026-06-30');
  assert.equal(indiaDate(Date.parse('2026-06-30T18:30:00Z')), '2026-07-01');
});
