import { Image } from 'expo-image';
import Feather from '@expo/vector-icons/Feather';
import { useState } from 'react';
import { Modal, Pressable, StyleSheet, View } from 'react-native';
import { productImageURL } from '@/api/catalog';
import { colors } from '@/ui/theme';

export function ProductMedia({
  path,
  detail = false,
  aspectRatio,
  rounded = true,
  fit = 'cover',
  padding = 0,
  backgroundColor,
}: {
  path: string;
  detail?: boolean;
  aspectRatio?: number;
  rounded?: boolean;
  fit?: 'cover' | 'contain';
  padding?: number;
  backgroundColor?: string;
}) {
  const uri = productImageURL(path, detail ? 960 : 480);
  const [failedURI, setFailedURI] = useState<string>();
  const [zoomed, setZoomed] = useState(false);

  const ratio = aspectRatio ?? (detail ? 1.05 : 1);
  const radius = detail || !rounded ? 0 : 10;

  const img =
    uri && failedURI !== uri ? (
      <Image
        source={{ uri }}
        recyclingKey={uri}
        style={styles.fill}
        contentFit={fit}
        transition={150}
        cachePolicy={detail ? 'disk' : 'memory-disk'}
        onError={() => setFailedURI(uri)}
      />
    ) : (
      <Feather name="image" color={colors.muted} size={24} />
    );

  const frameStyle = [
    styles.frame,
    { aspectRatio: ratio, borderRadius: radius },
    padding ? { padding } : null,
    backgroundColor ? { backgroundColor } : null,
  ];

  if (!detail || !uri || failedURI === uri) {
    return (
      <View accessible={false} style={frameStyle}>
        {img}
      </View>
    );
  }

  return (
    <>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel="Tap to zoom product photo"
        onPress={() => setZoomed(true)}
        style={frameStyle}
      >
        {img}
      </Pressable>
      <Modal visible={zoomed} transparent animationType="fade" onRequestClose={() => setZoomed(false)}>
        <View style={styles.modal}>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Close image preview"
            onPress={() => setZoomed(false)}
            style={styles.closeBtn}
          >
            <Feather name="x" size={24} color={colors.surface} />
          </Pressable>
          <Image source={{ uri }} style={styles.zoomImage} contentFit="contain" />
        </View>
      </Modal>
    </>
  );
}

const styles = StyleSheet.create({
  frame: {
    width: '100%',
    overflow: 'hidden',
    justifyContent: 'center',
    alignItems: 'center',
    backgroundColor: colors.imagePlaceholder,
  },
  fill: { width: '100%', height: '100%' },
  modal: {
    flex: 1,
    backgroundColor: 'rgba(18, 28, 24, 0.96)',
    justifyContent: 'center',
    alignItems: 'center',
    padding: 16,
  },
  closeBtn: {
    position: 'absolute',
    top: 56,
    right: 20,
    zIndex: 10,
    width: 44,
    height: 44,
    borderRadius: 22,
    backgroundColor: 'rgba(255,255,255,0.18)',
    alignItems: 'center',
    justifyContent: 'center',
  },
  zoomImage: { width: '100%', height: '82%' },
});
