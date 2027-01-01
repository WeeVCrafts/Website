import { useMutation, useQueryClient } from '@tanstack/react-query';
import * as DocumentPicker from 'expo-document-picker';
import { Directory, File, Paths } from 'expo-file-system';
import * as ImagePicker from 'expo-image-picker';
import { router, useLocalSearchParams } from 'expo-router';
import * as Sharing from 'expo-sharing';
import { useState } from 'react';
import { Pressable, Text, View } from 'react-native';
import { catalogOrigin } from '@/api/catalog';
import type {
  Address,
  SupportAttachment,
  SupportMessage,
  SupportTicket,
  WishlistItem,
} from '@/api/customer';
import { cleanDisplayText, formatDisplayBrand } from '@/i18n';
import { money } from '@/features/catalog/catalog-grid';
import { ProductMedia } from '@/features/catalog/product-media';
import { hapticError, hapticLight, hapticSuccess } from '@/platform/haptics';
import { colors, fonts } from '@/ui/theme';
import { useAccount, useWorkspaceQuery } from './session';
import {
  Action,
  Alert,
  Card,
  ChipBar,
  ConfirmActionModal,
  Copy,
  Field,
  ReadResult,
  SheetModal,
  StatusBadge,
  Subheading,
  workspaceStyles,
} from './ui';

