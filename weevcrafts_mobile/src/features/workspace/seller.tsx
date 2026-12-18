import { useMutation } from '@tanstack/react-query';
import * as DocumentPicker from 'expo-document-picker';
import { Directory, File, Paths } from 'expo-file-system';
import * as ImagePicker from 'expo-image-picker';
import { router, useLocalSearchParams } from 'expo-router';
import * as Sharing from 'expo-sharing';
import { useEffect, useState } from 'react';
import { Switch, Text, View } from 'react-native';
import { catalogOrigin, getPublicCategories, productImageURL, type PublicCategory } from '@/api/catalog';
import type { SupportAttachment, SupportMessage, SupportTicket } from '@/api/customer';
import type {
  CartonPlan,
  FitResultData,
  PackagingSetup,
  ProductOption,
  SellerInventoryRow,
  SellerOrderRow,
  SellerOrderView,
  SellerProductDraft,
  SellerReportSummary,
} from '@/api/seller';
import { makeIdempotencyKey } from '@/api/workspace';
import { money } from '@/features/catalog/catalog-grid';
import { ProductMedia } from '@/features/catalog/product-media';
import { hapticError, hapticSuccess } from '@/platform/haptics';
import { colors } from '@/ui/theme';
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
  SearchField,
  SectionHeader,
  SheetModal,
  StatGrid,
  StatusBadge,
  Subheading,
  statusLabel,
  workspaceStyles,
} from './ui';

function BoxMeasurements({ plan }: { plan: CartonPlan }) {
  const { L, W, H } = plan.outside_mm;
  return (
    <>
      <Text style={workspaceStyles.emphasis}>{plan.carton_name || 'Carton'}</Text>
      <Copy>
        Outside {L / 10} × {W / 10} × {H / 10} cm · {plan.weight_grams} g packed
      </Copy>
    </>
  );
}

export function SellerOverviewScreen() {
  const ordersQuery = useWorkspaceQuery<{ Orders: SellerOrderRow[] | null }>('/seller/fulfillment');
  const earningsQuery = useWorkspaceQuery<{ summary: SellerReportSummary; open_net_cents: number }>('/seller/earnings');
  const profileQuery = useWorkspaceQuery<{ display_name: string; status: string; public_location?: string }>('/seller/profile');
  const go = (section: string) => router.push({ pathname: '/workspace/[section]', params: { section } });

  return (
    <>
      <ReadResult query={profileQuery}>
        {(p) => (
          <Card accent>
            <View style={workspaceStyles.between}>
              <View style={{ flex: 1, gap: 2 }}>
                <Subheading>{p.display_name || 'Seller studio'}</Subheading>
                {p.public_location ? <Text style={workspaceStyles.muted}>{p.public_location}</Text> : null}
              </View>
              <StatusBadge status={p.status} />
            </View>
            <Copy>Manage handcrafted listings, inventory levels, order packing, and studio payouts.</Copy>
          </Card>
        )}
      </ReadResult>

      {earningsQuery.data ? (
        <StatGrid
          items={[
            {
              label: 'Pending orders',
              value: earningsQuery.data.summary.PendingOrders + earningsQuery.data.summary.ProcessingOrders,
              onPress: () => go('fulfillment'),
            },
            {
              label: 'Open payable',
              value: money(earningsQuery.data.open_net_cents),
              onPress: () => go('sellerEarnings'),
            },
            {
              label: 'Gross sales',
              value: money(earningsQuery.data.summary.GrossSalesCents),
              onPress: () => go('sellerAnalytics'),
            },
            {
              label: 'Units sold',
              value: earningsQuery.data.summary.UnitsSold,
              onPress: () => go('sellerCatalog'),
            },
          ]}
        />
      ) : null}

      <Card>
        <Subheading>Quick actions</Subheading>
        <View style={workspaceStyles.row}>
          <Action label="Fulfillment" compact onPress={() => go('fulfillment')} />
          <Action label="Listings" secondary compact onPress={() => go('sellerCatalog')} />
          <Action label="Inventory" secondary compact onPress={() => go('sellerInventory')} />
          <Action label="Analytics" secondary compact onPress={() => go('sellerAnalytics')} />
          <Action label="Box fit" secondary compact onPress={() => go('packaging')} />
          <Action label="Studio setup" secondary compact onPress={() => go('sellerSetup')} />
        </View>
      </Card>

      {ordersQuery.data?.Orders?.length ? (
        <Card>
          <View style={workspaceStyles.between}>
            <Subheading>Recent orders</Subheading>
            <Action label="See all" secondary compact onPress={() => go('fulfillment')} />
          </View>
          {ordersQuery.data.Orders.slice(0, 5).map((o, idx) => (
            <View
              key={o.ID}
              style={[
                workspaceStyles.between,
                idx > 0 && { paddingTop: 10, borderTopWidth: 0.5, borderTopColor: colors.border },
              ]}
            >
              <View style={{ flex: 1 }}>
                <Text style={workspaceStyles.emphasis}>{o.Number}</Text>
                <Text style={workspaceStyles.muted}>{statusLabel(o.SellerStage || o.Status)}</Text>
              </View>
              <Action
                label="Open"
                secondary
                compact
                onPress={() =>
                  router.push({
                    pathname: '/workspace/[section]',
                    params: { section: 'fulfillment', orderNumber: o.Number },
                  })
                }
              />
            </View>
          ))}
        </Card>
      ) : null}
    </>
  );
}

type SellerAnalyticsData = {
  days: number;
  gross_cents: number;
  orders_count: number;
  units_sold: number;
  top_products: { name: string; units: number; revenue_cents: number }[];
};

export function SellerAnalyticsScreen() {
  const [days, setDays] = useState<'7' | '30' | '90' | '365'>('30');
  const query = useWorkspaceQuery<SellerAnalyticsData>(`/seller/analytics?days=${days}`);

  return (
    <>
      <ChipBar
        value={days}
        onChange={setDays}
        options={[
          { label: '7 days', value: '7' },
          { label: '30 days', value: '30' },
          { label: '90 days', value: '90' },
          { label: '1 year', value: '365' },
        ]}
      />
      <ReadResult query={query}>
        {(data) => (
          <>
            <StatGrid
              items={[
                { label: `Gross (${data.days}d)`, value: money(data.gross_cents) },
                { label: 'Orders', value: data.orders_count },
                { label: 'Units sold', value: data.units_sold },
              ]}
            />
            <Card>
              <Subheading>Top handcrafted pieces</Subheading>
              {data.top_products?.length ? (
                data.top_products.map((p, idx) => (
                  <DetailRow
                    key={`${p.name}-${idx}`}
                    label={`${idx + 1}. ${p.name}`}
                    value={`${money(p.revenue_cents)} · ${p.units} sold`}
                  />
                ))
              ) : (
                <Copy>No completed sales in this window yet.</Copy>
              )}
            </Card>
          </>
        )}
      </ReadResult>
    </>
  );
}

