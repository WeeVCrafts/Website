import Feather from '@expo/vector-icons/Feather';
import { router } from 'expo-router';
import { useEffect, useState } from 'react';
import { Image, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { productImageURL } from '@/api/catalog';
import { money } from '@/features/catalog/catalog-grid';
import { useAccount } from '@/features/workspace/session';
import { getGrowthProducts, setGrowthProducts, STORAGE_KEYS, type GrowthProductSnapshot } from '@/platform/storage';
import { colors, fonts } from '@/ui/theme';

export default function CompareScreen() {
  const { account } = useAccount();
  const scope = account?.userId ? String(account.userId) : 'guest';
  const [items, setItems] = useState<GrowthProductSnapshot[]>([]);

  useEffect(() => {
    void getGrowthProducts(STORAGE_KEYS.compareProducts, scope).then(setItems);
  }, [scope]);

  const remove = async (slug: string) => {
    const next = items.filter((item) => item.slug !== slug);
    setItems(next);
    await setGrowthProducts(STORAGE_KEYS.compareProducts, scope, next);
  };

  return (
    <View style={styles.root}>
      <View style={styles.header}>
        <Pressable accessibilityRole="button" accessibilityLabel="Go back" onPress={() => router.back()} style={styles.back}>
          <Feather name="arrow-left" size={20} color={colors.ink} />
        </Pressable>
        <View style={{ flex: 1 }}>
          <Text accessibilityRole="header" style={styles.title}>Compare crafts</Text>
          <Text style={styles.subtitle}>A private shortlist saved on this device.</Text>
        </View>
      </View>
      {items.length === 0 ? (
        <View style={styles.empty}>
          <Feather name="columns" size={30} color={colors.forest} />
          <Text style={styles.emptyTitle}>Nothing to compare yet</Text>
          <Text style={styles.emptyText}>Choose Compare craft on up to three product pages to see price, stock and maker details together.</Text>
          <Pressable accessibilityRole="button" onPress={() => router.replace('/')} style={styles.primary}><Text style={styles.primaryText}>Browse crafts</Text></Pressable>
        </View>
      ) : (
        <ScrollView contentContainerStyle={styles.scroll} horizontal showsHorizontalScrollIndicator={false}>
          {items.map((item) => (
            <View key={item.slug} style={styles.card}>
              <Image source={{ uri: productImageURL(item.image_url, 320) }} style={styles.image} accessibilityLabel={item.name} />
              <Text style={styles.brand}>{item.brand || item.category_name || 'WeevCrafts'}</Text>
              <Text style={styles.name}>{item.name}</Text>
              <Text style={styles.price}>{money(item.price_cents)}</Text>
              <Text style={styles.stock}>{item.available && item.available > 0 ? `${item.available} in stock` : 'Currently unavailable'}</Text>
              <Pressable accessibilityRole="button" onPress={() => router.push({ pathname: '/products/[slug]', params: { slug: item.slug } })} style={styles.secondary}>
                <Text style={styles.secondaryText}>View craft</Text>
              </Pressable>
              <Pressable accessibilityRole="button" onPress={() => void remove(item.slug)} style={styles.remove}>
                <Text style={styles.removeText}>Remove</Text>
              </Pressable>
            </View>
          ))}
        </ScrollView>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  root: { flex: 1, backgroundColor: colors.paper },
  header: { flexDirection: 'row', alignItems: 'center', gap: 10, padding: 16, backgroundColor: colors.surface, borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: colors.border },
  back: { width: 44, height: 44, borderRadius: 22, alignItems: 'center', justifyContent: 'center' },
  title: { color: colors.ink, fontFamily: fonts.title, fontSize: 23 },
  subtitle: { color: colors.muted, fontFamily: fonts.body, fontSize: 13, marginTop: 2 },
  scroll: { padding: 16, gap: 12, alignItems: 'flex-start' },
  card: { width: 220, backgroundColor: colors.surface, borderRadius: 14, padding: 12, gap: 7 },
  image: { width: '100%', height: 180, borderRadius: 10, backgroundColor: colors.imagePlaceholder },
  brand: { color: colors.forest, fontFamily: fonts.strong, fontSize: 12 },
  name: { color: colors.ink, fontFamily: fonts.strong, fontSize: 15, lineHeight: 20 },
  price: { color: colors.ink, fontFamily: fonts.strong, fontSize: 17 },
  stock: { color: colors.muted, fontFamily: fonts.body, fontSize: 12.5 },
  secondary: { minHeight: 42, borderRadius: 10, backgroundColor: colors.forest, alignItems: 'center', justifyContent: 'center', marginTop: 4 },
  secondaryText: { color: colors.surface, fontFamily: fonts.strong, fontSize: 13.5 },
  remove: { minHeight: 38, alignItems: 'center', justifyContent: 'center' },
  removeText: { color: colors.clay, fontFamily: fonts.strong, fontSize: 13 },
  empty: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 28, gap: 10 },
  emptyTitle: { color: colors.ink, fontFamily: fonts.title, fontSize: 23, textAlign: 'center' },
  emptyText: { color: colors.muted, fontFamily: fonts.body, fontSize: 14.5, lineHeight: 21, textAlign: 'center', maxWidth: 340 },
  primary: { minHeight: 46, paddingHorizontal: 20, borderRadius: 10, backgroundColor: colors.forest, alignItems: 'center', justifyContent: 'center', marginTop: 8 },
  primaryText: { color: colors.surface, fontFamily: fonts.strong, fontSize: 14 },
});
