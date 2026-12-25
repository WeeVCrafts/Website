import { useQuery } from '@tanstack/react-query';
import { router } from 'expo-router';
import { FlatList, Image, Pressable, StyleSheet, Text, View } from 'react-native';
import { getPublicMakers, productImageURL } from '@/api/catalog';
import { useAccount } from '@/features/workspace/session';
import { Loading } from '@/features/workspace/ui';
import { colors, fonts } from '@/ui/theme';

export default function MakerDirectory() {
  const { account } = useAccount();
  const directory = useQuery({
    queryKey: ['makers', 'directory', account?.generation ?? 'guest'],
    queryFn: ({ signal }) => getPublicMakers(signal, account?.token),
  });
  if (directory.isPending) return <Loading label="Loading makers" />;
  return (
    <FlatList
      contentContainerStyle={styles.list}
      data={directory.data ?? []}
      refreshing={directory.isRefetching}
      onRefresh={() => void directory.refetch()}
      keyExtractor={(maker) => String(maker.id)}
      ListEmptyComponent={
        directory.isError ? (
          <Pressable accessibilityRole="button" style={styles.card} onPress={() => void directory.refetch()}>
            <Text style={styles.name}>Could not load makers. Tap to retry.</Text>
          </Pressable>
        ) : <Text style={styles.body}>No makers are available yet.</Text>
      }
      renderItem={({ item }) => {
        const image = item.portrait_url || item.hero_image_url;
        return (
          <Pressable
            accessibilityRole="button"
            accessibilityHint="Open artisan studio"
            onPress={() => router.push({ pathname: '/makers/[id]', params: { id: String(item.id) } })}
            style={({ pressed }) => [styles.card, pressed && { opacity: 0.8 }]}
          >
            {image ? <Image source={{ uri: productImageURL(image, 320) }} style={styles.photo} /> : null}
            <View style={{ flex: 1 }}>
              <Text style={styles.name}>{item.name}</Text>
              <Text style={styles.body}>{[item.technique, item.location].filter(Boolean).join(' · ')}</Text>
              <Text style={styles.body}>{item.product_count} {item.product_count === 1 ? 'piece' : 'pieces'}</Text>
            </View>
          </Pressable>
        );
      }}
    />
  );
}

const styles = StyleSheet.create({
  list: { padding: 16, gap: 12 },
  card: { flexDirection: 'row', alignItems: 'center', backgroundColor: colors.surface, padding: 16, gap: 14, borderRadius: 12, borderWidth: 1, borderColor: colors.border },
  photo: { width: 64, height: 64, borderRadius: 32, backgroundColor: colors.imagePlaceholder },
  name: { fontFamily: fonts.title, color: colors.forest, fontSize: 21 },
  body: { fontFamily: fonts.body, color: colors.ink, fontSize: 15, marginTop: 4 },
});
