import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readResume } from '../src/api/resume.ts';

const intent = {order_id:42,order_number:'WC-42',provider:'razorpay',provider_order_id:'order_saved',status:'pending',currency:'INR',amount_cents:10900};
test('old servers allow refresh, new servers reuse the same order', () => {
  assert.equal(readResume(intent,'WC-42').razorpay_key_id,undefined);
  assert.equal(readResume({...intent,razorpay_key_id:'rzp_test_public'},'WC-42').provider_order_id,'order_saved');
});
test('reject mismatched orders, invalid provider credentials and malformed amounts', () => {
  for (const patch of [{order_number:'WC-43'},{amount_cents:0},{amount_cents:1.3},{currency:'USD'},{razorpay_key_id:'invalid'}])
    assert.throws(()=>readResume({...intent,...patch},'WC-42'));
});

import { recoveryDelay } from '../src/api/resume.ts';
test('review and captured orders never start another payment', () => {
  for (const status of ['authorized','captured','review','refunded','unknown'])
    assert.throws(()=>readResume({...intent,status},'WC-42'));
  assert.equal(recoveryDelay({code:'PAYMENT_RECOVERY_REVIEW'}),null);
  assert.equal(recoveryDelay({code:'PAYMENT_RECOVERY_PENDING'}),20000);
  assert.equal(recoveryDelay({code:'PAYMENT_RECOVERY_PENDING',retryAfter:42}),42000);
});
