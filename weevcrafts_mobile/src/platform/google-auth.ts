import { Platform } from 'react-native';

const GOOGLE_WEB_CLIENT_ID = '816524157435-gk2bglbi067h010nnbltedf30e8t9j4j.apps.googleusercontent.com';
const GOOGLE_IOS_CLIENT_ID = '816524157435-4qsdj9nkfu3mbbbsjln3qfofkjsbkgvk.apps.googleusercontent.com';

let configured = false;

export class GoogleSignInCancelledError extends Error {
  constructor() {
    super('Google sign-in was cancelled.');
    this.name = 'GoogleSignInCancelledError';
  }
}

export async function signInWithGoogleFirebase(): Promise<{ idToken: string; email?: string; displayName?: string }> {
  if (Platform.OS === 'web') {
    throw new Error('Google sign-in is supported on the iOS and Android apps.');
  }

  const [{ GoogleSignin, isErrorWithCode, statusCodes }, { getAuth, GoogleAuthProvider, signInWithCredential }] =
    await Promise.all([
      import('@react-native-google-signin/google-signin'),
      import('@react-native-firebase/auth'),
    ]);

  if (!configured) {
    GoogleSignin.configure({
      webClientId: GOOGLE_WEB_CLIENT_ID,
      iosClientId: GOOGLE_IOS_CLIENT_ID,
    });
    configured = true;
  }

  try {
    await GoogleSignin.hasPlayServices({ showPlayServicesUpdateDialog: true });
    // Clear previous cached Google account so account chooser appears cleanly.
    await GoogleSignin.signOut().catch(() => {});
    const res = await GoogleSignin.signIn();
    if (res.type === 'cancelled' || !res.data?.idToken) {
      throw new GoogleSignInCancelledError();
    }
    const credential = GoogleAuthProvider.credential(res.data.idToken);
    const userCred = await signInWithCredential(getAuth(), credential);
    const firebaseIdToken = await userCred.user.getIdToken(true);
    return {
      idToken: firebaseIdToken,
      email: userCred.user.email ?? res.data.user.email ?? undefined,
      displayName: userCred.user.displayName ?? res.data.user.name ?? undefined,
    };
  } catch (err) {
    if (err instanceof GoogleSignInCancelledError) throw err;
    if (isErrorWithCode(err)) {
      if (err.code === statusCodes.SIGN_IN_CANCELLED) {
        throw new GoogleSignInCancelledError();
      }
      if (err.code === statusCodes.IN_PROGRESS) {
        throw new Error('Google sign-in is already in progress.');
      }
      if (err.code === statusCodes.PLAY_SERVICES_NOT_AVAILABLE) {
        throw new Error('Google Play Services is unavailable on this device.');
      }
      if (err.code === '10' || String(err.message || '').includes('DEVELOPER_ERROR')) {
        throw new Error(
          'Google Sign-In is not configured for this app build signature yet. Sign in with email/password or register this APK/Play App Signing SHA-1 in Firebase.',
        );
      }
    }
    if (err instanceof Error && err.message.includes('DEVELOPER_ERROR')) {
      throw new Error(
        'Google Sign-In is not configured for this app build signature yet. Sign in with email/password or register this APK/Play App Signing SHA-1 in Firebase.',
      );
    }
    throw err instanceof Error ? err : new Error('Google sign-in could not be completed.');
  }
}

export async function refreshGoogleFirebaseIdToken(): Promise<string | null> {
  if (Platform.OS === 'web') return null;
  const { getAuth } = await import('@react-native-firebase/auth');
  const current = getAuth().currentUser;
  if (!current) return null;
  return current.getIdToken(true);
}
