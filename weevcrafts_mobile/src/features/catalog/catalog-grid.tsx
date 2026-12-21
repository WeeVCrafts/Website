import Feather from '@expo/vector-icons/Feather';
import { Link } from 'expo-router';
import { type ReactElement, useState } from 'react';
import {
  ActivityIndicator,
  FlatList,
  Pressable,
  StyleSheet,
  Text,
  View,
  useWindowDimensions,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { type Product } from '@/api/catalog';
import { hapticLight } from '@/platform/haptics';
import { colors, fonts } from '@/ui/theme';
import { useCatalog } from './catalog-data';
import { ProductMedia } from './product-media';

const wholeRupees = new Intl.NumberFormat('en-IN', {
  style: 'currency',
  currency: 'INR',
  maximumFractionDigits: 0,
});
const rupeesWithPaise = new Intl.NumberFormat('en-IN', { style: 'currency', currency: 'INR' });

export function money(cents: number): string {
  return (cents % 100 === 0 ? wholeRupees : rupeesWithPaise).format(cents / 100);
}

export function CatalogMessage({
  title,
  description,
  onRetry,
  actionLabel = 'Try again',
}: {
  title: string;
  description?: string;
  onRetry?: () => void;
  actionLabel?: string;
}) {
  return (
    <View style={styles.message}>
      <Text accessibilityRole="header" style={styles.messageTitle}>
        {title}
      </Text>
      {description ? <Text style={styles.messageBody}>{description}</Text> : null}
      {onRetry ? (
        <Pressable
          accessibilityRole="button"
          onPress={() => {
            hapticLight();
            onRetry();
          }}
          style={styles.retry}
        >
          <Text style={styles.retryText}>{actionLabel}</Text>
        </Pressable>
      ) : null}
    </View>
  );
}

type CatalogQuery = ReturnType<typeof useCatalog>;

export function CatalogGrid({
  result,
  header,
  emptyMessage,
  onClearFilters,
}: {
  result: CatalogQuery;
  header: ReactElement;
  emptyMessage: string;
  onClearFilters?: () => void;
}) {
  const { width, fontScale } = useWindowDimensions();
  const insets = useSafeAreaInsets();
  const [pulling, setPulling] = useState(false);
  const columns = fontScale >= 1.5 || width < 320 ? 1 : width >= 768 ? 3 : 2;
  const horizontalPadding = Math.max(12, insets.left + 8, insets.right + 8);
  const gap = 10;
  const tileWidth = Math.floor((Math.min(width, 960) - horizontalPadding * 2 - gap * (columns - 1)) / columns);

  const seen = new Set<number>();
  const rows =
    result.data?.pages
      .flatMap((page) => page.products)
      .filter((product) => {
        if (seen.has(product.id)) return false;
        seen.add(product.id);
        return true;
      }) ?? [];

  function refresh() {
    setPulling(true);
    void result.refetch().finally(() => setPulling(false));
  }

  return (
    <FlatList
      key={`${columns}-${tileWidth}`}
      data={rows}
      extraData={tileWidth}
      style={styles.list}
      contentContainerStyle={[styles.content, { paddingHorizontal: horizontalPadding }]}
      columnWrapperStyle={columns > 1 ? [styles.row, { gap }] : undefined}
      numColumns={columns}
      keyExtractor={(product) => String(product.id)}
      renderItem={({ item }) => <ProductTile product={item} columns={columns} tileWidth={tileWidth} />}
      ListHeaderComponent={header}
      ListEmptyComponent={
        result.isPending ? (
          <ActivityIndicator color={colors.forest} style={styles.loader} accessibilityLabel="Loading products" />
        ) : result.isError ? (
          <CatalogMessage title="Could not load products" description={result.error.message} onRetry={refresh} />
        ) : (
          <CatalogMessage title={emptyMessage} actionLabel="Browse all products" onRetry={onClearFilters} />
        )
      }
      ListFooterComponent={
        result.isFetchingNextPage ? (
          <ActivityIndicator color={colors.forest} style={styles.loader} accessibilityLabel="Loading more products" />
        ) : result.isFetchNextPageError ? (
          <CatalogMessage
            title="Could not load more products"
            onRetry={() => {
              void result.fetchNextPage();
            }}
          />
        ) : result.isRefetchError && rows.length > 0 ? (
          <CatalogMessage title="Could not refresh products" onRetry={refresh} />
        ) : undefined
      }
      onEndReached={() => {
        if (result.hasNextPage && !result.isFetching && !result.isFetchNextPageError) {
          void result.fetchNextPage();
        }
      }}
      onEndReachedThreshold={0.6}
      onRefresh={refresh}
      refreshing={pulling}
      keyboardShouldPersistTaps="handled"
      keyboardDismissMode="on-drag"
    />
  );
}

export function ProductTile({
  product,
  columns = 2,
  tileWidth,
}: {
  product: Product;
  columns?: number;
  tileWidth?: number;
}) {
  const hasDiscount = product.has_compare_at && product.compare_at_cents > product.price_cents;
  const pct = hasDiscount
    ? Math.round(((product.compare_at_cents - product.price_cents) / product.compare_at_cents) * 100)
    : 0;

  return (
    <View
      style={[
        styles.tileWrap,
        tileWidth ? { width: tileWidth, maxWidth: tileWidth } : { flex: 1, maxWidth: `${100 / columns}%` },
      ]}
    >
      <Link href={{ pathname: '/products/[slug]', params: { slug: product.slug } }} asChild>
        <Pressable
          accessibilityRole="link"
          accessibilityLabel={`${product.name}, ${money(product.price_cents)}`}
          onPress={hapticLight}
          style={({ pressed }) => [styles.tileCard, pressed && { opacity: 0.9 }]}
        >
          <ProductMedia path={product.image_url} rounded={false} />
          <View style={styles.info}>
            <Text style={styles.brand} numberOfLines={1}>
              {product.brand || product.category_name}
            </Text>
            <Text style={styles.name} numberOfLines={2}>
              {product.name}
            </Text>
            <View style={styles.priceRow}>
              <Text style={styles.price}>{money(product.price_cents)}</Text>
              {hasDiscount ? <Text style={styles.compareAt}>{money(product.compare_at_cents)}</Text> : null}
              {pct >= 5 ? <Text style={styles.discount}>{pct}% off</Text> : null}
            </View>
            {product.review_count > 0 || product.available === 0 ? (
              <View style={styles.metaRow}>
                {product.review_count > 0 ? (
                  <View style={styles.ratingPill}>
                    <Text style={styles.ratingText}>★ {product.rating.toFixed(1)}</Text>
                    <Text style={styles.reviewCount}>({product.review_count})</Text>
                  </View>
                ) : null}
                {product.available === 0 ? <Text style={styles.soldOut}>Sold out</Text> : null}
              </View>
            ) : null}
          </View>
        </Pressable>
      </Link>
    </View>
  );
}

export function SearchIcon({ color = colors.ink, size = 21 }: { color?: string; size?: number }) {
  return <Feather name="search" size={size} color={color} aria-hidden />;
}

const styles = StyleSheet.create({
  list: { backgroundColor: colors.paper, flex: 1 },
  content: { paddingTop: 8, paddingBottom: 28, width: '100%', maxWidth: 960, alignSelf: 'center' },
  row: { width: '100%', marginBottom: 10 },
  tileWrap: { marginBottom: 2 },
  tileCard: {
    width: '100%',
    backgroundColor: colors.surface,
    borderRadius: 12,
    overflow: 'hidden',
    shadowColor: '#000',
    shadowOpacity: 0.04,
    shadowRadius: 6,
    shadowOffset: { width: 0, height: 2 },
  },
  info: { padding: 10, gap: 3 },
  brand: { color: colors.muted, fontFamily: fonts.body, fontSize: 11.5 },
  name: { color: colors.ink, fontFamily: fonts.strong, fontSize: 13.5, lineHeight: 18 },
  priceRow: { flexDirection: 'row', alignItems: 'baseline', gap: 5, marginTop: 2, flexWrap: 'wrap' },
  price: { color: colors.ink, fontFamily: fonts.strong, fontSize: 15 },
  compareAt: { color: colors.muted, fontFamily: fonts.body, fontSize: 12, textDecorationLine: 'line-through' },
  discount: { color: colors.clay, fontFamily: fonts.strong, fontSize: 11.5 },
  metaRow: { flexDirection: 'row', alignItems: 'center', gap: 6, marginTop: 2 },
  ratingPill: { flexDirection: 'row', alignItems: 'center', gap: 3 },
  ratingText: { color: colors.forest, fontFamily: fonts.strong, fontSize: 11.5 },
  reviewCount: { color: colors.muted, fontFamily: fonts.body, fontSize: 11.5 },
  soldOut: { color: colors.clay, fontFamily: fonts.strong, fontSize: 11.5 },
  loader: { paddingVertical: 32 },
  message: { paddingVertical: 30, paddingHorizontal: 14, gap: 10 },
  messageTitle: { color: colors.ink, fontFamily: fonts.strong, fontSize: 17 },
  messageBody: { color: colors.muted, fontFamily: fonts.body, fontSize: 14.5, lineHeight: 21 },
  retry: {
    backgroundColor: colors.forest,
    minHeight: 44,
    paddingHorizontal: 18,
    justifyContent: 'center',
    borderRadius: 10,
    alignSelf: 'flex-start',
  },
  retryText: { color: colors.surface, fontFamily: fonts.strong, fontSize: 14.5 },
});
