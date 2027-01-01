import { readResume, recoveryDelay } from '@/api/resume';
import Feather from '@expo/vector-icons/Feather';
import { Image } from 'expo-image';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Directory, File, Paths } from 'expo-file-system';
import * as ImagePicker from 'expo-image-picker';
import { router, useLocalSearchParams } from 'expo-router';
import * as Sharing from 'expo-sharing';
import { useCallback, useEffect, useRef, useState } from 'react';
import { Pressable, Switch, Text, View } from 'react-native';
import { catalogOrigin, getPublicBootstrap, productImageURL, type Product } from '@/api/catalog';
import type {
  Address,
  Cart,
  CartItem,
  CheckoutPlaceResponse,
  CustomerOrder,
  OrderDetailResponse,
  Quote,
} from '@/api/customer';
import { makeIdempotencyKey } from '@/api/workspace';
import { cleanDisplayText, formatDisplayBrand } from '@/i18n';
import { money } from '@/features/catalog/catalog-grid';
import { ProductMedia } from '@/features/catalog/product-media';
import { hapticError, hapticLight, hapticSuccess } from '@/platform/haptics';
import {
  openRazorpayCheckout,
  RazorpayCancelledError,
  RazorpayUnavailableError,
} from '@/platform/payments';
import { colors, fonts } from '@/ui/theme';
import { useAccount, useWorkspaceQuery } from './session';
import {
  Action,
  Alert,
  Card,
  ChipBar,
  ConfirmActionModal,
  Copy,
  DetailRow,
  Field,
  ReadResult,
  SheetModal,
  StatusBadge,
  StepHeader,
  Subheading,
  nextSaturdayDate,
  statusLabel,
  upcomingDeliveryDates,
  WorkspacePage,
  workspaceStyles,
} from './ui';

export function AddToBag({ product, wishlisted: initialSaved = false }: { product: Product; wishlisted?: boolean }) {
  const { account, guestRequest, request } = useAccount();
  const client = useQueryClient();
  const [saved, setSaved] = useState(initialSaved);
  const [wishlistBusy, setWishlistBusy] = useState(false);
  const [wishlistError, setWishlistError] = useState('');
  const [intentBusy, setIntentBusy] = useState(false);
  const [intentErr, setIntentErr] = useState('');

  const isStaff = !!account && account.role !== 'customer';

  const add = useMutation({
    mutationFn: () =>
      guestRequest<Cart>('/cart/items', {
        method: 'POST',
        body: { variant_id: product.variant_id, quantity: 1 },
      }),
    onSuccess: (updated) => {
      hapticSuccess();
      client.setQueryData(['cart', account?.generation ?? 'guest'], updated);
      void client.invalidateQueries({ queryKey: ['cart'] });
      void client.invalidateQueries({ queryKey: ['bootstrap'] });
    },
    onError: () => hapticError(),
    gcTime: 0,
  });

  const toggleWishlist = async () => {
    if (!account) {
      router.navigate('/account');
      return;
    }
    if (wishlistBusy) return;
    setWishlistBusy(true);
    setWishlistError('');
    setSaved(!saved);
    try {
      if (saved) await request(`/customer/wishlist/${product.id}`, { method: 'DELETE' });
      else await request('/customer/wishlist', { method: 'POST', body: { product_id: product.id } });
      hapticLight();
    } catch {
      setSaved(saved);
      setWishlistError('Could not update your wishlist. Please try again.');
      hapticError();
    } finally {
      void client.invalidateQueries({ queryKey: ['workspace', account.generation, '/customer/wishlist'] });
      setWishlistBusy(false);
    }
  };

  const buyNow = async () => {
    if (!account) {
      router.navigate('/account');
      return;
    }
    setIntentBusy(true);
    setIntentErr('');
    try {
      const intent = await request<{ id: string }>('/checkout/intents', {
        method: 'POST',
        body: {
          variant_id: product.variant_id,
          quantity: 1,
          idempotency_key: makeIdempotencyKey('buynow'),
        },
      });
      hapticSuccess();
      router.push({ pathname: '/workspace/[section]', params: { section: 'checkout', intent: intent.id } });
    } catch (e) {
      hapticError();
      setIntentErr((e as Error).message);
    } finally {
      setIntentBusy(false);
    }
  };

  if (product.available < 1 || product.variant_id < 1 || isStaff) return null;

  return (
    <View style={{ gap: 10 }}>
      <View style={workspaceStyles.row}>
        <View style={{ flex: 1 }}>
          <Action
            label={add.isPending ? 'Adding…' : 'Add to bag'}
            disabled={add.isPending || intentBusy}
            onPress={() => add.mutate()}
          />
        </View>
        <View style={{ flex: 1 }}>
          <Action
            label={intentBusy ? 'Preparing…' : 'Buy now'}
            secondary
            disabled={add.isPending || intentBusy}
            onPress={() => void buyNow()}
          />
        </View>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={saved ? 'Remove from wishlist' : 'Save to wishlist'}
          disabled={wishlistBusy}
          accessibilityState={{ selected: saved, busy: wishlistBusy, disabled: wishlistBusy }}
          onPress={() => void toggleWishlist()}
          style={{
            minWidth: 44,
            minHeight: 44,
            borderRadius: 10,
            borderWidth: 1,
            borderColor: saved ? colors.clay : colors.border,
            alignItems: 'center',
            justifyContent: 'center',
            backgroundColor: saved ? '#fbece8' : colors.paper,
          }}
        >
          <Feather name="heart" size={20} color={saved ? colors.clay : colors.ink} />
        </Pressable>
      </View>
      {add.isSuccess ? (
        <Action
          label="Added · View shopping bag"
          secondary
          onPress={() => router.push({ pathname: '/workspace/[section]', params: { section: 'cart' } })}
        />
      ) : null}
      <Alert>{add.error?.message || wishlistError || intentErr}</Alert>
    </View>
  );
}

function BagThumbnail({ item }: { item: CartItem }) {
  const uri = productImageURL(item.image_url ?? '', 320);
  return (
    <View style={{ width: 68, height: 76, borderRadius: 8, overflow: 'hidden', backgroundColor: colors.surfaceSoft }}>
      {uri ? <Image source={uri} contentFit="cover" accessible={false} style={{ width: '100%', height: '100%' }} /> : null}
    </View>
  );
}

export function ShoppingBag({ onRefresh, refreshing }: { onRefresh?: () => void; refreshing?: boolean } = {}) {
  const { account, guestRequest } = useAccount();
  const query = useQuery({
    queryKey: ['cart', account?.generation ?? 'guest'],
    queryFn: ({ signal }) => guestRequest<Cart>('/cart', { signal }),
    gcTime: 0,
  });
  const pageProps = { onRefresh, refreshing };
  if (!query.data) return <WorkspacePage {...pageProps}><ReadResult query={query}>{() => null}</ReadResult></WorkspacePage>;
  return <BagContents cart={query.data} {...pageProps} />;
}