export function SellerFulfillment() {
  const { orderNumber } = useLocalSearchParams<{ orderNumber?: string }>();
  const [stageFilter, setStageFilter] = useState<'all' | 'placed' | 'accepted' | 'packing' | 'ready_to_ship' | 'shipped'>('all');
  const [search, setSearch] = useState('');
  const query = useWorkspaceQuery<{ Orders: SellerOrderRow[] | null }>('/seller/fulfillment');

  if (orderNumber) return <SellerOrderDetail number={orderNumber} />;

  const q = search.trim().toLowerCase();
  const orders = query.data?.Orders ?? [];

  return (
    <>
      <ChipBar
        value={stageFilter}
        onChange={setStageFilter}
        options={[
          { label: 'All', value: 'all', count: orders.length },
          {
            label: 'New',
            value: 'placed',
            count: orders.filter((o) => ['placed', 'pending'].includes((o.SellerStage || o.Status).toLowerCase())).length,
          },
          {
            label: 'Accepted',
            value: 'accepted',
            count: orders.filter((o) => (o.SellerStage || o.Status).toLowerCase() === 'accepted').length,
          },
          {
            label: 'Packing',
            value: 'packing',
            count: orders.filter((o) => (o.SellerStage || o.Status).toLowerCase() === 'packing').length,
          },
          {
            label: 'Ready',
            value: 'ready_to_ship',
            count: orders.filter((o) => (o.SellerStage || o.Status).toLowerCase() === 'ready_to_ship').length,
          },
          {
            label: 'Shipped',
            value: 'shipped',
            count: orders.filter((o) => ['shipped', 'delivered'].includes((o.SellerStage || o.Status).toLowerCase())).length,
          },
        ]}
      />
      <SearchField value={search} onChangeText={setSearch} placeholder="Search order number" accessibilityLabel="Search fulfillment orders" />
      <ReadResult query={query}>
        {(data) => {
          const rows = (data.Orders ?? []).filter((o) => {
            const st = (o.SellerStage || o.Status).toLowerCase();
            if (stageFilter === 'placed' && st !== 'placed' && st !== 'pending') return false;
            else if (stageFilter === 'shipped' && st !== 'shipped' && st !== 'delivered') return false;
            else if (stageFilter !== 'all' && stageFilter !== 'placed' && stageFilter !== 'shipped' && st !== stageFilter)
              return false;
            return !q || o.Number.toLowerCase().includes(q);
          });
          if (!rows.length) {
            return (
              <Card>
                <Copy>No orders match this fulfillment stage.</Copy>
              </Card>
            );
          }
          return rows.map((order) => (
            <Card key={order.ID}>
              <View style={workspaceStyles.between}>
                <Text style={workspaceStyles.emphasis}>{order.Number}</Text>
                <StatusBadge status={order.SellerStage || order.Status} />
              </View>
              {order.TotalCents ? <DetailRow label="Order value" value={money(order.TotalCents)} /> : null}
              <Action
                label="Open fulfillment"
                accessibilityLabel={'View fulfillment ' + order.Number}
                secondary
                compact
                onPress={() =>
                  router.push({
                    pathname: '/workspace/[section]',
                    params: { section: 'fulfillment', orderNumber: order.Number },
                  })
                }
              />
            </Card>
          ));
        }}
      </ReadResult>
    </>
  );
}

type SellerExtendedOrderView = SellerOrderView & {
  Sellers?: (NonNullable<SellerOrderView['Sellers']>[number] & {
    QuotedShippingCents?: number;
    ReadyToShipBy?: string;
    DeliveryMethod?: string;
    PackingTargetDate?: string;
  })[] | null;
};

