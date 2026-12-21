import { Platform } from 'react-native';
import { nativeApplicationVersion, nativeBuildVersion } from 'expo-application';

const dsn = process.env.EXPO_PUBLIC_SENTRY_MOBILE_DSN;
const environment = process.env.EXPO_PUBLIC_SENTRY_ENVIRONMENT;
let started = false;
let lastReport = 0;

let report: ((error: Error) => void) | undefined;
export function reportScreenError(error: Error) {
  try { report?.(error); } catch { /* Keep recovery available offline. */ }
}

export function startMonitoring() {
  if (started || Platform.OS === 'web' || !dsn || !environment ||
      !/^https:\/\/[a-zA-Z0-9]+@o\d+\.ingest(?:\.[a-z]{2})?\.sentry\.io\/\d+$/.test(dsn) ||
      !['development','test','staging','production'].includes(environment) ||
      (__DEV__ && environment === 'production')) return;
  started = true;
  // Native crash envelopes bypass the JS privacy filter. Keep them disabled until
  // symbolication and native-side scrubbing have been verified on both devices.
  void import('@sentry/react-native').then(({ init, captureException }) => {
    init({
      dsn, environment, enableNative: false, enableNativeCrashHandling: false,
      enableAutoSessionTracking: false, enableAutoPerformanceTracing: false,
      enableCaptureFailedRequests: false, sendDefaultPii: false, sendClientReports: false,
      maxBreadcrumbs: 0, integrations: defaults => defaults.filter(i => i.name === 'ReactNativeErrorHandlers'),
      beforeSend(event) {
        const error = event.exception?.values?.at(-1);
        if (!error || Date.now() - lastReport < 60000) return null;
        lastReport = Date.now();
        const frames = (error.stacktrace?.frames ?? []).slice(-30).map(f => ({
          filename: Platform.OS === 'android' ? 'app:///index.android.bundle' : 'app:///main.jsbundle',
          lineno: f.lineno, colno: f.colno,
        }));
        return {
          type: undefined, event_id: event.event_id, timestamp: event.timestamp, level:'error',
          release: 'weevcrafts@' + (nativeApplicationVersion ?? 'unknown'),
          dist: nativeBuildVersion ?? undefined, environment, platform:'javascript',
          tags:{service:'mobile',platform:Platform.OS},
          exception:{values:[{type:'MobileError',value:'Application error',stacktrace:{frames}}]},
        };
      },
    });
    report = error => captureException(error);
  }).catch(() => { /* Monitoring is optional, including on offline startup. */ });
}
