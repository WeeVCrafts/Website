import type { components } from './schema';

type PaymentResume = components['schemas']['PaymentResume'];

export function readResume(value: unknown, expectedOrder: string): PaymentResume {
  const data = value as Partial<PaymentResume> | null;
  if (!data || data.order_number !== expectedOrder || !Number.isSafeInteger(data.order_id) || (data.order_id ?? 0) <= 0 ||
      typeof data.amount_cents !== 'number' || !Number.isSafeInteger(data.amount_cents) ||
      data.amount_cents < 100 || data.currency !== 'INR' || typeof data.provider !== 'string' ||
      typeof data.provider_order_id !== 'string' || !(data.status === 'created' || data.status === 'pending') ||
      (data.razorpay_key_id !== undefined && (data.provider !== 'razorpay' ||
        typeof data.razorpay_key_id !== 'string' || !/^rzp_(test|live)_\w+$/.test(data.razorpay_key_id)))) {
    throw new Error('Could not confirm this payment. Refresh your order before retrying.');
  }
  return data as PaymentResume;
}

// A payment attempt is never replayed on a timer. Only refresh the saved order.
export function recoveryDelay(error: unknown): number | null {
  const failure = error as { code?: string; retryAfter?: number } | null;
  if (failure?.code !== 'PAYMENT_RECOVERY_PENDING') return null;
  const seconds = failure.retryAfter;
  return typeof seconds === 'number' && Number.isFinite(seconds) && seconds > 0
    ? Math.min(86400, Math.ceil(seconds)) * 1000 : 20000;
}