function BagContents({ cart, onRefresh, refreshing }: { cart: Cart; onRefresh?: () => void; refreshing?: boolean }) {
  const { account, guestRequest, request } = useAccount();
  const client = useQueryClient();
  const [pin, setPin] = useState('');
  const [coupon, setCoupon] = useState('');
  const [speed, setSpeed] = useState<'standard' | 'faster'>('standard');
  const [showEstimator, setShowEstimator] = useState(false);

  const update = useMutation({
    mutationFn: (body: { variant_id: number; quantity: number }) =>
      guestRequest<Cart>('/cart/items', { method: 'PATCH', body }),
    onSuccess: (updated) => {
      hapticLight();
      client.setQueryData(['cart', account?.generation ?? 'guest'], updated);
      void client.invalidateQueries({ queryKey: ['bootstrap'] });
    },
    onError: () => hapticError(),
    gcTime: 0,
  });

  const moveWishlist = useMutation({
    mutationFn: (item: { variant_id: number; product_id: number }) =>
      request<Cart>('/cart/move-to-wishlist', { method: 'POST', body: item }),
    onSuccess: (updated) => {
      hapticSuccess();
      client.setQueryData(['cart', account?.generation ?? 'guest'], updated);
      void client.invalidateQueries({ queryKey: ['workspace', account?.generation, '/customer/wishlist'] });
    },
    gcTime: 0,
  });

  const quote = useMutation({
    mutationFn: async () => {
      const result = await request<Quote>('/checkout/quote', {
        method: 'POST',
        body: {
          postal_code: pin.trim(),
          delivery_speed: speed,
          ...(coupon.trim() ? { coupon_code: coupon.trim() } : {}),
        },
      });
      return { cart, quote: result };
    },
    gcTime: 0,
  });

  const busy = update.isPending || quote.isPending || moveWishlist.isPending;
  const change = (id: number, quantity: number) => {
    quote.reset();
    update.mutate({ variant_id: id, quantity });
  };
  const blocked = cart.items.some((item) => item.checkout_blocked);

  if (cart.items.length === 0) {
    return (
      <WorkspacePage onRefresh={onRefresh} refreshing={refreshing}>
        <Card>
          <View style={{ width: 52, height: 52, borderRadius: 26, backgroundColor: colors.surfaceSoft, alignItems: 'center', justifyContent: 'center' }}>
            <Feather name="shopping-bag" size={23} color={colors.forest} aria-hidden />
          </View>
          <Subheading>Your bag is waiting</Subheading>
          <Copy>Save a handmade piece here when you are ready to make it yours.</Copy>
          <Action label="Browse products" onPress={() => router.navigate('/')} />
          <Alert>{update.error?.message}</Alert>
        </Card>
      </WorkspacePage>
    );
  }

  return (
    <WorkspacePage onRefresh={onRefresh} refreshing={refreshing} footer={<View style={{ gap: 10 }}>
        <View style={workspaceStyles.between}>
          <Text style={workspaceStyles.emphasis}>
            Subtotal ({cart.item_count} {cart.item_count === 1 ? 'item' : 'items'})
          </Text>
          <Text style={workspaceStyles.emphasis}>{money(cart.subtotal_cents)}</Text>
        </View>
        {account ? (
          <Action
            label="Proceed to checkout"
            disabled={blocked || busy}
            onPress={() => router.push({ pathname: '/workspace/[section]', params: { section: 'checkout' } })}
          />
        ) : (
          <Action label="Sign in to checkout" onPress={() => router.push({ pathname: '/workspace/[section]', params: { section: 'checkout' } })} />
        )}
      </View>}>
        {cart.items.map((item) => (
          <Card key={item.variant_id}>
            <View style={{ flexDirection: 'row', gap: 12, alignItems: 'center' }}>
              <BagThumbnail item={item} />
              <View style={{ flex: 1 }}>
                <Text style={workspaceStyles.emphasis} numberOfLines={2}>
                  {item.product_name}
                </Text>
                {item.variant_name ? <Copy>{item.variant_name}</Copy> : null}
                <Copy>Quantity {item.quantity} · {money(item.line_total_cents)}</Copy>
                <Text style={workspaceStyles.emphasis}>{money(item.line_total_cents)}</Text>
              </View>
            </View>
            {item.checkout_blocked ? <Alert>Remove this unavailable item to continue.</Alert> : null}
            <View style={workspaceStyles.between}>
              <View style={workspaceStyles.row}>
                <Action
                  label="−"
                  accessibilityLabel={'Decrease quantity of ' + item.product_name}
                  secondary
                  compact
                  disabled={busy || item.quantity <= 1 || item.checkout_blocked}
                  onPress={() => change(item.variant_id, item.quantity - 1)}
                />
                <Text style={{ fontFamily: 'DMSans_600SemiBold', fontSize: 15, minWidth: 22, textAlign: 'center', color: colors.ink }}>
                  {item.quantity}
                </Text>
                <Action
                  label="+"
                  accessibilityLabel={'Increase quantity of ' + item.product_name}
                  secondary
                  compact
                  disabled={busy || item.quantity >= item.available || item.checkout_blocked}
                  onPress={() => change(item.variant_id, item.quantity + 1)}
                />
              </View>
              <View style={workspaceStyles.row}>
                {account && item.product_id ? (
                  <Pressable
                    accessibilityRole="button"
                    accessibilityLabel={`Save ${item.product_name} for later`}
                    disabled={busy}
                    onPress={() => moveWishlist.mutate({ variant_id: item.variant_id, product_id: item.product_id! })}
                    style={{ minHeight: 44, justifyContent: 'center', paddingHorizontal: 8 }}
                  >
                    <Text style={{ color: colors.forest, fontFamily: 'DMSans_600SemiBold', fontSize: 13 }}>Save for later</Text>
                  </Pressable>
                ) : null}
                <Pressable
                  accessibilityRole="button"
                  accessibilityLabel={'Remove ' + item.product_name}
                  disabled={busy}
                  onPress={() => change(item.variant_id, 0)}
                  style={{ minHeight: 44, justifyContent: 'center', paddingHorizontal: 8 }}
                >
                  <Text style={{ color: colors.clay, fontFamily: 'DMSans_600SemiBold', fontSize: 13 }}>Remove</Text>
                </Pressable>
              </View>
            </View>
          </Card>
        ))}
      <Alert>{update.error?.message || moveWishlist.error?.message}</Alert>

      {account ? (
        <Card>
          <Pressable
            accessibilityRole="button"
            accessibilityState={{ expanded: showEstimator }}
            accessibilityLabel="Delivery estimate and coupon"
            onPress={() => setShowEstimator((v) => !v)}
            style={[workspaceStyles.between, { minHeight: 44 }]}
          >
            <Text style={{ color: colors.ink, fontSize: 14.5, fontFamily: 'DMSans_600SemiBold' }}>
              Estimate delivery or apply coupon
            </Text>
            <Feather name={showEstimator ? 'chevron-up' : 'chevron-down'} size={18} color={colors.muted} />
          </Pressable>
          {showEstimator ? (
            <View style={{ gap: 10, paddingTop: 6 }}>
              <Field
                label="Delivery PIN code"
                value={pin}
                onChangeText={(next) => {
                  setPin(next);
                  quote.reset();
                }}
                inputMode="numeric"
                maxLength={6}
                editable={!busy}
              />
              <Field
                label="Coupon code"
                value={coupon}
                onChangeText={(next) => {
                  setCoupon(next.toUpperCase());
                  quote.reset();
                }}
                autoCapitalize="characters"
                editable={!busy}
              />
              <ChipBar
                value={speed}
                onChange={(next) => {
                  setSpeed(next);
                  quote.reset();
                }}
                options={[
                  { label: 'Standard', value: 'standard' },
                  { label: 'Faster', value: 'faster' },
                ]}
              />
              <Action
                label={quote.isPending ? 'Checking…' : 'Check PIN & coupon'}
                secondary
                compact
                disabled={blocked || busy || !/^[1-9][0-9]{5}$/.test(pin)}
                onPress={() => quote.mutate()}
              />
              <Alert>{quote.error?.message}</Alert>
              {quote.data?.cart === cart ? <DeliveryQuote quote={quote.data.quote} /> : null}
            </View>
          ) : null}
        </Card>
      ) : null}

    </WorkspacePage>
  );
}