export function WishlistScreen() {
  const { account, preferredLanguage, request } = useAccount();
  const client = useQueryClient();
  const query = useWorkspaceQuery<WishlistItem[]>('/customer/wishlist');
  const [busyId, setBusyId] = useState<number | null>(null);
  const [error, setError] = useState('');

  const remove = async (productId: number) => {
    setBusyId(productId);
    setError('');
    try {
      await request(`/customer/wishlist/${productId}`, { method: 'DELETE' });
      hapticSuccess();
      void client.invalidateQueries({ queryKey: ['customer-wishlist-preview'] });
      await query.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusyId(null);
    }
  };

  const addToBag = async (productId: number, variantId: number) => {
    setBusyId(productId);
    setError('');
    try {
      await request('/cart/items', { method: 'POST', body: { variant_id: variantId, quantity: 1 } });
      hapticSuccess();
      void client.invalidateQueries({ queryKey: ['cart', account?.generation] });
      router.push({ pathname: '/workspace/[section]', params: { section: 'cart' } });
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusyId(null);
    }
  };

  const savedItems = query.data ?? [];

  return (
    <>
      {savedItems.length > 0 ? (
        <View style={{ flexDirection: 'row', justifyContent: 'flex-end' }}>
          <Text style={[workspaceStyles.muted, { fontFamily: fonts.strong }]}>
            {savedItems.length} {savedItems.length === 1 ? 'item' : 'items'}
          </Text>
        </View>
      ) : null}
      <Alert>{error}</Alert>
      <ReadResult query={query} empty="You haven't saved any items yet.">
        {(items) =>
          items.map((item) => {
            const busy = busyId === item.product_id;
            const currency = item.currency === 'USD' ? 'USD' : 'INR';
            const hasDiscount = Boolean(
              item.has_compare_at && item.compare_at_cents && item.compare_at_cents > item.price_cents,
            );
            const pct = hasDiscount && item.compare_at_cents
              ? Math.round(((item.compare_at_cents - item.price_cents) / item.compare_at_cents) * 100)
              : 0;
            const inStock = (item.available ?? 1) > 0;
            return (
              <Card key={item.product_id}>
                <View style={{ flexDirection: 'row', gap: 14, alignItems: 'flex-start' }}>
                  <Pressable
                    accessibilityRole="button"
                    accessibilityLabel={`View ${cleanDisplayText(item.name)}`}
                    onPress={() => {
                      hapticLight();
                      router.push({ pathname: '/products/[slug]', params: { slug: item.slug } });
                    }}
                    style={{ width: 104, flexShrink: 0 }}
                  >
                    <ProductMedia path={item.image_url} aspectRatio={0.88} fit="contain" padding={4} />
                  </Pressable>
                  <View style={{ flex: 1, gap: 5 }}>
                    {item.brand ? (
                      <Text style={{ fontFamily: fonts.body, fontSize: 12.5, color: colors.muted }} numberOfLines={1}>
                        {formatDisplayBrand(item.brand)}
                      </Text>
                    ) : null}
                    <Pressable
                      accessibilityRole="button"
                      onPress={() => {
                        hapticLight();
                        router.push({ pathname: '/products/[slug]', params: { slug: item.slug } });
                      }}
                    >
                      <Text style={{ fontFamily: fonts.strong, fontSize: 16, lineHeight: 21, color: colors.ink }} numberOfLines={2}>
                        {cleanDisplayText(item.name)}
                      </Text>
                    </Pressable>
                    <View style={{ flexDirection: 'row', alignItems: 'baseline', flexWrap: 'wrap', gap: 6, marginTop: 2 }}>
                      <Text style={{ fontFamily: fonts.strong, fontSize: 17, color: colors.ink }}>
                        {money(item.price_cents, preferredLanguage, currency)}
                      </Text>
                      {hasDiscount && item.compare_at_cents ? (
                        <Text
                          style={{
                            fontFamily: fonts.body,
                            fontSize: 13,
                            color: colors.muted,
                            textDecorationLine: 'line-through',
                          }}
                        >
                          {money(item.compare_at_cents, preferredLanguage, currency)}
                        </Text>
                      ) : null}
                      {pct >= 5 ? (
                        <Text style={{ fontFamily: fonts.strong, fontSize: 12.5, color: colors.clay }}>
                          {pct}% off
                        </Text>
                      ) : null}
                    </View>
                    <View style={{ flexDirection: 'row', alignItems: 'center', gap: 6, marginTop: 1 }}>
                      <View
                        style={{
                          width: 7,
                          height: 7,
                          borderRadius: 4,
                          backgroundColor: inStock ? '#1B6B46' : colors.clay,
                        }}
                      />
                      <Text
                        style={{
                          fontFamily: fonts.strong,
                          fontSize: 12.5,
                          color: inStock ? '#1B6B46' : colors.clay,
                        }}
                      >
                        {inStock ? 'In stock' : 'Sold out'}
                      </Text>
                    </View>
                    <View style={[workspaceStyles.row, { marginTop: 6 }]}>
                      {item.variant_id && inStock ? (
                        <Action
                          label={busy ? 'Adding…' : 'Move to bag'}
                          compact
                          disabled={busy}
                          onPress={() => void addToBag(item.product_id, item.variant_id!)}
                        />
                      ) : (
                        <Action
                          label="View craft"
                          compact
                          disabled={busy}
                          onPress={() => router.push({ pathname: '/products/[slug]', params: { slug: item.slug } })}
                        />
                      )}
                      <Action
                        label={busy ? 'Removing…' : 'Remove'}
                        secondary
                        compact
                        disabled={busy}
                        onPress={() => void remove(item.product_id)}
                      />
                    </View>
                  </View>
                </View>
              </Card>
            );
          })
        }
      </ReadResult>
    </>
  );
}

export function FollowedMakersScreen() {
  const { request } = useAccount();
  const query = useWorkspaceQuery<{ id: number; name: string; location: string; product_count: number }[]>('/customer/following');
  const [busyId, setBusyId] = useState<number | null>(null);
  const [error, setError] = useState('');

  const unfollow = async (makerId: number) => {
    setBusyId(makerId);
    setError('');
    try {
      await request(`/customer/following/${makerId}`, { method: 'DELETE' });
      hapticSuccess();
      await query.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusyId(null);
    }
  };

  return (
    <>
      <Alert>{error}</Alert>
      <ReadResult query={query} empty="You are not following any artisan studios yet.">
        {(makers) =>
          makers.map((m) => (
            <Card key={m.id}>
              <Text style={workspaceStyles.emphasis}>{m.name}</Text>
              <Copy>{m.location ? `${m.location} · ` : ''}{m.product_count} products</Copy>
              <Action
                label={busyId === m.id ? 'Updating…' : 'Unfollow'}
                secondary
                compact
                disabled={busyId === m.id}
                onPress={() => void unfollow(m.id)}
              />
            </Card>
          ))
        }
      </ReadResult>
    </>
  );
}

