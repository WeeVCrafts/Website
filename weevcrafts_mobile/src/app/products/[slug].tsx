import Feather from '@expo/vector-icons/Feather';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Stack, router, useLocalSearchParams } from 'expo-router';
import { useEffect, useState } from 'react';
import { ActivityIndicator, Image, Pressable, ScrollView, Share, StyleSheet, Text, TextInput, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { catalogOrigin, getProduct, getPublicProductDetail, productImageURL, type ProductDeliveryCheck } from '@/api/catalog';
import type { Cart } from '@/api/customer';
import { makeIdempotencyKey } from '@/api/workspace';
import { CatalogMessage, money } from '@/features/catalog/catalog-grid';
import { usePreferredCountry } from '@/features/catalog/catalog-data';
import { ProductMedia } from '@/features/catalog/product-media';
import { useAccount, useWorkspaceQuery } from '@/features/workspace/session';
import { hapticError, hapticLight, hapticSuccess } from '@/platform/haptics';
import {
  getGrowthProducts,
  setGrowthProducts,
  STORAGE_KEYS,
  type GrowthProductSnapshot,
} from '@/platform/storage';
import { colors, fonts } from '@/ui/theme';

export default function ProductDetailScreen() {
  const { slug: rawSlug } = useLocalSearchParams<{ slug?: string | string[] }>();
  const slug = Array.isArray(rawSlug) ? (rawSlug[0] ?? '') : (rawSlug ?? '');
  const { account, guestRequest, request } = useAccount();
  const client = useQueryClient();
  const insets = useSafeAreaInsets();
  const [savedOverride, setSavedOverride] = useState<boolean | null>(null);
  const [selectedVariantId, setSelectedVariantId] = useState<number | null>(null);
  const [qty, setQty] = useState(1);
  const [actionMsg, setActionMsg] = useState('');
  const [actionErr, setActionErr] = useState('');
  const [buyNowBusy, setBuyNowBusy] = useState(false);
  const [wishBusy, setWishBusy] = useState(false);
  const [pin, setPin] = useState('');
  const [checkedPin, setCheckedPin] = useState('');
  const [deliveryResult, setDeliveryResult] = useState<ProductDeliveryCheck | null>(null);
  const [deliveryBusy, setDeliveryBusy] = useState(false);
  const [deliveryErr, setDeliveryErr] = useState('');
  const [compareSaved, setCompareSaved] = useState(false);
  const [alertSaved, setAlertSaved] = useState(false);
  const [alertBusy, setAlertBusy] = useState(false);
  const [country] = usePreferredCountry();

  const detail = useQuery({
    queryKey: ['product-detail', slug, account?.userId ?? 'guest', country],
    queryFn: async ({ signal }) => {
      try {
        return await getPublicProductDetail(slug, signal, account?.token, { countryCode: country });
      } catch {
        const fallback = await getProduct(slug, signal);
        return { product: fallback, seller: null, reviews: [], related_products: [], wishlisted: false };
      }
    },
    enabled: slug.length > 0,
    staleTime: 30_000,
    gcTime: 5 * 60_000,
  });

  const isStaff = !!account && account.role !== 'customer';
  const reviewsEligibility = useWorkspaceQuery<{ eligible?: { product_id: number }[] }>(
    '/customer/reviews',
    account?.role === 'customer',
  );

  const growthScope = account?.userId ? String(account.userId) : 'guest';

  useEffect(() => {
    if (!detail.data?.product) return;
    const product = detail.data.product;
    const snapshot: GrowthProductSnapshot = {
      id: product.id,
      slug: product.slug,
      name: product.name,
      image_url: product.image_url,
      price_cents: product.price_cents,
      compare_at_cents: product.compare_at_cents,
      brand: product.brand,
      category_name: product.category_name,
      available: product.available,
      rating: product.rating,
    };
    void getGrowthProducts(STORAGE_KEYS.recentlyViewed, growthScope).then((items) => {
      void setGrowthProducts(
        STORAGE_KEYS.recentlyViewed,
        growthScope,
        [snapshot, ...items.filter((item) => item.slug !== snapshot.slug)],
      );
    });
    void getGrowthProducts(STORAGE_KEYS.compareProducts, growthScope).then((items) => {
      setCompareSaved(items.some((item) => item.slug === snapshot.slug));
    });
  }, [detail.data, growthScope]);

  const addBag = useMutation({
    mutationFn: (item: { variant_id: number; quantity: number }) =>
      guestRequest<Cart>('/cart/items', { method: 'POST', body: { variant_id: item.variant_id, quantity: item.quantity } }),
    onSuccess: (cart) => {
      hapticSuccess();
      setActionErr('');
      setActionMsg('Added to your bag');
      client.setQueryData(['cart', account?.generation ?? 'guest'], cart);
      void client.invalidateQueries({ queryKey: ['bootstrap'] });
    },
    onError: (e) => {
      hapticError();
      setActionErr((e as Error).message);
    },
  });

  const buyNow = async (variantId: number, quantity: number) => {
    if (buyNowBusy) return;
    setActionErr('');
    if (!account) {
      setBuyNowBusy(true);
      try {
        await addBag.mutateAsync({ variant_id: variantId, quantity });
        router.push('/account');
      } finally {
        setBuyNowBusy(false);
      }
      return;
    }
    setBuyNowBusy(true);
    try {
      const intent = await request<{ id: string }>('/checkout/intents', {
        method: 'POST',
        body: {
          variant_id: variantId,
          quantity,
          idempotency_key: makeIdempotencyKey('buynow'),
        },
      });
      hapticSuccess();
      router.push({ pathname: '/workspace/[section]', params: { section: 'checkout', intent: intent.id } });
    } catch (e) {
      hapticError();
      setActionErr((e as Error).message);
    } finally {
      setBuyNowBusy(false);
    }
  };

  const toggleWishlist = async (productId: number, currentSaved: boolean) => {
    if (wishBusy) return;
    if (!account) {
      router.push('/account');
      return;
    }
    setWishBusy(true);
    setSavedOverride(!currentSaved);
    setActionErr('');
    try {
      if (currentSaved) await request(`/customer/wishlist/${productId}`, { method: 'DELETE' });
      else await request('/customer/wishlist', { method: 'POST', body: { product_id: productId } });
      hapticSuccess();
    } catch (e) {
      setSavedOverride(currentSaved);
      hapticError();
      setActionErr((e as Error).message);
    } finally {
      void client.invalidateQueries({ queryKey: ['workspace', account.generation, '/customer/wishlist'] });
      setWishBusy(false);
    }
  };

  const toggleCompare = async () => {
    if (!detail.data?.product) return;
    const product = detail.data.product;
    const snapshot: GrowthProductSnapshot = {
      id: product.id,
      slug: product.slug,
      name: product.name,
      image_url: product.image_url,
      price_cents: product.price_cents,
      compare_at_cents: product.compare_at_cents,
      brand: product.brand,
      category_name: product.category_name,
      available: product.available,
      rating: product.rating,
    };
    const items = await getGrowthProducts(STORAGE_KEYS.compareProducts, growthScope);
    if (items.some((item) => item.slug === snapshot.slug)) {
      await setGrowthProducts(STORAGE_KEYS.compareProducts, growthScope, items.filter((item) => item.slug !== snapshot.slug));
      setCompareSaved(false);
      return;
    }
    if (items.length >= 3) {
      setActionErr('You can compare up to three crafts at a time. Remove one to add another.');
      return;
    }
    await setGrowthProducts(STORAGE_KEYS.compareProducts, growthScope, [snapshot, ...items]);
    setCompareSaved(true);
    setActionErr('Added to comparison. Open Compare from this screen to review the saved crafts.');
  };

  const toggleStockAlert = async () => {
    if (!account || account.role !== 'customer') {
      router.push('/account');
      return;
    }
    if (alertBusy) return;
    setAlertBusy(true);
    setActionErr('');
    try {
      if (alertSaved) {
        await request(`/customer/product-alerts/${detail.data?.product.id}`, { method: 'DELETE' });
        setAlertSaved(false);
        setActionMsg('Stock alert removed');
      } else {
        await request('/customer/product-alerts', { method: 'POST', body: { product_id: detail.data?.product.id, alert_kind: 'stock' } });
        setAlertSaved(true);
        setActionMsg('We will notify you when this craft is back in stock');
      }
    } catch (e) {
      setActionErr((e as Error).message);
    } finally {
      setAlertBusy(false);
    }
  };

  if (detail.isPending) {
    return (
      <>
        <Stack.Screen options={{ title: '' }} />
        <View style={[styles.root, { justifyContent: 'center', alignItems: 'center', gap: 12, padding: 24 }]}>
          <ActivityIndicator color={colors.forest} size="large" accessibilityLabel="Loading craft details" />
          <Text style={styles.mutedText}>Loading craft details…</Text>
        </View>
      </>
    );
  }

  if (detail.error || !detail.data) {
    return (
      <>
        <Stack.Screen options={{ title: 'Unavailable' }} />
        <CatalogMessage title="Unavailable" description={detail.error?.message} onRetry={() => void detail.refetch()} />
      </>
    );
  }

  const { product, variants = [], seller, reviews, related_products, wishlisted } = detail.data;
  const activeVariant =
    variants.find((v) => v.id === selectedVariantId) ??
    variants.find((v) => v.id === product.variant_id) ??
    variants[0] ??
    null;
  const activeVariantId = activeVariant?.id ?? product.variant_id;
  const activePriceCents = activeVariant?.price_cents ?? product.price_cents;
  const activeCompareAtCents = activeVariant?.compare_at_cents ?? product.compare_at_cents;
  const activeHasCompareAt = activeVariant ? activeVariant.has_compare_at : product.has_compare_at;
  const activeAvailable = activeVariant ? activeVariant.available : product.available;
  const activeImagePath = activeVariant?.image_url || product.image_url;
  const showVariantChips =
    variants.length > 1 || (variants.length === 1 && variants[0].name.toLowerCase() !== 'default variant');
  const saved = savedOverride ?? wishlisted;
  const sellerPortrait = seller?.portrait_url ? productImageURL(seller.portrait_url, 320) : undefined;
  const hasDiscount = activeHasCompareAt && activeCompareAtCents > activePriceCents;
  const pct = hasDiscount
    ? Math.round(((activeCompareAtCents - activePriceCents) / activeCompareAtCents) * 100)
    : 0;

  const shareProduct = () => {
    void Share.share({
      title: product.name,
        message: `${product.name} — ${money(activePriceCents, 'en', product.currency)} on WeevCrafts\n${catalogOrigin()}/products/${encodeURIComponent(product.slug)}`,
    });
  };

  return (
    <View style={styles.root}>
      <Stack.Screen
        options={{
          title: '',
          headerStyle: { backgroundColor: colors.surface },
          headerRight: () => (
            <Pressable
              accessibilityRole="button"
              accessibilityLabel="Share piece"
              hitSlop={10}
              onPress={() => {
                hapticLight();
                shareProduct();
              }}
              style={{ paddingHorizontal: 8 }}
            >
              <Feather name="share" size={20} color={colors.ink} />
            </Pressable>
          ),
        }}
      />

      <ScrollView
        contentContainerStyle={[
          styles.scroll,
          { paddingBottom: isStaff ? Math.max(32, insets.bottom + 16) : 112 + insets.bottom },
        ]}
      >
        <ProductMedia path={activeImagePath} detail />

        <View style={styles.buyBox}>
          <View style={styles.metaTop}>
            <Text style={styles.brandText}>
              {product.brand || seller?.name || product.category_name}
            </Text>
            {product.review_count > 0 ? (
              <View style={styles.ratingBadge}>
                <Text style={styles.ratingBadgeText}>★ {product.rating.toFixed(1)}</Text>
                <Text style={styles.ratingCount}>({product.review_count})</Text>
              </View>
            ) : null}
          </View>

          <Text accessibilityRole="header" style={styles.title}>
            {product.name}
          </Text>

          <View style={styles.priceRow}>
            {pct >= 5 ? <Text style={styles.pctBadge}>-{pct}%</Text> : null}
            <Text style={styles.price}>{money(activePriceCents, 'en', product.currency)}</Text>
            {hasDiscount ? <Text style={styles.compareAt}>{money(activeCompareAtCents, 'en', product.currency)}</Text> : null}
          </View>

          {showVariantChips ? (
            <View style={{ gap: 6, marginTop: 4 }}>
              <Text style={styles.qtyLabel}>Option</Text>
              <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={{ gap: 8 }}>
                {variants.map((v) => {
                  const selected = v.id === activeVariantId;
                  return (
                    <Pressable
                      key={v.id}
                      accessibilityRole="button"
                      accessibilityState={{ selected }}
                      onPress={() => {
                        hapticLight();
                        setSelectedVariantId(v.id);
                        setQty(1);
                      }}
                      style={{
                        paddingHorizontal: 12,
                        paddingVertical: 8,
                        borderRadius: 999,
                        borderWidth: 1,
                        borderColor: selected ? colors.forest : colors.border,
                        backgroundColor: selected ? colors.forest : colors.surface,
                      }}
                    >
                      <Text style={{ color: selected ? colors.surface : colors.ink, fontFamily: fonts.strong, fontSize: 13 }}>
                        {v.name === 'Default variant' ? 'Standard' : v.name} · {money(v.price_cents, 'en', product.currency)}
                      </Text>
                    </Pressable>
                  );
                })}
              </ScrollView>
            </View>
          ) : null}

          <View style={styles.deliveryRow}>
            <Feather
              name={activeAvailable > 0 ? 'truck' : 'clock'}
              size={15}
              color={activeAvailable > 0 ? colors.forest : colors.clay}
            />
            <Text style={[styles.deliveryText, activeAvailable === 0 && { color: colors.clay }]}>
              {activeAvailable > 0
                ? `${product.delivery_label || 'Dispatches from artisan studio'} · ${activeAvailable} in stock`
                : 'Currently out of stock'}
            </Text>
          </View>

          <View style={styles.growthActions}>
            <Pressable accessibilityRole="button" accessibilityState={{ selected: compareSaved }} onPress={() => void toggleCompare()} style={styles.growthButton}>
              <Feather name="columns" size={15} color={colors.forest} />
              <Text style={styles.growthButtonText}>{compareSaved ? 'Remove from compare' : 'Compare craft'}</Text>
            </Pressable>
            {compareSaved ? (
              <Pressable accessibilityRole="button" onPress={() => router.push('/compare' as never)} style={styles.growthButton}>
                <Feather name="arrow-right" size={15} color={colors.forest} />
                <Text style={styles.growthButtonText}>Open compare</Text>
              </Pressable>
            ) : null}
            {activeAvailable === 0 ? (
              <Pressable accessibilityRole="button" accessibilityState={{ selected: alertSaved, busy: alertBusy }} onPress={() => void toggleStockAlert()} style={styles.growthButton}>
                <Feather name="bell" size={15} color={colors.clay} />
                <Text style={[styles.growthButtonText, { color: colors.clay }]}>{alertSaved ? 'Stock alert on' : 'Notify me when available'}</Text>
              </Pressable>
            ) : null}
          </View>

          {!isStaff && activeAvailable > 0 ? (
            <View style={styles.qtyRow}>
              <Text style={styles.qtyLabel}>Quantity</Text>
              <View style={styles.qtyStepper}>
                <Pressable
                  accessibilityRole="button"
                  accessibilityLabel="Decrease quantity"
                  disabled={qty <= 1}
                  onPress={() => {
                    hapticLight();
                    setQty((n) => Math.max(1, n - 1));
                  }}
                  style={[styles.qtyBtn, qty <= 1 && { opacity: 0.4 }]}
                >
                  <Text style={styles.qtyBtnText}>−</Text>
                </Pressable>
                <Text style={styles.qtyVal}>{qty}</Text>
                <Pressable
                  accessibilityRole="button"
                  accessibilityLabel="Increase quantity"
                  disabled={qty >= Math.min(10, activeAvailable)}
                  onPress={() => {
                    hapticLight();
                    setQty((n) => Math.min(10, activeAvailable, n + 1));
                  }}
                  style={[styles.qtyBtn, qty >= Math.min(10, activeAvailable) && { opacity: 0.4 }]}
                >
                  <Text style={styles.qtyBtnText}>+</Text>
                </Pressable>
              </View>
            </View>
          ) : null}

          {actionErr ? <Text style={styles.errText}>{actionErr}</Text> : null}
          {actionMsg ? (
            <View style={{ gap: 8 }}>
              <View style={styles.addedBanner}><Text accessibilityLiveRegion="polite" style={styles.addedText}>✓ {actionMsg}</Text></View>
              <Pressable accessibilityRole="button" onPress={() => setActionMsg('')} style={styles.keepShopping}>
                <Text style={styles.addedText}>Add another</Text>
              </Pressable>
              <Pressable accessibilityRole="button" onPress={() => router.navigate('/')} style={styles.keepShopping}>
                <Text style={styles.addedText}>Continue shopping</Text>
              </Pressable>
            </View>
          ) : null}
        </View>

        <View style={styles.section}>
          <Text style={styles.sectionHeading}>About this piece</Text>
          <Text style={styles.description}>
            {product.description || 'Handcrafted in small studio batches using authentic regional materials.'}
          </Text>
          {detail.data?.preparation_days !== undefined || detail.data?.returnable !== undefined ? (
            <Text style={[styles.mutedText, { marginTop: 8 }]}>
              {detail.data?.preparation_days ? `Ready to ship in ${detail.data.preparation_days} days` : 'Ready to ship'}
              {' · '}
              {detail.data?.returnable
                ? `Returnable within ${detail.data.return_window_days || 7} days`
                : 'Non-returnable · 48h damage claim'}
            </Text>
          ) : null}
        </View>

        <View style={styles.section}>
          <Text style={styles.sectionHeading}>Check delivery by PIN</Text>
          <View style={{ flexDirection: 'row', gap: 8, alignItems: 'center', marginTop: 4 }}>
            <TextInput
              value={pin}
              onChangeText={(t) => {
                setPin(t.replace(/\D/g, '').slice(0, 6));
                setDeliveryErr('');
              }}
              placeholder="6-digit PIN (e.g. 560001)"
              placeholderTextColor={colors.muted}
              keyboardType="number-pad"
              maxLength={6}
              accessibilityLabel="Delivery PIN code"
              style={{
                flex: 1,
                borderWidth: 1,
                borderColor: colors.border,
                borderRadius: 10,
                paddingHorizontal: 12,
                height: 44,
                fontFamily: fonts.body,
                color: colors.ink,
                backgroundColor: colors.surface,
              }}
            />
            <Pressable
              accessibilityRole="button"
              accessibilityLabel="Check PIN delivery"
              disabled={deliveryBusy || !/^[1-9][0-9]{5}$/.test(pin)}
              onPress={() => {
                const targetPin = pin.trim();
                if (!/^[1-9][0-9]{5}$/.test(targetPin)) {
                  setDeliveryErr('Enter a valid 6-digit Indian PIN code.');
                  return;
                }
                setDeliveryBusy(true);
                setDeliveryErr('');
                const controller = new AbortController();
                const currentVar = detail.data?.variants?.find((v) => v.id === selectedVariantId) ?? detail.data?.variants?.[0];
                void getPublicProductDetail(slug, controller.signal, account?.token, {
                  pin: targetPin,
                  variantId: currentVar?.id,
                  quantity: qty,
                })
                  .then((bundle) => {
                    setCheckedPin(targetPin);
                    setDeliveryResult(bundle.delivery ?? { state: 'unavailable' });
                  })
                  .catch((e: Error) => setDeliveryErr(e.message || 'Could not check delivery for this PIN.'))
                  .finally(() => setDeliveryBusy(false));
              }}
              style={[
                styles.buyBtn,
                { flex: 0, paddingHorizontal: 16 },
                (deliveryBusy || !/^[1-9][0-9]{5}$/.test(pin)) && { opacity: 0.5 },
              ]}
            >
              <Text style={styles.buyBtnText}>{deliveryBusy ? 'Checking…' : 'Check'}</Text>
            </Pressable>
          </View>
          {deliveryErr ? <Text style={styles.errText}>{deliveryErr}</Text> : null}
          {deliveryResult && checkedPin ? (
            <Text style={[styles.mutedText, { marginTop: 6 }]} accessibilityLiveRegion="polite">
              {deliveryResult.state === 'available'
                ? `PIN ${checkedPin}: Delivery ${deliveryResult.rate_cents ? money(deliveryResult.rate_cents, 'en', product.currency) : 'calculated at checkout'}${deliveryResult.transit_days ? ` · ~${deliveryResult.transit_days} days in transit` : ''}${deliveryResult.preparation_days ? ` · Ready in ${deliveryResult.preparation_days}d` : ''}`
                : `Delivery is currently unavailable to PIN ${checkedPin}.`}
            </Text>
          ) : null}
        </View>

        {seller ? (
          <Pressable
            accessibilityRole="button"
            onPress={() => {
              hapticLight();
              router.push({ pathname: '/makers/[id]', params: { id: String(seller.id) } });
            }}
            style={styles.makerRow}
          >
            {sellerPortrait ? (
              <Image source={{ uri: sellerPortrait }} style={styles.makerAvatar} accessibilityLabel={seller.name} />
            ) : (
              <View style={[styles.makerAvatar, styles.makerFallback]}>
                <Text style={styles.makerInitial}>{(seller.name || 'S')[0].toUpperCase()}</Text>
              </View>
            )}
            <View style={{ flex: 1 }}>
              <Text style={styles.makerTitle}>Crafted by {seller.name}</Text>
              <Text style={styles.makerSub}>{seller.location || 'Verified Indian Maker Studio'}</Text>
            </View>
            <Feather name="chevron-right" size={18} color={colors.muted} />
          </Pressable>
        ) : null}

        <View style={styles.section}>
          <View style={{ flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
            <Text style={styles.sectionHeading}>Customer Reviews ({reviews.length})</Text>
            {reviewsEligibility.data?.eligible?.some((e) => e.product_id === product.id) ? (
              <Pressable
                accessibilityRole="button"
                onPress={() => {
                  hapticLight();
                  router.push({ pathname: '/workspace/[section]', params: { section: 'reviews' } });
                }}
              >
                <Text style={{ fontFamily: fonts.strong, fontSize: 13, color: colors.forest }}>Write a review</Text>
              </Pressable>
            ) : null}
          </View>
          {reviews.length ? (
            reviews.slice(0, 4).map((rev) => (
              <View key={rev.id} style={styles.reviewRow}>
                <View style={styles.reviewHead}>
                  <Text style={styles.reviewStars}>{'★'.repeat(Math.max(1, rev.rating))}</Text>
                  <Text style={styles.reviewAuthor}>
                    {rev.author}
                    {rev.verified_purchase ? ' · Verified' : ''}
                  </Text>
                </View>
                {rev.title ? <Text style={styles.reviewTitle}>{rev.title}</Text> : null}
                <Text style={styles.reviewBody}>{rev.body}</Text>
                {rev.photos?.length ? (
                  <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={{ gap: 8, marginTop: 6 }}>
                    {rev.photos.map((photo, idx) => {
                      const uri = productImageURL(photo, 320);
                      return uri ? (
                        <Image key={`${rev.id}-${idx}`} source={{ uri }} style={styles.reviewPhoto} />
                      ) : null;
                    })}
                  </ScrollView>
                ) : null}
              </View>
            ))
          ) : (
            <Text style={styles.mutedText}>No customer reviews yet for this piece.</Text>
          )}
        </View>

        {related_products.length > 0 ? (
          <View style={styles.section}>
            <Text style={styles.sectionHeading}>Similar crafts</Text>
            <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.relatedRow}>
              {related_products.map((rel) => (
                <Pressable
                  key={rel.id}
                  accessibilityRole="button"
                  onPress={() => {
                    hapticLight();
                    router.push({ pathname: '/products/[slug]', params: { slug: rel.slug } });
                  }}
                  style={styles.relatedTile}
                >
                  <ProductMedia path={rel.image_url} />
                  <Text numberOfLines={2} style={styles.relatedName}>
                    {rel.name}
                  </Text>
                  <Text style={styles.relatedPrice}>{money(rel.price_cents, 'en', rel.currency)}</Text>
                </Pressable>
              ))}
            </ScrollView>
          </View>
        ) : null}
      </ScrollView>

      {!isStaff && actionMsg ? (
        <View style={[styles.stickyBar, { paddingBottom: Math.max(14, insets.bottom + 8) }]}>
          <Pressable accessibilityRole="button" onPress={() => router.push({ pathname: '/workspace/[section]', params: { section: 'cart' } })} style={[styles.bagLink, { flex: 1 }]}>
            <Text style={styles.addedLink}>View shopping bag</Text>
          </Pressable>
        </View>
      ) : !isStaff ? (
        <View style={[styles.stickyBar, { paddingBottom: Math.max(14, insets.bottom + 8) }]}>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={saved ? 'Remove from wishlist' : 'Save to wishlist'}
            disabled={wishBusy}
            onPress={() => void toggleWishlist(product.id, saved)}
            style={[styles.wishBtn, wishBusy && { opacity: 0.6 }]}
          >
            <Feather name="heart" size={20} color={saved ? colors.clay : colors.ink} />
          </Pressable>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Add to bag"
            disabled={activeAvailable === 0 || addBag.isPending || buyNowBusy}
            onPress={() => addBag.mutate({ variant_id: activeVariantId, quantity: qty })}
            style={({ pressed }) => [
              styles.bagBtn,
              (activeAvailable === 0 || addBag.isPending || buyNowBusy || pressed) && { opacity: 0.7 },
            ]}
          >
            <Text style={styles.bagBtnText}>{addBag.isPending ? 'Adding…' : 'Add to bag'}</Text>
          </Pressable>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Buy now"
            disabled={activeAvailable === 0 || addBag.isPending || buyNowBusy}
            onPress={() => void buyNow(activeVariantId, qty)}
            style={({ pressed }) => [
              styles.buyBtn,
              (activeAvailable === 0 || addBag.isPending || buyNowBusy || pressed) && { opacity: 0.7 },
            ]}
          >
            <Text style={styles.buyBtnText}>{buyNowBusy ? 'Preparing…' : 'Buy now'}</Text>
          </Pressable>
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  root: { flex: 1, backgroundColor: colors.paper },
  scroll: { gap: 10 },
  buyBox: {
    backgroundColor: colors.surface,
    paddingHorizontal: 16,
    paddingVertical: 16,
    gap: 8,
  },
  metaTop: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  brandText: { color: colors.forest, fontFamily: fonts.strong, fontSize: 13 },
  ratingBadge: { flexDirection: 'row', alignItems: 'center', gap: 4, backgroundColor: colors.surfaceSoft, paddingHorizontal: 8, paddingVertical: 3, borderRadius: 999 },
  ratingBadgeText: { color: colors.forest, fontFamily: fonts.strong, fontSize: 12 },
  ratingCount: { color: colors.muted, fontFamily: fonts.body, fontSize: 12 },
  title: { color: colors.ink, fontFamily: fonts.title, fontSize: 23, lineHeight: 29 },
  priceRow: { flexDirection: 'row', alignItems: 'baseline', gap: 8, marginTop: 2 },
  pctBadge: { color: colors.clay, fontFamily: fonts.strong, fontSize: 16 },
  price: { color: colors.ink, fontFamily: fonts.strong, fontSize: 23 },
  compareAt: { color: colors.muted, fontFamily: fonts.body, fontSize: 15, textDecorationLine: 'line-through' },
  deliveryRow: { flexDirection: 'row', alignItems: 'center', gap: 7, marginTop: 4 },
  deliveryText: { color: colors.ink, fontFamily: fonts.body, fontSize: 13.5, flex: 1 },
  growthActions: { flexDirection: 'row', flexWrap: 'wrap', gap: 8, marginTop: 2 },
  growthButton: { minHeight: 38, flexDirection: 'row', alignItems: 'center', gap: 6, paddingHorizontal: 10, borderRadius: 9, borderWidth: StyleSheet.hairlineWidth, borderColor: colors.border, backgroundColor: colors.paper },
  growthButtonText: { color: colors.forest, fontFamily: fonts.strong, fontSize: 12.5 },
  qtyRow: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', marginTop: 6 },
  qtyLabel: { color: colors.ink, fontFamily: fonts.strong, fontSize: 14 },
  qtyStepper: { flexDirection: 'row', alignItems: 'center', gap: 10, backgroundColor: colors.paper, borderRadius: 10, padding: 4 },
  qtyBtn: { width: 32, height: 32, borderRadius: 8, backgroundColor: colors.surface, alignItems: 'center', justifyContent: 'center' },
  qtyBtnText: { fontFamily: fonts.strong, fontSize: 16, color: colors.ink },
  qtyVal: { minWidth: 20, textAlign: 'center', fontFamily: fonts.strong, fontSize: 14, color: colors.ink },
  reviewPhoto: { width: 72, height: 72, borderRadius: 8, backgroundColor: colors.imagePlaceholder },
  errText: { color: colors.clay, fontFamily: fonts.strong, fontSize: 13.5 },
  addedBanner: {
    flexDirection: 'row',
    justifyContent: 'space-between',
    alignItems: 'center',
    backgroundColor: colors.surfaceSoft,
    paddingHorizontal: 12,
    paddingVertical: 10,
    borderRadius: 10,
    marginTop: 4,
  },
  addedText: { color: colors.forest, fontFamily: fonts.strong, fontSize: 13.5 },
  bagLink: { minHeight: 48, padding: 10, alignItems: 'center', justifyContent: 'center', borderRadius: 10, backgroundColor: colors.forest },
  keepShopping: { minHeight: 44, alignItems: 'center', justifyContent: 'center' },
  addedLink: { color: colors.surface, fontFamily: fonts.strong, fontSize: 15 },
  section: { backgroundColor: colors.surface, paddingHorizontal: 16, paddingVertical: 16, gap: 10 },
  sectionHeading: { fontFamily: fonts.strong, fontSize: 16, color: colors.ink },
  description: { color: colors.muted, fontFamily: fonts.body, fontSize: 14.5, lineHeight: 22 },
  makerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    backgroundColor: colors.surface,
    paddingHorizontal: 16,
    paddingVertical: 14,
  },
  makerAvatar: { width: 44, height: 44, borderRadius: 22, backgroundColor: colors.imagePlaceholder },
  makerFallback: { alignItems: 'center', justifyContent: 'center', backgroundColor: colors.surfaceSoft },
  makerInitial: { fontFamily: fonts.strong, fontSize: 17, color: colors.forest },
  makerTitle: { fontFamily: fonts.strong, fontSize: 14.5, color: colors.ink },
  makerSub: { fontFamily: fonts.body, fontSize: 12.5, color: colors.muted },
  reviewRow: { paddingTop: 8, borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.border, gap: 3 },
  reviewHead: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  reviewStars: { color: colors.gold, fontSize: 13 },
  reviewAuthor: { color: colors.muted, fontFamily: fonts.body, fontSize: 12 },
  reviewTitle: { color: colors.ink, fontFamily: fonts.strong, fontSize: 14 },
  reviewBody: { color: colors.muted, fontFamily: fonts.body, fontSize: 13.5, lineHeight: 19 },
  mutedText: { color: colors.muted, fontFamily: fonts.body, fontSize: 14 },
  relatedRow: { gap: 10 },
  relatedTile: { width: 146, gap: 5 },
  relatedName: { fontFamily: fonts.strong, fontSize: 13, color: colors.ink },
  relatedPrice: { fontFamily: fonts.strong, fontSize: 13.5, color: colors.ink },
  stickyBar: {
    position: 'absolute',
    left: 0,
    right: 0,
    bottom: 0,
    backgroundColor: colors.surface,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.border,
    paddingHorizontal: 14,
    paddingTop: 10,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
  },
  wishBtn: {
    width: 46,
    height: 46,
    borderRadius: 12,
    backgroundColor: colors.paper,
    alignItems: 'center',
    justifyContent: 'center',
  },
  bagBtn: {
    flex: 1,
    height: 46,
    borderRadius: 12,
    backgroundColor: colors.surfaceSoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  bagBtnText: { color: colors.forest, fontFamily: fonts.strong, fontSize: 15 },
  buyBtn: {
    flex: 1.15,
    height: 46,
    borderRadius: 12,
    backgroundColor: colors.forest,
    alignItems: 'center',
    justifyContent: 'center',
  },
  buyBtnText: { color: colors.surface, fontFamily: fonts.strong, fontSize: 15 },
});
