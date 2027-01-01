import * as ImageManipulator from 'expo-image-manipulator';
import * as ImagePicker from 'expo-image-picker';
import { Platform } from 'react-native';

export function avatarUploadEndpointForRole(role?: string): string {
  if (role === 'seller') return '/seller/account/avatar';
  if (role === 'customer') return '/customer/profile/avatar';
  return '/ops/profile/avatar';
}

export async function pickAndUploadAvatar(
  profilePath: string,
  request: <T>(path: string, options?: { method?: string; body?: object | FormData }) => Promise<T>,
): Promise<'cancelled' | 'uploaded'> {
  const perm = await ImagePicker.requestMediaLibraryPermissionsAsync();
  if (!perm.granted) {
    throw new Error('Photo library permission is required to upload an avatar.');
  }
  const picked = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ['images'], quality: 0.9 });
  if (picked.canceled || !picked.assets[0]) return 'cancelled';

  const asset = picked.assets[0];
  const resizeAction =
    asset.width && asset.height && (asset.width > 512 || asset.height > 512)
      ? [asset.height > asset.width ? { resize: { height: 512 } } : { resize: { width: 512 } }]
      : [];
  const manipulated = await ImageManipulator.manipulateAsync(asset.uri, resizeAction, {
    compress: 0.85,
    format: ImageManipulator.SaveFormat.JPEG,
  });

  const form = new FormData();
  if (Platform.OS === 'web') {
    const resp = await fetch(manipulated.uri);
    const blob = await resp.blob();
    form.append('photo', blob, 'avatar.jpg');
  } else {
    form.append('photo', {
      uri: manipulated.uri,
      name: 'avatar.jpg',
      type: 'image/jpeg',
    } as unknown as Blob);
  }
  await request(profilePath + '/avatar', { method: 'POST', body: form });
  return 'uploaded';
}

export async function deleteAvatarPhoto(
  profilePath: string,
  request: <T>(path: string, options?: { method?: string; body?: object | FormData }) => Promise<T>,
): Promise<void> {
  await request(profilePath + '/avatar', { method: 'DELETE' });
}
