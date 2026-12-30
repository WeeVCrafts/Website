import Feather from '@expo/vector-icons/Feather';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { getPublicCategories, type Sort } from '@/api/catalog';
import { CatalogGrid, useCatalog } from '@/features/catalog';
import { usePreferredCountry } from '@/features/catalog/catalog-data';
import { hapticSelection } from '@/platform/haptics';
import { colors, fonts } from '@/ui/theme';
import { Action, ChipBar, SheetModal } from '@/features/workspace/ui';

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
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [country, setCountry] = usePreferredCountry();

  const categoriesQuery = useQuery({
    queryKey: ['public-categories'],
    queryFn: ({ signal }) => getPublicCategories(signal),
    staleTime: 120_000,
  });

  useEffect(() => {
    const timer = setTimeout(() => setQuery(draft.trim()), 250);
    return () => clearTimeout(timer);
  }, [draft]);

  const result = useCatalog(query, sort === 'relevance' ? undefined : sort, category || undefined, price || undefined, stocked, country);
  const categories = categoriesQuery.data ?? [];
  const activeFilterCount = Number(Boolean(category)) + Number(Boolean(price)) + Number(stocked);
  const clearFilters = () => {
    setDraft('');
    setQuery('');
    setCategory('');
    setPrice('');
    setStocked(false);
    setFiltersOpen(false);
  };

  return (
    <View accessibilityRole="summary" accessibilityLabel="Explore WeevCrafts crafts" style={styles.screen}>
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

        <View style={styles.controlRow}>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={`Showing ${country === 'US' ? 'United States' : 'India'} catalogue. Tap to switch country`}
            onPress={() => setCountry(country === 'IN' ? 'US' : 'IN')}
            style={styles.countryButton}
          >
            <Text style={styles.countryLabel}>{country === 'IN' ? 'INR · India' : 'USD · US'}</Text>
          </Pressable>
          <ScrollView horizontal showsHorizontalScrollIndicator={false} style={{ flex: 1 }} contentContainerStyle={styles.chips}>
          {sorts.slice(0, 2).map((option) => {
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
          </ScrollView>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={activeFilterCount ? `Filters, ${activeFilterCount} active` : 'Open filters'}
            onPress={() => setFiltersOpen(true)}
            style={[styles.filterButton, activeFilterCount > 0 && styles.filterButtonActive]}
          >
            <Feather name="sliders" size={16} color={activeFilterCount > 0 ? colors.surface : colors.forest} />
            <Text style={[styles.filterLabel, activeFilterCount > 0 && styles.filterLabelActive]}>
              Filter{activeFilterCount ? ` · ${activeFilterCount}` : ''}
            </Text>
          </Pressable>
        </View>
      </View>

      <CatalogGrid
        result={result}
        onClearFilters={query || category || price || stocked ? clearFilters : undefined}
        emptyMessage={
          query || category || price || stocked
            ? 'No crafts matched. Try a different search or clear filters.'
            : 'Type a craft, material, region, or maker studio.'
        }
        header={<View style={styles.listGap} />}
      />

      <SheetModal
        visible={filtersOpen}
        title="Filter crafts"
        subtitle="Narrow the collection without losing your search."
        onClose={() => setFiltersOpen(false)}
      >
        <Text style={styles.filterHeading}>Sort by</Text>
        <ChipBar
          value={sort}
          onChange={setSort}
          options={sorts}
        />
        <Text style={styles.filterHeading}>Category</Text>
        <ChipBar
          value={category || 'all'}
          onChange={(value) => setCategory(value === 'all' ? '' : value)}
          options={[{ label: 'All', value: 'all' }, ...categories.map((item) => ({ label: item.name, value: item.slug }))]}
        />
        <Text style={styles.filterHeading}>Price</Text>
        <ChipBar
          value={price || 'all'}
          onChange={(value) => setPrice(value === 'all' ? '' : value)}
          options={[
            { label: 'Any price', value: 'all' },
            { label: country === 'US' ? 'Under $10' : 'Under ₹1,000', value: 'under-1000' },
            { label: country === 'US' ? 'Under $15' : 'Under ₹1,500', value: 'under-1500' },
            { label: country === 'US' ? '$10 – $25' : '₹1,000 – ₹2,500', value: '1000-2500' },
            { label: country === 'US' ? '$25 – $50' : '₹2,500 – ₹5,000', value: '2500-5000' },
            { label: country === 'US' ? '$50+' : '₹5,000+', value: 'over-5000' },
          ]}
        />
        <Pressable
          accessibilityRole="checkbox"
          accessibilityState={{ checked: stocked }}
          onPress={() => setStocked((current) => !current)}
          style={[styles.stockToggle, stocked && styles.stockToggleActive]}
        >
          <Feather name={stocked ? 'check-square' : 'square'} size={18} color={stocked ? colors.forest : colors.muted} />
          <Text style={styles.stockToggleText}>Show only pieces in stock</Text>
        </Pressable>
        <View style={styles.filterActions}>
          <Action label="Clear all" secondary onPress={clearFilters} />
          <Action label="Show results" onPress={() => setFiltersOpen(false)} />
        </View>
      </SheetModal>
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.paper },
  topBar: {
    backgroundColor: colors.surface,
    paddingHorizontal: 14,
    paddingBottom: 10,
    gap: 9,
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
  controlRow: { flexDirection: 'row', alignItems: 'center', gap: 8 },
  countryButton: { minHeight: 44, justifyContent: 'center', borderRadius: 999, paddingHorizontal: 11, backgroundColor: colors.surfaceSoft, borderWidth: StyleSheet.hairlineWidth, borderColor: colors.border },
  countryLabel: { color: colors.forest, fontFamily: fonts.strong, fontSize: 11.5 },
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
  filterButton: {
    minHeight: 44,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 5,
    borderRadius: 999,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.forest,
    backgroundColor: colors.surface,
    paddingHorizontal: 13,
  },
  filterButtonActive: { backgroundColor: colors.forest, borderColor: colors.forest },
  filterLabel: { color: colors.forest, fontFamily: fonts.strong, fontSize: 12.5 },
  filterLabelActive: { color: colors.surface },
  filterHeading: { color: colors.forest, fontFamily: fonts.strong, fontSize: 15, marginTop: 4 },
  stockToggle: { minHeight: 48, flexDirection: 'row', alignItems: 'center', gap: 10, paddingHorizontal: 4 },
  stockToggleActive: { backgroundColor: colors.surfaceSoft, borderRadius: 10, paddingHorizontal: 10 },
  stockToggleText: { color: colors.ink, fontFamily: fonts.strong, fontSize: 14 },
  filterActions: { flexDirection: 'row', gap: 8, paddingTop: 4 },
  listGap: { height: 4 },
});
