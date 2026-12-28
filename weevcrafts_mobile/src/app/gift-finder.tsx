import Feather from '@expo/vector-icons/Feather';
import { useQuery } from '@tanstack/react-query';
import { router } from 'expo-router';
import { useMemo, useState } from 'react';
import { Pressable, ScrollView, StyleSheet, Text, TextInput, View } from 'react-native';
import { getGiftFinder } from '@/api/catalog';
import { ProductTile } from '@/features/catalog';
import { colors, fonts } from '@/ui/theme';

const occasions = [
  { value: '', label: 'Any occasion' },
  { value: 'birthday', label: 'Birthday' },
  { value: 'housewarming', label: 'Housewarming' },
  { value: 'wedding', label: 'Wedding' },
  { value: 'thank-you', label: 'Thank you' },
];

export default function GiftFinderScreen() {
  const [occasion, setOccasion] = useState('');
  const [budget, setBudget] = useState('2500');
  const [postalCode, setPostalCode] = useState('');
  const [neededBy, setNeededBy] = useState('');
  const [submitted, setSubmitted] = useState(false);
  const query = useQuery({
    queryKey: ['gift-finder', submitted, occasion, budget, postalCode, neededBy],
    enabled: submitted,
    queryFn: ({ signal }) => getGiftFinder({ occasion, maxPriceRupees: budget, postalCode, neededBy }, signal),
  });
  const products = query.data?.products ?? [];
  const status = query.data?.delivery_status;
  const canCheckDelivery = postalCode.length === 6 && neededBy.length === 10;
  const helper = useMemo(() => {
    if (!submitted) return 'Choose an occasion and budget. Add a PIN code and date if delivery timing matters.';
    if (status === 'delivery_confirmed') return 'Delivery is confirmed for the selected PIN and date.';
    if (status === 'delivery_unavailable') return 'No in-stock gift matched that delivery promise. Try a later date or another PIN.';
    return 'Add a PIN code and needed-by date to confirm delivery.';
  }, [status, submitted]);

  return (
    <ScrollView style={styles.screen} contentContainerStyle={styles.content} keyboardShouldPersistTaps="handled">
      <Pressable accessibilityRole="button" accessibilityLabel="Back to home" onPress={() => router.back()} style={styles.back}>
        <Feather name="arrow-left" size={18} color={colors.forest} />
        <Text style={styles.backText}>Back</Text>
      </Pressable>
      <Text accessibilityRole="header" style={styles.title}>Find a gift that arrives in time</Text>
      <Text style={styles.subtitle}>A short list of handmade pieces, filtered by your moment and budget.</Text>

      <View style={styles.form}>
        <Text style={styles.label}>Occasion</Text>
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.chips}>
          {occasions.map((item) => (
            <Pressable key={item.value || 'any'} accessibilityRole="button" accessibilityState={{ selected: occasion === item.value }} onPress={() => setOccasion(item.value)} style={[styles.chip, occasion === item.value && styles.chipSelected]}>
              <Text style={[styles.chipText, occasion === item.value && styles.chipTextSelected]}>{item.label}</Text>
            </Pressable>
          ))}
        </ScrollView>
        <Text style={styles.label}>Maximum budget (INR)</Text>
        <TextInput value={budget} onChangeText={setBudget} keyboardType="number-pad" inputMode="numeric" placeholder="2500" placeholderTextColor={colors.muted} accessibilityLabel="Maximum budget in rupees" style={styles.input} />
        <View style={styles.row}>
          <View style={styles.half}><Text style={styles.label}>PIN code</Text><TextInput value={postalCode} onChangeText={(value) => setPostalCode(value.replace(/\D/g, '').slice(0, 6))} keyboardType="number-pad" inputMode="numeric" placeholder="560001" placeholderTextColor={colors.muted} accessibilityLabel="Delivery PIN code" style={styles.input} /></View>
          <View style={styles.half}><Text style={styles.label}>Needed by</Text><TextInput value={neededBy} onChangeText={setNeededBy} placeholder="YYYY-MM-DD" placeholderTextColor={colors.muted} accessibilityLabel="Needed by date" style={styles.input} /></View>
        </View>
        <Pressable accessibilityRole="button" onPress={() => setSubmitted(true)} style={styles.primary}>
          <Text style={styles.primaryText}>Show gift ideas</Text>
        </Pressable>
        <Text accessibilityRole="text" style={styles.helper}>{helper}</Text>
        {!canCheckDelivery && submitted ? <Text style={styles.note}>Delivery is not confirmed until both fields are complete.</Text> : null}
      </View>

      {query.isPending ? <Text style={styles.loading}>Finding suitable gifts…</Text> : null}
      {query.isError ? <Text accessibilityRole="alert" style={styles.error}>{query.error.message}</Text> : null}
      {products.length > 0 ? (
        <View style={styles.results}>
          <Text style={styles.resultsTitle}>Gift ideas</Text>
          <View style={styles.grid}>{products.map((product) => <ProductTile key={product.id} product={product} />)}</View>
        </View>
      ) : submitted && !query.isPending && !query.isError ? <Text style={styles.empty}>No gifts matched yet. Try a wider budget or a later date.</Text> : null}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.paper },
  content: { padding: 18, paddingBottom: 42, gap: 12 },
  back: { flexDirection: 'row', alignItems: 'center', gap: 8, minHeight: 44 },
  backText: { color: colors.forest, fontFamily: fonts.strong, fontSize: 14 },
  title: { color: colors.forest, fontFamily: fonts.title, fontSize: 31, lineHeight: 37, marginTop: 5 },
  subtitle: { color: colors.muted, fontFamily: fonts.body, fontSize: 15, lineHeight: 22 },
  form: { backgroundColor: colors.surface, borderRadius: 16, padding: 16, borderWidth: StyleSheet.hairlineWidth, borderColor: colors.border, gap: 10, marginTop: 6 },
  label: { color: colors.ink, fontFamily: fonts.strong, fontSize: 13 },
  chips: { gap: 8, paddingVertical: 2 },
  chip: { minHeight: 40, justifyContent: 'center', paddingHorizontal: 13, borderRadius: 20, borderWidth: 1, borderColor: colors.border, backgroundColor: colors.paper },
  chipSelected: { backgroundColor: colors.forest, borderColor: colors.forest },
  chipText: { color: colors.ink, fontFamily: fonts.strong, fontSize: 13 },
  chipTextSelected: { color: colors.surface },
  input: { minHeight: 46, borderWidth: 1, borderColor: colors.border, borderRadius: 10, paddingHorizontal: 12, color: colors.ink, fontFamily: fonts.body, fontSize: 16, backgroundColor: colors.paper },
  row: { flexDirection: 'row', gap: 10 },
  half: { flex: 1, gap: 6 },
  primary: { minHeight: 48, borderRadius: 10, backgroundColor: colors.forest, alignItems: 'center', justifyContent: 'center', marginTop: 4 },
  primaryText: { color: colors.surface, fontFamily: fonts.strong, fontSize: 15 },
  helper: { color: colors.forest, fontFamily: fonts.body, fontSize: 13, lineHeight: 19 },
  note: { color: colors.muted, fontFamily: fonts.body, fontSize: 12 },
  loading: { color: colors.muted, fontFamily: fonts.body, paddingVertical: 20 },
  error: { color: colors.clay, fontFamily: fonts.strong, paddingVertical: 16 },
  empty: { color: colors.muted, fontFamily: fonts.body, lineHeight: 21, paddingVertical: 24 },
  results: { gap: 10, marginTop: 8 },
  resultsTitle: { color: colors.forest, fontFamily: fonts.title, fontSize: 24 },
  grid: { flexDirection: 'row', flexWrap: 'wrap', gap: 10 },
});