function DeliveryQuote({ quote }: { quote: Quote }) {
  if (quote.shipping_pending || !quote.available) {
    return <Copy>Delivery is currently unavailable for this bag and PIN code.</Copy>;
  }
  const support = quote.shipping_support_cents ?? 0;
  const quoteCurrency = quote.currency === 'USD' ? 'USD' : 'INR';
  const format = (cents: number) => money(cents, 'en', quoteCurrency);
  const coupon = (quote.discount_cents ?? 0) - support;
  const shipments = quote.delivery_shipments ?? [];
  const savings = shipments.reduce((total, shipment) => total + (shipment.shipping_savings_cents ?? 0), 0);
  return (
    <View style={{ gap: 6 }} accessibilityLiveRegion="polite">
      <Copy>Delivery {format(quote.shipping_cents)}</Copy>
      {shipments.map((shipment, index) => (
        <View key={shipment.variant_id} style={{ gap: 4 }}>
          <Text style={workspaceStyles.emphasis}>
            {shipment.maker || `Shipment ${index + 1}`} · {format(shipment.shipping_cents ?? 0)}
          </Text>
          {shipment.parcels?.map((parcel, i) => (
            <Copy key={i}>
              {shipment.parcels!.length > 1 ? `Parcel ${i + 1} · ${format(parcel.shipping_cents)} · ` : ''}
              {parcel.contents.join(', ')}
              {parcel.arrival ? ` · Estimated arrival ${parcel.arrival}` : parcel.transit_days ? ` · ${parcel.transit_days} days in transit` : ''}
            </Copy>
          ))}
        </View>
      ))}
      {support > 0 ? <Copy>WeevCrafts shipping support −{format(support)}</Copy> : null}
      {support > 0 ? <Copy>Delivery after support {format(quote.shipping_cents - support)}</Copy> : null}
      {coupon > 0 ? <Copy>Coupon discount −{format(coupon)}</Copy> : null}
      {quote.ddp && quoteCurrency === 'USD' ? (
        <View style={{ gap: 2 }}>
          <Copy>Import charges (delivery included)</Copy>
          <Copy>Import duty {format(quote.ddp.duty_minor)}</Copy>
          <Copy>Import tax {format(quote.ddp.tax_minor)}</Copy>
          <Copy>Customs brokerage {format(quote.ddp.brokerage_minor)}</Copy>
        </View>
      ) : null}
      {savings > 0 ? (
        <Text style={workspaceStyles.emphasis}>You save {format(savings)} on delivery by shipping items together.</Text>
      ) : null}
      {shipments.some((shipment) => shipment.included_with_variant_id) ? (
        <Copy>Eligible items ship together at no extra delivery charge.</Copy>
      ) : null}
      {quote.estimated_arrival ? <Copy>Estimated arrival {quote.estimated_arrival}</Copy> : null}
      <Text style={workspaceStyles.emphasis}>Estimated total {format(quote.total_cents)}</Text>
    </View>
  );
}

