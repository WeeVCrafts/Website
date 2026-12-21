import {test} from 'node:test';
import assert from 'node:assert/strict';
import {watchExpiry} from '../src/api/workspace.ts';

test('remembered logins stay active for 30 days and previous timers are cancelled', t => {
  const day = 86400000;
  t.mock.timers.enable({apis:['Date','setTimeout'],now:0});
  let expired = 0;
  const cancel = watchExpiry(day,()=>expired++);
  cancel();
  watchExpiry(30*day,()=>expired++);
  for(let i=0;i<29;i++) t.mock.timers.tick(day);
  t.mock.timers.tick(day-1);
  assert.equal(expired,0);
  t.mock.timers.tick(1);
  assert.equal(expired,1);
});
