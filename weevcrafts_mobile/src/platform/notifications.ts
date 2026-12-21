import {
  getInitialNotification,
  getMessaging,
  getToken,
  onNotificationOpenedApp,
  onTokenRefresh,
  registerDeviceForRemoteMessages,
} from '@react-native-firebase/messaging';
import * as Device from 'expo-device';
import * as Notifications from 'expo-notifications';
import { Platform } from 'react-native';

Notifications.setNotificationHandler({
  handleNotification: async () => ({
    shouldPlaySound: true,
    shouldSetBadge: true,
    shouldShowBanner: true,
    shouldShowList: true,
  }),
});

export type PushPermissionResult =
  | { ok: true; token: string; platform: 'ios' | 'android' }
  | { ok: false; reason: string };

export async function registerNativePushToken(): Promise<PushPermissionResult> {
  if (Platform.OS === 'web') {
    return { ok: false, reason: 'Push notifications require a mobile device.' };
  }
  const existing = await Notifications.getPermissionsAsync();
  let finalStatus = existing.status;
  if (finalStatus !== 'granted') {
    const requested = await Notifications.requestPermissionsAsync();
    finalStatus = requested.status;
  }
  if (finalStatus !== 'granted') {
    return { ok: false, reason: 'Enable notifications in your device settings to receive alerts.' };
  }
  if (!Device.isDevice) {
    // Simulator cannot receive real APNs/FCM device tokens; return a clear non-fatal notice.
    return { ok: false, reason: 'Push notifications require a physical phone.' };
  }
  try {
    const messaging = getMessaging();
    await registerDeviceForRemoteMessages(messaging);
    const fcmToken = await getToken(messaging);
    if (fcmToken && fcmToken.length >= 20) {
      return { ok: true, token: fcmToken, platform: Platform.OS === 'ios' ? 'ios' : 'android' };
    }
  } catch {
    // Android native tokens also use FCM. Never send a raw APNs token to FCM.
  }
  if (Platform.OS === 'ios') {
    return { ok: false, reason: 'Firebase registration is unavailable. Try again later.' };
  }
  try {
    const nativeToken = await Notifications.getDevicePushTokenAsync();
    const raw = typeof nativeToken.data === 'string' ? nativeToken.data : String(nativeToken.data ?? '');
    if (raw.length < 20) {
      return { ok: false, reason: 'Could not obtain a valid push token.' };
    }
    return { ok: true, token: raw, platform: 'android' };
  } catch {
    return { ok: false, reason: 'Push token registration requires APNs and Firebase Messaging entitlements.' };
  }
}

function extractLinkUrl(data: Record<string, unknown> | undefined): string {
  if (!data) return '';
  if (typeof data.link_url === 'string') return data.link_url;
  if (typeof data.url === 'string') return data.url;
  return '';
}

export function subscribeNotificationTaps(onRoute: (linkUrl: string) => void) {
  if (Platform.OS === 'web') return () => {};
  const expoSub = Notifications.addNotificationResponseReceivedListener((response) => {
    const link = extractLinkUrl(response.notification.request.content.data as Record<string, unknown> | undefined);
    if (link) onRoute(link);
  });

  let fcmUnsub = () => {};
  try {
    const messaging = getMessaging();
    fcmUnsub = onNotificationOpenedApp(messaging, (message) => {
      const link = extractLinkUrl(message.data as Record<string, unknown> | undefined);
      if (link) onRoute(link);
    });
    void getInitialNotification(messaging)
      .then((message) => {
        const link = extractLinkUrl(message?.data as Record<string, unknown> | undefined);
        if (link) onRoute(link);
      })
      .catch(() => {});
  } catch {
    // Ignore if Firebase Messaging is not initialized in the current runtime.
  }

  return () => {
    expoSub.remove();
    fcmUnsub();
  };
}


export function subscribeTokenRefresh(onRefresh: (token: string, platform: string) => void) {
  if (!Device.isDevice || Platform.OS === 'web') return () => {};
  try {
    return onTokenRefresh(getMessaging(), (token) => {
      if (token.length >= 20) onRefresh(token, Platform.OS);
    });
  } catch {
    return () => {};
  }
}