export function AddressesScreen() {
  const { request } = useAccount();
  const query = useWorkspaceQuery<Address[]>('/customer/addresses');
  const [modalOpen, setModalOpen] = useState(false);
  const [editId, setEditId] = useState<number | null>(null);
  const [deleteAddr, setDeleteAddr] = useState<Address | null>(null);
  const [recipientName, setRecipientName] = useState('');
  const [phone, setPhone] = useState('');
  const [line1, setLine1] = useState('');
  const [line2, setLine2] = useState('');
  const [city, setCity] = useState('');
  const [stateName, setStateName] = useState('');
  const [postalCode, setPostalCode] = useState('');
  const [countryCode, setCountryCode] = useState('IN');
  const [error, setError] = useState('');

  const openNew = () => {
    setEditId(null);
    setRecipientName('');
    setPhone('');
    setLine1('');
    setLine2('');
    setCity('');
    setStateName('');
    setPostalCode('');
    setCountryCode('IN');
    setModalOpen(true);
  };

  const openEdit = (addr: Address) => {
    setEditId(addr.id);
    setRecipientName(addr.recipient_name);
    setPhone(addr.phone);
    setLine1(addr.line1);
    setLine2(addr.line2);
    setCity(addr.city);
    setStateName(addr.state);
    setPostalCode(addr.postal_code);
    setCountryCode(addr.country_code || 'IN');
    setModalOpen(true);
  };

  const save = useMutation({
    mutationFn: () =>
      request(editId ? `/customer/addresses/${editId}` : '/customer/addresses', {
        method: editId ? 'PATCH' : 'POST',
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
      }),
    onSuccess: () => {
      hapticSuccess();
      setModalOpen(false);
      setEditId(null);
      void query.refetch();
    },
    onError: (e: Error) => {
      hapticError();
      setError(e.message);
    },
  });

  return (
    <>
      <Alert>{error}</Alert>
      <Action label="Add new address" onPress={openNew} />

      <ReadResult query={query} empty="No saved addresses yet.">
        {(addresses) =>
          addresses.map((addr) => (
            <Card key={addr.id}>
              <Text style={workspaceStyles.emphasis}>{addr.recipient_name}</Text>
              <Copy>
                {addr.line1}
                {addr.line2 ? `, ${addr.line2}` : ''}, {addr.city}, {addr.state} {addr.postal_code}
              </Copy>
              <Text style={workspaceStyles.muted}>{addr.phone}</Text>
              <View style={workspaceStyles.row}>
                <Action label="Edit" secondary compact onPress={() => openEdit(addr)} />
                <Action label="Delete" danger compact onPress={() => setDeleteAddr(addr)} />
              </View>
            </Card>
          ))
        }
      </ReadResult>

      <SheetModal visible={modalOpen} title={editId ? 'Edit address' : 'New delivery address'} onClose={() => setModalOpen(false)}>
        <Field label="Recipient name" value={recipientName} onChangeText={setRecipientName} />
        <Field label="Phone" value={phone} onChangeText={setPhone} keyboardType="phone-pad" />
        <Field label="Address line 1" value={line1} onChangeText={setLine1} />
        <Field label="Address line 2 (optional)" value={line2} onChangeText={setLine2} />
        <Field label="City" value={city} onChangeText={setCity} />
        <Field label="State" value={stateName} onChangeText={setStateName} />
        <Field label="Country code (IN or US)" value={countryCode} onChangeText={setCountryCode} autoCapitalize="characters" maxLength={2} />
        <Field label="PIN / ZIP code" value={postalCode} onChangeText={setPostalCode} keyboardType="number-pad" maxLength={10} />
        <Action label={save.isPending ? 'Saving…' : 'Save address'} disabled={save.isPending} onPress={() => save.mutate()} />
      </SheetModal>

      <ConfirmActionModal
        visible={deleteAddr !== null}
        title="Delete delivery address?"
        message={`Remove ${deleteAddr?.recipient_name ?? ''}'s address (${deleteAddr?.postal_code ?? ''})?`}
        confirmLabel="Delete"
        danger
        onCancel={() => setDeleteAddr(null)}
        onConfirm={() => {
          if (!deleteAddr) return;
          const id = deleteAddr.id;
          setDeleteAddr(null);
          void request(`/customer/addresses/${id}`, { method: 'DELETE' }).then(() => query.refetch());
        }}
      />
    </>
  );
}

