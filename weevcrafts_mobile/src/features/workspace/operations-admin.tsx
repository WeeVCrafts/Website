import * as DocumentPicker from 'expo-document-picker';
import { Directory, File, Paths } from 'expo-file-system';
import * as ImagePicker from 'expo-image-picker';
import * as Sharing from 'expo-sharing';
import { useState } from 'react';
import { router } from 'expo-router';
import { caseAge, inventoryPreview, indiaDate } from '@/api/queue';
import type { components } from '@/api/schema';
import { Switch, Text, View } from 'react-native';
import { catalogOrigin } from '@/api/catalog';
import type {
  OpsDeliveryException,
  OpsInventoryRow,
  OpsManagedProduct,
  OpsPaymentReview,
  OpsReturnRow,
  OpsReviewRow,
  OpsSellerEntry,
  OpsSettlementRow,
} from '@/api/ops';
import { money } from '@/features/catalog/catalog-grid';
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

type SellerModalState = {
  seller: OpsSellerEntry;
  nextStatus: 'active' | 'suspended' | 'closed';
  label: string;
  danger?: boolean;
} | null;

export function SellersDirectoryScreen() {
  const { request } = useAccount();
  const [filter, setFilter] = useState<'all' | 'pending' | 'active' | 'suspended' | 'closed'>('all');
  const [search, setSearch] = useState('');
  const [modal, setModal] = useState<SellerModalState>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');
  const query = useWorkspaceQuery<OpsSellerEntry[]>('/ops/sellers');

  const applyStatus = async (reason: string) => {
    if (!modal) return;
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request(`/ops/sellers/${modal.seller.ID}/status`, {
        method: 'POST',
        body: { status: modal.nextStatus, reason },
      });
      hapticSuccess();
      setNotice(`${modal.seller.DisplayName} updated to ${statusLabel(modal.nextStatus)}.`);
      setModal(null);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const q = search.trim().toLowerCase();
  const sellers = query.data ?? [];

  return (
    <>
      <ChipBar
        value={filter}
        onChange={setFilter}
        options={[
          { label: 'All', value: 'all', count: sellers.length },
          { label: 'Pending', value: 'pending', count: sellers.filter((s) => s.Status.toLowerCase() === 'pending').length },
          { label: 'Active', value: 'active', count: sellers.filter((s) => s.Status.toLowerCase() === 'active').length },
          { label: 'Suspended', value: 'suspended', count: sellers.filter((s) => s.Status.toLowerCase() === 'suspended').length },
          { label: 'Closed', value: 'closed', count: sellers.filter((s) => s.Status.toLowerCase() === 'closed').length },
        ]}
      />
      <SearchField value={search} onChangeText={setSearch} placeholder="Search studio name or owner email" accessibilityLabel="Search sellers" />
      <Alert>{err}</Alert>
      <Alert tone="success">{notice}</Alert>

      <ReadResult query={query} empty="No sellers found.">
        {(items) => {
          const filtered = items.filter((s) => {
            if (filter !== 'all' && s.Status.toLowerCase() !== filter) return false;
            if (!q) return true;
            return (
              s.DisplayName.toLowerCase().includes(q) ||
              s.OwnerEmail.toLowerCase().includes(q) ||
              s.OwnerName.toLowerCase().includes(q)
            );
          });
          if (!filtered.length) {
            return (
              <Card>
                <Copy>No sellers match this filter.</Copy>
              </Card>
            );
          }
          return filtered.map((s) => {
            const st = s.Status.toLowerCase();
            return (
              <Card key={s.ID}>
                <View style={workspaceStyles.between}>
                  <View style={{ flex: 1, gap: 2 }}>
                    <Text style={workspaceStyles.emphasis}>{s.DisplayName}</Text>
                    <Text style={workspaceStyles.muted}>Seller #{s.ID}</Text>
                  </View>
                  <StatusBadge status={s.Status} />
                </View>
                <DetailRow label="Owner" value={s.OwnerName} />
                <DetailRow label="Email" value={s.OwnerEmail} />
                {s.CreatedAt ? <DetailRow label="Joined" value={s.CreatedAt.slice(0, 10)} /> : null}
                <View style={workspaceStyles.row}>
                  {st !== 'active' ? (
                    <Action
                      compact
                      label={st === 'pending' ? 'Approve & activate' : 'Activate'}
                      onPress={() => setModal({ seller: s, nextStatus: 'active', label: `Activate ${s.DisplayName}` })}
                    />
                  ) : null}
                  {st !== 'suspended' && st !== 'closed' ? (
                    <Action
                      compact
                      secondary
                      label="Suspend"
                      onPress={() => setModal({ seller: s, nextStatus: 'suspended', label: `Suspend ${s.DisplayName}` })}
                    />
                  ) : null}
                  {st !== 'closed' ? (
                    <Action
                      compact
                      danger
                      label="Close"
                      onPress={() => setModal({ seller: s, nextStatus: 'closed', label: `Close ${s.DisplayName}`, danger: true })}
                    />
                  ) : null}
                </View>
              </Card>
            );
          });
        }}
      </ReadResult>

      <ConfirmActionModal
        visible={!!modal}
        title={modal?.label ?? 'Update seller'}
        message={`Change ${modal?.seller.DisplayName ?? 'seller'} to ${statusLabel(modal?.nextStatus ?? '')}. This takes effect immediately and is audit-logged.`}
        confirmLabel={modal?.nextStatus === 'active' ? 'Activate seller' : 'Apply status'}
        danger={modal?.danger}
        requireReason
        minReasonLength={4}
        busy={busy}
        onCancel={() => setModal(null)}
        onConfirm={(reason) => void applyStatus(reason)}
      />
    </>
  );
}

type CatalogVariant = {
  ID: number;
  Name: string;
  SKU: string;
  PriceCents: number;
  CompareAtCents?: number;
  Available?: number;
};

type CatalogDetailPayload = {
  product: {
    ID: number;
    SellerID: number;
    SellerName?: string;
    Name: string;
    Slug: string;
    BrandSlug?: string;
    BrandName?: string;
    CategorySlug?: string;
    CategoryName?: string;
    Status: string;
    SKU: string;
    PriceCents: number;
    CompareAtCents?: number;
    HasCompareAt?: boolean;
    Stock?: number;
    Description?: string;
    DeliveryLabel?: string;
    PreparationDays?: number;
    Returnable?: boolean;
    ReturnWindowDays?: number;
  };
  variants?: CatalogVariant[] | null;
  listing_change?: { Revision: number; Summary: string; Status: string } | null;
};

type ProductModModal =
  | { kind: 'approve'; id: number; name: string; approved: boolean }
  | { kind: 'listing'; id: number; name: string; revision: number; approve: boolean }
  | { kind: 'lifecycle'; id: number; name: string; action: 'archive' | 'restore' }
  | null;

export function CatalogModerationScreen() {
  const { account, request } = useAccount();
  const isSuper = account?.role === 'super_admin';
  const [statusFilter, setStatusFilter] = useState<'pending_review' | 'active' | 'draft' | 'rejected' | 'archived' | 'all'>(
    'pending_review',
  );
  const [search, setSearch] = useState('');
  const [inspectId, setInspectId] = useState<number | null>(null);
  const [modal, setModal] = useState<ProductModModal>(null);
  const [authorModal, setAuthorModal] = useState<'create' | 'edit' | null>(null);
  const [variantModal, setVariantModal] = useState<{ mode: 'create' | 'edit'; variant?: CatalogVariant } | null>(null);

  const [pSellerId, setPSellerId] = useState('');
  const [pBrandSlug, setPBrandSlug] = useState('');
  const [pCatSlug, setPCatSlug] = useState('');
  const [pName, setPName] = useState('');
  const [pSlug, setPSlug] = useState('');
  const [pDesc, setPDesc] = useState('');
  const [pPrice, setPPrice] = useState('');
  const [pCompare, setPCompare] = useState('');
  const [pSku, setPSku] = useState('');
  const [pStock, setPStock] = useState('1');
  const [pPrepDays, setPPrepDays] = useState('2');
  const [pReturnable, setPReturnable] = useState(true);
  const [pReturnDays, setPReturnDays] = useState('7');

  const [vName, setVName] = useState('');
  const [vSku, setVSku] = useState('');
  const [vPrice, setVPrice] = useState('');
  const [vStock, setVStock] = useState('1');

  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');

  const qs = new URLSearchParams();
  if (statusFilter) qs.set('status', statusFilter);
  if (search.trim()) qs.set('q', search.trim());
  const query = useWorkspaceQuery<OpsManagedProduct[]>(`/ops/products?${qs.toString()}`);
  const detailQuery = useWorkspaceQuery<CatalogDetailPayload>(
    inspectId ? `/ops/products/${inspectId}` : '/ops/products/0',
    Boolean(inspectId),
  );
  const sellersQuery = useWorkspaceQuery<OpsSellerEntry[]>('/ops/sellers', isSuper);
  const catsQuery = useWorkspaceQuery<{ Slug: string; Name: string }[]>('/ops/categories', isSuper);

  const openCreate = () => {
    setPSellerId(sellersQuery.data?.[0]?.ID ? String(sellersQuery.data[0].ID) : '');
    setPBrandSlug('');
    setPCatSlug(catsQuery.data?.[0]?.Slug ?? '');
    setPName('');
    setPSlug('');
    setPDesc('');
    setPPrice('');
    setPCompare('');
    setPSku('');
    setPStock('5');
    setPPrepDays('2');
    setPReturnable(true);
    setPReturnDays('7');
    setAuthorModal('create');
  };

  const openEdit = (p: CatalogDetailPayload['product']) => {
    setPBrandSlug(p.BrandSlug ?? '');
    setPCatSlug(p.CategorySlug ?? '');
    setPName(p.Name);
    setPSlug(p.Slug);
    setPDesc(p.Description ?? '');
    setPPrice(String(Math.round(p.PriceCents / 100)));
    setPCompare(p.CompareAtCents ? String(Math.round(p.CompareAtCents / 100)) : '');
    setPSku(p.SKU);
    setPStock(String(p.Stock ?? 0));
    setPPrepDays(String(p.PreparationDays ?? 2));
    setPReturnable(p.Returnable ?? true);
    setPReturnDays(String(p.ReturnWindowDays ?? 7));
    setAuthorModal('edit');
  };

  const saveProduct = async () => {
    const priceCents = Math.round((Number(pPrice) || 0) * 100);
    if (!pName.trim() || priceCents <= 0) {
      setErr('Product name and positive price in INR are required.');
      return;
    }
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      const compareCents = Number(pCompare) > 0 ? Math.round(Number(pCompare) * 100) : null;
      const body = {
        seller_id: Number(pSellerId) || undefined,
        slug: pSlug.trim() || undefined,
        brand_slug: pBrandSlug.trim() || undefined,
        category_slug: pCatSlug.trim() || undefined,
        name: pName.trim(),
        description: pDesc.trim(),
        price_cents: priceCents,
        compare_at_cents: compareCents,
        sku: pSku.trim(),
        initial_stock: Math.max(0, Number.parseInt(pStock, 10) || 0),
        preparation_days: Math.max(0, Number.parseInt(pPrepDays, 10) || 0),
        returnable: pReturnable,
        return_window_days: Math.max(0, Number.parseInt(pReturnDays, 10) || 0),
      };
      if (authorModal === 'create') {
        await request('/ops/products', { method: 'POST', body });
        setNotice(`Created product ${pName.trim()}.`);
      } else if (inspectId) {
        await request(`/ops/products/${inspectId}`, { method: 'PATCH', body });
        setNotice(`Updated product ${pName.trim()}.`);
        await detailQuery.refetch();
      }
      hapticSuccess();
      setAuthorModal(null);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const saveVariant = async () => {
    if (!inspectId || !variantModal) return;
    const priceCents = Math.round((Number(vPrice) || 0) * 100);
    if (!vName.trim() || !vSku.trim() || priceCents <= 0) {
      setErr('Variant name, SKU, and positive price are required.');
      return;
    }
    setBusy(true);
    setErr('');
    try {
      const body = {
        name: vName.trim(),
        sku: vSku.trim(),
        price_cents: priceCents,
        initial_stock: Math.max(0, Number.parseInt(vStock, 10) || 0),
      };
      if (variantModal.mode === 'create') {
        await request(`/ops/products/${inspectId}/variants`, { method: 'POST', body });
      } else if (variantModal.variant) {
        await request(`/ops/products/${inspectId}/variants/${variantModal.variant.ID}`, { method: 'PATCH', body });
      }
      hapticSuccess();
      setVariantModal(null);
      setNotice('Variant saved.');
      await detailQuery.refetch();
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const archiveVariant = async (vid: number) => {
    if (!inspectId) return;
    setBusy(true);
    setErr('');
    try {
      await request(`/ops/products/${inspectId}/variants/${vid}`, { method: 'DELETE' });
      hapticSuccess();
      setNotice('Variant archived.');
      await detailQuery.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const submitForReview = async (id: number) => {
    setBusy(true);
    setErr('');
    try {
      await request(`/ops/products/${id}/submit`, { method: 'POST', body: {} });
      hapticSuccess();
      setNotice('Submitted for review.');
      await detailQuery.refetch();
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const handleConfirm = async (reason: string) => {
    if (!modal) return;
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      if (modal.kind === 'approve') {
        await request(`/ops/products/${modal.id}/approve`, {
          method: 'POST',
          body: { approved: modal.approved, reason },
        });
        setNotice(`${modal.name} ${modal.approved ? 'approved' : 'rejected'}.`);
      } else if (modal.kind === 'listing') {
        await request(`/ops/products/${modal.id}/listing-review`, {
          method: 'POST',
          body: { revision: modal.revision, approve: modal.approve, reason },
        });
        setNotice(`Listing revision #${modal.revision} ${modal.approve ? 'approved' : 'rejected'}.`);
      } else {
        await request(`/ops/products/${modal.id}/${modal.action}`, {
          method: 'POST',
          body: { reason },
        });
        setNotice(`${modal.name} ${modal.action === 'archive' ? 'archived' : 'restored'}.`);
      }
      hapticSuccess();
      setModal(null);
      await detailQuery.refetch();
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <SectionHeader
        title="Catalog moderation"
        subtitle="Review listings, diffs, and product authoring"
        right={isSuper ? <Action compact label="New product" onPress={openCreate} /> : undefined}
      />
      <ChipBar
        value={statusFilter}
        onChange={setStatusFilter}
        options={[
          { label: 'Pending', value: 'pending_review' },
          { label: 'Active', value: 'active' },
          { label: 'Draft', value: 'draft' },
          { label: 'Rejected', value: 'rejected' },
          { label: 'Archived', value: 'archived' },
          { label: 'All', value: 'all' },
        ]}
      />
      <SearchField value={search} onChangeText={setSearch} placeholder="Search product name, SKU, or seller" accessibilityLabel="Search catalog products" />
      <Alert>{err}</Alert>
      <Alert tone="success">{notice}</Alert>

      <ReadResult query={query} empty="No products match this queue.">
        {(products) =>
          products.map((p) => {
            const st = p.status.toLowerCase();
            return (
              <Card key={p.id}>
                <View style={workspaceStyles.between}>
                  <View style={{ flex: 1, gap: 2 }}>
                    <Text style={workspaceStyles.emphasis}>{p.name}</Text>
                    <Text style={workspaceStyles.muted}>
                      {p.seller_name || `Seller #${p.seller_id}`} · SKU {p.sku || '—'}
                    </Text>
                  </View>
                  <StatusBadge status={p.status} />
                </View>
                <DetailRow label="Price" value={money(p.price_cents)} />
                <DetailRow label="Stock" value={`${p.stock} · ${p.category_name || p.category_slug || 'Uncategorised'}`} />
                <View style={workspaceStyles.row}>
                  <Action compact secondary label="Inspect" onPress={() => setInspectId(p.id)} />
                  {st !== 'active' && st !== 'archived' ? (
                    <Action
                      compact
                      label="Approve"
                      onPress={() => setModal({ kind: 'approve', id: p.id, name: p.name, approved: true })}
                    />
                  ) : null}
                  {st !== 'rejected' && st !== 'archived' ? (
                    <Action
                      compact
                      danger
                      label="Reject"
                      onPress={() => setModal({ kind: 'approve', id: p.id, name: p.name, approved: false })}
                    />
                  ) : null}
                </View>
              </Card>
            );
          })
        }
      </ReadResult>

      <SheetModal
        visible={inspectId !== null}
        title={detailQuery.data?.product.Name ?? 'Product inspection'}
        subtitle={detailQuery.data?.product.SellerName ? `By ${detailQuery.data.product.SellerName}` : undefined}
        onClose={() => setInspectId(null)}
      >
        <ReadResult query={detailQuery}>
          {({ product: p, variants, listing_change }) => {
            const st = p.Status.toLowerCase();
            return (
              <>
                <View style={workspaceStyles.between}>
                  <Text style={workspaceStyles.emphasis}>{p.SKU || 'No SKU'}</Text>
                  <StatusBadge status={p.Status} />
                </View>
                <DetailRow label="Slug" value={p.Slug} />
                <DetailRow label="Category" value={p.CategoryName || p.CategorySlug || '—'} />
                <DetailRow label="Brand" value={p.BrandName || p.BrandSlug || '—'} />
                <DetailRow label="Price" value={money(p.PriceCents)} />
                {p.CompareAtCents ? <DetailRow label="Compare at" value={money(p.CompareAtCents)} /> : null}
                <DetailRow label="Returns" value={p.Returnable ? `${p.ReturnWindowDays ?? 7} days` : 'Final sale'} />
                {p.Description ? <Copy>{p.Description}</Copy> : null}

                {listing_change ? (
                  <Card accent>
                    <Subheading>Pending edit · Rev {listing_change.Revision}</Subheading>
                    <Copy>{listing_change.Summary || statusLabel(listing_change.Status)}</Copy>
                    <View style={workspaceStyles.row}>
                      <Action
                        compact
                        label="Approve edit"
                        onPress={() =>
                          setModal({
                            kind: 'listing',
                            id: p.ID,
                            name: p.Name,
                            revision: listing_change.Revision,
                            approve: true,
                          })
                        }
                      />
                      <Action
                        compact
                        danger
                        label="Reject edit"
                        onPress={() =>
                          setModal({
                            kind: 'listing',
                            id: p.ID,
                            name: p.Name,
                            revision: listing_change.Revision,
                            approve: false,
                          })
                        }
                      />
                    </View>
                  </Card>
                ) : null}

                {isSuper ? (
                  <Card>
                    <SectionHeader
                      title="Super Admin authoring"
                      right={<Action compact secondary label="Edit" onPress={() => openEdit(p)} />}
                    />
                    <View style={workspaceStyles.row}>
                      {st === 'draft' || st === 'rejected' ? (
                        <Action compact secondary label="Submit review" disabled={busy} onPress={() => void submitForReview(p.ID)} />
                      ) : null}
                      {st !== 'archived' ? (
                        <Action
                          compact
                          danger
                          label="Archive"
                          onPress={() => setModal({ kind: 'lifecycle', id: p.ID, name: p.Name, action: 'archive' })}
                        />
                      ) : (
                        <Action
                          compact
                          label="Restore"
                          onPress={() => setModal({ kind: 'lifecycle', id: p.ID, name: p.Name, action: 'restore' })}
                        />
                      )}
                    </View>
                  </Card>
                ) : null}

                <Card>
                  <SectionHeader
                    title={`Variants (${variants?.length ?? 0})`}
                    right={
                      isSuper ? (
                        <Action
                          compact
                          secondary
                          label="Add variant"
                          onPress={() => {
                            setVName('');
                            setVSku('');
                            setVPrice(String(Math.round(p.PriceCents / 100)));
                            setVStock('5');
                            setVariantModal({ mode: 'create' });
                          }}
                        />
                      ) : undefined
                    }
                  />
                  {variants?.length ? (
                    variants.map((v) => (
                      <View key={v.ID} style={{ gap: 6, paddingTop: 8, borderTopWidth: 0.5, borderTopColor: colors.border }}>
                        <DetailRow label={`${v.Name} (${v.SKU})`} value={`${money(v.PriceCents)} · ${v.Available ?? 0} avail`} />
                        {isSuper ? (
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
                                setVariantModal({ mode: 'edit', variant: v });
                              }}
                            />
                            <Action compact danger label="Archive" disabled={busy} onPress={() => void archiveVariant(v.ID)} />
                          </View>
                        ) : null}
                      </View>
                    ))
                  ) : (
                    <Copy>No active variants.</Copy>
                  )}
                </Card>
              </>
            );
          }}
        </ReadResult>
      </SheetModal>

      <SheetModal
        visible={authorModal !== null}
        title={authorModal === 'create' ? 'New catalog product' : 'Edit product'}
        onClose={() => setAuthorModal(null)}
      >
        {authorModal === 'create' ? (
          <Field label="Seller ID" value={pSellerId} onChangeText={setPSellerId} keyboardType="number-pad" placeholder="e.g. 1" />
        ) : null}
        <Field label="Product name" value={pName} onChangeText={setPName} />
        <Field label="Slug (optional)" value={pSlug} onChangeText={setPSlug} autoCapitalize="none" />
        <Field label="Category slug" value={pCatSlug} onChangeText={setPCatSlug} autoCapitalize="none" />
        <Field label="Brand slug (optional)" value={pBrandSlug} onChangeText={setPBrandSlug} autoCapitalize="none" />
        <Field label="SKU" value={pSku} onChangeText={setPSku} autoCapitalize="characters" />
        <Field label="Price (₹)" value={pPrice} onChangeText={setPPrice} keyboardType="numeric" />
        <Field label="Compare-at price (₹ optional)" value={pCompare} onChangeText={setPCompare} keyboardType="numeric" />
        <Field label="Initial stock" value={pStock} onChangeText={setPStock} keyboardType="number-pad" />
        <Field label="Prep days" value={pPrepDays} onChangeText={setPPrepDays} keyboardType="number-pad" />
        <View style={workspaceStyles.between}>
          <Text style={workspaceStyles.emphasis}>Returnable item</Text>
          <Switch value={pReturnable} onValueChange={setPReturnable} trackColor={{ true: colors.forest }} />
        </View>
        {pReturnable ? (
          <Field label="Return window (days)" value={pReturnDays} onChangeText={setPReturnDays} keyboardType="number-pad" />
        ) : null}
        <Field label="Description" value={pDesc} onChangeText={setPDesc} multiline />
        <Action label={busy ? 'Saving…' : 'Save product'} disabled={busy} onPress={() => void saveProduct()} />
      </SheetModal>

      <SheetModal
        visible={variantModal !== null}
        title={variantModal?.mode === 'create' ? 'Add variant' : 'Edit variant'}
        onClose={() => setVariantModal(null)}
      >
        <Field label="Variant name" value={vName} onChangeText={setVName} placeholder="e.g. Indigo 1.5m" />
        <Field label="SKU" value={vSku} onChangeText={setVSku} autoCapitalize="characters" />
        <Field label="Price (₹)" value={vPrice} onChangeText={setVPrice} keyboardType="numeric" />
        <Field label="Stock" value={vStock} onChangeText={setVStock} keyboardType="number-pad" />
        <Action label={busy ? 'Saving…' : 'Save variant'} disabled={busy} onPress={() => void saveVariant()} />
      </SheetModal>

      <ConfirmActionModal
        visible={!!modal}
        title={
          modal?.kind === 'approve'
            ? `${modal.approved ? 'Approve' : 'Reject'} ${modal.name}`
            : modal?.kind === 'listing'
              ? `${modal.approve ? 'Approve' : 'Reject'} listing edit`
              : `${modal?.action === 'archive' ? 'Archive' : 'Restore'} ${modal?.name ?? 'product'}`
        }
        message="Record an audit reason for this catalog decision."
        confirmLabel="Confirm"
        danger={modal?.kind === 'approve' ? !modal.approved : modal?.kind === 'listing' ? !modal.approve : modal?.action === 'archive'}
        requireReason
        minReasonLength={4}
        busy={busy}
        onCancel={() => setModal(null)}
        onConfirm={(reason) => void handleConfirm(reason)}
      />
    </>
  );
}

export function ReviewsModerationScreen() {
  const { request } = useAccount();
  const [filter, setFilter] = useState<'all' | 'pending' | 'published' | 'rejected' | 'hidden'>('published');
  const [search, setSearch] = useState('');
  const [modal, setModal] = useState<{ row: OpsReviewRow; status: 'published' | 'rejected' | 'hidden' } | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');
  const query = useWorkspaceQuery<OpsReviewRow[]>(`/ops/reviews${filter !== 'all' ? `?status=${filter}` : ''}`);

  const moderate = async (reason: string) => {
    if (!modal) return;
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request(`/ops/reviews/${modal.row.id}/moderate`, {
        method: 'POST',
        body: { status: modal.status, reason },
      });
      hapticSuccess();
      setNotice(`Review #${modal.row.id} marked ${statusLabel(modal.status)}.`);
      setModal(null);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const q = search.trim().toLowerCase();

  return (
    <>
      <ChipBar
        value={filter}
        onChange={setFilter}
        options={[
          { label: 'Published', value: 'published' },
          { label: 'Pending', value: 'pending' },
          { label: 'Hidden', value: 'hidden' },
          { label: 'Rejected', value: 'rejected' },
          { label: 'All', value: 'all' },
        ]}
      />
      <SearchField value={search} onChangeText={setSearch} placeholder="Search product, author, or title" accessibilityLabel="Search reviews" />
      <Alert>{err}</Alert>
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={query} empty="No customer reviews in this queue.">
        {(rows) => {
          const filtered = !q
            ? rows
            : rows.filter(
                (r) =>
                  r.product_name.toLowerCase().includes(q) ||
                  r.author.toLowerCase().includes(q) ||
                  r.title.toLowerCase().includes(q),
              );
          if (!filtered.length) {
            return (
              <Card>
                <Copy>No reviews match your search.</Copy>
              </Card>
            );
          }
          return filtered.map((r) => {
            const st = r.status.toLowerCase();
            return (
              <Card key={r.id}>
                <View style={workspaceStyles.between}>
                  <View style={{ flex: 1, gap: 2 }}>
                    <Text style={workspaceStyles.emphasis}>{r.product_name}</Text>
                    <Text style={workspaceStyles.muted}>
                      {'★'.repeat(Math.max(1, Math.min(5, r.rating)))} ({r.rating}/5) · {r.author}
                      {r.verified_purchase ? ' · Verified buyer' : ''}
                    </Text>
                  </View>
                  <StatusBadge status={r.status} />
                </View>
                {r.seller_name ? <DetailRow label="Seller" value={r.seller_name} /> : null}
                {r.title ? <Text style={workspaceStyles.emphasis}>{r.title}</Text> : null}
                <Copy>{r.body}</Copy>
                <View style={workspaceStyles.row}>
                  {st !== 'published' ? (
                    <Action compact label="Publish" onPress={() => setModal({ row: r, status: 'published' })} />
                  ) : null}
                  {st !== 'hidden' ? (
                    <Action compact secondary label="Hide" onPress={() => setModal({ row: r, status: 'hidden' })} />
                  ) : null}
                  {st !== 'rejected' ? (
                    <Action compact danger label="Reject" onPress={() => setModal({ row: r, status: 'rejected' })} />
                  ) : null}
                </View>
              </Card>
            );
          });
        }}
      </ReadResult>

      <ConfirmActionModal
        visible={!!modal}
        title={`${statusLabel(modal?.status ?? '')} review`}
        message={`Set "${modal?.row.title || modal?.row.product_name || 'review'}" to ${modal?.status}. Product ratings recalculate automatically.`}
        confirmLabel={modal ? statusLabel(modal.status) : 'Confirm'}
        danger={modal?.status === 'rejected'}
        requireReason
        minReasonLength={4}
        busy={busy}
        onCancel={() => setModal(null)}
        onConfirm={(reason) => void moderate(reason)}
      />
    </>
  );
}

export function OpsInventoryScreen() {
  const { request, account } = useAccount();
  const canAdjust = account?.role === 'super_admin';
  const [stockFilter, setStockFilter] = useState<'all' | 'low' | 'out'>('all');
  const [search, setSearch] = useState('');
  const [selected, setSelected] = useState<OpsInventoryRow | null>(null);
  const [delta, setDelta] = useState('0');
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');
  const query = useWorkspaceQuery<OpsInventoryRow[]>('/ops/inventory');

  const preview = selected ? inventoryPreview(selected.available, delta) : null;
  const adjust = async () => {
    if (!canAdjust || !selected || busy) return;
    if (!preview || reason.trim().length < 4 || reason.trim().length > 500) {
      setErr('Enter a non-zero integer delta and an audit reason (min 4 characters).');
      return;
    }
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      const d = preview.delta;
      await request('/ops/inventory/adjust', {
        headers: { 'X-Expected-Stock': String(selected.available) },
        method: 'POST',
        body: { VariantID: selected.variant_id, Delta: d, Reason: reason.trim() },
      });
      hapticSuccess();
      setNotice(`Adjusted ${selected.sku} by ${d > 0 ? `+${d}` : d}.`);
      setSelected(null);
      setDelta('0');
      setReason('');
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const q = search.trim().toLowerCase();
  const rows = query.data ?? [];

  return (
    <>
      <ChipBar
        value={stockFilter}
        onChange={setStockFilter}
        options={[
          { label: 'All SKUs', value: 'all', count: rows.length },
          { label: 'Low stock (≤5)', value: 'low', count: rows.filter((r) => r.available > 0 && r.available <= 5).length },
          { label: 'Out of stock', value: 'out', count: rows.filter((r) => r.available <= 0).length },
        ]}
      />
      <SearchField value={search} onChangeText={setSearch} placeholder="Filter by product, SKU, or seller" accessibilityLabel="Search inventory" />
      <Alert>{err}</Alert>
      <Alert tone="success">{notice}</Alert>

      <ReadResult query={query} empty="No inventory records.">
        {(items) => {
          const filtered = items.filter((r) => {
            if (stockFilter === 'low' && (r.available <= 0 || r.available > 5)) return false;
            if (stockFilter === 'out' && r.available > 0) return false;
            if (!q) return true;
            return (
              r.product_name.toLowerCase().includes(q) ||
              r.sku.toLowerCase().includes(q) ||
              r.seller_name.toLowerCase().includes(q)
            );
          });
          if (!filtered.length) {
            return (
              <Card>
                <Copy>No SKUs match this filter.</Copy>
              </Card>
            );
          }
          return filtered.map((r) => (
            <Card key={r.variant_id}>
              <View style={workspaceStyles.between}>
                <View style={{ flex: 1, gap: 2 }}>
                  <Text style={workspaceStyles.emphasis}>{r.product_name}</Text>
                  <Text style={workspaceStyles.muted}>
                    {r.variant_name} · {r.sku} · {r.seller_name}
                  </Text>
                </View>
                <StatusBadge status={r.available <= 0 ? 'out_of_stock' : r.status} tone={r.available <= 5 ? 'clay' : undefined} />
              </View>
              <DetailRow label="Stock" value={`${r.available} available · ${r.reserved} reserved`} />
              {canAdjust ? <Action
                compact
                secondary
                label="Adjust stock"
                onPress={() => {
                  setSelected(r);
                  setDelta('0');
                  setReason('');
                  setErr('');
                }}
              /> : null}
            </Card>
          ));
        }}
      </ReadResult>

      <SheetModal
        visible={selected !== null}
        title={`Adjust stock · ${selected?.sku ?? ''}`}
        subtitle={selected ? `${selected.product_name} (current available: ${selected.available})` : undefined}
        onClose={() => setSelected(null)}
      >
        <View style={workspaceStyles.row}>
          {['-5', '-1', '+1', '+5', '+10'].map((preset) => (
            <Action key={preset} compact secondary label={preset} onPress={() => setDelta(preset)} />
          ))}
        </View>
        <Copy>{preview ? `Expected available stock: ${preview.after}` : 'Enter a valid whole number. Reserved units stay unchanged.'}</Copy>
        <Field label="Delta (+ adds stock, - deducts)" value={delta} onChangeText={setDelta} keyboardType="numbers-and-punctuation" />
        <Field label="Audit reason" value={reason} onChangeText={setReason} placeholder="Min 4 chars (e.g. Cycle count)" />
        <Action label={busy ? 'Updating…' : 'Apply adjustment'} disabled={busy} onPress={() => void adjust()} />
      </SheetModal>
    </>
  );
}

export function DeliveryExceptionsScreen() {
  const { request } = useAccount();
  const [search, setSearch] = useState('');
  const [filter, setFilter] = useState<'all' | 'unassigned' | 'assigned'>('all');
  const [modal, setModal] = useState<{ row: OpsDeliveryException; action: 'assign' | 'resolve' | 'cancel'; title: string } | null>(
    null,
  );
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');
  const query = useWorkspaceQuery<OpsDeliveryException[]>('/ops/delivery-exceptions');

  const act = async (reason: string) => {
    if (!modal) return;
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request('/ops/delivery-exceptions/action', {
        method: 'POST',
        body: {
          order_id: modal.row.OrderID,
          seller_id: modal.row.SellerID,
          kind: modal.row.Kind,
          action: modal.action,
          reason,
        },
      });
      hapticSuccess();
      setNotice(`Applied ${statusLabel(modal.action)} on order ${modal.row.OrderNumber}.`);
      setModal(null);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const q = search.trim().toLowerCase();

  return (
    <>
      <SectionHeader title="Queue status" subtitle="Record the next handoff without losing the carrier context." />
      <SearchField value={search} onChangeText={setSearch} placeholder="Search order or exception" accessibilityLabel="Search delivery exceptions" />
      <ChipBar
        value={filter}
        onChange={setFilter}
        options={[
          { label: 'All open', value: 'all' },
          { label: 'Needs an owner', value: 'unassigned' },
          { label: 'Assigned', value: 'assigned' },
        ]}
      />
      <Alert>{err}</Alert>
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={query} empty="No open delivery exceptions.">
        {(rows) => {
          // Older API responses and an empty SQL result can arrive as null or an
          // unexpected object. Keep the screen recoverable instead of calling
          // array methods on malformed data (the original native crash path).
          const safeRows = Array.isArray(rows) ? rows.filter(Boolean) : [];
          const filtered = safeRows.filter((r) => {
            if (filter === 'unassigned' && r.AssigneeID) return false;
            if (filter === 'assigned' && !r.AssigneeID) return false;
            if (!q) return true;
            return (
              (r.OrderNumber ?? '').toLowerCase().includes(q) ||
              (r.Kind ?? '').toLowerCase().includes(q) ||
              (r.AWB ?? '').toLowerCase().includes(q) ||
              (r.Courier ?? '').toLowerCase().includes(q) ||
              (r.SellerName ?? '').toLowerCase().includes(q)
            );
          });

          const unassigned = safeRows.filter((r) => !r.AssigneeID).length;
          const stale = safeRows.filter((r) => {
            const age = caseAge(r.UpdatedAt || r.OpenedAt);
            return age?.endsWith(' d') || (age?.endsWith(' h') && Number.parseInt(age, 10) >= 24);
          }).length;

          return (
            <>
              <Card accent>
                <View style={workspaceStyles.between}>
                  <View style={{ flex: 1, gap: 3 }}>
                    <Subheading>Keep the handoff moving</Subheading>
                    <Copy>{safeRows.length ? `${safeRows.length} open case${safeRows.length === 1 ? '' : 's'} · ${unassigned} without an owner` : 'The queue is clear. New carrier exceptions will appear here.'}</Copy>
                  </View>
                  <StatusBadge status={safeRows.length ? 'Needs review' : 'Clear'} tone={safeRows.length ? 'clay' : 'forest'} />
                </View>
                {stale ? <Copy>{stale} case{stale === 1 ? '' : 's'} have been open for more than a day.</Copy> : null}
              </Card>
              {!filtered.length ? (
                <Card>
                  <Copy>{safeRows.length ? 'No exceptions match this filter.' : 'No open delivery exceptions.'}</Copy>
                </Card>
              ) : filtered.map((row, index) => (
                <Card key={`${row.OrderID ?? 'order'}-${row.SellerID ?? 'seller'}-${row.Kind ?? index}`}>
                  <View style={workspaceStyles.between}>
                    <View style={{ flex: 1, gap: 3 }}>
                      <Text style={workspaceStyles.emphasis}>{row.OrderNumber || 'Order unavailable'}</Text>
                      <Text style={workspaceStyles.muted}>{row.SellerName || `Seller #${row.SellerID || '—'}`}</Text>
                    </View>
                    <StatusBadge status={row.Status || 'Open'} />
                  </View>
                  <DetailRow label="Exception" value={statusLabel(row.Kind || 'delivery exception')} />
                  {caseAge(row.UpdatedAt || row.OpenedAt) ? <DetailRow label="Last update" value={caseAge(row.UpdatedAt || row.OpenedAt) + ' ago'} /> : null}
                  {row.AssigneeID ? <DetailRow label="Owner" value={`Operator #${row.AssigneeID}`} /> : <DetailRow label="Owner" value="Needs assignment" />}
                  {row.ShipmentStatus ? <DetailRow label="Shipment" value={statusLabel(row.ShipmentStatus)} /> : null}
                  {row.Courier || row.AWB ? <DetailRow label="Carrier" value={`${row.Courier || 'Courier'} ${row.AWB || ''}`.trim()} /> : null}
                  {row.Detail ? <Copy>{row.Detail}</Copy> : null}
                  <View style={workspaceStyles.row}>
                    {!row.AssigneeID ? <Action
                      compact
                      secondary
                      label="Assign to me"
                      onPress={() => setModal({ row, action: 'assign', title: `Assign ${row.OrderNumber || 'exception'}` })}
                    /> : null}
                    {row.CanResolve !== false ? (
                      <Action
                        compact
                        label="Resolve"
                        onPress={() => setModal({ row, action: 'resolve', title: `Resolve ${row.OrderNumber || 'exception'}` })}
                      />
                    ) : null}
                    {row.CanCancel ? (
                      <Action
                        compact
                        danger
                        label="Cancel shipment"
                        onPress={() => setModal({ row, action: 'cancel', title: `Cancel shipment for ${row.OrderNumber || 'exception'}` })}
                      />
                    ) : null}
                  </View>
                </Card>
              ))}
            </>
          );
        }}
      </ReadResult>

      <ConfirmActionModal
        visible={!!modal}
        title={modal?.title ?? 'Exception action'}
        message="This records an audit entry and updates carrier exception handling."
        confirmLabel="Apply"
        danger={modal?.action === 'cancel'}
        requireReason
        minReasonLength={4}
        busy={busy}
        onCancel={() => setModal(null)}
        onConfirm={(reason) => void act(reason)}
      />
    </>
  );
}

export function OpsReturnsScreen() {
  const { request } = useAccount();
  const [filter, setFilter] = useState<'all' | 'requested' | 'approved' | 'rejected' | 'refunded'>('all');
  const [search, setSearch] = useState('');
  const [modal, setModal] = useState<{ item: OpsReturnRow; status: 'approved' | 'rejected' | 'refunded' } | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');
  const query = useWorkspaceQuery<OpsReturnRow[]>('/ops/returns');

  const act = async (reason: string) => {
    if (!modal) return;
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request(`/ops/returns/${modal.item.ID}/action`, {
        method: 'POST',
        body: { status: modal.status, reason },
      });
      hapticSuccess();
      setNotice(`Return #${modal.item.ID} updated to ${statusLabel(modal.status)}.`);
      setModal(null);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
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
          { label: 'All', value: 'all', count: rows.length },
          { label: 'Requested', value: 'requested', count: rows.filter((r) => r.Status.toLowerCase() === 'requested').length },
          { label: 'Approved', value: 'approved', count: rows.filter((r) => r.Status.toLowerCase() === 'approved').length },
          { label: 'Refunded', value: 'refunded', count: rows.filter((r) => r.Status.toLowerCase() === 'refunded').length },
          { label: 'Rejected', value: 'rejected', count: rows.filter((r) => r.Status.toLowerCase() === 'rejected').length },
        ]}
      />
      <SearchField value={search} onChangeText={setSearch} placeholder="Search order # or customer email" accessibilityLabel="Search returns" />
      <Alert>{err}</Alert>
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={query} empty="No return requests found.">
        {(items) => {
          const filtered = items.filter((item) => {
            if (filter !== 'all' && item.Status.toLowerCase() !== filter) return false;
            if (!q) return true;
            return (
              item.OrderNumber.toLowerCase().includes(q) ||
              (item.CustomerEmail ?? '').toLowerCase().includes(q) ||
              item.Reason.toLowerCase().includes(q)
            );
          });
          if (!filtered.length) {
            return (
              <Card>
                <Copy>No returns match this filter.</Copy>
              </Card>
            );
          }
          return filtered.map((item) => {
            const st = item.Status.toLowerCase();
            return (
              <Card key={item.ID}>
                <View style={workspaceStyles.between}>
                  <Text style={workspaceStyles.emphasis}>
                    Return #{item.ID} · {item.OrderNumber}
                  </Text>
                  <StatusBadge status={item.Status} />
                </View>
                <DetailRow label="Amount" value={money(item.AmountCents)} />
                {item.CustomerEmail ? <DetailRow label="Customer" value={item.CustomerEmail} /> : null}
                {item.CreatedAt ? <DetailRow label="Requested" value={item.CreatedAt.slice(0, 10)} /> : null}
                <Copy>{item.Reason}</Copy>
                {st !== 'refunded' && st !== 'rejected' ? (
                  <View style={workspaceStyles.row}>
                    {st === 'requested' ? (
                      <Action compact label="Approve" onPress={() => setModal({ item, status: 'approved' })} />
                    ) : null}
                    <Action compact secondary label="Mark refunded" onPress={() => setModal({ item, status: 'refunded' })} />
                    <Action compact danger label="Reject" onPress={() => setModal({ item, status: 'rejected' })} />
                  </View>
                ) : null}
              </Card>
            );
          });
        }}
      </ReadResult>

      <ConfirmActionModal
        visible={!!modal}
        title={`${statusLabel(modal?.status ?? '')} return #${modal?.item.ID ?? ''}`}
        message="Provide an audit note explaining this return resolution."
        confirmLabel="Confirm"
        danger={modal?.status === 'rejected'}
        requireReason
        minReasonLength={4}
        busy={busy}
        onCancel={() => setModal(null)}
        onConfirm={(reason) => void act(reason)}
      />
    </>
  );
}

type FinanceData = {
  ledger: {
    OrderID: number;
    OrderNumber: string;
    OrderStatus: string;
    PaymentStatus: string;
    RefundStatus: string;
    Provider: string;
    ProviderPaymentID: string;
    AmountCents: number;
    RefundedAmountCents: number;
  }[];
  failed_payments: { id: number; order_number: string; provider: string; status: string; amount_cents: number; failure_code: string }[];
  refunds: { id: number; order_number: string; amount_cents: number; status: string; provider_refund_id: string; reason: string; created_at?: string }[];
};

type ReconData = components['schemas']['Reconciliation'];

export function FinanceScreen() {
  const [tab, setTab] = useState<'recon' | 'ledger' | 'failed' | 'refunds'>('recon');
  const [date, setDate] = useState(() => indiaDate());
  const [appliedDate, setAppliedDate] = useState(date);
  const [search, setSearch] = useState('');

  const finQuery = useWorkspaceQuery<FinanceData>('/ops/finance');
  const reconQuery = useWorkspaceQuery<ReconData>(`/ops/finance/reconciliation?date=${encodeURIComponent(appliedDate)}`);

  const q = search.trim().toLowerCase();

  return (
    <>
      <ChipBar
        value={tab}
        onChange={setTab}
        options={[
          { label: 'Daily recon', value: 'recon' },
          { label: 'Ledger', value: 'ledger', count: finQuery.data?.ledger?.length },
          { label: 'Failed', value: 'failed', count: finQuery.data?.failed_payments?.length },
          { label: 'Refunds', value: 'refunds', count: finQuery.data?.refunds?.length },
        ]}
      />

      {tab === 'recon' ? (
        <>
          <Card>
            <Field label="Reconciliation date (IST)" value={date} onChangeText={setDate} placeholder="YYYY-MM-DD" />
            <Action compact secondary label="Load date" disabled={!/^\d{4}-\d{2}-\d{2}$/.test(date)} onPress={() => date === appliedDate ? void reconQuery.refetch() : setAppliedDate(date)} />
          </Card>
          <ReadResult query={reconQuery}>
            {(r) => (
              <StatGrid
                items={[
                  { label: 'Captured', value: money(r.captured_cents) },
                  { label: 'Refunds', value: money(r.refunds_cents) },
                  { label: 'Shipping', value: money(r.shipping_cents) },
                  { label: 'Commission', value: money(r.commission_cents) },
                  { label: 'Reversals', value: money(r.reversals_cents) },
                  { label: 'Payouts', value: money(r.payouts_cents) },
                  { label: 'Quoted -> Funded', value: `${r.quoted} -> ${r.funded}` },
                  { label: 'Payment started', value: r.payment_started },
                ]}
              />
            )}
          </ReadResult>
          <Card accent>
            <Subheading>Refund follow-up</Subheading>
            <Copy>Review the payment or return before authorizing a refund.</Copy>
            <View style={workspaceStyles.row}>
              <Action label="Payment reviews" onPress={() => router.push({ pathname: '/workspace/[section]', params: { section: 'paymentReviews' } })} />
              <Action secondary label="Returns queue" onPress={() => router.push({ pathname: '/workspace/[section]', params: { section: 'opsReturns' } })} />
            </View>
          </Card>
        </>
      ) : (
        <>
          <SearchField value={search} onChangeText={setSearch} placeholder="Filter by order # or provider ID" accessibilityLabel="Search finance records" />
          <ReadResult query={finQuery}>
            {(data) => {
              if (tab === 'ledger') {
                const list = !q
                  ? (data.ledger ?? [])
                  : (data.ledger ?? []).filter(
                      (e) =>
                        e.OrderNumber.toLowerCase().includes(q) ||
                        (e.ProviderPaymentID ?? '').toLowerCase().includes(q),
                    );
                return list.map((e) => (
                  <Card key={e.OrderID}>
                    <View style={workspaceStyles.between}>
                      <Text style={workspaceStyles.emphasis}>{e.OrderNumber}</Text>
                      <StatusBadge status={e.PaymentStatus} />
                    </View>
                    <DetailRow label="Amount" value={`${money(e.AmountCents)}${e.RefundedAmountCents > 0 ? ` · Refunded ${money(e.RefundedAmountCents)}` : ''}`} />
                    <DetailRow label="Provider" value={`${e.Provider || '—'} · ${e.ProviderPaymentID || '—'}`} />
                  </Card>
                ));
              }
              if (tab === 'failed') {
                const list = !q ? (data.failed_payments ?? []) : (data.failed_payments ?? []).filter((f) => f.order_number.toLowerCase().includes(q));
                return list.length ? (
                  list.map((f) => (
                    <Card key={f.id}>
                      <View style={workspaceStyles.between}>
                        <Text style={workspaceStyles.emphasis}>{f.order_number}</Text>
                        <StatusBadge status={f.status} />
                      </View>
                      <DetailRow label="Amount" value={money(f.amount_cents)} />
                      <DetailRow label="Failure" value={f.failure_code || f.provider} />
                    </Card>
                  ))
                ) : (
                  <Card>
                    <Copy>No failed payment attempts.</Copy>
                  </Card>
                );
              }
              const list = !q ? (data.refunds ?? []) : (data.refunds ?? []).filter((r) => r.order_number.toLowerCase().includes(q));
              return list.length ? (
                list.map((r) => (
                  <Card key={r.id}>
                    <View style={workspaceStyles.between}>
                      <Text style={workspaceStyles.emphasis}>{r.order_number}</Text>
                      <StatusBadge status={r.status} />
                    </View>
                    <DetailRow label="Refund" value={money(r.amount_cents)} />
                    {caseAge(r.created_at) ? <DetailRow label="Submitted" value={caseAge(r.created_at) + ' ago'} /> : null}
                    {r.provider_refund_id ? <DetailRow label="Gateway ID" value={r.provider_refund_id} /> : null}
                    <Copy>{r.reason}</Copy>
                  </Card>
                ))
              ) : (
                <Card>
                  <Copy>No refunds recorded yet.</Copy>
                </Card>
              );
            }}
          </ReadResult>
        </>
      )}

    </>
  );
}

export function PaymentReviewsScreen() {
  const { request } = useAccount();
  const [modal, setModal] = useState<{ c: OpsPaymentReview; action: 'approve' | 'refund' | 'retry_refund' } | null>(null);
  const [expectedRefundId, setExpectedRefundId] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');
  const query = useWorkspaceQuery<OpsPaymentReview[]>('/ops/payment-reviews');

  const act = async (reason: string) => {
    if (!modal) return;
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request(`/ops/payment-reviews/${modal.c.ID}/action`, {
        method: 'POST',
        body: {
          action: modal.action,
          reason,
          expected_refund_id: expectedRefundId.trim(),
        },
      });
      hapticSuccess();
      setNotice(`Applied ${statusLabel(modal.action)} on case #${modal.c.ID}.`);
      setModal(null);
      setExpectedRefundId('');
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Alert>{err}</Alert>
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={query} empty="No open payment review cases.">
        {(cases) =>
          cases.map((c) => {
            const st = c.Status.toLowerCase();
            const isClosed = st === 'resolved' || st === 'refunded' || st === 'closed';
            return (
              <Card key={c.ID}>
                <View style={workspaceStyles.between}>
                  <Text style={workspaceStyles.emphasis}>
                    Case #{c.ID} · {c.OrderNumber}
                  </Text>
                  <StatusBadge status={c.Status} />
                </View>
                {c.AmountCents ? <DetailRow label="Amount" value={money(c.AmountCents)} /> : null}
                {c.ProviderPaymentID ? <DetailRow label="Payment ID" value={c.ProviderPaymentID} /> : null}
                {c.OrderStatus ? <DetailRow label="Order status" value={statusLabel(c.OrderStatus)} /> : null}
                {c.RefundSubmissionState ? <DetailRow label="Refund state" value={statusLabel(c.RefundSubmissionState)} /> : null}
                {c.RefundID ? <DetailRow label="Refund ID" value={c.RefundID} /> : null}
                {c.Reason ? <Copy>{c.Reason}</Copy> : null}
                {!isClosed ? (
                  <View style={workspaceStyles.row}>
                    {c.CanApprove !== false ? (
                      <Action compact label="Approve payment" onPress={() => setModal({ c, action: 'approve' })} />
                    ) : null}
                    <Action compact secondary label="Refund" onPress={() => setModal({ c, action: 'refund' })} />
                    <Action
                      compact
                      secondary
                      label="Retry refund"
                      onPress={() => {
                        setExpectedRefundId(c.RefundID ?? '');
                        setModal({ c, action: 'retry_refund' });
                      }}
                    />
                  </View>
                ) : null}
              </Card>
            );
          })
        }
      </ReadResult>

      <ConfirmActionModal
        visible={!!modal}
        title={`${statusLabel(modal?.action ?? '')} · ${modal?.c.OrderNumber ?? ''}`}
        message="Provide an audit reason for this payment exception resolution."
        confirmLabel={modal ? statusLabel(modal.action) : 'Confirm'}
        danger={modal?.action === 'refund'}
        requireReason
        minReasonLength={4}
        busy={busy}
        extraContent={
          modal?.action === 'retry_refund' ? (
            <Field
              label="Expected Razorpay refund ID (if recovering uncertain)"
              value={expectedRefundId}
              onChangeText={setExpectedRefundId}
              placeholder="rfnd_..."
            />
          ) : undefined
        }
        onCancel={() => setModal(null)}
        onConfirm={(reason) => void act(reason)}
      />
    </>
  );
}

type PickedEvidence = { uri: string; name: string; mimeType: string };

export function SettlementsScreen() {
  const { account, request } = useAccount();
  const [createModal, setCreateModal] = useState(false);
  const [prepareRow, setPrepareRow] = useState<OpsSettlementRow | null>(null);
  const [transferRow, setTransferRow] = useState<OpsSettlementRow | null>(null);
  const [statusModal, setStatusModal] = useState<{ row: OpsSettlementRow; status: 'approved' | 'paid' | 'failed' } | null>(
    null,
  );

  const [holder, setHolder] = useState('');
  const [bank, setBank] = useState('');
  const [last4, setLast4] = useState('');
  const [routing, setRouting] = useState('');
  const [note, setNote] = useState('');
  const [bankRef, setBankRef] = useState('');
  const [transferDate, setTransferDate] = useState(new Date().toISOString().slice(0, 10));
  const [evidence, setEvidence] = useState<PickedEvidence | null>(null);
  const [verifiedCheck, setVerifiedCheck] = useState(false);

  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');
  const query = useWorkspaceQuery<OpsSettlementRow[]>('/ops/settlements');

  const pickPdf = async () => {
    const res = await DocumentPicker.getDocumentAsync({ type: 'application/pdf', copyToCacheDirectory: true });
    if (!res.canceled && res.assets[0]) {
      const a = res.assets[0];
      setEvidence({ uri: a.uri, name: a.name || 'evidence.pdf', mimeType: a.mimeType || 'application/pdf' });
    }
  };

  const pickImage = async () => {
    const res = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ['images'], quality: 0.85 });
    if (!res.canceled && res.assets[0]) {
      const a = res.assets[0];
      setEvidence({ uri: a.uri, name: a.fileName || 'evidence.jpg', mimeType: a.mimeType || 'image/jpeg' });
    }
  };

  const createBatch = async (reason: string) => {
    setBusy(true);
    setErr('');
    try {
      await request('/ops/settlements/create', { method: 'POST', body: { reason } });
      hapticSuccess();
      setNotice('Settlement batches created from open seller ledger entries.');
      setCreateModal(false);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const submitPrepare = async () => {
    if (!prepareRow || !evidence || holder.trim().length < 2 || bank.trim().length < 2 || last4.trim().length !== 4 || routing.trim().length < 4) {
      setErr('Recipient holder, bank, 4-digit account suffix, routing/IFSC, and evidence file are required.');
      return;
    }
    setBusy(true);
    setErr('');
    try {
      const form = new FormData();
      form.append('revision', String(prepareRow.revision));
      form.append('account_holder', holder.trim());
      form.append('bank_name', bank.trim());
      form.append('account_last4', last4.trim());
      form.append('routing_code', routing.trim());
      form.append('note', note.trim());
      form.append('evidence', { uri: evidence.uri, name: evidence.name, type: evidence.mimeType } as unknown as Blob);
      await request(`/ops/settlements/${prepareRow.id}/prepare`, { method: 'POST', body: form });
      hapticSuccess();
      setNotice(`Payee prepared for ${prepareRow.seller_name}.`);
      setPrepareRow(null);
      setEvidence(null);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const submitTransfer = async () => {
    if (!transferRow || !evidence || bankRef.trim().length < 4) {
      setErr('Bank reference (min 4 chars), transfer date, and proof file are required.');
      return;
    }
    setBusy(true);
    setErr('');
    try {
      const form = new FormData();
      form.append('revision', String(transferRow.revision));
      form.append('transfer_amount_cents', String(transferRow.net_cents));
      form.append('transfer_date', transferDate.trim());
      form.append('bank_reference', bankRef.trim());
      form.append('evidence', { uri: evidence.uri, name: evidence.name, type: evidence.mimeType } as unknown as Blob);
      await request(`/ops/settlements/${transferRow.id}/transfer`, { method: 'POST', body: form });
      hapticSuccess();
      setNotice(`Transfer proof uploaded for settlement #${transferRow.id}.`);
      setTransferRow(null);
      setEvidence(null);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const updateStatus = async () => {
    if (!statusModal) return;
    const { row, status } = statusModal;
    setBusy(true);
    setErr('');
    try {
      await request(`/ops/settlements/${row.id}/status`, {
        method: 'POST',
        body: {
          status,
          revision: row.revision,
          verified_payee: status === 'approved' ? verifiedCheck : false,
          verified_transfer: status === 'paid' ? verifiedCheck : false,
        },
      });
      hapticSuccess();
      setNotice(`Settlement #${row.id} marked ${statusLabel(status)}.`);
      setStatusModal(null);
      setVerifiedCheck(false);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const downloadEvidence = async (id: number, kind: 'payee' | 'transfer') => {
    setBusy(true);
    setErr('');
    try {
      const dir = new Directory(Paths.cache, 'settlement-evidence');
      if (!dir.exists) dir.create({ intermediates: true });
      const target = new File(dir, `settlement-${id}-${kind}`);
      const headers: Record<string, string> = {};
      if (account?.token) headers.Authorization = `Bearer ${account.token}`;
      await File.downloadFileAsync(`${catalogOrigin()}/api/v1/mobile/ops/settlements/${id}/evidence/${kind}`, target, {
        headers,
        idempotent: true,
      });
      await Sharing.shareAsync(target.uri);
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <SectionHeader
        title="Seller settlements"
        subtitle="Two-person control for bank payouts"
        right={<Action compact label="Create batches" onPress={() => setCreateModal(true)} />}
      />
      <Alert>{err}</Alert>
      <Alert tone="success">{notice}</Alert>

      <ReadResult query={query} empty="No settlements created yet.">
        {(rows) =>
          rows.map((s) => (
            <Card key={s.id}>
              <View style={workspaceStyles.between}>
                <View style={{ flex: 1, gap: 2 }}>
                  <Text style={workspaceStyles.emphasis}>
                    #{s.id} · {s.seller_name}
                  </Text>
                  <Text style={workspaceStyles.muted}>Rev {s.revision}</Text>
                </View>
                <StatusBadge status={s.status} />
              </View>
              <DetailRow label="Net payout" value={money(s.net_cents)} />
              <DetailRow label="Gross / Commission" value={`${money(s.gross_cents)} / ${money(s.commission_cents)}`} />
              {s.payee_holder ? (
                <DetailRow label="Payee" value={`${s.payee_holder} · ${s.payee_bank} ·•••${s.payee_last4}`} />
              ) : null}
              {s.bank_reference ? <DetailRow label="Bank reference" value={s.bank_reference} /> : null}
              <View style={workspaceStyles.row}>
                {s.status === 'pending' || s.status === 'approved' ? (
                  <Action
                    compact
                    secondary
                    label="Prepare payee"
                    onPress={() => {
                      setPrepareRow(s);
                      setHolder(s.payee_holder);
                      setBank(s.payee_bank);
                      setLast4(s.payee_last4);
                      setRouting(s.payee_routing);
                      setNote('');
                      setEvidence(null);
                    }}
                  />
                ) : null}
                {s.status === 'pending' && s.has_payee_evidence ? (
                  <Action
                    compact
                    label="Approve payee"
                    onPress={() => {
                      setVerifiedCheck(false);
                      setStatusModal({ row: s, status: 'approved' });
                    }}
                  />
                ) : null}
                {s.status === 'approved' && !s.has_transfer_evidence ? (
                  <Action
                    compact
                    label="Record transfer"
                    onPress={() => {
                      setTransferRow(s);
                      setBankRef('');
                      setTransferDate(new Date().toISOString().slice(0, 10));
                      setEvidence(null);
                    }}
                  />
                ) : null}
                {s.status === 'approved' && s.has_transfer_evidence ? (
                  <Action
                    compact
                    label="Mark paid"
                    onPress={() => {
                      setVerifiedCheck(false);
                      setStatusModal({ row: s, status: 'paid' });
                    }}
                  />
                ) : null}
                {s.status !== 'paid' && s.status !== 'failed' && !s.has_transfer_evidence ? (
                  <Action compact danger label="Mark failed" onPress={() => setStatusModal({ row: s, status: 'failed' })} />
                ) : null}
                {s.has_payee_evidence ? (
                  <Action compact secondary label="Payee proof" onPress={() => void downloadEvidence(s.id, 'payee')} />
                ) : null}
                {s.has_transfer_evidence ? (
                  <Action compact secondary label="Transfer proof" onPress={() => void downloadEvidence(s.id, 'transfer')} />
                ) : null}
              </View>
            </Card>
          ))
        }
      </ReadResult>

      <ConfirmActionModal
        visible={createModal}
        title="Create settlement batches"
        message="Group open settled ledger entries into pending payout batches per artisan studio."
        confirmLabel="Create batches"
        requireReason
        minReasonLength={4}
        busy={busy}
        onCancel={() => setCreateModal(false)}
        onConfirm={(reason) => void createBatch(reason)}
      />

      <SheetModal
        visible={prepareRow !== null}
        title={`Prepare payee · #${prepareRow?.id ?? ''}`}
        subtitle={prepareRow?.seller_name}
        onClose={() => setPrepareRow(null)}
      >
        <Field label="Account holder" value={holder} onChangeText={setHolder} />
        <Field label="Bank name" value={bank} onChangeText={setBank} />
        <Field label="Account last 4" value={last4} onChangeText={setLast4} keyboardType="number-pad" maxLength={4} />
        <Field label="IFSC / routing code" value={routing} onChangeText={setRouting} autoCapitalize="characters" />
        <Field label="Verification note" value={note} onChangeText={setNote} />
        <View style={workspaceStyles.row}>
          <Action compact secondary label="Attach PDF" onPress={() => void pickPdf()} />
          <Action compact secondary label="Attach photo" onPress={() => void pickImage()} />
        </View>
        {evidence ? <Copy>Selected: {evidence.name}</Copy> : null}
        <Action label={busy ? 'Uploading…' : 'Save payee & evidence'} disabled={busy} onPress={() => void submitPrepare()} />
      </SheetModal>

      <SheetModal
        visible={transferRow !== null}
        title={`Record transfer · #${transferRow?.id ?? ''}`}
        subtitle={transferRow ? `Net payout: ${money(transferRow.net_cents)}` : undefined}
        onClose={() => setTransferRow(null)}
      >
        <Field label="Transfer date (YYYY-MM-DD)" value={transferDate} onChangeText={setTransferDate} />
        <Field label="Bank / UTR reference" value={bankRef} onChangeText={setBankRef} />
        <View style={workspaceStyles.row}>
          <Action compact secondary label="Attach PDF" onPress={() => void pickPdf()} />
          <Action compact secondary label="Attach photo" onPress={() => void pickImage()} />
        </View>
        {evidence ? <Copy>Selected: {evidence.name}</Copy> : null}
        <Action label={busy ? 'Uploading…' : 'Save transfer proof'} disabled={busy} onPress={() => void submitTransfer()} />
      </SheetModal>

      <ConfirmActionModal
        visible={statusModal !== null}
        title={`${statusLabel(statusModal?.status ?? '')} settlement #${statusModal?.row.id ?? ''}`}
        message="Dual-control requires a second reviewer distinct from the preparer."
        confirmLabel={statusModal ? statusLabel(statusModal.status) : 'Confirm'}
        danger={statusModal?.status === 'failed'}
        confirmDisabled={statusModal?.status !== 'failed' && !verifiedCheck}
        busy={busy}
        extraContent={
          statusModal && statusModal.status !== 'failed' ? (
            <View style={workspaceStyles.between}>
              <Text style={workspaceStyles.emphasis}>
                {statusModal.status === 'approved' ? 'I verified the payee evidence' : 'I verified the bank transfer proof'}
              </Text>
              <Switch value={verifiedCheck} onValueChange={setVerifiedCheck} trackColor={{ true: colors.forest }} />
            </View>
          ) : undefined
        }
        onCancel={() => setStatusModal(null)}
        onConfirm={() => void updateStatus()}
      />
    </>
  );
}

type BrandResult = { Records: { ID: string; Name: string }[] };
type CouponRow = {
  id: number;
  code: string;
  name: string;
  discount_type: string;
  discount_value: number;
  usage_limit?: number | null;
  usage_count: number;
  active: boolean;
};

export function BrandsAndCouponsScreen({ mode = 'brands' }: { mode?: 'brands' | 'coupons' } = {}) {
  const { request } = useAccount();
  const [tab, setTab] = useState<'brands' | 'coupons'>(mode);
  const [search, setSearch] = useState('');
  const [brandModal, setBrandModal] = useState<{ mode: 'create' | 'edit'; slug: string; name: string } | null>(null);
  const [brandSlug, setBrandSlug] = useState('');
  const [brandName, setBrandName] = useState('');
  const [brandReason, setBrandReason] = useState('');
  const [deleteBrandSlug, setDeleteBrandSlug] = useState<string | null>(null);

  const [couponModal, setCouponModal] = useState(false);
  const [cCode, setCCode] = useState('');
  const [cName, setCName] = useState('');
  const [cType, setCType] = useState<'percentage' | 'fixed' | 'free_shipping'>('percentage');
  const [cVal, setCVal] = useState('');
  const [cLimit, setCLimit] = useState('');

  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');

  const brandsQuery = useWorkspaceQuery<BrandResult>('/ops/brands');
  const couponsQuery = useWorkspaceQuery<CouponRow[]>('/ops/coupons');

  const openBrandModal = (next: { mode: 'create' | 'edit'; slug: string; name: string }) => {
    setBrandSlug(next.slug);
    setBrandName(next.name);
    setBrandReason('');
    setBrandModal(next);
  };

  const saveBrand = async () => {
    if (!brandModal || !brandName.trim()) return;
    setBusy(true);
    setErr('');
    try {
      if (brandModal.mode === 'create') {
        await request('/ops/brands', {
          method: 'POST',
          body: { slug: brandSlug.trim(), name: brandName.trim(), reason: brandReason.trim() || 'Created brand' },
        });
      } else {
        await request(`/ops/brands/${encodeURIComponent(brandModal.slug)}`, {
          method: 'PATCH',
          body: { name: brandName.trim(), reason: brandReason.trim() || 'Updated brand' },
        });
      }
      hapticSuccess();
      setBrandModal(null);
      setNotice('Brand saved.');
      await brandsQuery.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const confirmDeleteBrand = async () => {
    if (!deleteBrandSlug) return;
    setBusy(true);
    setErr('');
    try {
      await request(`/ops/brands/${encodeURIComponent(deleteBrandSlug)}`, { method: 'DELETE' });
      hapticSuccess();
      setDeleteBrandSlug(null);
      setNotice('Brand deleted.');
      await brandsQuery.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const createCoupon = async () => {
    const rawNum = Number(cVal) || 0;
    const discountValue = cType === 'fixed' ? Math.round(rawNum * 100) : cType === 'percentage' ? Math.round(rawNum) : 0;
    const limitNum = Number.parseInt(cLimit, 10);
    setBusy(true);
    setErr('');
    try {
      await request('/ops/coupons', {
        method: 'POST',
        body: {
          code: cCode.trim().toUpperCase(),
          name: cName.trim() || cCode.trim().toUpperCase(),
          discount_type: cType,
          discount_value: discountValue,
          usage_limit: Number.isFinite(limitNum) && limitNum > 0 ? limitNum : null,
        },
      });
      hapticSuccess();
      setCouponModal(false);
      setCCode('');
      setCName('');
      setCVal('');
      setCLimit('');
      setNotice('Coupon created.');
      await couponsQuery.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const toggleCoupon = async (c: CouponRow, active: boolean) => {
    setErr('');
    try {
      await request(`/ops/coupons/${c.id}`, { method: 'PATCH', body: { active } });
      hapticSuccess();
      await couponsQuery.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    }
  };

  const q = search.trim().toLowerCase();

  return (
    <>
      <SectionHeader
        title="Brands & coupons"
        right={
          <Action
            compact
            label={tab === 'brands' ? 'New brand' : 'New coupon'}
            onPress={() => {
              if (tab === 'brands') openBrandModal({ mode: 'create', slug: '', name: '' });
              else setCouponModal(true);
            }}
          />
        }
      />
      <ChipBar
        value={tab}
        onChange={setTab}
        options={[
          { label: 'Brands', value: 'brands', count: brandsQuery.data?.Records?.length },
          { label: 'Coupons', value: 'coupons', count: couponsQuery.data?.length },
        ]}
      />
      <SearchField
        value={search}
        onChangeText={setSearch}
        placeholder={tab === 'brands' ? 'Filter brands by name or slug' : 'Filter coupons by code or name'}
        accessibilityLabel="Search brands and coupons"
      />
      <Alert>{err}</Alert>
      <Alert tone="success">{notice}</Alert>

      {tab === 'brands' ? (
        <ReadResult query={brandsQuery}>
          {({ Records }) => {
            const list = !q
              ? Records ?? []
              : (Records ?? []).filter((b) => b.Name.toLowerCase().includes(q) || String(b.ID).toLowerCase().includes(q));
            return list.map((b) => (
              <Card key={b.ID}>
                <View style={workspaceStyles.between}>
                  <View style={{ flex: 1, gap: 2 }}>
                    <Text style={workspaceStyles.emphasis}>{b.Name}</Text>
                    <Text style={workspaceStyles.muted}>{b.ID}</Text>
                  </View>
                  <View style={workspaceStyles.row}>
                    <Action compact secondary label="Edit" onPress={() => openBrandModal({ mode: 'edit', slug: b.ID, name: b.Name })} />
                    <Action compact danger label="Delete" onPress={() => setDeleteBrandSlug(b.ID)} />
                  </View>
                </View>
              </Card>
            ));
          }}
        </ReadResult>
      ) : (
        <ReadResult query={couponsQuery} empty="No coupons configured.">
          {(list) => {
            const filtered = !q
              ? list
              : list.filter((c) => c.code.toLowerCase().includes(q) || c.name.toLowerCase().includes(q));
            return filtered.map((c) => (
              <Card key={c.id}>
                <View style={workspaceStyles.between}>
                  <View style={{ flex: 1, gap: 2 }}>
                    <Text style={workspaceStyles.emphasis}>
                      {c.code} · {c.name}
                    </Text>
                    <Text style={workspaceStyles.muted}>
                      {c.discount_type === 'percentage'
                        ? `${c.discount_value}% off`
                        : c.discount_type === 'fixed'
                          ? `${money(c.discount_value)} off`
                          : 'Free shipping'}
                      {c.usage_limit ? ` · ${c.usage_count}/${c.usage_limit} uses` : ` · ${c.usage_count} uses`}
                    </Text>
                  </View>
                  <Switch value={c.active} onValueChange={(v) => void toggleCoupon(c, v)} trackColor={{ true: colors.forest }} />
                </View>
              </Card>
            ));
          }}
        </ReadResult>
      )}

      <SheetModal
        visible={brandModal !== null}
        title={brandModal?.mode === 'create' ? 'New brand' : `Edit ${brandModal?.slug ?? 'brand'}`}
        onClose={() => setBrandModal(null)}
      >
        {brandModal?.mode === 'create' ? (
          <Field label="Slug" value={brandSlug} onChangeText={setBrandSlug} autoCapitalize="none" placeholder="kutch-loom" />
        ) : null}
        <Field label="Brand name" value={brandName} onChangeText={setBrandName} />
        <Field label="Audit reason" value={brandReason} onChangeText={setBrandReason} />
        <Action label={busy ? 'Saving…' : 'Save brand'} disabled={busy} onPress={() => void saveBrand()} />
      </SheetModal>

      <ConfirmActionModal
        visible={deleteBrandSlug !== null}
        title={`Delete brand ${deleteBrandSlug ?? ''}?`}
        message="Brands still attached to products cannot be deleted."
        confirmLabel="Delete brand"
        danger
        busy={busy}
        onCancel={() => setDeleteBrandSlug(null)}
        onConfirm={() => void confirmDeleteBrand()}
      />

      <SheetModal visible={couponModal} title="New promotional coupon" onClose={() => setCouponModal(false)}>
        <Field label="Coupon code" value={cCode} onChangeText={setCCode} autoCapitalize="characters" placeholder="CRAFT15" />
        <Field label="Promotion name" value={cName} onChangeText={setCName} placeholder="Monsoon Craft Festival" />
        <ChipBar
          value={cType}
          onChange={setCType}
          options={[
            { label: 'Percent %', value: 'percentage' },
            { label: 'Fixed ₹', value: 'fixed' },
            { label: 'Free ship', value: 'free_shipping' },
          ]}
        />
        {cType !== 'free_shipping' ? (
          <Field
            label={cType === 'percentage' ? 'Percentage off (e.g. 15)' : 'Discount amount in ₹ (e.g. 250)'}
            value={cVal}
            onChangeText={setCVal}
            keyboardType="numeric"
          />
        ) : null}
        <Field label="Usage limit (optional)" value={cLimit} onChangeText={setCLimit} keyboardType="number-pad" placeholder="Leave blank for unlimited" />
        <Action label={busy ? 'Creating…' : 'Create coupon'} disabled={busy} onPress={() => void createCoupon()} />
      </SheetModal>
    </>
  );
}

type AdminCustomerRow = {
  ID: number;
  DisplayName: string;
  EmailMasked: string;
  Status: string;
  OrderCount: number;
  CreatedAt?: string;
};

export function CustomersDirectoryScreen() {
  const [search, setSearch] = useState('');
  const [limit, setLimit] = useState(30);
  const query = useWorkspaceQuery<AdminCustomerRow[]>('/ops/customers');
  const q = search.trim().toLowerCase();

  return (
    <>
      <SearchField value={search} onChangeText={setSearch} placeholder="Filter customer name or masked email" accessibilityLabel="Search customers" />
      <ReadResult query={query} empty="No customer accounts found.">
        {(rows) => {
          const filtered = !q
            ? rows
            : rows.filter((c) => c.DisplayName.toLowerCase().includes(q) || c.EmailMasked.toLowerCase().includes(q));
          const visible = filtered.slice(0, limit);
          return (
            <>
              {visible.map((c) => (
                <Card key={c.ID}>
                  <View style={workspaceStyles.between}>
                    <View style={{ flex: 1, gap: 2 }}>
                      <Text style={workspaceStyles.emphasis}>{c.DisplayName}</Text>
                      <Text style={workspaceStyles.muted}>{c.EmailMasked}</Text>
                    </View>
                    <StatusBadge status={c.Status} />
                  </View>
                  <DetailRow label="Orders placed" value={c.OrderCount} />
                  {c.CreatedAt ? <DetailRow label="Joined" value={c.CreatedAt.slice(0, 10)} /> : null}
                </Card>
              ))}
              {filtered.length > visible.length ? (
                <Action
                  secondary
                  label={`Show more (${filtered.length - visible.length} remaining)`}
                  onPress={() => setLimit((n) => n + 30)}
                />
              ) : null}
            </>
          );
        }}
      </ReadResult>
    </>
  );
}
