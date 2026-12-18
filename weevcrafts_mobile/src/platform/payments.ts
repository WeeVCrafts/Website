import { Platform } from 'react-native';
import RazorpayCheckout from 'react-native-razorpay';

export type RazorpayPaymentInput = {
  key: string;
  amount: number;
  currency: string;
  name: string;
  description: string;
  order_id: string;
  prefill?: {
    name?: string;
    email?: string;
    contact?: string;
  };
  theme?: {
    color?: string;
  };
};

export type RazorpayPaymentSuccess = {
  razorpay_order_id: string;
  razorpay_payment_id: string;
  razorpay_signature: string;
};

export class RazorpayUnavailableError extends Error {
  constructor(message = 'Native Razorpay checkout requires an iOS development or production build.') {
    super(message);
    this.name = 'RazorpayUnavailableError';
  }
}

export class RazorpayCancelledError extends Error {
  constructor(message = 'Payment was cancelled before completion.') {
    super(message);
    this.name = 'RazorpayCancelledError';
  }
}

export async function openRazorpayCheckout(options: RazorpayPaymentInput): Promise<RazorpayPaymentSuccess> {
  if (Platform.OS === 'web') {
    throw new RazorpayUnavailableError('Razorpay native checkout is available on iOS and Android builds.');
  }
  try {
    const result = await RazorpayCheckout.open({
      ...options,
      theme: { color: '#123f32', ...options.theme },
    });
    if (!result?.razorpay_payment_id || !result?.razorpay_signature) {
      throw new Error('Payment confirmation returned incomplete details.');
    }
    return {
      razorpay_order_id: result.razorpay_order_id || options.order_id,
      razorpay_payment_id: result.razorpay_payment_id,
      razorpay_signature: result.razorpay_signature,
    };
  } catch (err: unknown) {
    const info = err as { code?: number; description?: string; message?: string };
    const message = info?.description || info?.message || '';
    if (info?.code === 0 || info?.code === 2 || /cancel/i.test(message)) {
      throw new RazorpayCancelledError();
    }
    if (/NativeModules|TurboModule|RNRazorpayCheckout|null is not an object/i.test(message)) {
      throw new RazorpayUnavailableError();
    }
    throw new Error(message || 'Payment could not be completed.');
  }
}
