import Feather from '@expo/vector-icons/Feather';
import { useQuery } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useState } from 'react';
import { Image, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { getPublicBootstrap, getPublicMakers, productImageURL } from '@/api/catalog';
import { CatalogGrid, HeroBannerCarousel, useCatalog } from '@/features/catalog';
import { usePreferredCountry } from '@/features/catalog/catalog-data';
import { useAccount } from '@/features/workspace/session';
import { hapticLight, hapticSelection } from '@/platform/haptics';
import { colors, fonts } from '@/ui/theme';

export default function BrowseScreen() {
  const { account } = useAccount();
  const [selectedCategory, setSelectedCategory] = useState<string>('');
  const [country, setCountry] = usePreferredCountry();
  const result = useCatalog('', undefined, selectedCategory || undefined, undefined, undefined, country);

  const bootstrapQuery = useQuery({
    queryKey: ['bootstrap', account?.generation ?? 'guest'],
    queryFn: ({ signal }) => getPublicBootstrap(signal, account?.token),
    staleTime: 60_000,
  });

  const makersQuery = useQuery({
    queryKey: ['makers', 'preview', account?.generation ?? 'guest'],
    queryFn: ({ signal }) => getPublicMakers(signal, account?.token, 8),
    staleTime: 60_000,
  });

  const categories = (bootstrapQuery.data?.categories ?? []).filter(
    (category) => category.show_in_navigation !== false || category.slug === selectedCategory,
  );
  const heroSlides = bootstrapQuery.data?.hero_slides;
  const heroMotion = bootstrapQuery.data?.hero_motion;
  const makers = makersQuery.data ?? [];

  const handleHeroAction = (rawUrl: string) => {
    try {
      const parsed = new URL(rawUrl, 'https://weevcrafts.com');
      if (!['https://weevcrafts.com', 'https://www.weevcrafts.com'].includes(parsed.origin)) return;
      const cat = parsed.searchParams.get('category');
      if (cat) {
        // A campaign may remain published after its category empties.
        const category = bootstrapQuery.data?.categories.find(item => item.slug === cat);
        setSelectedCategory(bootstrapQuery.data && (!category || category.product_count === 0) && cat !== 'offers' ? '' : cat);
        return;
      }
      if (parsed.pathname === '/makers' || parsed.pathname === '/makers/') {
        router.push('/makers');
        return;
      }
      const studio = parsed.pathname.match(/^\/makers\/(\d+)\/?$/);
      if (studio) {
        router.push({ pathname: '/makers/[id]', params: { id: studio[1] } });
        return;
      }
      const product = parsed.pathname.match(/^\/products\/([a-z0-9-]+)\/?$/i);
      if (product) {
        router.push({ pathname: '/products/[slug]', params: { slug: product[1] } });
        return;
      }
      if (parsed.pathname === '/products' || parsed.pathname === '/categories') {
        setSelectedCategory('');
        return;
      }
    } catch {
      // Fall back to search view on unexpected URL format.
    }
    router.push('/search');
  };

  return (
    <View accessibilityRole="summary" accessibilityLabel="WeevCrafts craft marketplace" style={styles.root}>
      {/* Sticky Amazon/Flipkart-inspired quick search header */}
      <View style={styles.stickySearch}>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Find a craft or maker"
          onPress={() => {
            hapticLight();
            router.push('/search');
          }}
          style={({ pressed }) => [styles.searchPill, pressed && { opacity: 0.85 }]}
        >
          <Feather name="search" size={17} color={colors.muted} aria-hidden />
          <Text style={styles.searchPlaceholder}>Find a craft or maker</Text>
        </Pressable>
        <Pressable accessibilityRole="button" accessibilityLabel="Open gift finder" onPress={() => router.push('/gift-finder' as never)} style={styles.giftFinderLink}>
          <Feather name="gift" size={15} color={colors.clay} aria-hidden />
          <Text style={styles.giftFinderText}>Need a gift? Find one by occasion and budget</Text>
        </Pressable>
      </View>

      <CatalogGrid
        result={result}
        onClearFilters={selectedCategory ? () => setSelectedCategory('') : undefined}
        emptyMessage="No crafts available in this category yet."
        header={
          <View style={styles.header}>
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={`Showing ${country === 'US' ? 'United States' : 'India'} catalogue. Tap to switch country`}
              onPress={() => setCountry(country === 'IN' ? 'US' : 'IN')}
              style={styles.countryButton}
            >
              <Text style={styles.countryText}>{country === 'IN' ? 'INR · India catalogue' : 'USD · US catalogue'}</Text>
            </Pressable>
            {bootstrapQuery.isError ? (
              <Pressable accessibilityRole="button" onPress={() => void bootstrapQuery.refetch()} style={styles.chip}>
                <Text style={styles.chipText}>Collections unavailable. Tap to retry.</Text>
              </Pressable>
            ) : null}

            {!selectedCategory && heroSlides?.length ? (
              <HeroBannerCarousel slides={heroSlides} motion={heroMotion} onNavigateUrl={handleHeroAction} />
            ) : null}

            {categories.length > 0 || selectedCategory ? (
              <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.chipsRow}>
                <Pressable
                  accessibilityRole="button"
                  accessibilityState={{ selected: !selectedCategory }}
                  onPress={() => {
                    hapticSelection();
                    setSelectedCategory('');
                  }}
                  style={[styles.chip, !selectedCategory && styles.chipSelected]}
                >
                  <Text style={[styles.chipText, !selectedCategory && styles.chipTextSelected]}>All</Text>
                </Pressable>
                {categories.map((cat) => {
                  const active = selectedCategory === cat.slug;
                  return (
                    <Pressable
                      key={cat.slug}
                      accessibilityRole="button"
                      accessibilityState={{ selected: active }}
                      onPress={() => {
                        hapticSelection();
                        setSelectedCategory(active ? '' : cat.slug);
                      }}
                      style={[styles.chip, active && styles.chipSelected]}
                    >
                      <Text style={[styles.chipText, active && styles.chipTextSelected]}>{cat.name}</Text>
                    </Pressable>
                  );
                })}
              </ScrollView>
            ) : null}

            {!selectedCategory && makers.length > 0 ? (
              <View style={styles.makersSection}>
                <View style={styles.sectionHeading}>
                  <Text style={styles.sectionTitle}>From our makers</Text>
                  <Pressable
                    accessibilityRole="button"
                    accessibilityLabel="View all makers"
                    onPress={() => router.push('/makers')}
                    style={styles.viewAll}
                  >
                    <Text style={styles.viewAllText}>View all</Text>
                    <Feather name="arrow-right" size={14} color={colors.clay} aria-hidden />
                  </Pressable>
                </View>
                <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.makersRow}>
                  {makers.slice(0, 8).map((m) => {
                    const avatar = m.portrait_url ? productImageURL(m.portrait_url, 320) : undefined;
                    return (
                      <Pressable
                        key={m.id}
                        accessibilityRole="button"
                        accessibilityLabel={`${m.name}, ${m.product_count} crafts`}
                        onPress={() => {
                          hapticLight();
                          router.push({ pathname: '/makers/[id]', params: { id: String(m.id) } });
                        }}
                        style={styles.makerPill}
                      >
                        {avatar ? (
                          <Image source={{ uri: avatar }} style={styles.makerAvatar} accessibilityLabel={m.name} />
                        ) : (
                          <View style={[styles.makerAvatar, styles.makerFallback]}>
                            <Text style={styles.makerInitial}>{(m.name || 'A')[0].toUpperCase()}</Text>
                          </View>
                        )}
                        <View>
                          <Text numberOfLines={1} style={styles.makerName}>
                            {m.name}
                          </Text>
                          <Text numberOfLines={1} style={styles.makerCount}>
                            {m.product_count} crafts
                          </Text>
                        </View>
                      </Pressable>
                    );
                  })}
                </ScrollView>
              </View>
            ) : null}
          </View>
        }
      />
    </View>
  );
}

