import { useState } from 'react';
import { Text, View } from 'react-native';
import type { InternationalListing } from '@/api/seller';
import { colors, fonts } from '@/ui/theme';
import { useAccount, useWorkspaceQuery } from './session';
import { Action, Alert, Card, Copy, DetailRow, Field, ReadResult, SectionHeader, StatusBadge, Subheading, workspaceStyles } from './ui';

type InternationalCommerceSettings = {
  us_enabled: boolean;
  emergency_disabled: boolean;
  payment_provider: string;
  fx_source: string;
  fx_rate_micros: number;
  ddp_currency: string;
  ddp_provider: string;
  ddp_guaranteed: boolean;
  seller_settlement_currency: string;
  duty_minor: number;
  tax_minor: number;
  brokerage_minor: number;
};

export function InternationalCommerceScreen() {
  const { request } = useAccount();
  const query = useWorkspaceQuery<InternationalListing[]>('/ops/international/listings');
  const settingsQuery = useWorkspaceQuery<InternationalCommerceSettings>('/ops/international/settings');
  const [settingsDraft, setSettingsDraft] = useState<InternationalCommerceSettings | null>(null);
  const [selected, setSelected] = useState<InternationalListing | null>(null);
  const [orderNumber, setOrderNumber] = useState('');
  const [sellerID, setSellerID] = useState('');
  const [fulfillmentStatus, setFulfillmentStatus] = useState('in_transit');
  const [carrier, setCarrier] = useState('');
  const [trackingNumber, setTrackingNumber] = useState('');
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');
  const [settingsBusy, setSettingsBusy] = useState(false);

  const review = async (listing: InternationalListing, status: 'approved' | 'rejected') => {
    setError(''); setNotice(''); setBusy(true);
    try {
      await request('/ops/international/listings', { method: 'POST', body: { product_id: listing.product_id, status, reason: status === 'approved' ? 'Approved in Super Admin mobile review.' : 'Rejected in Super Admin mobile review.' } });
      setNotice(`${listing.product_name || `Product #${listing.product_id}`} marked ${status}.`);
      await query.refetch();
    } catch (cause) { setError(cause instanceof Error ? cause.message : 'The listing decision could not be saved.'); }
    finally { setBusy(false); }
  };

  const verifyHandover = async () => {
    setError(''); setNotice('');
    const seller = Number(sellerID);
    if (!orderNumber.trim() || !Number.isSafeInteger(seller) || seller <= 0) { setError('Enter an order number and a positive seller ID.'); return; }
    setBusy(true);
    try {
      await request('/ops/international/handover', { method: 'POST', body: { order_number: orderNumber.trim(), seller_id: seller, reason: 'Verified by Super Admin in India.' } });
      setNotice(`Indian handover verified for ${orderNumber.trim()}.`); setOrderNumber(''); setSellerID('');
    } catch (cause) { setError(cause instanceof Error ? cause.message : 'The handover could not be verified.'); }
    finally { setBusy(false); }
  };

  const saveSettings = async () => {
    const draft = settingsDraft ?? settingsQuery.data;
    if (!draft) return;
    setError(''); setNotice(''); setSettingsBusy(true);
    try {
      await request('/ops/international/settings', { method: 'POST', body: draft });
      setNotice('US launch controls saved.');
      await settingsQuery.refetch();
    } catch (cause) { setError(cause instanceof Error ? cause.message : 'The launch controls could not be saved.'); }
    finally { setSettingsBusy(false); }
  };

  const updateFulfillment = async () => {
    const seller = Number(sellerID);
    if (!orderNumber.trim() || !Number.isSafeInteger(seller) || seller <= 0 || !fulfillmentStatus) { setError('Enter an order number, seller ID and fulfilment status.'); return; }
    if (fulfillmentStatus === 'in_transit' && (!carrier.trim() || !trackingNumber.trim())) { setError('Carrier and tracking number are required for in-transit updates.'); return; }
    setError(''); setNotice(''); setBusy(true);
    try {
      await request('/ops/international/fulfillment', { method: 'POST', body: { order_number: orderNumber.trim(), seller_id: seller, status: fulfillmentStatus, carrier: carrier.trim(), tracking_number: trackingNumber.trim() } });
      setNotice(`Fulfilment updated to ${fulfillmentStatus}.`);
    } catch (cause) { setError(cause instanceof Error ? cause.message : 'The fulfilment update could not be saved.'); }
    finally { setBusy(false); }
  };

  return <>
    <Text accessibilityRole="header" style={{ fontFamily: fonts.title, fontSize: 30, color: colors.forest }}>International commerce</Text>
    <Copy>Approve individual US listings and verify the Indian seller handover before purchase-price settlement. Customer checkout remains gated until FX, DDP and provider inputs are ready.</Copy>
    {notice ? <Alert tone="success">{notice}</Alert> : null}{error ? <Alert tone="error">{error}</Alert> : null}
    <SectionHeader title="US listing approvals" />
    <ReadResult query={query} empty="No international listings are waiting for review.">
      {items => <View style={{ gap: 10 }}>{items.map(listing => <Card key={listing.product_id} accent={selected?.product_id === listing.product_id}>
        <View style={workspaceStyles.between}><View style={{ flex: 1 }}><Text style={workspaceStyles.emphasis}>{listing.product_name || `Product #${listing.product_id}`}</Text><Text style={workspaceStyles.muted}>{listing.seller_name || 'India seller'} · {listing.country_code}</Text></View><StatusBadge status={listing.status} /></View>
        <DetailRow label="Seller export price" value={`${listing.export_currency} ${listing.export_purchase_price_minor}`} /><DetailRow label="Proposed retail" value={`${listing.retail_currency} ${listing.retail_price_minor}`} /><DetailRow label="Customs" value={[listing.hs_code, listing.origin_country, listing.materials].filter(Boolean).join(' · ') || 'Incomplete'} />
        {listing.rejection_reason ? <Copy>{listing.rejection_reason}</Copy> : null}
        <View style={{ flexDirection: 'row', gap: 10, marginTop: 10 }}><Action label={busy ? 'Saving…' : 'Approve'} disabled={busy || listing.status === 'approved'} onPress={() => { setSelected(listing); void review(listing, 'approved'); }} /><Action secondary label="Reject" disabled={busy || listing.status === 'rejected'} onPress={() => { setSelected(listing); void review(listing, 'rejected'); }} /></View>
      </Card>)}</View>}
    </ReadResult>
    <SectionHeader title="Verify seller handover" /><Card><Subheading>Release only after the product is received in India</Subheading><Field label="International order number" value={orderNumber} onChangeText={setOrderNumber} placeholder="e.g. WC-2026-0001" autoCapitalize="characters" /><Field label="Seller ID" value={sellerID} onChangeText={setSellerID} keyboardType="number-pad" placeholder="India seller ID" /><Action label={busy ? 'Verifying…' : 'Verify handover'} disabled={busy} onPress={() => void verifyHandover()} /></Card>
    <SectionHeader title="Update carrier status" /><Card><Subheading>Keep customer delivery status separate from seller payout eligibility</Subheading><Field label="Status (in_transit or delivered)" value={fulfillmentStatus} onChangeText={setFulfillmentStatus} autoCapitalize="none" /><Field label="Carrier" value={carrier} onChangeText={setCarrier} /><Field label="Tracking number" value={trackingNumber} onChangeText={setTrackingNumber} autoCapitalize="characters" /><Action label={busy ? 'Saving…' : 'Save fulfilment update'} disabled={busy} onPress={() => void updateFulfillment()} /></Card>
    <SectionHeader title="US launch controls" /><ReadResult query={settingsQuery} empty="International controls are unavailable.">
      {settings => <Card><Copy>Reviewed local controls. Live checkout remains gated until real FX, DDP and payment-provider inputs are enabled.</Copy>
        <Field label="FX source" value={(settingsDraft ?? settings).fx_source} onChangeText={value => setSettingsDraft({ ...(settingsDraft ?? settings), fx_source: value })} />
        <Field label="FX rate (micros, INR per USD)" value={String((settingsDraft ?? settings).fx_rate_micros)} onChangeText={value => setSettingsDraft({ ...(settingsDraft ?? settings), fx_rate_micros: Number(value) || 0 })} keyboardType="number-pad" />
        <DetailRow label="Payment provider" value={(settingsDraft ?? settings).payment_provider.toUpperCase()} />
        <DetailRow label="DDP provider" value={`${(settingsDraft ?? settings).ddp_provider} · ${(settingsDraft ?? settings).ddp_guaranteed ? 'guaranteed' : 'not guaranteed'}`} />
        <DetailRow label="Seller settlement" value={(settingsDraft ?? settings).seller_settlement_currency} />
        <Field label="Duty (USD minor units)" value={String((settingsDraft ?? settings).duty_minor)} onChangeText={value => setSettingsDraft({ ...(settingsDraft ?? settings), duty_minor: Number(value) || 0 })} keyboardType="number-pad" />
        <Field label="Tax (USD minor units)" value={String((settingsDraft ?? settings).tax_minor)} onChangeText={value => setSettingsDraft({ ...(settingsDraft ?? settings), tax_minor: Number(value) || 0 })} keyboardType="number-pad" />
        <Field label="Brokerage (USD minor units)" value={String((settingsDraft ?? settings).brokerage_minor)} onChangeText={value => setSettingsDraft({ ...(settingsDraft ?? settings), brokerage_minor: Number(value) || 0 })} keyboardType="number-pad" />
        <Action label={settingsBusy ? 'Saving…' : 'Save launch controls'} disabled={settingsBusy} onPress={() => void saveSettings()} />
      </Card>}
    </ReadResult>
  </>;
}