export function ReturnsScreen() {
  const query = useWorkspaceQuery<{
    legacy_returns: { id: number; order_number: string; status: string; reason: string; amount_cents: number }[];
    claims_and_requests?: {
      Rows?: {
        ID: number;
        OrderID?: number;
        Number?: string;
        Kind?: string;
        Item?: string;
        Seller?: string;
        Status: string;
        Reason: string;
        AmountCents?: number;
        AmountKnown?: boolean;
      }[];
    } | null;
  }>('/customer/returns');

  return (
    <ReadResult query={query}>
      {({ legacy_returns, claims_and_requests }) => {
        const claims = claims_and_requests?.Rows ?? [];
        if (!legacy_returns.length && !claims.length) {
          return (
            <Card>
              <Copy>No return requests or claims yet.</Copy>
            </Card>
          );
        }
        return (
          <>
            {legacy_returns.map((r) => (
              <Card key={`r-${r.id}`}>
                <View style={workspaceStyles.between}>
                  <Text style={workspaceStyles.emphasis}>{r.order_number}</Text>
                  <StatusBadge status={r.status} />
                </View>
                <Copy>{r.reason}</Copy>
                <Text style={workspaceStyles.muted}>{money(r.amount_cents)}</Text>
              </Card>
            ))}
            {claims.map((c) => (
              <Card key={`c-${c.Kind ?? 'req'}-${c.ID}`}>
                <View style={workspaceStyles.between}>
                  <Text style={workspaceStyles.emphasis}>{c.Number || `Request #${c.ID}`}</Text>
                  <StatusBadge status={c.Status} />
                </View>
                {c.Item ? <Copy>{c.Item}{c.Seller ? ` · ${c.Seller}` : ''}</Copy> : null}
                <Copy>{c.Kind ? `${c.Kind.replace(/_/g, ' ')} · ` : ''}{c.Reason}</Copy>
                {c.AmountKnown && c.AmountCents ? <Text style={workspaceStyles.muted}>{money(c.AmountCents)}</Text> : null}
              </Card>
            ))}
          </>
        );
      }}
    </ReadResult>
  );
}

export function PaymentsScreen() {
  const query = useWorkspaceQuery<{
    payments: { order_number: string; provider: string; status: string; amount_cents: number; created_at: string }[];
    store_credit_cents: number;
    store_credit_history: { id: number; kind: string; amount_cents: number; order_number: string }[];
  }>('/customer/payments');

  return (
    <ReadResult query={query}>
      {({ payments, store_credit_cents, store_credit_history }) => (
        <>
          <Card accent>
            <Subheading>Available store credit</Subheading>
            <Text style={workspaceStyles.emphasis}>{money(store_credit_cents)}</Text>
            {store_credit_history.map((h) => (
              <Text key={h.id} style={workspaceStyles.muted}>
                {h.kind} · {money(h.amount_cents)} {h.order_number ? `(${h.order_number})` : ''}
              </Text>
            ))}
          </Card>
          <Subheading>Recent payments</Subheading>
          {payments.length === 0 ? (
            <Card>
              <Copy>No payment attempts recorded yet.</Copy>
            </Card>
          ) : (
            payments.map((p, idx) => (
              <Card key={`${p.order_number}-${idx}`}>
                <View style={workspaceStyles.between}>
                  <Text style={workspaceStyles.emphasis}>{p.order_number}</Text>
                  <StatusBadge status={p.status} />
                </View>
                <Copy>{money(p.amount_cents)} · {p.provider}</Copy>
                <Text style={workspaceStyles.muted}>{new Date(p.created_at).toLocaleString()}</Text>
              </Card>
            ))
          )}
        </>
      )}
    </ReadResult>
  );
}