const styles = StyleSheet.create({
  root: { flex: 1, backgroundColor: colors.paper },
  stickySearch: {
    backgroundColor: colors.surface,
    paddingHorizontal: 14,
    paddingBottom: 10,
    paddingTop: 4,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: colors.border,
  },
  searchPill: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    backgroundColor: colors.paper,
    borderRadius: 12,
    paddingHorizontal: 14,
    height: 44,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.border,
  },
  searchPlaceholder: {
    flex: 1,
    color: colors.muted,
    fontFamily: fonts.body,
    fontSize: 14.5,
  },
  giftFinderLink: { flexDirection: 'row', alignItems: 'center', gap: 7, minHeight: 36, paddingHorizontal: 4 },
  giftFinderText: { color: colors.clay, fontFamily: fonts.strong, fontSize: 12.5 },
  header: { gap: 12, paddingTop: 4, paddingBottom: 8 },
  countryButton: { alignSelf: 'flex-start', minHeight: 40, justifyContent: 'center', borderRadius: 999, paddingHorizontal: 12, backgroundColor: colors.surface, borderWidth: StyleSheet.hairlineWidth, borderColor: colors.border },
  countryText: { color: colors.forest, fontFamily: fonts.strong, fontSize: 12.5 },
  chipsRow: { gap: 8, paddingVertical: 2 },
  chip: {
    borderRadius: 999,
    paddingHorizontal: 15,
    paddingVertical: 8,
    backgroundColor: colors.surface,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.border,
  },
  chipSelected: { backgroundColor: colors.forest, borderColor: colors.forest },
  chipText: { fontFamily: fonts.strong, fontSize: 13, color: colors.ink },
  chipTextSelected: { color: colors.surface },
  makersRow: { gap: 8 },
  makerPill: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 9,
    backgroundColor: colors.surface,
    borderRadius: 999,
    paddingVertical: 6,
    paddingLeft: 6,
    paddingRight: 14,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.border,
  },
  makerAvatar: { width: 32, height: 32, borderRadius: 16, backgroundColor: colors.imagePlaceholder },
  makerFallback: { alignItems: 'center', justifyContent: 'center', backgroundColor: colors.surfaceSoft },
  makerInitial: { fontFamily: fonts.strong, fontSize: 14, color: colors.forest },
  makerName: { fontFamily: fonts.strong, fontSize: 12.5, color: colors.ink, maxWidth: 110 },
  makerCount: { fontFamily: fonts.body, fontSize: 11, color: colors.muted },
  makersSection: { gap: 8, paddingTop: 2 },
  sectionHeading: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 12 },
  sectionTitle: { color: colors.forest, fontFamily: fonts.title, fontSize: 21, lineHeight: 27 },
  viewAll: { minHeight: 44, flexDirection: 'row', alignItems: 'center', gap: 4, paddingHorizontal: 4 },
  viewAllText: { color: colors.clay, fontFamily: fonts.strong, fontSize: 13 },
});
