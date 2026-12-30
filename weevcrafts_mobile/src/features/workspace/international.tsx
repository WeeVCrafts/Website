import { useMemo, useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import type { InternationalListing, SellerProductDraft } from '@/api/seller';
import { useAccount, useWorkspaceQuery } from './session';
import { Action, Alert, Card, Copy, DetailRow, Field, ReadResult, SectionHeader, StatusBadge, Subheading, workspaceStyles } from './ui';
import { colors, fonts } from '@/ui/theme';

export function SellerInternationalScreen() {
  const { request } = useAccount();
  const products = useWorkspaceQuery<SellerProductDraft[]>('/seller/products');
  const listings = useWorkspaceQuery<InternationalListing[]>('/seller/international/listings');
  const approved = useMemo(() => (products.data ?? []).filter((product) => product.status === 'approved'), [products.data]);
  const [productID, setProductID] = useState<number | null>(null);
  const [exportPrice, setExportPrice] = useState('');
  const [retailPrice, setRetailPrice] = useState('');
  const [hsCode, setHSCode] = useState('');
  const [origin, setOrigin] = useState('IN');
  const [materials, setMaterials] = useState('');
  const [customs, setCustoms] = useState('');
  const [lengthMM, setLengthMM] = useState('');
  const [widthMM, setWidthMM] = useState('');
  const [heightMM, setHeightMM] = useState('');
  const [weightG, setWeightG] = useState('');
  const [deliveryDays, setDeliveryDays] = useState('');
  const [restricted, setRestricted] = useState(false);
  const [restrictionReason, setRestrictionReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');

  const selected = approved.find((product) => product.id === productID);
  const existing = listings.data?.find((listing) => listing.product_id === productID);

  const selectProduct = (id: number) => {
    setProductID(id);
    const listing = listings.data?.find((item) => item.product_id === id);
    if (!listing) return;
    setExportPrice(String(listing.export_purchase_price_minor || ''));
    setRetailPrice(String(listing.retail_price_minor || ''));
    setHSCode(listing.hs_code || '');
    setOrigin(listing.origin_country || 'IN');
    setMaterials(listing.materials || '');
    setCustoms(listing.customs_description || '');
    setLengthMM(String(listing.dimensions?.length_mm || ''));
    setWidthMM(String(listing.dimensions?.width_mm || ''));
    setHeightMM(String(listing.dimensions?.height_mm || ''));
    setWeightG(String(listing.dimensions?.weight_g || ''));
    setDeliveryDays(String(listing.delivery_promise_days || ''));
    setRestricted(Boolean(listing.restricted_item));
    setRestrictionReason(listing.restriction_reason || '');
  };

  const save = async () => {
    setError('');
    setNotice('');
    const exportMinor = Number(exportPrice);
    const retailMinor = Number(retailPrice);
    const dimensions = { length_mm: Number(lengthMM), width_mm: Number(widthMM), height_mm: Number(heightMM), weight_g: Number(weightG) };
    const promise = Number(deliveryDays);
    if (!productID || !Number.isSafeInteger(exportMinor) || exportMinor <= 0 || !Number.isSafeInteger(retailMinor) || retailMinor <= 0 || Object.values(dimensions).some(value => !Number.isSafeInteger(value) || value <= 0) || !Number.isSafeInteger(promise) || promise < 1 || promise > 365) {
      setError('Choose a product and enter positive whole minor-unit prices.');
      return;
    }
    if (!hsCode.trim() || !materials.trim() || !customs.trim() || (restricted && !restrictionReason.trim())) {
      setError('HS code, materials, customs description and any restriction reason are required.');
      return;
    }
    setBusy(true);
    try {
      await request('/seller/international/listings', {
        method: 'POST',
        body: {
          product_id: productID,
          export_purchase_price_minor: exportMinor,
          export_currency: 'INR',
          retail_price_minor: retailMinor,
          retail_currency: 'USD',
          hs_code: hsCode.trim(),
          origin_country: origin.trim().toUpperCase(),
          materials: materials.trim(),
          customs_description: customs.trim(),
          dimensions,
          restricted_item: restricted,
          restriction_reason: restrictionReason.trim(),
          delivery_promise_days: promise,
        },
      });
      await listings.refetch();
      setNotice('Saved for Super Admin review. US visibility remains blocked until approval.');
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : 'The export listing could not be saved.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Text accessibilityRole="header" style={{ fontFamily: fonts.title, fontSize: 30, color: colors.forest }}>US export catalogue</Text>
      <Copy>Choose an approved India product, enter the seller-approved export price and customs details, then submit it for individual Super Admin review.</Copy>
      {notice ? <Alert tone="success">{notice}</Alert> : null}
      {error ? <Alert tone="error">{error}</Alert> : null}
      <SectionHeader title="Approved India products" />
      <ReadResult query={products} empty="No approved India products are available yet. Finish the India listing review first.">
        {items => {
          const available = items.filter((product) => product.status === 'approved');
          if (!available.length) return <Card><Copy>No approved products are ready for export submission.</Copy></Card>;
          return <Card>
            {available.map((product) => {
              const active = product.id === productID;
              return <Pressable
                key={product.id}
                accessibilityRole="radio"
                accessibilityState={{ selected: active }}
                onPress={() => selectProduct(product.id)}
                style={{ paddingVertical: 12, borderBottomWidth: 1, borderBottomColor: colors.border, backgroundColor: active ? colors.surfaceSoft : 'transparent' }}
              >
                <Text style={workspaceStyles.emphasis}>{product.name}</Text>
                <Text style={workspaceStyles.muted}>{product.sku} · India status approved</Text>
              </Pressable>;
            })}
          </Card>;
        }}
      </ReadResult>
      <Card>
        <Subheading>{selected ? `Export details · ${selected.name}` : 'Export details'}</Subheading>
        <Field label="Export purchase price (INR minor units)" value={exportPrice} onChangeText={setExportPrice} keyboardType="number-pad" placeholder="e.g. 190000" />
        <Field label="US retail price (USD minor units)" value={retailPrice} onChangeText={setRetailPrice} keyboardType="number-pad" placeholder="e.g. 24900" />
        <Field label="HS code" value={hsCode} onChangeText={setHSCode} autoCapitalize="characters" placeholder="Required for customs review" />
        <Field label="Origin country" value={origin} onChangeText={setOrigin} autoCapitalize="characters" maxLength={2} />
        <Field label="Materials" value={materials} onChangeText={setMaterials} multiline placeholder="What the product is made from" />
        <Field label="Customs description" value={customs} onChangeText={setCustoms} multiline placeholder="Plain-language description for import documents" />
        <Field label="Length (mm)" value={lengthMM} onChangeText={setLengthMM} keyboardType="number-pad" placeholder="Package length" />
        <Field label="Width (mm)" value={widthMM} onChangeText={setWidthMM} keyboardType="number-pad" placeholder="Package width" />
        <Field label="Height (mm)" value={heightMM} onChangeText={setHeightMM} keyboardType="number-pad" placeholder="Package height" />
        <Field label="Weight (g)" value={weightG} onChangeText={setWeightG} keyboardType="number-pad" placeholder="Package weight" />
        <Field label="Delivery promise (days)" value={deliveryDays} onChangeText={setDeliveryDays} keyboardType="number-pad" placeholder="1–365 days" />
        <Pressable accessibilityRole="checkbox" accessibilityState={{ checked: restricted }} onPress={() => setRestricted(value => !value)} style={{ flexDirection: 'row', alignItems: 'center', gap: 10, paddingVertical: 10 }}><Text style={{ fontSize: 20, color: colors.forest }}>{restricted ? '☑' : '☐'}</Text><Text style={workspaceStyles.emphasis}>Restricted or regulated item</Text></Pressable>
        {restricted ? <Field label="Restriction reason" value={restrictionReason} onChangeText={setRestrictionReason} multiline placeholder="Required for restricted items" /> : null}
        <Action label={busy ? 'Saving…' : existing ? 'Update for review' : 'Save for Super Admin review'} disabled={busy} onPress={() => void save()} />
      </Card>
      <SectionHeader title="Submitted export listings" />
      <ReadResult query={listings} empty="No US export listings submitted yet.">
        {items => <Card>{items.map((listing) => <View key={listing.product_id} style={{ paddingVertical: 10, borderBottomWidth: 1, borderBottomColor: colors.border }}>
          <View style={workspaceStyles.between}><Text style={workspaceStyles.emphasis}>{listing.product_name || `Product #${listing.product_id}`}</Text><StatusBadge status={listing.status} /></View>
          <DetailRow label="Prices" value={`${listing.export_currency} ${listing.export_purchase_price_minor} → ${listing.retail_currency} ${listing.retail_price_minor}`} />
          <DetailRow label="Delivery promise" value={`${listing.delivery_promise_days || '—'} days${listing.restricted_item ? ' · restricted' : ''}`} />
          {listing.rejection_reason ? <Text style={workspaceStyles.muted}>{listing.rejection_reason}</Text> : null}
        </View>)}</Card>}
      </ReadResult>
    </>
  );
}
