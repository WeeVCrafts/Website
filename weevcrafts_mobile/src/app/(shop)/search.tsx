import Feather from '@expo/vector-icons/Feather';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { getPublicCategories, type Sort } from '@/api/catalog';
import { CatalogGrid, useCatalog } from '@/features/catalog';
import { hapticSelection } from '@/platform/haptics';
import { colors, fonts } from '@/ui/theme';

type SortOption = 'relevance' | NonNullable<Sort>;

const sorts: { value: SortOption; label: string }[] = [
  { value: 'relevance', label: 'Relevance' },
  { value: 'newest', label: 'Newest' },
  { value: 'price_asc', label: 'Price: Low-High' },
  { value: 'price_desc', label: 'Price: High-Low' },
];

export default function SearchScreen() {
  const insets = useSafeAreaInsets();
  const [draft, setDraft] = useState('');
  const [query, setQuery] = useState('');
  const [sort, setSort] = useState<SortOption>('relevance');
  const [price, setPrice] = useState('');
  const [stocked, setStocked] = useState(false);
  const [category, setCategory] = useState<string>('');

  const categoriesQuery = useQuery({
    queryKey: ['public-categories'],
    queryFn: ({ signal }) => getPublicCategories(signal),
    staleTime: 120_000,
  });

  useEffect(() => {
    const timer = setTimeout(() => setQuery(draft.trim()), 250);
    return () => clearTimeout(timer);
  }, [draft]);

  const result = useCatalog(query, sort === 'relevance' ? undefined : sort, category || undefined, price || undefined, stocked);
  const categories = categoriesQuery.data ?? [];

  return (
    <View style={styles.screen}>
      <View style={[styles.topBar, { paddingTop: insets.top + 8 }]}>
        <View style={styles.searchWrap}>
          <Feather name="search" size={17} color={colors.muted} aria-hidden />
          <TextInput
            value={draft}
            onChangeText={setDraft}
            placeholder="Search brassware, pottery, handloom…"
            placeholderTextColor={colors.muted}
            returnKeyType="search"
            onSubmitEditing={() => setQuery(draft.trim())}
            accessibilityLabel="Search the marketplace"
            style={styles.input}
          />
          {draft ? (
            <Pressable
              accessibilityRole="button"
              accessibilityLabel="Clear search"
              onPress={() => {
                setDraft('');
                setQuery('');
              }}
              hitSlop={14}
            >
              <Feather name="x-circle" size={17} color={colors.muted} />
            </Pressable>
          ) : null}
        </View>

        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.chips}>
          {sorts.map((option) => {
            const active = sort === option.value;
            return (
              <Pressable
                key={option.value}
                accessibilityRole="button"
                accessibilityState={{ selected: active }}
                onPress={() => {
                  hapticSelection();
                  setSort(option.value);
                }}
                style={[styles.chip, active && styles.selected]}
              >
                <Text style={[styles.chipLabel, active && styles.selectedLabel]}>{option.label}</Text>
              </Pressable>
            );
          })}
          <Pressable accessibilityRole="checkbox" accessibilityState={{ checked: stocked }}
            onPress={() => setStocked(!stocked)} style={[styles.chip, stocked && styles.selected]}>
            <Text style={[styles.chipLabel, stocked && styles.selectedLabel]}>In stock</Text>
          </Pressable>
          {[
            ['under-1000', 'Under ₹1,000'], ['under-1500', 'Under ₹1,500'],
            ['1000-2500', '₹1,000 – ₹2,500'], ['2500-5000', '₹2,500 – ₹5,000'], ['over-5000', '₹5,000+'],
          ].map(([id, label]) => (
            <Pressable key={id} accessibilityRole="button" accessibilityState={{ selected: price === id }}
              onPress={() => setPrice(price === id ? '' : id)} style={[styles.chip, price === id && styles.selected]}>
              <Text style={[styles.chipLabel, price === id && styles.selectedLabel]}>{label}</Text>
            </Pressable>
          ))}
          {categories.map((c) => {
            const active = category === c.slug;
            return (
              <Pressable
                key={c.slug}
                accessibilityRole="button"
                accessibilityState={{ selected: active }}
                onPress={() => {
                  hapticSelection();
                  setCategory(active ? '' : c.slug);
                }}
                style={[styles.chip, active && styles.selected]}
              >
                <Text style={[styles.chipLabel, active && styles.selectedLabel]}>{c.name}</Text>
              </Pressable>
            );
          })}
        </ScrollView>
      </View>

      <CatalogGrid
        result={result}
        onClearFilters={query || category || price || stocked ? () => { setDraft(''); setQuery(''); setCategory(''); setPrice(''); setStocked(false); } : undefined}
        emptyMessage={
          query || category || price || stocked
            ? 'No crafts matched. Try a different search or clear filters.'
            : 'Type a craft, material, region, or maker studio.'
        }
        header={<View style={styles.listGap} />}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.paper },
  topBar: {
    backgroundColor: colors.surface,
    paddingHorizontal: 14,
    paddingBottom: 10,
    gap: 10,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: colors.border,
  },
  searchWrap: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    minHeight: 44,
    borderRadius: 12,
    paddingHorizontal: 13,
    backgroundColor: colors.paper,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.border,
  },
  input: {
    flex: 1,
    color: colors.ink,
    fontFamily: fonts.body,
    fontSize: 15,
    paddingVertical: 8,
  },
  chips: { gap: 8, paddingVertical: 2 },
  chip: {
    minHeight: 44,
    justifyContent: 'center',
    borderRadius: 999,
    paddingHorizontal: 13,
    paddingVertical: 7,
    backgroundColor: colors.paper,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.border,
  },
  selected: { backgroundColor: colors.forest, borderColor: colors.forest },
  chipLabel: { color: colors.ink, fontFamily: fonts.strong, fontSize: 12.5 },
  selectedLabel: { color: colors.surface },
  listGap: { height: 4 },
});