function SellerOrderDetail({ number }: { number: string }) {
  const { account, request } = useAccount();
  const query = useWorkspaceQuery<SellerExtendedOrderView>(
    '/seller/fulfillment?order_number=' + encodeURIComponent(number),
  );
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [qcOpen, setQcOpen] = useState(false);
  const [rejectOpen, setRejectOpen] = useState(false);
  const [dispatchPkgId, setDispatchPkgId] = useState<number | null>(null);
  const [carrier, setCarrier] = useState('');
  const [tracking, setTracking] = useState('');

  const runAction = async (action: string, extra: Record<string, unknown> = {}) => {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await request(`/seller/fulfillment/${encodeURIComponent(number)}/action`, {
        method: 'POST',
        body: { Action: action, Key: makeIdempotencyKey(`sel-${action}`), ...extra },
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

  const downloadSlip = async (pkgId: number) => {
    if (!account) return;
    setBusy(true);
    setError('');
    try {
      const dir = new Directory(Paths.cache, 'slips');
      dir.create({ intermediates: true, idempotent: true });
      const file = new File(dir, `${number}-pkg-${pkgId}.pdf`);
      const res = await File.downloadFileAsync(
        `${catalogOrigin()}/api/v1/mobile/seller/fulfillment/${encodeURIComponent(number)}/packing-slip/${pkgId}`,
        file,
        { headers: { Authorization: `Bearer ${account.token}` }, idempotent: true },
      );
      if (await Sharing.isAvailableAsync()) {
        await Sharing.shareAsync(res.uri, { mimeType: 'application/pdf' });
      } else {
        setNotice(`Packing slip saved to ${res.uri}`);
      }
    } catch (e) {
      setError((e as Error).message || 'Packing slip unavailable.');
    } finally {
      setBusy(false);
    }
  };

  const uploadVideo = async (pkgId: number) => {
    const perm = await ImagePicker.requestMediaLibraryPermissionsAsync();
    if (!perm.granted) return;
    const picked = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ['videos'], quality: 0.7 });
    if (picked.canceled || !picked.assets[0]) return;
    const asset = picked.assets[0];
    const form = new FormData();
    form.append('package_id', String(pkgId));
    form.append('packing_video', {
      uri: asset.uri,
      name: asset.fileName || 'packing.mp4',
      type: asset.mimeType || 'video/mp4',
    } as unknown as Blob);
    setBusy(true);
    setError('');
    try {
      await request(`/seller/fulfillment/${encodeURIComponent(number)}/packing-video`, {
        method: 'POST',
        body: form,
      });
      hapticSuccess();
      setNotice('Packing video uploaded.');
      await query.refetch();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Alert>{error}</Alert>
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={query}>
        {(order) => {
          const sellerRow = order.Sellers?.[0];
          const stage = (sellerRow?.LifecycleStatus || order.Status).toLowerCase();
          const revision = sellerRow?.Revision ?? 0;
          const sellerId = sellerRow?.SellerID ?? 0;
          const reviewKey = sellerRow?.PackingReviewKey ?? '';
          const canAccept = stage === 'placed' || stage === 'pending';
          const canPack = stage === 'accepted' || stage === 'packing';
          const canReady = stage === 'packing';
          const canReject = stage === 'placed' || stage === 'pending' || stage === 'accepted';
          return (
            <>
              <Card>
                <View style={workspaceStyles.between}>
                  <Subheading>{order.Number}</Subheading>
                  <StatusBadge status={stage} />
                </View>
                {sellerRow?.DeliveryMethod ? <DetailRow label="Method" value={statusLabel(sellerRow.DeliveryMethod)} /> : null}
                {sellerRow?.QuotedShippingCents ? <DetailRow label="Shipping" value={money(sellerRow.QuotedShippingCents)} /> : null}
                {sellerRow?.ReadyToShipBy ? <DetailRow label="Ship deadline" value={sellerRow.ReadyToShipBy} /> : null}
                {order.Lines?.map((line) => (
                  <DetailRow key={line.ID} label={line.Name} value={`Qty ${line.Quantity}`} />
                ))}
              </Card>

              <Card accent>
                <Subheading>Guided fulfillment actions</Subheading>
                <View style={workspaceStyles.row}>
                  {canAccept ? (
                    <Action
                      label="Accept order"
                      compact
                      disabled={busy}
                      onPress={() => void runAction('accept', { SellerID: sellerId, Revision: revision })}
                    />
                  ) : null}
                  {canPack ? (
                    <>
                      <Action
                        label="Quick pack"
                        secondary
                        compact
                        disabled={busy}
                        onPress={() => void runAction('quick_pack', { SellerID: sellerId, Revision: revision })}
                      />
                      {reviewKey ? (
                        <Action
                          label="Confirm carton plan"
                          secondary
                          compact
                          disabled={busy}
                          onPress={() =>
                            void runAction('confirm_packing_plan', {
                              SellerID: sellerId,
                              Revision: revision,
                              PackingReviewKey: reviewKey,
                            })
                          }
                        />
                      ) : null}
                    </>
                  ) : null}
                  {canReady ? (
                    <Action label="Mark ready to ship" compact disabled={busy} onPress={() => setQcOpen(true)} />
                  ) : null}
                  {canReject ? (
                    <Action label="Reject order" danger compact disabled={busy} onPress={() => setRejectOpen(true)} />
                  ) : null}
                </View>
                {!canAccept && !canPack && !canReady && !canReject ? (
                  <Copy>All preparation stages complete ({statusLabel(stage)}).</Copy>
                ) : null}
              </Card>

              {order.Sellers?.flatMap((seller) =>
                (seller.PackingPlan ?? []).map((parcel, index) => (
                  <Card key={seller.SellerID + '-' + index}>
                    <BoxMeasurements plan={parcel.plan} />
                    {parcel.pickup_location ? <DetailRow label="Pickup" value={parcel.pickup_location} /> : null}
                    {Object.entries(parcel.plan.items ?? {}).map(([variant, quantity]) => (
                      <Copy key={variant}>
                        {quantity} ×{' '}
                        {order.Lines?.find((line) => String(line.VariantID) === variant)?.Name ??
                          'Variant ' + variant}
                      </Copy>
                    ))}
                  </Card>
                )),
              )}

              {order.Packages?.length ? (
                <Card>
                  <Subheading>Packages & labels ({order.Packages.length})</Subheading>
                  {order.Packages.map((pkg) => (
                    <View key={pkg.ID} style={{ gap: 6, paddingTop: 8, borderTopWidth: 0.5, borderTopColor: colors.border }}>
                      <View style={workspaceStyles.between}>
                        <Text style={workspaceStyles.emphasis}>Package #{pkg.ID}</Text>
                        <StatusBadge status={pkg.Status} />
                      </View>
                      {pkg.AWB ? <DetailRow label="Carrier" value={`${pkg.Courier || 'Courier'} · ${pkg.AWB}`} /> : null}
                      <View style={workspaceStyles.row}>
                        <Action label="Packing slip PDF" secondary compact disabled={busy} onPress={() => void downloadSlip(pkg.ID)} />
                        <Action label="Packing video" secondary compact disabled={busy} onPress={() => void uploadVideo(pkg.ID)} />
                        {pkg.DeliveryMethod === 'manual' && pkg.Status === 'created' && (stage === 'ready_to_ship' || stage === 'shipped') ? (
                          <Action
                            label="Manual dispatch"
                            compact
                            disabled={busy}
                            onPress={() => {
                              setCarrier('');
                              setTracking('');
                              setDispatchPkgId(pkg.ID);
                            }}
                          />
                        ) : null}
                      </View>
                    </View>
                  ))}
                </Card>
              ) : null}

              <ConfirmActionModal
                visible={qcOpen}
                title="Confirm QC & Ready to Ship"
                message="Enter brief quality-check notes (at least 10 characters) before booking pickup."
                confirmLabel="Mark ready"
                requireReason
                reasonLabel="QC evidence notes"
                minReasonLength={10}
                busy={busy}
                onCancel={() => setQcOpen(false)}
                onConfirm={(qc) => {
                  setQcOpen(false);
                  void runAction('ready', { SellerID: sellerId, Revision: revision, QCEvidence: qc });
                }}
              />
              <ConfirmActionModal
                visible={rejectOpen}
                title="Reject seller order?"
                message="Provide a valid operational reason for rejecting this order."
                confirmLabel="Reject order"
                danger
                requireReason
                minReasonLength={6}
                busy={busy}
                onCancel={() => setRejectOpen(false)}
                onConfirm={(reason) => {
                  setRejectOpen(false);
                  void runAction('reject_order', { SellerID: sellerId, Revision: revision, Reason: reason });
                }}
              />
              <ConfirmActionModal
                visible={dispatchPkgId !== null}
                title={`Manual dispatch · Package #${dispatchPkgId ?? ''}`}
                message="Enter the courier name, tracking number, and dispatch note (min 10 chars)."
                confirmLabel="Save dispatch"
                requireReason
                minReasonLength={10}
                busy={busy}
                extraContent={
                  <>
                    <Field label="Courier / carrier" value={carrier} onChangeText={setCarrier} placeholder="e.g. India Post / DTDC" />
                    <Field label="Tracking / AWB" value={tracking} onChangeText={setTracking} autoCapitalize="characters" />
                  </>
                }
                onCancel={() => setDispatchPkgId(null)}
                onConfirm={(reason) => {
                  if (!dispatchPkgId) return;
                  const pid = dispatchPkgId;
                  setDispatchPkgId(null);
                  void runAction('manual_dispatch', {
                    SellerID: sellerId,
                    PackageID: pid,
                    Carrier: carrier.trim(),
                    Tracking: tracking.trim(),
                    Reason: reason,
                  });
                }}
              />
            </>
          );
        }}
      </ReadResult>
    </>
  );
}

export function PackagingAssistant() {
  const { request } = useAccount();
  const [before, setBefore] = useState(0);
  const [search, setSearch] = useState('');
  const [first, setFirst] = useState<ProductOption>();
  const [second, setSecond] = useState<ProductOption>();
  const query = useWorkspaceQuery<PackagingSetup>('/seller/packaging' + (before > 0 ? '?before=' + before : ''));
  const fit = useMutation({
    mutationFn: (body: { first_variant_id: number; second_variant_id: number }) =>
      request<FitResultData>('/seller/packaging/fit', { method: 'POST', body }),
    gcTime: 0,
  });

  const q = search.trim().toLowerCase();

  return (
    <>
      <Copy>
        Choose two products (or the same product twice) to check saved carton fit and pickup location compatibility.
      </Copy>
      <Card>
        <DetailRow label="Item 1" value={first ? `${first.Product} · ${first.SKU}` : 'Tap below to choose'} />
        <DetailRow label="Item 2" value={second ? `${second.Product} · ${second.SKU}` : 'Tap below to choose'} />
        <View style={workspaceStyles.row}>
          <Action
            label="Check box fit"
            disabled={!first || !second || fit.isPending}
            onPress={() => {
              if (first && second) fit.mutate({ first_variant_id: first.ID, second_variant_id: second.ID });
            }}
          />
          <Action
            label="Clear"
            secondary
            disabled={!first || fit.isPending}
            onPress={() => {
              setFirst(undefined);
              setSecond(undefined);
              fit.reset();
            }}
          />
        </View>
        <Alert>{fit.error?.message}</Alert>
        {fit.data ? <FitResult fit={fit.data} /> : null}
      </Card>
      <SearchField value={search} onChangeText={setSearch} placeholder="Filter variants by product or SKU" accessibilityLabel="Filter packaging options" />
      <ReadResult query={query}>
        {(data) => {
          const options = (data.Options ?? []).filter(
            (o) => !q || o.Product.toLowerCase().includes(q) || o.SKU.toLowerCase().includes(q),
          );
          return (
            <>
              {!options.length ? <Copy>No product options match.</Copy> : null}
              {options.map((option) => (
                <Action
                  key={option.ID}
                  label={`${option.Product} · ${option.SKU}`}
                  secondary
                  disabled={!!second || fit.isPending}
                  onPress={() => {
                    if (first) setSecond(option);
                    else setFirst(option);
                  }}
                />
              ))}
              <View style={workspaceStyles.row}>
                {before > 0 ? <Action label="First products" onPress={() => setBefore(0)} secondary /> : null}
                {data.Next > 0 ? <Action label="More products" onPress={() => setBefore(data.Next)} secondary /> : null}
              </View>
            </>
          );
        }}
      </ReadResult>
    </>
  );
}

function FitResult({ fit }: { fit: FitResultData }) {
  if (fit.MissingWrap) return <Copy>Add wrapped item measurements before checking again.</Copy>;
  if (fit.SeparateOrigins) return <Copy>These products need separate shipments because they have different pickup locations.</Copy>;
  if (!fit.Box.carton_id) return <Copy>No saved carton at this pickup location fits both items.</Copy>;
  return (
    <>
      <BoxMeasurements plan={fit.Box} />
      {fit.Pickup ? <DetailRow label="Pickup" value={fit.Pickup} /> : null}
    </>
  );
}

export function SellerCatalogScreen() {
  const { productId } = useLocalSearchParams<{ productId?: string }>();
  const [statusFilter, setStatusFilter] = useState<'all' | 'active' | 'pending_review' | 'draft' | 'rejected' | 'archived'>('all');
  const [search, setSearch] = useState('');
  const query = useWorkspaceQuery<SellerProductDraft[]>('/seller/products');

  if (productId) return <SellerProductEditor productId={productId} />;

  const q = search.trim().toLowerCase();
  const products = query.data ?? [];

  return (
    <>
      <SectionHeader
        title="My listings"
        right={
          <Action
            compact
            label="New listing"
            onPress={() =>
              router.push({ pathname: '/workspace/[section]', params: { section: 'sellerCatalog', productId: 'new' } })
            }
          />
        }
      />
      <ChipBar
        value={statusFilter}
        onChange={setStatusFilter}
        options={[
          { label: 'All', value: 'all', count: products.length },
          { label: 'Active', value: 'active', count: products.filter((p) => p.status === 'active').length },
          { label: 'Pending', value: 'pending_review', count: products.filter((p) => p.status === 'pending_review').length },
          { label: 'Draft', value: 'draft', count: products.filter((p) => p.status === 'draft').length },
          { label: 'Archived', value: 'archived', count: products.filter((p) => p.status === 'archived').length },
        ]}
      />
      <SearchField value={search} onChangeText={setSearch} placeholder="Filter listings by title, SKU, or category" accessibilityLabel="Search seller listings" />
      <ReadResult query={query} empty="No listings yet. Create your first product draft above.">
        {(items) => {
          const filtered = items.filter((p) => {
            if (statusFilter !== 'all' && p.status !== statusFilter) return false;
            if (!q) return true;
            return (
              p.name.toLowerCase().includes(q) ||
              p.sku.toLowerCase().includes(q) ||
              (p.category_name || p.category_slug).toLowerCase().includes(q)
            );
          });
          if (!filtered.length) {
            return (
              <Card>
                <Copy>No listings match this filter.</Copy>
              </Card>
            );
          }
          return filtered.map((p) => (
            <Card key={p.id}>
              <View style={workspaceStyles.between}>
                <Text style={[workspaceStyles.emphasis, { flex: 1 }]}>{p.name}</Text>
                <StatusBadge status={p.status} />
              </View>
              <DetailRow label="Price" value={money(p.price_cents)} />
              <DetailRow label="Stock & category" value={`${p.stock} avail · ${p.category_name || p.category_slug}`} />
              <Action
                label="Edit listing, variants & media"
                secondary
                compact
                onPress={() =>
                  router.push({
                    pathname: '/workspace/[section]',
                    params: { section: 'sellerCatalog', productId: String(p.id) },
                  })
                }
              />
            </Card>
          ));
        }}
      </ReadResult>
    </>
  );
}

type SellerVariantRow = {
  ID: number;
  Name: string;
  SKU: string;
  PriceCents: number;
  CompareAtCents?: number;
  Available?: number;
};

function SellerProductEditor({ productId }: { productId: string }) {
  const { account, request } = useAccount();
  const isNew = productId === 'new';
  const detailQuery = useWorkspaceQuery<{
    product: SellerProductDraft & { preparation_days?: number };
    variants?: SellerVariantRow[] | null;
    media: { id: number; url: string; is_primary: boolean; status: string }[];
  }>(`/seller/products/${encodeURIComponent(productId)}`, !isNew);

  const [name, setName] = useState<string | null>(null);
  const [categorySlug, setCategorySlug] = useState<string | null>(null);
  const [priceRupees, setPriceRupees] = useState<string | null>(null);
  const [compareRupees, setCompareRupees] = useState<string | null>(null);
  const [sku, setSku] = useState<string | null>(null);
  const [stock, setStock] = useState('1');
  const [prepDays, setPrepDays] = useState<string | null>(null);
  const [description, setDescription] = useState<string | null>(null);
  const [returnable, setReturnable] = useState<boolean | null>(null);
  const [returnDays, setReturnDays] = useState<string | null>(null);
  const [categories, setCategories] = useState<PublicCategory[]>([]);

  const [variantModal, setVariantModal] = useState<{ mode: 'create' | 'edit'; v?: SellerVariantRow } | null>(null);
  const [vName, setVName] = useState('');
  const [vSku, setVSku] = useState('');
  const [vPrice, setVPrice] = useState('');
  const [vStock, setVStock] = useState('1');

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  useEffect(() => {
    const controller = new AbortController();
    void getPublicCategories(controller.signal)
      .then((cats) => {
        if (cats.length) setCategories(cats);
      })
      .catch(() => {});
    return () => controller.abort();
  }, []);

  const existing = detailQuery.data?.product;
  const effName = name ?? existing?.name ?? '';
  const effCategory = categorySlug ?? existing?.category_slug ?? 'crafts';
  const effPrice = priceRupees ?? (existing ? String(Math.round(existing.price_cents / 100)) : '');
  const effCompare = compareRupees ?? (existing?.compare_at_cents ? String(Math.round(existing.compare_at_cents / 100)) : '');
  const effSku = sku ?? existing?.sku ?? '';
  const effPrepDays = prepDays ?? String(existing?.preparation_days ?? 2);
  const effDesc = description ?? existing?.description ?? '';
  const effReturnable = returnable ?? existing?.returnable ?? true;
  const effReturnDays = returnDays ?? String(existing?.return_window_days ?? 7);

  const saveDraft = async (): Promise<number | null> => {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      const priceCents = Math.max(100, Math.round((Number(effPrice || '0')) * 100));
      const compareCents = Number(effCompare) > 0 ? Math.round(Number(effCompare) * 100) : null;
      const body = {
        Name: effName.trim(),
        CategorySlug: effCategory,
        CategoryName: categories.find((c) => c.slug === effCategory)?.name || 'Crafts',
        Description: effDesc.trim(),
        PriceCents: priceCents,
        CompareAtCents: compareCents,
        SKU: effSku.trim(),
        InitialStock: Math.max(0, Number.parseInt(stock || '0', 10) || 0),
        PreparationDays: Math.max(0, Number.parseInt(effPrepDays || '2', 10) || 0),
        Returnable: effReturnable,
        ReturnWindowDays: effReturnable ? Math.max(1, Number.parseInt(effReturnDays || '7', 10) || 7) : 0,
        DeliveryLabel: 'Delivery to serviceable PIN codes in India',
      };
      if (isNew) {
        const created = await request<SellerProductDraft>('/seller/products', { method: 'POST', body });
        hapticSuccess();
        router.replace({
          pathname: '/workspace/[section]',
          params: { section: 'sellerCatalog', productId: String(created.id) },
        });
        return created.id;
      } else {
        await request(`/seller/products/${encodeURIComponent(productId)}`, { method: 'PATCH', body });
        hapticSuccess();
        setNotice('Listing draft saved.');
        await detailQuery.refetch();
        return Number(productId);
      }
    } catch (e) {
      hapticError();
      setError((e as Error).message);
      return null;
    } finally {
      setBusy(false);
    }
  };

  const uploadMedia = async () => {
    const id = isNew ? await saveDraft() : Number(productId);
    if (!id || !account) return;
    const perm = await ImagePicker.requestMediaLibraryPermissionsAsync();
    if (!perm.granted) return;
    const picked = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ['images'], quality: 0.85 });
    if (picked.canceled || !picked.assets[0]) return;
    const asset = picked.assets[0];
    setBusy(true);
    setError('');
    try {
      const contentType = asset.mimeType === 'image/png' ? 'image/png' : 'image/jpeg';
      const fileResp = await fetch(asset.uri);
      const blob = await fileResp.blob();
      const uploadMeta = await request<{ id: number; ID?: number }>('/seller/products/media-url', {
        basePath: '/api/v1',
        method: 'POST',
        body: { product_id: id, content_type: contentType, byte_size: blob.size },
      });
      const mediaId = uploadMeta.id || uploadMeta.ID;
      if (!mediaId) throw new Error('Could not start media upload.');

      const putRes = await fetch(`${catalogOrigin()}/api/v1/seller/products/media-upload/${mediaId}`, {
        method: 'PUT',
        headers: {
          Authorization: `Bearer ${account.token}`,
          'Content-Type': contentType,
        },
        body: blob,
      });
      if (!putRes.ok) throw new Error('Image upload failed.');

      await request('/seller/products/media-finalize', {
        basePath: '/api/v1',
        method: 'POST',
        body: { media_id: mediaId },
      });
      hapticSuccess();
      setNotice('Product photo uploaded.');
      await detailQuery.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const moveMediaFirst = async (mediaId: number) => {
    const list = detailQuery.data?.media ?? [];
    const ordered = [mediaId, ...list.filter((m) => m.id !== mediaId).map((m) => m.id)];
    setBusy(true);
    setError('');
    try {
      await request('/seller/products/media-reorder', {
        basePath: '/api/v1',
        method: 'POST',
        body: { product_id: Number(productId), media_ids: ordered },
      });
      hapticSuccess();
      await detailQuery.refetch();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const runLifecycle = async (action: 'submit' | 'archive' | 'restore') => {
    if (isNew) return;
    setBusy(true);
    setError('');
    try {
      await request(`/seller/products/${encodeURIComponent(productId)}/${action}`, {
        method: 'POST',
        body: { reason: `Seller ${action} via mobile studio` },
      });
      hapticSuccess();
      setNotice(`Listing ${action} succeeded.`);
      await detailQuery.refetch();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const saveVariant = async () => {
    if (!variantModal) return;
    const cents = Math.round((Number(vPrice) || 0) * 100);
    if (!vName.trim() || !vSku.trim() || cents <= 0) {
      setError('Variant name, SKU, and positive price are required.');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const body = {
        Name: vName.trim(),
        SKU: vSku.trim(),
        PriceCents: cents,
        InitialStock: Math.max(0, Number.parseInt(vStock || '0', 10) || 0),
      };
      if (variantModal.mode === 'create') {
        await request(`/seller/products/${encodeURIComponent(productId)}/variants`, { method: 'POST', body });
      } else if (variantModal.v) {
        await request(`/seller/products/${encodeURIComponent(productId)}/variants/${variantModal.v.ID}`, {
          method: 'PATCH',
          body,
        });
      }
      hapticSuccess();
      setVariantModal(null);
      setNotice('Variant saved.');
      await detailQuery.refetch();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const archiveVariant = async (vid: number) => {
    setBusy(true);
    setError('');
    try {
      await request(`/seller/products/${encodeURIComponent(productId)}/variants/${vid}`, { method: 'DELETE' });
      hapticSuccess();
      await detailQuery.refetch();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Alert>{error}</Alert>
      <Alert tone="success">{notice}</Alert>
      {existing ? (
        <View style={workspaceStyles.between}>
          <StatusBadge status={existing.status} />
          <Text style={workspaceStyles.muted}>SKU {existing.sku}</Text>
        </View>
      ) : null}

      <Card>
        <Subheading>{isNew ? 'Create listing' : 'Edit listing'}</Subheading>
        <Field label="Product title" value={effName} onChangeText={setName} />
        {categories.length > 0 ? (
          <ChipBar
            value={effCategory}
            onChange={setCategorySlug}
            options={categories.map((c) => ({ label: c.name, value: c.slug }))}
          />
        ) : (
          <Field label="Category slug" value={effCategory} onChangeText={setCategorySlug} />
        )}
        <Field label="Price (₹)" value={effPrice} onChangeText={setPriceRupees} keyboardType="numeric" />
        <Field label="Compare-at MRP (₹ optional)" value={effCompare} onChangeText={setCompareRupees} keyboardType="numeric" />
        <Field label="SKU (optional)" value={effSku} onChangeText={setSku} autoCapitalize="characters" />
        {isNew ? <Field label="Initial stock" value={stock} onChangeText={setStock} keyboardType="number-pad" /> : null}
        <Field label="Dispatch prep days" value={effPrepDays} onChangeText={setPrepDays} keyboardType="number-pad" />
        <Field label="Craft story & description" value={effDesc} onChangeText={setDescription} multiline />
        <View style={workspaceStyles.between}>
          <Text style={workspaceStyles.emphasis}>Returnable craft item</Text>
          <Switch value={effReturnable} onValueChange={setReturnable} trackColor={{ true: colors.forest }} />
        </View>
        {effReturnable ? (
          <Field label="Return window (days)" value={effReturnDays} onChangeText={setReturnDays} keyboardType="number-pad" />
        ) : null}
        <Action label={busy ? 'Saving…' : 'Save draft'} disabled={busy || !effName.trim()} onPress={() => void saveDraft()} />
      </Card>

      {!isNew ? (
        <>
          <Card>
            <SectionHeader
              title={`Variants (${detailQuery.data?.variants?.length ?? 0})`}
              right={
                <Action
                  compact
                  secondary
                  label="Add variant"
                  onPress={() => {
                    setVName('');
                    setVSku('');
                    setVPrice(effPrice);
                    setVStock('5');
                    setVariantModal({ mode: 'create' });
                  }}
                />
              }
            />
            {detailQuery.data?.variants?.length ? (
              detailQuery.data.variants.map((v) => (
                <View key={v.ID} style={{ gap: 6, paddingTop: 8, borderTopWidth: 0.5, borderTopColor: colors.border }}>
                  <DetailRow label={`${v.Name} (${v.SKU})`} value={`${money(v.PriceCents)} · ${v.Available ?? 0} avail`} />
                  <View style={workspaceStyles.row}>
                    <Action
                      compact
                      secondary
                      label="Edit"
                      onPress={() => {
                        setVName(v.Name);
                        setVSku(v.SKU);
                        setVPrice(String(Math.round(v.PriceCents / 100)));
                        setVStock(String(v.Available ?? 0));
                        setVariantModal({ mode: 'edit', v });
                      }}
                    />
                    <Action compact danger label="Archive" disabled={busy} onPress={() => void archiveVariant(v.ID)} />
                  </View>
                </View>
              ))
            ) : (
              <Copy>Single default SKU active.</Copy>
            )}
          </Card>

          <Card>
            <Subheading>Product photos & publishing</Subheading>
            {detailQuery.data?.media?.map((m, idx) => (
              <View key={m.id} style={{ gap: 6 }}>
                {productImageURL(m.url) ? <ProductMedia path={m.url} /> : null}
                <View style={workspaceStyles.between}>
                  <StatusBadge status={m.is_primary ? 'primary' : m.status} />
                  <View style={workspaceStyles.row}>
                    {idx > 0 ? (
                      <Action compact secondary label="Move first" disabled={busy} onPress={() => void moveMediaFirst(m.id)} />
                    ) : null}
                    {!m.is_primary ? (
                      <Action
                        label="Set primary"
                        secondary
                        compact
                        onPress={() => {
                          void request('/seller/products/media-primary', {
                            basePath: '/api/v1',
                            method: 'POST',
                            body: { product_id: Number(productId), media_id: m.id },
                          }).then(() => detailQuery.refetch());
                        }}
                      />
                    ) : null}
                  </View>
                </View>
              </View>
            ))}
            <View style={workspaceStyles.row}>
              <Action label="Upload photo" secondary disabled={busy} onPress={() => void uploadMedia()} />
              {existing?.status !== 'pending_review' && existing?.status !== 'archived' ? (
                <Action label="Submit for review" disabled={busy} onPress={() => void runLifecycle('submit')} />
              ) : null}
              {existing?.status !== 'archived' ? (
                <Action label="Archive" danger compact disabled={busy} onPress={() => void runLifecycle('archive')} />
              ) : (
                <Action label="Restore" compact disabled={busy} onPress={() => void runLifecycle('restore')} />
              )}
            </View>
          </Card>
        </>
      ) : null}

      <SheetModal
        visible={variantModal !== null}
        title={variantModal?.mode === 'create' ? 'Add product variant' : 'Edit variant'}
        onClose={() => setVariantModal(null)}
      >
        <Field label="Variant name" value={vName} onChangeText={setVName} placeholder="e.g. Natural Indigo 2m" />
        <Field label="SKU" value={vSku} onChangeText={setVSku} autoCapitalize="characters" />
        <Field label="Price (₹)" value={vPrice} onChangeText={setVPrice} keyboardType="numeric" />
        <Field label="Stock" value={vStock} onChangeText={setVStock} keyboardType="number-pad" />
        <Action label={busy ? 'Saving…' : 'Save variant'} disabled={busy} onPress={() => void saveVariant()} />
      </SheetModal>
    </>
  );
}

export function SellerInventoryScreen() {
  const { request } = useAccount();
  const query = useWorkspaceQuery<SellerInventoryRow[]>('/seller/inventory');
  const [filter, setFilter] = useState<'all' | 'low' | 'out'>('all');
  const [search, setSearch] = useState('');
  const [adjustItem, setAdjustItem] = useState<SellerInventoryRow | null>(null);
  const [delta, setDelta] = useState('1');
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const applyAdjust = async () => {
    if (!adjustItem) return;
    const num = Number.parseInt(delta, 10);
    if (!Number.isInteger(num) || num === 0 || reason.trim().length < 3) {
      setError('Enter a non-zero integer quantity delta and a brief reason.');
      return;
    }
    setBusy(true);
    setError('');
    try {
      await request('/seller/inventory/adjust', {
        method: 'POST',
        body: { VariantID: adjustItem.VariantID, Delta: num, Reason: reason.trim() },
      });
      hapticSuccess();
      setNotice(`Adjusted ${adjustItem.SKU} by ${num > 0 ? `+${num}` : num}.`);
      setAdjustItem(null);
      setDelta('1');
      setReason('');
      await query.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const q = search.trim().toLowerCase();
  const rows = query.data ?? [];

  return (
    <>
      <ChipBar
        value={filter}
        onChange={setFilter}
        options={[
          { label: 'All SKUs', value: 'all', count: rows.length },
          {
            label: 'Low stock',
            value: 'low',
            count: rows.filter((r) => r.AvailableQuantity > 0 && r.AvailableQuantity <= 5).length,
          },
          { label: 'Out', value: 'out', count: rows.filter((r) => r.AvailableQuantity <= 0).length },
        ]}
      />
      <SearchField value={search} onChangeText={setSearch} placeholder="Filter by product or SKU" accessibilityLabel="Search seller inventory" />
      <Alert>{error}</Alert>
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={query} empty="No inventory records yet.">
        {(items) => {
          const filtered = items.filter((item) => {
            if (filter === 'low' && (item.AvailableQuantity <= 0 || item.AvailableQuantity > 5)) return false;
            if (filter === 'out' && item.AvailableQuantity > 0) return false;
            if (!q) return true;
            return item.ProductName.toLowerCase().includes(q) || item.SKU.toLowerCase().includes(q);
          });
          if (!filtered.length) {
            return (
              <Card>
                <Copy>No inventory SKUs match this filter.</Copy>
              </Card>
            );
          }
          return filtered.map((item) => (
            <Card key={item.VariantID}>
              <View style={workspaceStyles.between}>
                <Text style={[workspaceStyles.emphasis, { flex: 1 }]}>{item.ProductName}</Text>
                <StatusBadge
                  status={item.AvailableQuantity <= 0 ? 'out_of_stock' : item.Status}
                  tone={item.AvailableQuantity <= 5 ? 'clay' : undefined}
                />
              </View>
              <DetailRow label="SKU" value={item.SKU} />
              <DetailRow label="Stock" value={`${item.AvailableQuantity} available · ${item.ReservedQuantity} reserved`} />
              <Action
                label="Adjust stock"
                secondary
                compact
                onPress={() => {
                  setAdjustItem(item);
                  setDelta('1');
                  setReason('');
                  setError('');
                }}
              />
            </Card>
          ));
        }}
      </ReadResult>

      <SheetModal
        visible={adjustItem !== null}
        title={`Adjust stock · ${adjustItem?.SKU ?? ''}`}
        subtitle={adjustItem ? `${adjustItem.ProductName} (current: ${adjustItem.AvailableQuantity})` : undefined}
        onClose={() => setAdjustItem(null)}
      >
        <View style={workspaceStyles.row}>
          {['-5', '-1', '+1', '+5', '+10'].map((p) => (
            <Action key={p} compact secondary label={p} onPress={() => setDelta(p)} />
          ))}
        </View>
        <Field label="Quantity delta (+ or -)" value={delta} onChangeText={setDelta} keyboardType="numbers-and-punctuation" />
        <Field label="Audit reason" value={reason} onChangeText={setReason} placeholder="e.g. Fresh studio batch" />
        <Action label={busy ? 'Saving…' : 'Apply adjustment'} disabled={busy} onPress={() => void applyAdjust()} />
      </SheetModal>
    </>
  );
}

export function SellerConfirmationsScreen() {
  const { request } = useAccount();
  const [filter, setFilter] = useState<'all' | 'open' | 'answered' | 'closed'>('all');
  const query = useWorkspaceQuery<{ ID: number; CaseNumber: string; Question: string; Answer?: string; Status: string }[]>(
    '/seller/confirmations',
  );
  const [replyId, setReplyId] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  return (
    <>
      <ChipBar
        value={filter}
        onChange={setFilter}
        options={[
          { label: 'All', value: 'all' },
          { label: 'Open', value: 'open' },
          { label: 'Answered', value: 'answered' },
          { label: 'Closed', value: 'closed' },
        ]}
      />
      <Alert>{error}</Alert>
      <ReadResult query={query} empty="No company confirmation requests right now.">
        {(rows) => {
          const filtered = filter === 'all' ? rows : rows.filter((r) => r.Status === filter);
          if (!filtered.length) {
            return (
              <Card>
                <Copy>No confirmation requests match this filter.</Copy>
              </Card>
            );
          }
          return filtered.map((r) => (
            <Card key={r.ID}>
              <View style={workspaceStyles.between}>
                <Text style={workspaceStyles.emphasis}>{r.CaseNumber}</Text>
                <StatusBadge status={r.Status} />
              </View>
              <Copy>{r.Question}</Copy>
              {r.Answer ? <DetailRow label="Your reply" value={r.Answer} /> : null}
              {r.Status === 'open' ? <Action label="Reply" compact onPress={() => setReplyId(r.ID)} /> : null}
            </Card>
          ));
        }}
      </ReadResult>
      <ConfirmActionModal
        visible={replyId !== null}
        title="Reply to confirmation request"
        message="Send your pickup/fulfillment confirmation to WeevCrafts support."
        confirmLabel="Send reply"
        requireReason
        reasonLabel="Message"
        minReasonLength={4}
        busy={busy}
        onCancel={() => setReplyId(null)}
        onConfirm={(msg) => {
          if (!replyId) return;
          setBusy(true);
          void request(`/seller/confirmations/${replyId}/reply`, {
            method: 'POST',
            body: { message: msg, request_key: makeIdempotencyKey('sconf') },
          })
            .then(() => {
              hapticSuccess();
              setReplyId(null);
              return query.refetch();
            })
            .catch((e: Error) => setError(e.message))
            .finally(() => setBusy(false));
        }}
      />
    </>
  );
}

export function SellerSupportScreen() {
  const { account, request } = useAccount();
  const query = useWorkspaceQuery<SupportTicket[]>('/seller/support');
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const detailQuery = useWorkspaceQuery<{
    ticket: SupportTicket;
    messages: SupportMessage[];
    attachments?: SupportAttachment[];
  }>(`/seller/support/${selectedId}`, selectedId !== null);

  const [creating, setCreating] = useState(false);
  const [orderNumber, setOrderNumber] = useState('');
  const [subject, setSubject] = useState('');
  const [message, setMessage] = useState('');
  const [reply, setReply] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const uploadAttachment = async (source: 'image' | 'pdf') => {
    if (selectedId === null) return;
    setError('');
    try {
      let uri = '';
      let name = '';
      let mime = '';
      if (source === 'image') {
        const res = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ['images'], quality: 0.85 });
        if (res.canceled || !res.assets[0]) return;
        uri = res.assets[0].uri;
        name = res.assets[0].fileName || 'attachment.jpg';
        mime = res.assets[0].mimeType || 'image/jpeg';
      } else {
        const res = await DocumentPicker.getDocumentAsync({ type: 'application/pdf', copyToCacheDirectory: true });
        if (res.canceled || !res.assets[0]) return;
        uri = res.assets[0].uri;
        name = res.assets[0].name || 'attachment.pdf';
        mime = res.assets[0].mimeType || 'application/pdf';
      }
      setBusy(true);
      const form = new FormData();
      form.append('files', { uri, name, type: mime } as unknown as Blob);
      await request(`/seller/support/${selectedId}/attachments`, { method: 'POST', body: form });
      hapticSuccess();
      setNotice(`Uploaded ${name}.`);
      await detailQuery.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const openAttachment = async (att: SupportAttachment) => {
    const id = att.id ?? att.ID;
    const filename = att.file_name ?? att.FileName ?? 'attachment';
    if (!id) return;
    try {
      const dir = new Directory(Paths.cache, 'seller-support');
      if (!dir.exists) dir.create({ intermediates: true });
      const target = new File(dir, `att-${id}-${filename.replace(/[^a-zA-Z0-9._-]/g, '_')}`);
      const headers: Record<string, string> = {};
      if (account?.token) headers.Authorization = `Bearer ${account.token}`;
      await File.downloadFileAsync(`${catalogOrigin()}/api/v1/mobile/seller/support/attachments/${id}`, target, {
        headers,
        idempotent: true,
      });
      await Sharing.shareAsync(target.uri);
    } catch (e) {
      setError((e as Error).message);
    }
  };

  if (selectedId !== null) {
    return (
      <>
        <Action label="Back to seller cases" secondary onPress={() => setSelectedId(null)} />
        <Alert>{error}</Alert>
        <Alert tone="success">{notice}</Alert>
        <ReadResult query={detailQuery}>
          {({ ticket, messages, attachments }) => (
            <>
              <Card>
                <View style={workspaceStyles.between}>
                  <Subheading>{ticket.subject}</Subheading>
                  <StatusBadge status={ticket.status} />
                </View>
                {ticket.order_number ? <DetailRow label="Order" value={ticket.order_number} /> : null}
              </Card>
              <Card>
                <View style={workspaceStyles.between}>
                  <Subheading>Attachments ({attachments?.length ?? 0})</Subheading>
                  <View style={workspaceStyles.row}>
                    <Action compact secondary label="Photo" disabled={busy} onPress={() => void uploadAttachment('image')} />
                    <Action compact secondary label="PDF" disabled={busy} onPress={() => void uploadAttachment('pdf')} />
                  </View>
                </View>
                {attachments?.map((a, idx) => {
                  const id = a.id ?? a.ID ?? idx;
                  const name = a.file_name ?? a.FileName ?? `Attachment ${idx + 1}`;
                  return (
                    <View key={id} style={workspaceStyles.between}>
                      <Text style={[workspaceStyles.muted, { flex: 1 }]} numberOfLines={1}>
                        {name}
                      </Text>
                      <Action compact secondary label="Open" onPress={() => void openAttachment(a)} />
                    </View>
                  );
                })}
              </Card>
              {messages.map((m) => (
                <Card key={m.id}>
                  <View style={workspaceStyles.between}>
                    <Text style={workspaceStyles.emphasis}>{m.author}</Text>
                    <Text style={workspaceStyles.muted}>{statusLabel(m.author_role)}</Text>
                  </View>
                  <Copy>{m.body}</Copy>
                </Card>
              ))}
              <Card>
                <Field label="Reply" value={reply} onChangeText={setReply} multiline />
                <Action
                  label={busy ? 'Sending…' : 'Send reply'}
                  disabled={busy || !reply.trim()}
                  onPress={() => {
                    setBusy(true);
                    void request(`/seller/support/${selectedId}/reply`, {
                      method: 'POST',
                      body: { message: reply.trim() },
                    })
                      .then(() => {
                        setReply('');
                        return detailQuery.refetch();
                      })
                      .catch((e: Error) => setError(e.message))
                      .finally(() => setBusy(false));
                  }}
                />
              </Card>
            </>
          )}
        </ReadResult>
      </>
    );
  }

  return (
    <>
      <SectionHeader
        title="Seller support"
        right={<Action compact label="New case" onPress={() => setCreating(true)} />}
      />
      <Alert>{error}</Alert>
      <ReadResult query={query} empty="No seller support cases yet.">
        {(tickets) =>
          tickets.map((t) => (
            <Card key={t.id}>
              <View style={workspaceStyles.between}>
                <Text style={[workspaceStyles.emphasis, { flex: 1 }]}>{t.subject}</Text>
                <StatusBadge status={t.status} />
              </View>
              {t.order_number ? <DetailRow label="Order" value={t.order_number} /> : null}
              <Action label="Open" secondary compact onPress={() => setSelectedId(t.id)} />
            </Card>
          ))
        }
      </ReadResult>

      <SheetModal visible={creating} title="Open seller support case" onClose={() => setCreating(false)}>
        <Field label="Related order number (optional)" value={orderNumber} onChangeText={setOrderNumber} autoCapitalize="characters" />
        <Field label="Subject" value={subject} onChangeText={setSubject} />
        <Field label="Message (min 10 chars)" value={message} onChangeText={setMessage} multiline />
        <Action
          label="Submit case"
          disabled={subject.trim().length < 3 || message.trim().length < 10}
          onPress={() => {
            void request('/seller/support', {
              method: 'POST',
              body: {
                order_number: orderNumber.trim() || undefined,
                subject: subject.trim(),
                message: message.trim(),
              },
            })
              .then(() => {
                hapticSuccess();
                setCreating(false);
                setOrderNumber('');
                setSubject('');
                setMessage('');
                return query.refetch();
              })
              .catch((e: Error) => setError(e.message));
          }}
        />
      </SheetModal>
    </>
  );
}

type SellerClaimRow = {
  ID: number;
  Kind: string;
  Status: string;
  Resolution?: string;
  Reason?: string;
  AmountCents?: number;
  ReturnAWB?: string;
  ReturnCourier?: string;
  InspectionNote?: string;
};

export function SellerReturnsScreen() {
  const [tab, setTab] = useState<'returns' | 'claims'>('returns');
  const query = useWorkspaceQuery<{
    returns: { ID: number; OrderNumber?: string; Status: string; Reason: string; Carrier?: string; Tracking?: string }[];
    claims?: SellerClaimRow[];
  }>('/seller/returns');

  return (
    <>
      <ChipBar
        value={tab}
        onChange={setTab}
        options={[
          { label: 'Returns', value: 'returns', count: query.data?.returns?.length ?? 0 },
          { label: 'Policy claims', value: 'claims', count: query.data?.claims?.length ?? 0 },
        ]}
      />
      <ReadResult query={query}>
        {({ returns, claims }) => {
          if (tab === 'claims') {
            return claims?.length ? (
              claims.map((c) => (
                <Card key={c.ID}>
                  <View style={workspaceStyles.between}>
                    <Text style={workspaceStyles.emphasis}>
                      Claim #{c.ID} · {statusLabel(c.Kind)}
                    </Text>
                    <StatusBadge status={c.Status} />
                  </View>
                  {c.Resolution ? <DetailRow label="Resolution" value={statusLabel(c.Resolution)} /> : null}
                  {c.AmountCents ? <DetailRow label="Amount" value={money(c.AmountCents)} /> : null}
                  {c.ReturnAWB ? <DetailRow label="Return AWB" value={`${c.ReturnCourier || 'Courier'} · ${c.ReturnAWB}`} /> : null}
                  {c.Reason ? <Copy>{c.Reason}</Copy> : null}
                </Card>
              ))
            ) : (
              <Card>
                <Copy>No policy claims on your items.</Copy>
              </Card>
            );
          }
          return returns?.length ? (
            returns.map((r) => (
              <Card key={r.ID}>
                <View style={workspaceStyles.between}>
                  <Text style={workspaceStyles.emphasis}>{r.OrderNumber || `Return #${r.ID}`}</Text>
                  <StatusBadge status={r.Status} />
                </View>
                {r.Tracking ? <DetailRow label="Tracking" value={`${r.Carrier || 'Courier'} · ${r.Tracking}`} /> : null}
                <Copy>{r.Reason}</Copy>
              </Card>
            ))
          ) : (
            <Card>
              <Copy>No seller returns right now.</Copy>
            </Card>
          );
        }}
      </ReadResult>
    </>
  );
}

export function SellerEarningsScreen() {
  const query = useWorkspaceQuery<{
    summary: SellerReportSummary;
    open_net_cents: number;
    settlements: {
      id: number;
      gross_cents: number;
      commission_cents: number;
      net_cents: number;
      status: string;
      bank_reference: string;
      created_at?: string;
    }[];
  }>('/seller/earnings');

  return (
    <ReadResult query={query}>
      {({ summary, open_net_cents, settlements }) => (
        <>
          <StatGrid
            items={[
              { label: 'Gross sales', value: money(summary.GrossSalesCents) },
              { label: 'Open payable', value: money(open_net_cents) },
              { label: 'Delivered orders', value: summary.DeliveredOrders },
              { label: 'Units sold', value: summary.UnitsSold },
            ]}
          />
          <Subheading>Settlement payouts ({settlements.length})</Subheading>
          {settlements.length === 0 ? (
            <Card>
              <Copy>No settlement batches created yet.</Copy>
            </Card>
          ) : (
            settlements.map((s) => (
              <Card key={s.id}>
                <View style={workspaceStyles.between}>
                  <Text style={workspaceStyles.emphasis}>
                    Batch #{s.id} · {money(s.net_cents)}
                  </Text>
                  <StatusBadge status={s.status} />
                </View>
                <DetailRow label="Gross / Commission" value={`${money(s.gross_cents)} / ${money(s.commission_cents)}`} />
                {s.bank_reference ? <DetailRow label="Bank ref" value={s.bank_reference} /> : null}
                {s.created_at ? <DetailRow label="Created" value={s.created_at.slice(0, 10)} /> : null}
              </Card>
            ))
          )}
        </>
      )}
    </ReadResult>
  );
}

export function SellerSetupScreen() {
  const { request } = useAccount();
  const query = useWorkspaceQuery<{
    id: number;
    display_name: string;
    status: string;
    public_location?: string;
    public_story?: string;
    public_technique?: string;
  }>('/seller/profile');
  const [name, setName] = useState<string | null>(null);
  const [location, setLocation] = useState<string | null>(null);
  const [technique, setTechnique] = useState<string | null>(null);
  const [story, setStory] = useState<string | null>(null);
  const [reason, setReason] = useState('');
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');

  const effName = name ?? query.data?.display_name ?? '';
  const effLoc = location ?? query.data?.public_location ?? '';
  const effTech = technique ?? query.data?.public_technique ?? '';
  const effStory = story ?? query.data?.public_story ?? '';

  return (
    <>
      <Alert>{error}</Alert>
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={query}>
        {(p) => (
          <Card>
            <View style={workspaceStyles.between}>
              <Subheading>{p.display_name}</Subheading>
              <StatusBadge status={p.status} />
            </View>
            <Field label="Studio display name" value={effName} onChangeText={setName} />
            <Field label="Craft region / town" value={effLoc} onChangeText={setLocation} placeholder="e.g. Bhuj, Gujarat" />
            <Field label="Traditional technique" value={effTech} onChangeText={setTechnique} placeholder="e.g. Extra-weft Kala cotton weaving" />
            <Field label="Artisan studio story" value={effStory} onChangeText={setStory} multiline />
            <Field label="Reason for update (min 4 chars)" value={reason} onChangeText={setReason} />
            <Action
              label="Save studio profile"
              disabled={reason.trim().length < 4 || !effName.trim()}
              onPress={() => {
                void request('/seller/profile', {
                  method: 'PATCH',
                  body: {
                    display_name: effName.trim(),
                    public_location: effLoc.trim(),
                    public_technique: effTech.trim(),
                    public_story: effStory.trim(),
                    reason: reason.trim(),
                  },
                })
                  .then(() => {
                    hapticSuccess();
                    setNotice('Studio profile updated.');
                    setReason('');
                    return query.refetch();
                  })
                  .catch((e: Error) => setError(e.message));
              }}
            />
          </Card>
        )}
      </ReadResult>
    </>
  );
}