export function ReviewsScreen() {
  const { request } = useAccount();
  const query = useWorkspaceQuery<{
    eligible: { order_id: number; order_number: string; product_id: number; product_name: string }[];
    submitted: { id: number; product_name: string; rating: number; title: string; body: string; status: string }[];
  }>('/customer/reviews');

  const [target, setTarget] = useState<{ order_id: number; product_id: number; product_name: string } | null>(null);
  const [rating, setRating] = useState(5);
  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const [photo, setPhoto] = useState<ImagePicker.ImagePickerAsset | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const pickPhoto = async () => {
    const perm = await ImagePicker.requestMediaLibraryPermissionsAsync();
    if (!perm.granted) return;
    const res = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ['images'], quality: 0.85 });
    if (!res.canceled && res.assets[0]) setPhoto(res.assets[0]);
  };

  const submitReview = async () => {
    if (!target) return;
    setBusy(true);
    setError('');
    try {
      if (photo) {
        const form = new FormData();
        form.append('order_id', String(target.order_id));
        form.append('product_id', String(target.product_id));
        form.append('rating', String(rating));
        form.append('title', title.trim());
        form.append('body', body.trim());
        form.append('photos', {
          uri: photo.uri,
          name: photo.fileName || 'review.jpg',
          type: photo.mimeType || 'image/jpeg',
        } as unknown as Blob);
        await request('/customer/reviews', { method: 'POST', body: form });
      } else {
        await request('/customer/reviews', {
          method: 'POST',
          body: {
            order_id: target.order_id,
            product_id: target.product_id,
            rating,
            title: title.trim(),
            body: body.trim(),
          },
        });
      }
      hapticSuccess();
      setTarget(null);
      setTitle('');
      setBody('');
      setPhoto(null);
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
      {target ? (
        <Card accent>
          <Subheading>Review {target.product_name}</Subheading>
          <ChipBar
            value={String(rating)}
            onChange={(v) => setRating(Number(v))}
            options={['5', '4', '3', '2', '1'].map((n) => ({ label: `${n} ★`, value: n }))}
          />
          <Field label="Title" value={title} onChangeText={setTitle} />
          <Field label="Your review (min 10 chars)" value={body} onChangeText={setBody} multiline />
          <View style={workspaceStyles.row}>
            <Action label={photo ? 'Photo attached ✓' : 'Attach photo'} secondary compact onPress={() => void pickPhoto()} />
            <Action label="Cancel" secondary compact onPress={() => setTarget(null)} />
            <Action label={busy ? 'Submitting…' : 'Submit'} compact disabled={busy} onPress={() => void submitReview()} />
          </View>
        </Card>
      ) : null}

      <ReadResult query={query}>
        {({ eligible, submitted }) => (
          <>
            <Subheading>Ready to review</Subheading>
            {eligible.length === 0 ? (
              <Card>
                <Copy>No pending verified purchases to review.</Copy>
              </Card>
            ) : (
              eligible.map((item) => (
                <Card key={`${item.order_id}-${item.product_id}`}>
                  <Text style={workspaceStyles.emphasis}>{item.product_name}</Text>
                  <Text style={workspaceStyles.muted}>Order {item.order_number}</Text>
                  <Action label="Write review" secondary compact onPress={() => setTarget(item)} />
                </Card>
              ))
            )}
            <Subheading>Submitted reviews</Subheading>
            {submitted.map((r) => (
              <Card key={r.id}>
                <View style={workspaceStyles.between}>
                  <Text style={workspaceStyles.emphasis}>{r.product_name}</Text>
                  <StatusBadge status={r.status} />
                </View>
                <Copy>{r.rating} ★ · {r.title}</Copy>
                <Text style={workspaceStyles.muted}>{r.body}</Text>
              </Card>
            ))}
          </>
        )}
      </ReadResult>
    </>
  );
}