export function CheckoutScreen() {
  const { account, request } = useAccount();
  const { intent } = useLocalSearchParams<{ intent?: string }>();
  const client = useQueryClient();

  const addressesQuery = useWorkspaceQuery<Address[]>('/customer/addresses');
  const bootstrapQuery = useQuery({
    queryKey: ['bootstrap'],
    queryFn: ({ signal }) => getPublicBootstrap(signal),
    staleTime: 60_000,
  });
  const [step, setStep] = useState<1 | 2 | 3>(1);
  const [selectedAddress, setSelectedAddress] = useState<Address | null>(null);
  const [contactPhone, setContactPhone] = useState(account?.phone ?? '');

  // New inline address state
  const [creatingAddress, setCreatingAddress] = useState(false);
  const [recipientName, setRecipientName] = useState(account?.displayName ?? '');
  const [phone, setPhone] = useState(account?.phone ?? '');
  const [line1, setLine1] = useState('');
  const [line2, setLine2] = useState('');
  const [city, setCity] = useState('');
  const [stateName, setStateName] = useState('');
  const [postalCode, setPostalCode] = useState('');
  const [countryCode, setCountryCode] = useState('IN');

  // Step 2 quote options
  const [speed, setSpeed] = useState<'standard' | 'faster'>('standard');
  const [expedited, setExpedited] = useState<number[]>([]);
  const [deliveryBy, setDeliveryBy] = useState('');
  const [noPayment, setNoPayment] = useState(false);
  const [coupon, setCoupon] = useState('');
  const [useStoreCredit, setUseStoreCredit] = useState(false);
  const [quoteData, setQuoteData] = useState<Quote | null>(null);
  const cartQuery = useWorkspaceQuery<Cart>('/cart', !intent && quoteData != null && !quoteData.items);
  const [reviewedOptions, setReviewedOptions] = useState<{ coupon: string; date: string }>();
  const [showSavings, setShowSavings] = useState(false);
  const autoChecked = useRef(false);
  const quoting = useRef(false);
  const placing = useRef(false);

  // Step 3 placed order & payment
  const [placed, setPlaced] = useState<CheckoutPlaceResponse | null>(null);
  const [idempotencyKey, setIdempotencyKey] = useState(() => makeIdempotencyKey('order'));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const saveAddressAndContinue = async () => {
    setBusy(true);
    setError('');
    try {
      const created = await request<{ id: number }>('/customer/addresses', {
        method: 'POST',
        body: {
          recipient_name: recipientName.trim(),
          phone: phone.trim(),
          line1: line1.trim(),
          line2: line2.trim(),
          city: city.trim(),
          state: stateName.trim(),
          postal_code: postalCode.trim(),
          country_code: countryCode.trim().toUpperCase() || 'IN',
        },
      });
      const nextAddr: Address = {
        id: created.id,
        recipient_name: recipientName.trim(),
        phone: phone.trim(),
        line1: line1.trim(),
        line2: line2.trim(),
        city: city.trim(),
        state: stateName.trim(),
        postal_code: postalCode.trim(),
        country_code: countryCode.trim().toUpperCase() || 'IN',
      };
      setSelectedAddress(nextAddr);
      setCreatingAddress(false);
      void addressesQuery.refetch();
      await fetchQuote(nextAddr.postal_code,speed,useStoreCredit,deliveryBy,[],nextAddr.country_code);
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const fetchQuote = useCallback(async (pin: string, nextSpeed = speed, nextCredit = useStoreCredit, nextDeliveryBy = deliveryBy, makers = expedited, nextCountry = selectedAddress?.country_code || countryCode) => {
    if (quoting.current || placing.current) return;
    quoting.current = true;
    const selected = nextSpeed === 'standard' && !nextDeliveryBy.trim() ? makers : [];
    const enteredCoupon = coupon.trim();
    const date = nextSpeed === 'standard' ? nextDeliveryBy.trim() : '';
    setBusy(true);
    setError('');
    try {
      const q = await request<Quote>('/checkout/quote', {
        method: 'POST',
        body: {
          postal_code: pin,
          country_code: nextCountry.trim().toUpperCase() || 'IN',
          include_items: true,
          delivery_speed: nextSpeed,
          ...(selected.length ? { expedited_makers: selected.join(',') } : {}),
          use_store_credit: nextCredit,
          ...(date ? { delivery_by: date } : {}),
          ...(enteredCoupon ? { coupon_code: enteredCoupon } : {}),
          ...(intent ? { intent } : {}),
        },
      });
      setSpeed(nextSpeed);
      setUseStoreCredit(nextCredit);
      setDeliveryBy(date);
      setExpedited(selected);
      setReviewedOptions({ coupon: enteredCoupon, date });
      setQuoteData(q);
      setStep(2);
      hapticLight();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      quoting.current = false;
      setBusy(false);
    }
  }, [coupon, countryCode, deliveryBy, expedited, intent, request, selectedAddress?.country_code, speed, useStoreCredit]);

  useEffect(() => {
    if (!addressesQuery.data || autoChecked.current) return;
    const timer = setTimeout(() => {
      autoChecked.current = true;
      const latest = addressesQuery.data[0];
      if ((latest?.country_code === 'IN' && /^[1-9][0-9]{5}$/.test(latest.postal_code) || latest?.country_code === 'US' && /^\d{5}(?:\d{4})?$/.test(latest.postal_code)) && (latest.phone?.replace(/\D/g, '').length ?? 0) >= 7) {
        setSelectedAddress(latest);
        void fetchQuote(latest.postal_code, speed, useStoreCredit, deliveryBy, [], latest.country_code || 'IN');
      }
    }, 0);
    return () => clearTimeout(timer);
  }, [addressesQuery.data, fetchQuote]);

  const quoteNeedsReview = !reviewedOptions ||
    reviewedOptions.coupon !== coupon.trim() || reviewedOptions.date !== deliveryBy.trim();

  const placeOrder = async () => {
    if (!selectedAddress || !quoteData || quoteNeedsReview || quoting.current || placing.current) return;
    placing.current = true;
    setBusy(true);
    setError('');
    setNotice('');
    try {
      const res = await request<CheckoutPlaceResponse>('/checkout/place', {
        method: 'POST',
        headers: { 'Idempotency-Key': idempotencyKey },
        body: {
          cart_id: quoteData.cart_id ?? 0,
          ...(intent ? { checkout_intent_id: intent } : {}),
          ...(coupon.trim() ? { coupon_code: coupon.trim() } : {}),
          use_store_credit: useStoreCredit,
          ...(useStoreCredit ? { expected_credit_cents: quoteData.credit_cents ?? 0 } : {}),
          ...(quoteData.cart_items_key ? { expected_cart_items_key: quoteData.cart_items_key } : {}),
          ...(quoteData.policy_revision !== undefined ? { expected_policy_revision: quoteData.policy_revision } : {}),
          expected_total_cents: quoteData.total_cents,
          expected_shipping_cents: quoteData.shipping_cents,
          ...(expedited.length ? { expedited_makers: expedited.join(',') } : {}),
          delivery_speed: speed,
          ...(speed === 'standard' && deliveryBy.trim() ? { delivery_by: deliveryBy.trim() } : {}),
          ...(noPayment && bootstrapQuery.data?.config?.no_payment_demo ? { no_payment: true } : {}),
          ...(quoteData.delivery_plan_key ? { expected_delivery_plan_key: quoteData.delivery_plan_key } : {}),
          address: {
            recipient_name: selectedAddress.recipient_name,
            phone:
              (selectedAddress.phone && selectedAddress.phone.replace(/\D/g, '').length >= 7
                ? selectedAddress.phone
                : contactPhone.trim()),
            line1: selectedAddress.line1,
            line2: selectedAddress.line2,
            city: selectedAddress.city,
            state: selectedAddress.state,
            postal_code: selectedAddress.postal_code,
            country_code: selectedAddress.country_code || 'IN',
          },
        },
      });
      setPlaced(res);
      setStep(3);
      hapticSuccess();
      void client.invalidateQueries({ queryKey: ['cart'] });

      if (res.payment_intent && res.razorpay_key_id && !res.local_dev_helper) {
        await runRazorpay(res);
      }
    } catch (e) {
      hapticError();
      const err = e as Error & { code?: string };
      if (err.code === 'QUOTE_CHANGED') {
        setIdempotencyKey(makeIdempotencyKey('order'));
        setError('Shipping or stock changed. Review the updated delivery quote before placing your order.');
        setReviewedOptions(undefined);
        setStep(2);
      } else {
        setError(err.message);
      }
    } finally {
      placing.current = false;
      setBusy(false);
    }
  };

  const paying = useRef(false);
  const runRazorpay = async (res: CheckoutPlaceResponse) => {
    if (!res.payment_intent || !res.razorpay_key_id || paying.current) return;
    if (res.payment_intent.provider !== 'razorpay') {
      setError('This payment provider is not available in the native checkout yet. Please use the web checkout or contact support.');
      return;
    }
    paying.current = true;
    setBusy(true);
    setError('');
    setNotice('');
    try {
      const payment = await openRazorpayCheckout({
        key: res.razorpay_key_id,
        amount: res.payment_intent.amount_cents,
        currency: res.payment_intent.currency || 'INR',
        name: 'WeevCrafts',
        description: `Order ${res.order.order_number}`,
        order_id: res.payment_intent.provider_order_id,
        prefill: {
          name: selectedAddress?.recipient_name || account?.displayName,
          email: account?.email,
          contact: selectedAddress?.phone || account?.phone,
        },
      });
      await request('/checkout/payment/verify', {
        method: 'POST',
        body: {
          order_number: res.order.order_number,
          ...payment,
        },
      });
      hapticSuccess();
      router.replace({
        pathname: '/workspace/[section]',
        params: { section: 'orders', orderNumber: res.order.order_number },
      });
    } catch (e) {
      if (e instanceof RazorpayCancelledError || e instanceof RazorpayUnavailableError) {
        setNotice(`${e.message} Your order ${res.order.order_number} is saved and can be paid from My Orders.`);
      } else {
        setError('Payment could not be confirmed. Check My Orders and your bank before trying again.');
      }
    } finally {
      paying.current = false;
      setBusy(false);
    }
  };

  const runLocalHelper = async (action: 'capture' | 'fail' | 'pending') => {
    if (!placed) return;
    setBusy(true);
    setError('');
    try {
      await request('/checkout/payment/local-complete', {
        method: 'POST',
        body: { order_number: placed.order.order_number, action },
      });
      hapticSuccess();
      if (action === 'capture') {
        router.replace({
          pathname: '/workspace/[section]',
          params: { section: 'orders', orderNumber: placed.order.order_number },
        });
      } else {
        setNotice(`Local test payment marked as ${action}. Check My Orders to resume or inspect.`);
      }
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const payable = quoteData?.cash_due_cents ?? quoteData?.total_cents ?? 0;
  const checkoutCurrency = quoteData?.currency === 'USD' ? 'USD' : 'INR';
  const checkoutMoney = (cents: number) => money(cents, 'en', checkoutCurrency);
  const missingPhone = selectedAddress != null &&
    (selectedAddress.phone?.replace(/\D/g, '').length ?? 0) < 7 &&
    contactPhone.replace(/\D/g, '').length < 7;

  return (
    <WorkspacePage footer={step === 2 && quoteData ? (
      <View style={{ gap: 6 }}>
        <Text accessibilityLiveRegion="polite" style={workspaceStyles.emphasis}>Payable {checkoutMoney(payable)}</Text>
        <Action
          label={busy ? 'Updating checkout…' : quoteNeedsReview ? 'Refresh total' : noPayment ? 'Place demo order' : payable === 0 ? 'Confirm prepaid order' : 'Pay securely'}
          disabled={busy || (!quoteNeedsReview && (!quoteData.available || quoteData.shipping_pending || missingPhone))}
          onPress={() => {
            if (!selectedAddress) return;
            if (quoteNeedsReview) void fetchQuote(selectedAddress.postal_code);
            else void placeOrder();
          }}
        />
      </View>
    ) : undefined}>
      <Alert>{error}</Alert>
      <Alert tone="info">{notice}</Alert>

      {step === 1 ? (
        <Card>
          <StepHeader step={1} total={3} title="Delivery address" subtitle="Choose where your order should be delivered." />
          <ReadResult query={addressesQuery}>
            {(addresses) => (
              <>
                {addresses.map((addr) => {
                  const chosen = selectedAddress?.id === addr.id;
                  return (
                    <Card key={addr.id} accent={chosen}>
                      <Text style={workspaceStyles.emphasis}>{addr.recipient_name}</Text>
                      <Copy>
                        {addr.line1}
                        {addr.line2 ? `, ${addr.line2}` : ''}, {addr.city}, {addr.state} {addr.postal_code}
                      </Copy>
                      <Text style={workspaceStyles.muted}>Phone: {addr.phone}</Text>
                      <Action
                        label={chosen ? 'Selected · Continue' : 'Deliver to this address'}
                        secondary={!chosen}
                        disabled={busy}
                        onPress={() => {
                          setSelectedAddress(addr);
                          void fetchQuote(addr.postal_code,speed,useStoreCredit,deliveryBy,[],addr.country_code || 'IN');
                        }}
                      />
                    </Card>
                  );
                })}
                {!creatingAddress ? (
                  <Action
                    label={addresses.length ? 'Add a new address' : 'Enter delivery address'}
                    secondary={addresses.length > 0}
                    disabled={busy}
                    onPress={() => setCreatingAddress(true)}
                  />
                ) : null}
              </>
            )}
          </ReadResult>

          {creatingAddress ? <Card>
                <View style={workspaceStyles.between}>
                  <Subheading>New delivery address</Subheading>
                  <Action label="Cancel" secondary compact disabled={busy} onPress={() => setCreatingAddress(false)} />
                </View>
                <Alert>{error}</Alert>
                <Field label="Recipient name" value={recipientName} onChangeText={setRecipientName} />
                <Field label="Mobile phone" value={phone} onChangeText={setPhone} keyboardType="phone-pad" />
                <Field label="Street address line 1" value={line1} onChangeText={setLine1} />
                <Field label="Address line 2 (optional)" value={line2} onChangeText={setLine2} />
                <Field label="City" value={city} onChangeText={setCity} />
                <Field label="State" value={stateName} onChangeText={setStateName} />
                <Field label="Country code (IN or US)" value={countryCode} onChangeText={setCountryCode} autoCapitalize="characters" maxLength={2} />
                <Field label="PIN / ZIP code" value={postalCode} onChangeText={setPostalCode} keyboardType="number-pad" maxLength={10} />
                <Action
                  label={busy ? 'Saving…' : 'Save & deliver here'}
                  disabled={busy || !recipientName.trim() || !line1.trim() || (countryCode.trim().toUpperCase() === 'US' ? !/^\d{5}(?:\d{4})?$/.test(postalCode.replace(/[- ]/g, '')) : !/^[1-9][0-9]{5}$/.test(postalCode))}
                  onPress={() => void saveAddressAndContinue()}
                />
          </Card> : null}
        </Card>
      ) : null}

      {step === 2 && selectedAddress && quoteData ? (
        <Card>
          <StepHeader step={2} total={3} title="Review shipping & total" subtitle={`Shipping to ${selectedAddress.city} (${selectedAddress.postal_code})`} />
          <Card>
            <View style={workspaceStyles.between}>
              <Subheading>Delivery address</Subheading>
              <Action label="Edit address" secondary compact disabled={busy} onPress={() => { setQuoteData(null); setStep(1); }} />
            </View>
            <Text style={workspaceStyles.emphasis}>{selectedAddress.recipient_name}</Text>
            <Copy>{[selectedAddress.line1, selectedAddress.line2, selectedAddress.city, selectedAddress.state, selectedAddress.postal_code].filter(Boolean).join(', ')}</Copy>
          </Card>
          <Subheading>Delivery options</Subheading>
          <ChipBar
            value={speed}
            onChange={(next) => {
              if (busy) return;
              const mode: 'standard' | 'faster' = next === 'faster' ? 'faster' : 'standard';
              const nextDate = mode === 'faster' ? '' : deliveryBy;
              void fetchQuote(selectedAddress.postal_code, mode, useStoreCredit, nextDate, []);
            }}
            options={
              quoteData.delivery_options?.length
                ? quoteData.delivery_options.map((opt) => ({
                    label: `${opt.speed === 'faster' ? 'Faster' : 'Standard'} · ${checkoutMoney(opt.shipping_cents)}${opt.transit_days ? ` (${opt.transit_days}d)` : ''}`,
                    value: opt.speed === 'faster' ? ('faster' as const) : ('standard' as const),
                  }))
                : [
                    { label: 'Standard delivery', value: 'standard' as const },
                    { label: 'Faster delivery', value: 'faster' as const },
                  ]
            }
          />
          {speed === 'standard' ? (
            <View style={{ gap: 8 }}>
              <ChipBar
                value={deliveryBy}
                onChange={(next) => {
                  setDeliveryBy(next);
                  if (!busy) void fetchQuote(selectedAddress.postal_code, 'standard', useStoreCredit, next, []);
                }}
                options={[
                  { label: 'Regular', value: '' },
                  ...(nextSaturdayDate() ? [{ label: 'This Saturday', value: nextSaturdayDate() }] : []),
                ]}
              />
              <Field
                label="Or enter delivery date (YYYY-MM-DD)"
                editable={!busy}
                value={deliveryBy}
                onChangeText={setDeliveryBy}
                placeholder="YYYY-MM-DD"
              />
            </View>
          ) : null}
          {bootstrapQuery.data?.config?.no_payment_demo ? (
            <View style={workspaceStyles.between}>
              <Text style={workspaceStyles.emphasis}>Demo instant order (skip payment)</Text>
              <Switch value={noPayment} onValueChange={setNoPayment} trackColor={{ true: colors.forest }} />
            </View>
          ) : null}
          <Subheading>Savings and payment</Subheading>
          <Action label={showSavings ? 'Hide coupon' : 'Apply a coupon'} secondary onPress={() => setShowSavings(!showSavings)} />
          {showSavings ? <View style={workspaceStyles.row}>
            <View style={{ flex: 1 }}>
              <Field label="Coupon code" editable={!busy} value={coupon} onChangeText={(v) => setCoupon(v.toUpperCase())} autoCapitalize="characters" />
            </View>
            <Action
              label="Apply"
              secondary
              compact
              disabled={busy}
              onPress={() => void fetchQuote(selectedAddress.postal_code)}
            />
          </View> : null}
          <Action
            label={useStoreCredit ? 'Remove store credit' : `Use store credit · ${checkoutMoney(quoteData.credit_available_cents ?? 0)} available`}
            secondary={!useStoreCredit}
            compact
            disabled={busy || (!useStoreCredit && !quoteData.credit_available_cents)}
            onPress={() => {
              const next = !useStoreCredit;
              void fetchQuote(selectedAddress.postal_code, speed, next);
            }}
          />
          <Card accent>
            <DeliveryQuote quote={quoteData} />
            {!deliveryBy.trim() && quoteData.delivery_shipments?.map(shipment => shipment.alternative ? (
              <Action key={shipment.variant_id} secondary disabled={busy}
                label={`${shipment.maker || 'Shipment'} · ${shipment.expedited ? 'Use standard' : 'Get faster delivery'} · ${checkoutMoney(shipment.alternative.shipping_cents)} · ${shipment.alternative.transit_days} days in transit`}
                onPress={() => {
                  const next = shipment.expedited ? expedited.filter(id => id !== shipment.variant_id) : [...expedited, shipment.variant_id].sort();
                  void fetchQuote(selectedAddress.postal_code, 'standard', useStoreCredit, '', next);
                }} />
            ) : null)}
          </Card>
          {!(selectedAddress.phone && selectedAddress.phone.replace(/\D/g, '').length >= 7) ? (
            <Field
              label="Courier contact phone (required)"
              value={contactPhone}
              onChangeText={setContactPhone}
              keyboardType="phone-pad"
              placeholder="10-digit mobile number"
            />
          ) : null}
          <Card>
            <Subheading>Your order</Subheading>
            {!!intent && <Copy>Buying this item only. Your shopping bag is saved.</Copy>}
            {(quoteData.items ?? (intent ? [] : cartQuery.data?.items ?? [])).map(item => (
              <View key={item.variant_id} style={{ flexDirection: 'row', alignItems: 'center', gap: 12 }}>
                <BagThumbnail item={item} />
                <View style={{ flex: 1 }}>
                  <Text style={workspaceStyles.emphasis}>{item.product_name}</Text>
                  <Copy>{item.variant_name} · Qty {item.quantity}</Copy>
                  <Text style={workspaceStyles.emphasis}>{checkoutMoney(item.line_total_cents)}</Text>
                </View>
              </View>
            ))}
            <DetailRow label="Items" value={checkoutMoney(quoteData.subtotal_cents)} />
            <DetailRow label="Delivery" value={checkoutMoney(quoteData.shipping_cents)} />
            {!!quoteData.discount_cents && <DetailRow label="Discounts" value={`−${checkoutMoney(quoteData.discount_cents)}`} />}
            {!!quoteData.credit_cents && <DetailRow label="Store credit" value={`−${checkoutMoney(quoteData.credit_cents)}`} />}
            <DetailRow label="Payable" value={checkoutMoney(payable)} />
          </Card>
          <Copy>Secure online payment through the approved payment provider.</Copy>
        </Card>
      ) : null}

      {step === 3 && placed ? (
        <Card>
          <StepHeader step={3} total={3} title={`Order ${placed.order.order_number}`} subtitle="Complete payment to confirm with the artisan." />
          <View style={workspaceStyles.between}>
            <Text style={workspaceStyles.emphasis}>Amount due</Text>
            <Text style={workspaceStyles.emphasis}>{checkoutMoney(placed.payment_intent?.amount_cents ?? payable)}</Text>
          </View>
          {placed.local_dev_helper ? (
            <Card accent>
              <Copy>Local development payment simulator (no real charge):</Copy>
              <View style={workspaceStyles.row}>
                <Action label="Simulate Capture (Paid)" disabled={busy} onPress={() => void runLocalHelper('capture')} />
                <Action label="Simulate Pending" secondary disabled={busy} onPress={() => void runLocalHelper('pending')} />
                <Action label="Simulate Fail" danger disabled={busy} onPress={() => void runLocalHelper('fail')} />
              </View>
            </Card>
          ) : placed.payment_intent && placed.razorpay_key_id ? (
            <Action label={placed.payment_intent.provider === 'paypal' ? 'Pay now with PayPal' : 'Pay now with Razorpay'} disabled={busy} onPress={() => void runRazorpay(placed)} />
          ) : (
            <Copy>Order recorded. Open My Orders to view payment and fulfillment updates.</Copy>
          )}
          <Action
            label="View order status"
            secondary
            onPress={() =>
              router.replace({
                pathname: '/workspace/[section]',
                params: { section: 'orders', orderNumber: placed.order.order_number },
              })
            }
          />
        </Card>
      ) : null}
    </WorkspacePage>
  );
}

function formatCompactOrderRef(orderNumber: string): string {
  const m = /^WC-\d{2}(\d{6})-[^.]*\.?\d*?(\d{4})(?:-\d+)?$/.exec(orderNumber.trim());
  if (m) return `#WC-${m[1]}-${m[2]}`;
  return orderNumber.startsWith('#') ? orderNumber : `#${orderNumber}`;
}

export function CustomerOrders() {
  const { orderNumber } = useLocalSearchParams<{ orderNumber?: string }>();
  const [filter, setFilter] = useState<'all' | 'active' | 'delivered' | 'failed_refunded'>('all');
  const query = useWorkspaceQuery<CustomerOrder[]>(`/customer/orders?status=${filter}`);

  if (orderNumber) {
    return <CustomerOrderDetail number={orderNumber} />;
  }

  const openOrder = (num: string) =>
    router.push({
      pathname: '/workspace/[section]',
      params: { section: 'orders', orderNumber: num },
    });

  return (
    <>
      <View style={{ gap: 3 }}>
        <Subheading>My orders</Subheading>
        <Copy>Keep every delivery, payment and aftercare step in one place.</Copy>
      </View>
      <ChipBar
        value={filter}
        onChange={setFilter}
        options={[
          { label: 'All', value: 'all', count: filter === 'all' ? query.data?.length : undefined },
          { label: 'Active', value: 'active' },
          { label: 'Delivered', value: 'delivered' },
          { label: 'Failed & Refunded', value: 'failed_refunded' },
        ]}
      />
      <ReadResult query={query} empty="No orders match this filter.">
        {(orders) =>
          orders.map((order) => {
            const isFailed = order.status === 'payment_failed' || order.payment_status === 'failed';
            const isRefunded = order.status === 'refunded';
            const isCancelled = order.status === 'cancelled';
            const isDelivered = order.status === 'delivered';
            const isPendingPay = order.status === 'pending' || order.status === 'pending_payment';
            const dateStr = order.created_at
              ? new Date(order.created_at).toLocaleDateString('en-IN', { day: 'numeric', month: 'short', year: 'numeric' })
              : '';
            const statusMessage = isFailed
              ? 'Payment unsuccessful · No amount charged'
              : isRefunded
                ? 'Refund processed to original payment method'
                : isCancelled
                  ? 'Order cancelled'
                  : isDelivered
                    ? 'Delivered · Eligible for review or support'
                    : isPendingPay
                      ? 'Awaiting payment confirmation'
                      : 'In progress · Track shipment & delivery';
            const bannerBg = isFailed ? '#FDF1EE' : isDelivered ? '#EAF4EF' : isRefunded || isCancelled || isPendingPay ? '#F2EFE9' : '#EAF4EF';
            const bannerColor = isFailed ? colors.clay : isRefunded || isCancelled || isPendingPay ? colors.muted : colors.forest;
            const showRetry = !isRefunded && !isCancelled && (order.can_pay || isFailed || isPendingPay);

            return (
              <Card key={order.id}>
                <View style={{ flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
                  <Text
                    numberOfLines={1}
                    ellipsizeMode="middle"
                    style={{ flex: 1, fontFamily: fonts.body, fontSize: 13, color: colors.muted }}
                  >
                    {formatCompactOrderRef(order.order_number)}
                    {dateStr ? ` · ${dateStr}` : ''}
                  </Text>
                  <StatusBadge status={order.status} />
                </View>

                {order.first_item_name ? (
                  <View style={{ flexDirection: 'row', alignItems: 'center', gap: 12 }}>
                    <View style={{ width: 58, flexShrink: 0 }}>
                      <ProductMedia path={order.first_item_image || ''} aspectRatio={1} fit="contain" padding={3} />
                    </View>
                    <View style={{ flex: 1, gap: 3 }}>
                      <Text numberOfLines={2} style={{ fontFamily: fonts.strong, fontSize: 15, lineHeight: 20, color: colors.ink }}>
                        {cleanDisplayText(order.first_item_name)}
                        {order.item_count && order.item_count > 1 ? ` +${order.item_count - 1} more` : ''}
                      </Text>
                      <Text numberOfLines={1} style={{ fontFamily: fonts.body, fontSize: 12.5, color: colors.muted }}>
                        {order.first_item_seller ? `By ${formatDisplayBrand(order.first_item_seller)} · ` : ''}
                        Qty {order.total_quantity || 1}
                      </Text>
                    </View>
                    <Text style={{ fontFamily: fonts.strong, fontSize: 16, color: colors.ink }}>
                      {money(order.total_cents)}
                    </Text>
                  </View>
                ) : (
                  <View style={workspaceStyles.between}>
                    <Text style={workspaceStyles.muted}>Total</Text>
                    <Text style={workspaceStyles.emphasis}>{money(order.total_cents)}</Text>
                  </View>
                )}

                <View style={{ backgroundColor: bannerBg, borderRadius: 10, paddingHorizontal: 12, paddingVertical: 9 }}>
                  <Text style={{ color: bannerColor, fontFamily: fonts.strong, fontSize: 13 }}>
                    {statusMessage}
                  </Text>
                </View>

                {showRetry ? (
                  <View style={{ flexDirection: 'row', gap: 10 }}>
                    <View style={{ flex: 1 }}>
                      <Action
                        compact
                        label={isFailed ? 'Retry payment' : 'Complete payment'}
                        accessibilityLabel={`${isFailed ? 'Retry' : 'Complete'} payment for ${order.order_number}`}
                        onPress={() => openOrder(order.order_number)}
                      />
                    </View>
                    <View style={{ flex: 1 }}>
                      <Action
                        compact
                        secondary
                        label="View details"
                        accessibilityLabel={`View order ${order.order_number}`}
                        onPress={() => openOrder(order.order_number)}
                      />
                    </View>
                  </View>
                ) : (
                  <Action
                    compact
                    label={
                      isRefunded
                        ? 'View refund details'
                        : isDelivered
                          ? 'View order & review'
                          : isCancelled
                            ? 'View details'
                            : 'Track order'
                    }
                    accessibilityLabel={`View order ${order.order_number}`}
                    secondary
                    onPress={() => openOrder(order.order_number)}
                  />
                )}
              </Card>
            );
          })
        }
      </ReadResult>
    </>
  );
}

function CustomerOrderDetail({ number }: { number: string }) {
  const { account, request } = useAccount();
  const query = useWorkspaceQuery<OrderDetailResponse>('/customer/orders/' + encodeURIComponent(number));
  const isUSOrder = (query.data?.detail.shipping_address?.country_code || '').toUpperCase() === 'US';
  const [cancelOpen, setCancelOpen] = useState(false);
  const [returnOpen, setReturnOpen] = useState(false);
  const [claimModal, setClaimModal] = useState(false);
  const [claimKind, setClaimKind] = useState<'damage' | 'defect' | 'wrong_item' | 'change_of_mind'>('damage');
  const [claimItemId, setClaimItemId] = useState<number>(0);
  const [claimPackageId, setClaimPackageId] = useState<number>(0);
  const [claimQuantity, setClaimQuantity] = useState('1');
  const [claimCandidateKey, setClaimCandidateKey] = useState('');
  const [claimReason, setClaimReason] = useState('');
  const [ndrPkgId, setNdrPkgId] = useState<number | null>(null);
  const ndrDateOptions = upcomingDeliveryDates(4);
  const [ndrDate, setNdrDate] = useState<string>(ndrDateOptions[0]?.value ?? '');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const resuming = useRef(false);
  const [waiting, setWaiting] = useState<number | null>(null);
  const { refetch } = query;
  const claimCandidates = (query.data?.workspace?.view?.Packages ?? []).flatMap((pkg) =>
    pkg.Status === 'delivered'
      ? (pkg.Items ?? []).filter((item) => item.order_item_id > 0 && item.Quantity > 0).map((item) => ({
        key: `${pkg.ID}-${item.order_item_id}`,
        itemID: item.order_item_id,
        packageID: pkg.ID,
        quantity: item.Quantity,
        label: `${item.Name || item.SKU || `Item #${item.order_item_id}`} · Package #${pkg.ID} · Qty ${item.Quantity}`,
      }))
      : [],
  );
  useEffect(() => {
    if (!waiting) return;
    const timer = setTimeout(() => {
      setWaiting(null);
      void refetch();
    }, waiting);
    return () => clearTimeout(timer);
  }, [waiting, refetch]);

  const resumePayment = async (orderNumber: string) => {
    if (resuming.current || waiting) return;
    resuming.current = true;
    setNotice('');
    setBusy(true);
    setError('');
    try {
      const pi = readResume(await request<unknown>(`/orders/${encodeURIComponent(orderNumber)}/payment`, {
        basePath: '/api/v1',
        method: 'POST',
      }), orderNumber);
      if (pi.provider !== 'razorpay') {
        setError('This payment provider is not available in the native checkout yet. Please use the web checkout or contact support.');
        return;
      }
      if (pi.razorpay_key_id && pi.provider_order_id) {
        const paid = await openRazorpayCheckout({
          key: pi.razorpay_key_id,
          amount: pi.amount_cents,
          currency: pi.currency || 'INR',
          name: 'WeevCrafts',
          description: `Order ${orderNumber}`,
          order_id: pi.provider_order_id,
        });
        await request('/checkout/payment/verify', {
          method: 'POST',
          body: { order_number: orderNumber, ...paid },
        });
        setNotice('Payment verified!');
        await query.refetch();
      } else {
        await request(`/customer/orders/${encodeURIComponent(orderNumber)}/refresh`, { method: 'POST' });
        setNotice('Payment status refreshed.');
        await query.refetch();
      }
    } catch (e) {
      setWaiting(recoveryDelay(e));
      setError((e as Error).message + ' Check the order status before retrying.');
      await query.refetch();
    } finally {
      resuming.current = false;
      setBusy(false);
    }
  };

  const uploadClaimEvidence = async (claimId: number) => {
    const res = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ['images', 'videos'], quality: 0.8 });
    if (res.canceled || !res.assets[0]) return;
    const asset = res.assets[0];
    setBusy(true);
    setError('');
    try {
      const form = new FormData();
      form.append('claim_id', String(claimId));
      form.append('file', {
        uri: asset.uri,
        name: asset.fileName || 'claim-evidence.jpg',
        type: asset.mimeType || 'image/jpeg',
      } as unknown as Blob);
      await request(`/customer/orders/${encodeURIComponent(number)}/evidence`, { method: 'POST', body: form });
      hapticSuccess();
      setNotice('Evidence uploaded for policy claim.');
      await query.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const runFulfillmentAction = async (action: string, extra: Record<string, unknown> = {}) => {
    setBusy(true);
    setError('');
    try {
      await request(`/customer/orders/${encodeURIComponent(number)}/fulfillment-action`, {
        method: 'POST',
        body: { Action: action, Key: makeIdempotencyKey(`cust-${action}`), ...extra },
      });
      hapticSuccess();
      setNotice(`Updated: ${statusLabel(action)}`);
      await query.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const downloadInvoice = async (invoiceId: number, invoiceNum: string) => {
    if (!account) return;
    setBusy(true);
    setError('');
    try {
      const dir = new Directory(Paths.cache, 'invoices');
      dir.create({ intermediates: true, idempotent: true });
      const target = new File(dir, `${invoiceNum}.pdf`);
      const downloaded = await File.downloadFileAsync(
        `${catalogOrigin()}/api/v1/mobile/customer/orders/${encodeURIComponent(number)}/invoices/${invoiceId}/pdf`,
        target,
        { headers: { Authorization: `Bearer ${account.token}` }, idempotent: true },
      );
      if (await Sharing.isAvailableAsync()) {
        await Sharing.shareAsync(downloaded.uri, { mimeType: 'application/pdf' });
      } else {
        setNotice(`Invoice saved to ${downloaded.uri}`);
      }
    } catch (e) {
      setError((e as Error).message || 'Invoice could not be downloaded.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Alert>{error}</Alert>
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={query}>
        {({ detail, workspace, return: returnReq }) => {
          const packages = workspace?.view?.Packages ?? [];
          const lines = workspace?.view?.Lines ?? [];
          const confirmableLine = lines.find((line) => line.CanConfirmOpening && line.ID > 0);
          const firstClaimCandidate = claimCandidates[0];
          const invoices = workspace?.view?.Invoices ?? [];
          const creditNotes = workspace?.view?.CreditNotes ?? [];
          const claims = workspace?.view?.Claims ?? [];
          const newPolicy = Boolean(workspace?.view?.NewReturnPolicy);
          const payable = detail.can_pay || detail.status === 'pending' || detail.status === 'pending_payment' || detail.status === 'payment_failed';
          const paidOrShipped = detail.status === 'paid' || detail.status === 'delivered';
          const progress = ['pending', 'paid', 'shipped', 'delivered'];
          const progressLabels = ['Placed', 'Paid', 'Shipped', 'Delivered'];
          const currentProgress = detail.status === 'pending_payment' ? 0 : progress.indexOf(detail.status);
          return (
            <>
              {!['cancelled', 'payment_failed', 'refunded'].includes(detail.status) ? (
                <Card accent>
                  <Subheading>Order progress</Subheading>
                  <View style={{ flexDirection: 'row', gap: 4 }} accessibilityLabel={`Order progress: ${statusLabel(detail.status)}`}>
                    {progressLabels.map((label, index) => {
                      const complete = currentProgress >= index;
                      return (
                        <View key={label} style={{ flex: 1, alignItems: 'center', gap: 5 }}>
                          <View style={{ width: 24, height: 24, borderRadius: 12, alignItems: 'center', justifyContent: 'center', backgroundColor: complete ? colors.forest : colors.border }}>
                            {complete ? <Feather name="check" size={14} color={colors.surface} aria-hidden /> : null}
                          </View>
                          <Text numberOfLines={1} style={{ color: complete ? colors.forest : colors.muted, fontFamily: 'DMSans_600SemiBold', fontSize: 11.5 }}>
                            {label}
                          </Text>
                        </View>
                      );
                    })}
                  </View>
                </Card>
              ) : null}
              <Card>
                <View style={workspaceStyles.between}>
                  <Subheading>{detail.order_number}</Subheading>
                  <StatusBadge status={detail.status} />
                </View>
                {detail.subtotal_cents ? <DetailRow label="Subtotal" value={money(detail.subtotal_cents)} /> : null}
                {detail.shipping_cents ? <DetailRow label="Shipping" value={money(detail.shipping_cents)} /> : null}
                {detail.discount_cents ? <DetailRow label="Discount" value={`-${money(detail.discount_cents)}`} /> : null}
                <DetailRow label="Total" value={money(detail.total_cents)} />
                {detail.items?.map((item, idx) => (
                  <DetailRow key={item.sku || idx} label={item.product_name} value={`Qty ${item.quantity}`} />
                ))}
              </Card>

              {isUSOrder ? (
                <Card accent>
                  <Subheading>United States delivery</Subheading>
                  <Copy>Import duties, taxes, brokerage, and delivery are collected together at checkout under DDP. US change-of-mind returns are not available initially; damage, defect, or wrong-item claims require photo evidence (video preferred).</Copy>
                </Card>
              ) : null}

              {payable ? (
                <Card accent>
                  <Copy>Payment is pending for this order.</Copy>
                  <View style={workspaceStyles.row}>
                    <Action label={waiting ? 'Checking payment…' : busy ? 'Opening…' : 'Complete payment'} disabled={busy || !!waiting} onPress={() => void resumePayment(detail.order_number)} />
                    <Action label="Cancel order" danger secondary disabled={busy} onPress={() => setCancelOpen(true)} />
                  </View>
                </Card>
              ) : null}

              {packages.length > 0 || detail.packages?.length ? (
                <Card>
                  <Subheading>Tracking & packages</Subheading>
                  {packages.map((p) => (
                    <View key={p.ID} style={{ gap: 6, paddingTop: 6 }}>
                      <View style={workspaceStyles.between}>
                        <Text style={workspaceStyles.emphasis}>Package #{p.ID}</Text>
                        <StatusBadge status={p.Status} />
                      </View>
                      {p.AWB ? <DetailRow label="Carrier" value={`${p.Courier || 'Courier'} · ${p.AWB}`} /> : null}
                      {p.LastScanLocation ? <DetailRow label="Last scan" value={p.LastScanLocation} /> : null}
                      {p.CanCustomerRescheduleNDR ? (
                        <Action
                          compact
                          secondary
                          label="Request delivery reattempt"
                          onPress={() => setNdrPkgId(p.ID)}
                        />
                      ) : null}
                    </View>
                  ))}
                  {!packages.length &&
                    detail.packages?.map((p) => (
                      <View key={p.id}>
                        <StatusBadge status={p.status} />
                        {p.awb ? <Copy>{p.courier} {p.awb}</Copy> : null}
                      </View>
                    ))}
                </Card>
              ) : null}

              {invoices.length > 0 || creditNotes.length > 0 ? (
                <Card>
                  <Subheading>Tax invoices & credit notes</Subheading>
                  {invoices.map((inv) => (
                    <View key={inv.ID} style={workspaceStyles.between}>
                      <Copy>Invoice {inv.Number}</Copy>
                      <Action label="Download PDF" secondary compact disabled={busy} onPress={() => void downloadInvoice(inv.ID, inv.Number)} />
                    </View>
                  ))}
                  {creditNotes.map((cn) => (
                    <View key={cn.ID} style={workspaceStyles.between}>
                      <Copy>Credit note {cn.Number}</Copy>
                      <Action label="Download PDF" secondary compact disabled={busy} onPress={() => void downloadInvoice(cn.ID, cn.Number)} />
                    </View>
                  ))}
                </Card>
              ) : null}

              {claims.length > 0 ? (
                <Card accent>
                  <Subheading>Policy claims ({claims.length})</Subheading>
                  {claims.map((c) => (
                    <View key={c.ID} style={{ gap: 6, paddingTop: 6 }}>
                      <View style={workspaceStyles.between}>
                        <Text style={workspaceStyles.emphasis}>{statusLabel(c.Kind)}</Text>
                        <StatusBadge status={c.Status} />
                      </View>
                      {c.Resolution ? <DetailRow label="Resolution" value={statusLabel(c.Resolution)} /> : null}
                      <Copy>{c.Reason}</Copy>
                      <Action compact secondary label="Upload photo/video evidence" disabled={busy} onPress={() => void uploadClaimEvidence(c.ID)} />
                    </View>
                  ))}
                </Card>
              ) : null}

              {returnReq ? (
                <Card accent>
                  <Subheading>Return status</Subheading>
                  <StatusBadge status={returnReq.status} />
                  <Copy>{returnReq.reason}</Copy>
                </Card>
              ) : null}

              <View style={workspaceStyles.row}>
                {newPolicy && detail.status === 'delivered' && (confirmableLine || firstClaimCandidate) ? (
                  <>
                    {confirmableLine ? <Action
                        label="Package opening OK"
                        compact
                        secondary
                        disabled={busy}
                        onPress={() => void runFulfillmentAction('confirm_opening_ok', { ItemID: confirmableLine.ID, Quantity: confirmableLine.Quantity })}
                      /> : null}
                    <Action
                      label="Report issue / claim"
                      compact
                      onPress={() => {
                        const candidate = claimCandidates[0];
                        if (!candidate) return;
                        setClaimCandidateKey(candidate.key);
                        setClaimItemId(candidate.itemID);
                        setClaimPackageId(candidate.packageID);
                        setClaimQuantity('1');
                        setClaimKind('damage');
                        setClaimReason('');
                        setClaimModal(true);
                      }}
                    />
                  </>
                ) : null}
                {!newPolicy && paidOrShipped && !returnReq ? (
                  <Action label="Request return / refund" secondary onPress={() => setReturnOpen(true)} />
                ) : null}
                {detail.status === 'delivered' || packages.some((pkg) => pkg.Status === 'delivered') ? (
                  <Action
                    label="Write a review"
                    compact
                    secondary
                    onPress={() =>
                      router.push({ pathname: '/workspace/[section]', params: { section: 'reviews' } })
                    }
                  />
                ) : null}
                <Action
                  label="Get order help"
                  secondary
                  onPress={() =>
                    router.push({
                      pathname: '/workspace/[section]',
                      params: { section: 'customerSupport', orderNumber: detail.order_number },
                    })
                  }
                />
              </View>
            </>
          );
        }}
      </ReadResult>

      <SheetModal visible={claimModal} title="Submit policy claim" subtitle={`Order ${number}`} onClose={() => setClaimModal(false)}>
        {claimCandidates.length > 1 ? (
          <ChipBar
            value={claimCandidateKey}
            onChange={(key) => {
              const candidate = claimCandidates.find((item) => item.key === key);
              if (!candidate) return;
              setClaimCandidateKey(candidate.key);
              setClaimItemId(candidate.itemID);
              setClaimPackageId(candidate.packageID);
              setClaimQuantity('1');
            }}
            options={claimCandidates.map((item) => ({ label: item.label, value: item.key }))}
          />
        ) : null}
        <ChipBar
          value={claimKind}
          onChange={setClaimKind}
          options={[
            { label: 'Damage', value: 'damage' },
            { label: 'Defect', value: 'defect' },
            { label: 'Wrong item', value: 'wrong_item' },
            ...(!isUSOrder ? [{ label: 'Change of mind', value: 'change_of_mind' as const }] : []),
          ]}
        />
        <Field label="Quantity (available units)" value={claimQuantity} onChangeText={setClaimQuantity} keyboardType="number-pad" />
        <Field label="Describe the issue (min 10 chars)" value={claimReason} onChangeText={setClaimReason} multiline />
        <Action
          label={busy ? 'Submitting…' : 'Submit policy claim'}
          disabled={busy || claimReason.trim().length < 10}
          onPress={() => {
            setClaimModal(false);
            void runFulfillmentAction('submit_claim', {
              ItemID: claimItemId,
              PackageID: claimPackageId,
              Quantity: Math.max(1, Number(claimQuantity || '1')),
              Kind: claimKind,
              Reason: claimReason.trim(),
            });
          }}
        />
      </SheetModal>

      <ConfirmActionModal
        visible={ndrPkgId !== null}
        title={`Reschedule delivery · Package #${ndrPkgId ?? ''}`}
        message="Choose a preferred non-Sunday redelivery date and confirm delivery instructions (min 4 characters)."
        confirmLabel="Request reattempt"
        requireReason
        minReasonLength={4}
        busy={busy}
        extraContent={
          ndrDateOptions.length ? (
            <ChipBar value={ndrDate} onChange={setNdrDate} options={ndrDateOptions} />
          ) : undefined
        }
        onCancel={() => setNdrPkgId(null)}
        onConfirm={(reason) => {
          if (!ndrPkgId) return;
          const pid = ndrPkgId;
          setNdrPkgId(null);
          void runFulfillmentAction('customer_ndr_reattempt', {
            PackageID: pid,
            PreferredDate: ndrDate,
            Reason: reason,
          });
        }}
      />

      <ConfirmActionModal
        visible={cancelOpen}
        title="Cancel pending order?"
        message={`This cancels ${number} and releases reserved items back to inventory.`}
        confirmLabel="Cancel order"
        busy={busy}
        onCancel={() => setCancelOpen(false)}
        onConfirm={() => {
          setBusy(true);
          void request(`/customer/orders/${encodeURIComponent(number)}/cancel`, { method: 'POST' })
            .then(() => {
              setCancelOpen(false);
              setNotice('Order cancelled.');
              return query.refetch();
            })
            .catch((e: Error) => setError(e.message))
            .finally(() => setBusy(false));
        }}
      />

      <ConfirmActionModal
        visible={returnOpen}
        title="Request return or refund"
        message={`Describe the damage, defect, or mismatch for order ${number}.`}
        confirmLabel="Submit request"
        requireReason
        reasonLabel="Reason (min 10 characters)"
        minReasonLength={10}
        busy={busy}
        onCancel={() => setReturnOpen(false)}
        onConfirm={(reason) => {
          setBusy(true);
          void request('/customer/returns', {
            method: 'POST',
            body: { order_number: number, reason },
          })
            .then(() => {
              setReturnOpen(false);
              setNotice('Return request submitted.');
              return query.refetch();
            })
            .catch((e: Error) => setError(e.message))
            .finally(() => setBusy(false));
        }}
      />
    </>
  );
}
