import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Stack, router, useLocalSearchParams } from 'expo-router';
import { Image, Pressable, ScrollView, StyleSheet, Text, View, useWindowDimensions } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { getPublicMakerDetail, productImageURL } from '@/api/catalog';
import { CatalogMessage, money } from '@/features/catalog/catalog-grid';
import { ProductMedia } from '@/features/catalog/product-media';
import { useAccount } from '@/features/workspace/session';
import { Action, Alert, Card, Copy, Loading, Subheading } from '@/features/workspace/ui';
import { hapticError, hapticLight, hapticSuccess } from '@/platform/haptics';
import { colors, fonts } from '@/ui/theme';

export default function MakerStudioScreen() {
  const params = useLocalSearchParams<{ id?: string | string[] }>();
  const id = Array.isArray(params.id) ? params.id[0] ?? '' : params.id ?? '';
  const { account, request } = useAccount();
  const client = useQueryClient();
  const insets = useSafeAreaInsets();
  const { width } = useWindowDimensions();

  const query = useQuery({
    queryKey: ['maker', id, account?.userId ?? 'guest'],
    queryFn: ({ signal }) => getPublicMakerDetail(id, signal, account?.token),
    enabled: !!id,
  });

  const toggleFollow = useMutation({
    mutationFn: async (currentlyFollowing: boolean) => {
      if (currentlyFollowing) {
        return request(`/customer/following/${id}`, { method: 'DELETE' });
      }
      return request(`/customer/following/${id}`, { method: 'POST' });
    },
    onSuccess: () => {
      hapticSuccess();
      void query.refetch();
      void client.invalidateQueries({ queryKey: ['workspace', account?.generation, '/customer/following'] });
    },
    onError: () => hapticError(),
  });

  if (query.isPending) {
    return (
      <>
        <Stack.Screen options={{ title: 'Artisan studio' }} />
        <Loading label="Loading artisan studio" />
      </>
    );
  }

  if (query.error || !query.data) {
    return (
      <>
        <Stack.Screen options={{ title: 'Artisan studio' }} />
        <CatalogMessage
          title="Studio unavailable"
          description={query.error?.message || 'This maker profile could not be loaded.'}
          onRetry={() => void query.refetch()}
        />
      </>
    );
  }

  const { maker, products } = query.data;
  const portrait = maker.portrait_url ? productImageURL(maker.portrait_url, 320) : undefined;
  const canFollow = !account || account.role === 'customer';
  const tileWidth = Math.max(140, Math.floor((width - 44) / (width >= 700 ? 3 : 2)));

  return (
    <ScrollView
      style={styles.page}
      contentContainerStyle={[
        styles.content,
        {
          paddingHorizontal: Math.max(18, insets.left + 14, insets.right + 14),
          paddingBottom: Math.max(40, insets.bottom + 20),
        },
      ]}
    >
      <Stack.Screen options={{ title: maker.name || 'Artisan studio' }} />
      <Card accent>
        <View style={styles.headerRow}>
          {portrait ? (
            <Image source={{ uri: portrait }} style={styles.portrait} accessibilityLabel={maker.name} />
          ) : (
            <View style={[styles.portrait, styles.portraitFallback]}>
              <Text style={styles.initial}>{(maker.name || 'W')[0].toUpperCase()}</Text>
            </View>
          )}
          <View style={styles.headerMeta}>
            <Text style={styles.title}>{maker.name}</Text>
            {maker.location ? <Copy>{maker.location}</Copy> : null}
            <Copy>
              {maker.product_count} pieces · {maker.follower_count} followers {maker.rating ? `· ★ ${maker.rating}` : ''}
            </Copy>
          </View>
        </View>
        {maker.technique ? <Text style={styles.technique}>Craft technique: {maker.technique}</Text> : null}
        {maker.story ? <Copy>{maker.story}</Copy> : null}
        {canFollow ? (
          account ? (
            <Action
              label={maker.following ? 'Following maker ✓' : 'Follow maker studio'}
              secondary={maker.following}
              disabled={toggleFollow.isPending}
              onPress={() => toggleFollow.mutate(maker.following)}
            />
          ) : (
            <Action
              secondary
              label="Sign in to follow this studio"
              onPress={() => router.push('/account')}
            />
          )
        ) : null}
        {toggleFollow.error ? <Alert>{toggleFollow.error.message}</Alert> : null}
      </Card>

      <Subheading>Pieces from {maker.name}</Subheading>
      {products.length ? (
        <View style={styles.grid}>
          {products.map((p, idx) => (
            <Pressable
              key={p.id ?? p.slug ?? idx}
              accessibilityRole="button"
              onPress={() => {
                if (p.slug) {
                  hapticLight();
                  router.push({ pathname: '/products/[slug]', params: { slug: p.slug } });
                }
              }}
              style={[styles.tile, { width: tileWidth }]}
            >
              <ProductMedia path={p.image_url ?? ''} />
              <Text numberOfLines={2} style={styles.tileName}>
                {p.name}
              </Text>
              {typeof p.price_cents === 'number' ? (
                <Text style={styles.tilePrice}>{money(p.price_cents)}</Text>
              ) : null}
            </Pressable>
          ))}
        </View>
      ) : (
        <Card>
          <Copy>No published pieces from this studio right now.</Copy>
        </Card>
      )}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  page: { flex: 1, backgroundColor: colors.paper },
  content: { paddingTop: 18, gap: 14 },
  headerRow: { flexDirection: 'row', gap: 14, alignItems: 'center' },
  portrait: { width: 72, height: 72, borderRadius: 36, backgroundColor: colors.imagePlaceholder },
  portraitFallback: { alignItems: 'center', justifyContent: 'center', borderWidth: 1, borderColor: colors.border },
  initial: { fontFamily: fonts.title, fontSize: 28, color: colors.forest },
  headerMeta: { flex: 1, gap: 3 },
  title: { fontFamily: fonts.title, fontSize: 22, color: colors.ink },
  technique: { fontFamily: fonts.strong, fontSize: 13.5, color: colors.forest },
  grid: { flexDirection: 'row', flexWrap: 'wrap', gap: 12 },
  tile: {
    borderWidth: 1,
    borderColor: colors.border,
    borderRadius: 12,
    backgroundColor: colors.paper,
    padding: 10,
    gap: 6,
  },
  tileImage: { width: '100%', aspectRatio: 1, borderRadius: 8 },
  tileName: { fontFamily: fonts.strong, fontSize: 13.5, color: colors.ink },
  tilePrice: { fontFamily: fonts.strong, fontSize: 13.5, color: colors.forest },
});