export function CustomerSupportScreen() {
  const { request } = useAccount();
  const { ticketId, orderNumber: initialOrder } = useLocalSearchParams<{ ticketId?: string; orderNumber?: string }>();
  const query = useWorkspaceQuery<SupportTicket[]>('/customer/support');
  const [creating, setCreating] = useState(!!initialOrder);
  const [orderNumber, setOrderNumber] = useState(initialOrder ?? '');
  const [subject, setSubject] = useState('');
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  if (ticketId) {
    return <CustomerTicketDetail ticketId={ticketId} />;
  }

  const submit = async () => {
    setBusy(true);
    setError('');
    try {
      const created = await request<SupportTicket>('/customer/support', {
        method: 'POST',
        body: { order_number: orderNumber.trim(), subject: subject.trim(), message: message.trim() },
      });
      hapticSuccess();
      setCreating(false);
      setSubject('');
      setMessage('');
      await query.refetch();
      router.push({
        pathname: '/workspace/[section]',
        params: { section: 'customerSupport', ticketId: String(created.id) },
      });
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <Alert>{error}</Alert>
      {!creating ? <Action label="New support request" onPress={() => setCreating(true)} /> : null}
      {creating ? (
        <Card>
          <Subheading>Ask customer support</Subheading>
          <Field label="Order number (optional)" value={orderNumber} onChangeText={setOrderNumber} />
          <Field label="Subject" value={subject} onChangeText={setSubject} />
          <Field label="Message (min 10 chars)" value={message} onChangeText={setMessage} multiline />
          <View style={workspaceStyles.row}>
            <Action label="Cancel" secondary onPress={() => setCreating(false)} />
            <Action label={busy ? 'Sending…' : 'Send request'} disabled={busy} onPress={() => void submit()} />
          </View>
        </Card>
      ) : null}

      <ReadResult query={query} empty="You have no support tickets yet.">
        {(tickets) =>
          tickets.map((t) => (
            <Card key={t.id}>
              <View style={workspaceStyles.between}>
                <Text style={workspaceStyles.emphasis}>{t.subject}</Text>
                <StatusBadge status={t.status} />
              </View>
              <Text style={workspaceStyles.muted}>
                {t.ticket_number}
                {t.order_number ? ` · ${t.order_number}` : ''}
              </Text>
              <Action
                label="Open conversation"
                secondary
                compact
                onPress={() =>
                  router.push({
                    pathname: '/workspace/[section]',
                    params: { section: 'customerSupport', ticketId: String(t.id) },
                  })
                }
              />
            </Card>
          ))
        }
      </ReadResult>
    </>
  );
}

function CustomerTicketDetail({ ticketId }: { ticketId: string }) {
  const { account, request } = useAccount();
  const query = useWorkspaceQuery<{
    ticket: SupportTicket;
    messages: SupportMessage[];
    attachments: SupportAttachment[];
  }>(`/customer/support/${encodeURIComponent(ticketId)}`);
  const [reply, setReply] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const sendReply = async () => {
    if (!reply.trim()) return;
    setBusy(true);
    setError('');
    try {
      await request(`/customer/support/${encodeURIComponent(ticketId)}/reply`, {
        method: 'POST',
        body: { message: reply.trim() },
      });
      setReply('');
      hapticSuccess();
      await query.refetch();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const uploadEvidence = async (source: 'media' | 'pdf') => {
    let uri = '';
    let name = '';
    let mime = '';
    if (source === 'media') {
      const perm = await ImagePicker.requestMediaLibraryPermissionsAsync();
      if (!perm.granted) return;
      const picked = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ['images', 'videos'], quality: 0.85 });
      if (picked.canceled || !picked.assets[0]) return;
      uri = picked.assets[0].uri;
      name = picked.assets[0].fileName || 'evidence.jpg';
      mime = picked.assets[0].mimeType || 'image/jpeg';
    } else {
      const picked = await DocumentPicker.getDocumentAsync({ type: 'application/pdf', copyToCacheDirectory: true });
      if (picked.canceled || !picked.assets[0]) return;
      uri = picked.assets[0].uri;
      name = picked.assets[0].name || 'document.pdf';
      mime = picked.assets[0].mimeType || 'application/pdf';
    }
    const form = new FormData();
    form.append('files', { uri, name, type: mime } as unknown as Blob);
    setBusy(true);
    try {
      await request(`/customer/support/${encodeURIComponent(ticketId)}/attachments`, {
        method: 'POST',
        body: form,
      });
      hapticSuccess();
      await query.refetch();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const openAttachment = async (att: SupportAttachment) => {
    const id = att.id ?? att.ID;
    const filename = att.file_name ?? att.FileName ?? 'attachment';
    if (!id) return;
    setError('');
    try {
      const dir = new Directory(Paths.cache, 'customer-support');
      if (!dir.exists) dir.create({ intermediates: true });
      const target = new File(dir, `att-${id}-${filename.replace(/[^a-zA-Z0-9._-]/g, '_')}`);
      const headers: Record<string, string> = {};
      if (account?.token) headers.Authorization = `Bearer ${account.token}`;
      await File.downloadFileAsync(`${catalogOrigin()}/api/v1/mobile/customer/support/attachments/${id}`, target, {
        headers,
        idempotent: true,
      });
      await Sharing.shareAsync(target.uri);
    } catch (e) {
      setError((e as Error).message);
    }
  };

  return (
    <>
      <Alert>{error}</Alert>
      <ReadResult query={query}>
        {({ ticket, messages, attachments }) => (
          <>
            <Card>
              <View style={workspaceStyles.between}>
                <Subheading>{ticket.subject}</Subheading>
                <StatusBadge status={ticket.status} />
              </View>
              <Text style={workspaceStyles.muted}>
                {ticket.ticket_number}
                {ticket.order_number ? ` · Order ${ticket.order_number}` : ''}
              </Text>
            </Card>
            {messages.map((m) => (
              <Card key={m.id} accent={m.author_role === 'customer'}>
                <View style={workspaceStyles.between}>
                  <Text style={workspaceStyles.emphasis}>{m.author}</Text>
                  <Text style={workspaceStyles.muted}>{m.author_role}</Text>
                </View>
                <Copy>{m.body}</Copy>
              </Card>
            ))}
            {attachments.length > 0 ? (
              <Card>
                <Subheading>Attachments ({attachments.length}/3)</Subheading>
                {attachments.map((a, idx) => {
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
            ) : null}
            <Card>
              <Field label="Reply" value={reply} onChangeText={setReply} multiline />
              <View style={workspaceStyles.row}>
                {attachments.length < 3 ? (
                  <>
                    <Action label="Photo/video" secondary compact disabled={busy} onPress={() => void uploadEvidence('media')} />
                    <Action label="PDF" secondary compact disabled={busy} onPress={() => void uploadEvidence('pdf')} />
                  </>
                ) : null}
                <Action label={busy ? 'Sending…' : 'Send reply'} disabled={busy || !reply.trim()} onPress={() => void sendReply()} />
              </View>
            </Card>
          </>
        )}
      </ReadResult>
    </>
  );
}
