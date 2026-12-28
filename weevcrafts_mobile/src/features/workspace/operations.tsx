import Feather from '@expo/vector-icons/Feather';
import { caseAge } from '@/api/queue';
import * as DocumentPicker from 'expo-document-picker';
import { Directory, File, Paths } from 'expo-file-system';
import * as ImagePicker from 'expo-image-picker';
import { router, useLocalSearchParams } from 'expo-router';
import * as Sharing from 'expo-sharing';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { catalogOrigin } from '@/api/catalog';
import type { SupportAttachment, SupportMessage } from '@/api/customer';
import type { OpsConfirmation, OpsOrderRow, OpsSupportTicket } from '@/api/ops';
import { makeIdempotencyKey } from '@/api/workspace';
import { money } from '@/features/catalog/catalog-grid';
import { hapticError, hapticSuccess } from '@/platform/haptics';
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
  SearchField,
  SectionHeader,
  StatGrid,
  StatusBadge,
  Subheading,
  statusLabel,
  upcomingDeliveryDates,
  workspaceStyles,
} from './ui';

export {
  BrandsAndCouponsScreen,
  CatalogModerationScreen,
  CustomersDirectoryScreen,
  DeliveryExceptionsScreen,
  FinanceScreen,
  OpsInventoryScreen,
  OpsReturnsScreen,
  PaymentReviewsScreen,
  ReviewsModerationScreen,
  SellersDirectoryScreen,
  SettlementsScreen,
} from './operations-admin';

export {
  AuditLogScreen,
  CategoriesScreen,
  CommissionsScreen,
  PayoutControlsScreen,
  EmailHistoryScreen,
  FulfillmentSetupScreen,
  InsightsScreen,
  PlatformSettingsScreen,
  ReadinessScreen,
  ShippingReadinessMatrixScreen,
  SystemHealthScreen,
  UserDirectory,
} from './operations-super';

export function OperationsOverview() {
  const { account } = useAccount();
  const query = useWorkspaceQuery<Record<string, number | boolean>>('/ops/dashboard');
  const isSuper = account?.role === 'super_admin';
  const isAdmin = account?.role === 'admin' || isSuper;

  return (
    <ReadResult query={query}>
      {(data) => {
        const n = (key: string) => Number(data[key] ?? 0);
        const go = (section: string) =>
          router.push({ pathname: '/workspace/[section]', params: { section } });

        if (isSuper) return <SuperAdminOverview data={data} go={go} />;

        return (
          <>
            <StatGrid
              items={[
                {
                  label: 'Open tickets',
                  value: n('open_tickets') + n('in_progress_tickets'),
                  onPress: () => go('support'),
                },
                {
                  label: 'Seller confirmations',
                  value: n('open_confirmations'),
                  onPress: () => go('confirmations'),
                },
                ...(isAdmin
                  ? [
                      {
                        label: 'Pending approvals',
                        value: n('pending_sellers') + n('pending_products'),
                        onPress: () => go(n('pending_sellers') > 0 ? 'sellers' : 'catalogModeration'),
                      },
                      {
                        label: 'Open settlements',
                        value: n('pending_settlements'),
                        onPress: () => go('settlements'),
                      },
                    ]
                  : []),
                ...(isSuper
                  ? [
                      {
                        label: 'Users',
                        value: n('users_count'),
                        onPress: () => go('users'),
                      },
                      {
                        label: 'Shipping reviews',
                        value: n('pending_fulfillment_reviews'),
                        onPress: () => go('fulfillmentSetup'),
                      },
                      {
                        label: 'Checkout readiness',
                        value: data.checkout_ready ? 'Ready' : 'Needs setup',
                        onPress: () => go('readiness'),
                      },
                    ]
                  : []),
              ]}
            />

            {isSuper ? (
              <Card accent>
                <Subheading>Super Admin quick controls</Subheading>
                <View style={workspaceStyles.row}>
                  <Action compact label="Insights" onPress={() => go('insights')} />
                  <Action compact secondary label="Users & roles" onPress={() => go('users')} />
                  <Action compact secondary label="Readiness" onPress={() => go('readiness')} />
                  <Action compact secondary label="Ship matrix" onPress={() => go('shippingReadiness')} />
                  <Action compact secondary label="System health" onPress={() => go('systemHealth')} />
                </View>
              </Card>
            ) : null}

            {isAdmin ? (
              <Card>
                <Subheading>Attention queues</Subheading>
                {[
                  { label: 'Seller applications', count: n('pending_sellers'), section: 'sellers' as const },
                  { label: 'Product approvals', count: n('pending_products'), section: 'catalogModeration' as const },
                  { label: 'Review moderation', count: n('pending_reviews'), section: 'reviewsModeration' as const },
                  { label: 'Return requests', count: n('pending_returns'), section: 'opsReturns' as const },
                  { label: 'Payment reviews', count: n('open_payment_reviews'), section: 'paymentReviews' as const },
                  ...(isSuper
                    ? [{ label: 'Seller shipping reviews', count: n('pending_fulfillment_reviews'), section: 'fulfillmentSetup' as const }]
                    : []),
                ].map((q, i) => (
                  <View
                    key={q.section}
                    style={[
                      workspaceStyles.between,
                      i > 0 && { paddingTop: 10, borderTopWidth: 0.5, borderTopColor: colors.border },
                    ]}
                  >
                    <Text style={workspaceStyles.muted}>
                      {q.label} · {q.count} pending
                    </Text>
                    <Action compact secondary label="Review" onPress={() => go(q.section)} />
                  </View>
                ))}
              </Card>
            ) : (
              <Card accent>
                <Copy>
                  Shipping Support coordinates customer support cases, delivery exceptions, and private seller confirmations.
                </Copy>
              </Card>
            )}
          </>
        );
      }}
    </ReadResult>
  );
}

function SuperAdminOverview({ data, go }: { data: Record<string, number | boolean>; go: (section: string) => void }) {
  const pendingSettlements = Number(data.pending_settlements ?? 0);
  const openPaymentReviews = Number(data.open_payment_reviews ?? 0);
  const checkoutReady = Boolean(data.checkout_ready);
  const healthStatus = checkoutReady ? 'Ready' : 'Needs setup';

  return (
    <>
      <Pressable accessibilityRole="button" accessibilityLabel="Settlement queue" onPress={() => go('settlements')} style={({ pressed }) => [opsStyles.settlement, pressed && opsStyles.pressed]}>
        <View style={opsStyles.settlementTop}>
          <Text style={opsStyles.settlementLabel}>Settlement queue</Text>
          <Feather name="credit-card" size={20} color={colors.surface} />
        </View>
        <Text style={opsStyles.settlementValue}>{pendingSettlements}</Text>
        <View style={opsStyles.settlementBottom}>
          <Text style={opsStyles.settlementNote}>{pendingSettlements === 1 ? 'seller settlement needs review' : 'seller settlements need review'}</Text>
          <Text style={opsStyles.settlementAction}>Review →</Text>
        </View>
      </Pressable>

      <View style={opsStyles.sectionHeader}>
        <Subheading>Payment reviews</Subheading>
        <Action compact secondary label="View queue" onPress={() => go('paymentReviews')} />
      </View>
      <Card>
        <View style={opsStyles.between}>
          <Text style={opsStyles.metric}>{openPaymentReviews} open</Text>
          <StatusBadge status={openPaymentReviews ? 'Needs review' : 'Resolved'} />
        </View>
        <Copy>{openPaymentReviews ? 'Refunds and captured payments need a decision.' : 'No payment reviews need a decision.'}</Copy>
      </Card>

      <View style={opsStyles.sectionHeader}>
        <Subheading>System health</Subheading>
        <Action compact secondary label="Details" onPress={() => go('systemHealth')} />
      </View>
      <Card>
        <HealthRow icon="server" label="Marketplace API" note="Dashboard data reachable" status="Healthy" />
        <HealthRow icon="shopping-bag" label="Checkout" note="Payment and order readiness" status={healthStatus} />
      </Card>
    </>
  );
}

function HealthRow({ icon, label, note, status }: { icon: keyof typeof Feather.glyphMap; label: string; note: string; status: string }) {
  return (
    <View style={opsStyles.healthRow}>
      <View style={opsStyles.healthIcon}><Feather name={icon} size={19} color={colors.forest} /></View>
      <View style={{ flex: 1, gap: 3 }}>
        <Text style={opsStyles.healthLabel}>{label}</Text>
        <Text style={workspaceStyles.muted}>{note}</Text>
      </View>
      <StatusBadge status={status} />
    </View>
  );
}

const opsStyles = StyleSheet.create({
  settlement: { backgroundColor: colors.forest, borderRadius: 28, padding: 22, gap: 12 },
  settlementTop: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  settlementLabel: { color: colors.surface, fontFamily: fonts.body, fontSize: 16 },
  settlementValue: { color: colors.surface, fontFamily: fonts.strong, fontSize: 46, lineHeight: 52 },
  settlementBottom: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', gap: 12 },
  settlementNote: { color: '#DDEBE4', fontFamily: fonts.body, fontSize: 14, flex: 1 },
  settlementAction: { color: colors.surface, fontFamily: fonts.strong, fontSize: 15 },
  sectionHeader: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', gap: 10, marginTop: 8 },
  between: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', gap: 10 },
  metric: { color: colors.ink, fontFamily: fonts.strong, fontSize: 21 },
  healthRow: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 8 },
  healthIcon: { width: 44, height: 44, borderRadius: 14, backgroundColor: colors.surfaceSoft, alignItems: 'center', justifyContent: 'center' },
  healthLabel: { color: colors.ink, fontFamily: fonts.strong, fontSize: 15 },
  pressed: { opacity: 0.72 },
});

export function SupportQueue() {
  const { ticketId } = useLocalSearchParams<{ ticketId?: string }>();
  const [statusFilter, setStatusFilter] = useState<'all' | 'open' | 'in_progress' | 'waiting_customer' | 'resolved' | 'closed'>('all');
  const [search, setSearch] = useState('');
  const query = useWorkspaceQuery<OpsSupportTicket[]>('/ops/support');

  if (ticketId) return <OpsTicketDetail ticketId={ticketId} />;

  const q = search.trim().toLowerCase();
  const tickets = Array.isArray(query.data) ? query.data.filter(Boolean) : [];

  return (
    <>
      <SectionHeader title="Work the oldest case first" subtitle="Keep customer replies and private seller follow-up in separate threads." />
      <ChipBar
        value={statusFilter}
        onChange={setStatusFilter}
        options={[
          { label: 'All', value: 'all', count: tickets.length },
          { label: 'Open', value: 'open', count: tickets.filter((t) => t.Status === 'open').length },
          { label: 'In progress', value: 'in_progress', count: tickets.filter((t) => t.Status === 'in_progress').length },
          { label: 'Waiting', value: 'waiting_customer', count: tickets.filter((t) => t.Status === 'waiting_customer').length },
          { label: 'Resolved', value: 'resolved', count: tickets.filter((t) => t.Status === 'resolved').length },
          { label: 'Closed', value: 'closed', count: tickets.filter((t) => t.Status === 'closed').length },
        ]}
      />
      <SearchField value={search} onChangeText={setSearch} placeholder="Search ticket #, subject, order #, or email" accessibilityLabel="Search support cases" />
      <ReadResult query={query} empty="No support cases in the queue.">
        {(rows) => {
          const safeRows = Array.isArray(rows) ? rows.filter(Boolean) : [];
          const filtered = safeRows.filter((t) => {
            if (statusFilter !== 'all' && t.Status !== statusFilter) return false;
            if (!q) return true;
            return (
              (t.TicketNumber ?? '').toLowerCase().includes(q) ||
              (t.Subject ?? '').toLowerCase().includes(q) ||
              (t.OrderNumber ?? '').toLowerCase().includes(q) ||
              (t.CustomerEmail ?? '').toLowerCase().includes(q)
            );
          });
          if (!filtered.length) {
            return (
              <Card>
                <Copy>No tickets match this filter.</Copy>
              </Card>
            );
          }
          return filtered.map((ticket) => (
            <Card key={ticket.ID}>
              <View style={workspaceStyles.between}>
                <StatusBadge status={ticket.Status === 'waiting_customer' ? 'Reply due' : ticket.Status || 'Open'} />
                <Text style={workspaceStyles.muted}>#{ticket.TicketNumber || ticket.ID}</Text>
              </View>
              <Text style={workspaceStyles.emphasis}>{ticket.Subject || 'Support case'}</Text>
              <Text style={workspaceStyles.muted}>{ticket.OrderNumber ? `Order ${ticket.OrderNumber}` : ticket.CustomerEmail ? `Customer · ${ticket.CustomerEmail}` : 'Marketplace support'}</Text>
              {['open', 'in_progress', 'waiting_customer'].includes(ticket.Status) && caseAge(ticket.CreatedAt) ? (
                <Text style={workspaceStyles.muted}>Waiting {caseAge(ticket.CreatedAt) ?? ''}</Text>
              ) : null}
              <Action
                label="Open ticket →"
                secondary
                compact
                onPress={() =>
                  router.push({
                    pathname: '/workspace/[section]',
                    params: { section: 'support', ticketId: String(ticket.ID) },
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

function OpsTicketDetail({ ticketId }: { ticketId: string }) {
  const { account, request } = useAccount();
  const query = useWorkspaceQuery<{
    ticket: OpsSupportTicket;
    messages: SupportMessage[];
    attachments: SupportAttachment[];
    case_sellers: { SellerID: number; SellerName: string }[] | null;
    order_summary?: { order_number: string; status: string; payment_status: string; total_cents: number } | null;
  }>(`/ops/support/${encodeURIComponent(ticketId)}`);

  const [reply, setReply] = useState('');
  const [statusNote, setStatusNote] = useState('');
  const [sellerModal, setSellerModal] = useState<{ SellerID: number; SellerName: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const updateStatus = async (status: string) => {
    setBusy(true);
    setError('');
    try {
      await request(`/ops/support/${encodeURIComponent(ticketId)}/status`, {
        method: 'POST',
        body: { status, note: statusNote.trim() },
      });
      hapticSuccess();
      setNotice(`Case status set to ${statusLabel(status)}.`);
      setStatusNote('');
      await query.refetch();
    } catch (e) {
      hapticError();
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const sendReply = async () => {
    if (!reply.trim()) return;
    setBusy(true);
    setError('');
    try {
      await request(`/ops/support/${encodeURIComponent(ticketId)}/reply`, {
        method: 'POST',
        body: { message: reply.trim() },
      });
      hapticSuccess();
      setReply('');
      await query.refetch();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const attachFile = async (source: 'image' | 'pdf') => {
    setError('');
    try {
      let uri = '';
      let name = '';
      let mime = '';
      if (source === 'image') {
        const res = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ['images'], quality: 0.85 });
        if (res.canceled || !res.assets[0]) return;
        uri = res.assets[0].uri;
        name = res.assets[0].fileName || 'evidence.jpg';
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
      await request(`/ops/support/${encodeURIComponent(ticketId)}/attachments`, { method: 'POST', body: form });
      hapticSuccess();
      setNotice(`Uploaded ${name}.`);
      await query.refetch();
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
    setError('');
    try {
      const dir = new Directory(Paths.cache, 'support-attachments');
      if (!dir.exists) dir.create({ intermediates: true });
      const target = new File(dir, `ticket-${ticketId}-${id}-${filename.replace(/[^a-zA-Z0-9._-]/g, '_')}`);
      const headers: Record<string, string> = {};
      if (account?.token) headers.Authorization = `Bearer ${account.token}`;
      await File.downloadFileAsync(`${catalogOrigin()}/api/v1/mobile/ops/support/attachments/${id}`, target, {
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
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={query}>
        {({ ticket, messages, attachments, case_sellers, order_summary }) => (
          <>
            <Card>
              <View style={workspaceStyles.between}>
                <Subheading>{ticket.Subject}</Subheading>
                <StatusBadge status={ticket.Status} />
              </View>
              <DetailRow label="Ticket" value={`${ticket.TicketNumber} · ${statusLabel(ticket.Priority)}`} />
              {ticket.CustomerEmail ? <DetailRow label="Customer" value={ticket.CustomerEmail} /> : null}
              <Field label="Internal status note (optional)" value={statusNote} onChangeText={setStatusNote} />
              <View style={workspaceStyles.row}>
                <Action label="In progress" secondary compact disabled={busy} onPress={() => void updateStatus('in_progress')} />
                <Action label="Waiting customer" secondary compact disabled={busy} onPress={() => void updateStatus('waiting_customer')} />
                <Action label="Resolve" compact disabled={busy} onPress={() => void updateStatus('resolved')} />
                <Action label="Close" danger compact disabled={busy} onPress={() => void updateStatus('closed')} />
              </View>
            </Card>

            {order_summary ? (
              <Card>
                <View style={workspaceStyles.between}>
                  <Subheading>Linked order · {order_summary.order_number}</Subheading>
                  <StatusBadge status={order_summary.status} />
                </View>
                <DetailRow label="Payment" value={`${statusLabel(order_summary.payment_status)} · ${money(order_summary.total_cents)}`} />
                <Action
                  compact
                  secondary
                  label="Inspect order"
                  onPress={() =>
                    router.push({
                      pathname: '/workspace/[section]',
                      params: { section: 'marketplaceOrders', orderNumber: order_summary.order_number },
                    })
                  }
                />
              </Card>
            ) : null}

            {case_sellers?.length ? (
              <Card accent>
                <Subheading>Private seller confirmation</Subheading>
                <Copy>Ask a seller represented on this order without exposing customer notes.</Copy>
                <View style={workspaceStyles.row}>
                  {case_sellers.map((s) => (
                    <Action
                      key={s.SellerID}
                      label={`Ask ${s.SellerName}`}
                      secondary
                      compact
                      onPress={() => setSellerModal(s)}
                    />
                  ))}
                </View>
              </Card>
            ) : null}

            <Card>
              <View style={workspaceStyles.between}>
                <Subheading>Attachments ({attachments?.length ?? 0})</Subheading>
                <View style={workspaceStyles.row}>
                  <Action compact secondary label="Photo" disabled={busy} onPress={() => void attachFile('image')} />
                  <Action compact secondary label="PDF" disabled={busy} onPress={() => void attachFile('pdf')} />
                </View>
              </View>
              {attachments?.length ? (
                attachments.map((att, idx) => {
                  const id = att.id ?? att.ID ?? idx;
                  const name = att.file_name ?? att.FileName ?? `Attachment ${idx + 1}`;
                  return (
                    <View key={id} style={workspaceStyles.between}>
                      <Text style={[workspaceStyles.muted, { flex: 1 }]} numberOfLines={1}>
                        {name}
                      </Text>
                      <Action compact secondary label="Open" onPress={() => void openAttachment(att)} />
                    </View>
                  );
                })
              ) : (
                <Copy>No attachments yet.</Copy>
              )}
            </Card>

            {(messages ?? []).map((m) => (
              <Card key={m.id}>
                <View style={workspaceStyles.between}>
                  <Text style={workspaceStyles.emphasis}>{m.author}</Text>
                  <Text style={workspaceStyles.muted}>{statusLabel(m.author_role)}</Text>
                </View>
                <Copy>{m.body}</Copy>
              </Card>
            ))}

            <Card>
              <Field label="Customer reply" value={reply} onChangeText={setReply} multiline />
              <Action label={busy ? 'Sending…' : 'Send reply'} disabled={busy || !reply.trim()} onPress={() => void sendReply()} />
            </Card>
          </>
        )}
      </ReadResult>

      <ConfirmActionModal
        visible={!!sellerModal}
        title={`Ask ${sellerModal?.SellerName ?? 'seller'}`}
        message="This sends a private confirmation request to the seller for this order."
        confirmLabel="Send request"
        requireReason
        reasonLabel="Question for seller"
        minReasonLength={6}
        busy={busy}
        onCancel={() => setSellerModal(null)}
        onConfirm={(question) => {
          if (!sellerModal) return;
          setBusy(true);
          void request('/ops/confirmations', {
            method: 'POST',
            body: {
              ticket_id: Number(ticketId),
              seller_id: sellerModal.SellerID,
              question,
              request_key: makeIdempotencyKey('conf'),
            },
          })
            .then(() => {
              hapticSuccess();
              setSellerModal(null);
              setNotice('Seller confirmation sent.');
            })
            .catch((e: Error) => setError(e.message))
            .finally(() => setBusy(false));
        }}
      />
    </>
  );
}

export function SellerConfirmations() {
  const { request } = useAccount();
  const [status, setStatus] = useState<'all' | 'open' | 'answered' | 'closed'>('all');
  const [search, setSearch] = useState('');
  const query = useWorkspaceQuery<OpsConfirmation[]>(
    `/ops/confirmations${status !== 'all' ? `?status=${status}` : ''}`,
  );
  const [closeId, setCloseId] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const q = search.trim().toLowerCase();

  return (
    <>
      <Alert>{error}</Alert>
      <ChipBar
        value={status}
        onChange={setStatus}
        options={[
          { label: 'All', value: 'all' },
          { label: 'Open', value: 'open' },
          { label: 'Answered', value: 'answered' },
          { label: 'Closed', value: 'closed' },
        ]}
      />
      <SearchField value={search} onChangeText={setSearch} placeholder="Search case #, seller, or question" accessibilityLabel="Search confirmations" />
      <ReadResult query={query} empty="No seller confirmations in this queue.">
        {(rows) => {
          const filtered = !q
            ? rows
            : rows.filter(
                (r) =>
                  r.CaseNumber.toLowerCase().includes(q) ||
                  r.SellerName.toLowerCase().includes(q) ||
                  r.Question.toLowerCase().includes(q),
              );
          if (!filtered.length) {
            return (
              <Card>
                <Copy>No confirmations match your search.</Copy>
              </Card>
            );
          }
          return filtered.map((row) => (
            <Card key={row.ID}>
              <View style={workspaceStyles.between}>
                <Text style={workspaceStyles.emphasis}>{row.SellerName}</Text>
                <StatusBadge status={row.Status} />
              </View>
              <DetailRow label="Case" value={row.CaseNumber} />
              {row.TicketID ? <DetailRow label="Ticket ID" value={`#${row.TicketID}`} /> : null}
              <Copy>{row.Question}</Copy>
              {row.Answer ? <DetailRow label="Seller reply" value={row.Answer} /> : null}
              {row.Outcome ? <DetailRow label="Outcome" value={row.Outcome} /> : null}
              <View style={workspaceStyles.row}>
                {row.TicketID ? (
                  <Action
                    compact
                    secondary
                    label="Open ticket"
                    onPress={() =>
                      router.push({
                        pathname: '/workspace/[section]',
                        params: { section: 'support', ticketId: String(row.TicketID) },
                      })
                    }
                  />
                ) : null}
                {row.Status !== 'closed' ? (
                  <Action label="Close with outcome" secondary compact onPress={() => setCloseId(row.ID)} />
                ) : null}
              </View>
            </Card>
          ));
        }}
      </ReadResult>
      <ConfirmActionModal
        visible={closeId !== null}
        title="Close seller confirmation"
        message="Record the follow-up outcome before closing this private seller request."
        confirmLabel="Close confirmation"
        requireReason
        reasonLabel="Follow-up outcome"
        minReasonLength={4}
        busy={busy}
        onCancel={() => setCloseId(null)}
        onConfirm={(reason) => {
          if (closeId === null) return;
          setBusy(true);
          void request(`/ops/confirmations/${closeId}/close`, {
            method: 'POST',
            body: { reason },
          })
            .then(() => {
              hapticSuccess();
              setCloseId(null);
              return query.refetch();
            })
            .catch((e: Error) => setError(e.message))
            .finally(() => setBusy(false));
        }}
      />
    </>
  );
}

export function MarketplaceOrders() {
  const { orderNumber } = useLocalSearchParams<{ orderNumber?: string }>();
  const [filter, setFilter] = useState<'all' | 'pending' | 'paid' | 'shipped' | 'delivered' | 'cancelled'>('all');
  const [search, setSearch] = useState('');
  const [limit, setLimit] = useState(25);
  const query = useWorkspaceQuery<OpsOrderRow[]>('/ops/orders');

  if (orderNumber) return <OpsOrderDetail orderNumber={orderNumber} />;

  const q = search.trim().toLowerCase();
  const allOrders = query.data ?? [];

  return (
    <>
      <ChipBar
        value={filter}
        onChange={setFilter}
        options={[
          { label: 'All', value: 'all', count: allOrders.length },
          { label: 'Paid', value: 'paid', count: allOrders.filter((o) => o.Status.toLowerCase() === 'paid').length },
          { label: 'Shipped', value: 'shipped', count: allOrders.filter((o) => o.Status.toLowerCase() === 'shipped').length },
          { label: 'Delivered', value: 'delivered', count: allOrders.filter((o) => o.Status.toLowerCase() === 'delivered').length },
          { label: 'Cancelled', value: 'cancelled', count: allOrders.filter((o) => o.Status.toLowerCase() === 'cancelled').length },
        ]}
      />
      <SearchField value={search} onChangeText={setSearch} placeholder="Search order # or customer" accessibilityLabel="Search orders" />
      <ReadResult query={query} empty="No marketplace orders yet.">
        {(orders) => {
          const filtered = orders.filter((o) => {
            if (filter !== 'all' && o.Status.toLowerCase() !== filter) return false;
            if (!q) return true;
            return (
              o.OrderNumber.toLowerCase().includes(q) ||
              (o.CustomerLabel ?? '').toLowerCase().includes(q) ||
              (o.CustomerEmailMasked ?? '').toLowerCase().includes(q)
            );
          });
          const visible = filtered.slice(0, limit);
          if (!visible.length) {
            return (
              <Card>
                <Copy>No orders match this filter.</Copy>
              </Card>
            );
          }
          return (
            <>
              {visible.map((order) => (
                <Card key={order.ID}>
                  <View style={workspaceStyles.between}>
                    <Text style={workspaceStyles.emphasis}>{order.OrderNumber}</Text>
                    <StatusBadge status={order.Status} />
                  </View>
                  <DetailRow label="Total" value={`${money(order.TotalCents)} · ${statusLabel(order.PaymentStatus)}`} />
                  {order.FulfillmentStatus ? <DetailRow label="Fulfillment" value={statusLabel(order.FulfillmentStatus)} /> : null}
                  {order.CustomerLabel || order.CustomerEmailMasked ? (
                    <DetailRow label="Customer" value={order.CustomerLabel || order.CustomerEmailMasked || ''} />
                  ) : null}
                  <Action
                    label="Inspect order"
                    secondary
                    compact
                    onPress={() =>
                      router.push({
                        pathname: '/workspace/[section]',
                        params: { section: 'marketplaceOrders', orderNumber: order.OrderNumber },
                      })
                    }
                  />
                </Card>
              ))}
              {filtered.length > visible.length ? (
                <Action
                  secondary
                  label={`Show more (${filtered.length - visible.length} remaining)`}
                  onPress={() => setLimit((n) => n + 25)}
                />
              ) : null}
            </>
          );
        }}
      </ReadResult>
    </>
  );
}

type OrderActionModalState = {
  action: string;
  caseId?: number;
  packageId?: number;
  refundId?: number;
  title: string;
  danger?: boolean;
  needsCarrier?: boolean;
} | null;

function OpsOrderDetail({ orderNumber }: { orderNumber: string }) {
  const { account, request } = useAccount();
  const query = useWorkspaceQuery<{
    summary: Record<string, unknown>;
    view: {
      Number: string;
      Status: string;
      Payment: string;
      Sellers?: { SellerID: number; Name: string; Status: string; DeliveryMethod?: string }[];
      Packages?: { ID: number; Status: string; DeliveryMethod?: string; Courier?: string; AWB?: string; NDRRequestPending?: boolean }[];
      Cases?: { ID: number; Kind: string; Status: string; Reason: string; NextAction?: string }[];
      Refunds?: { ID: number; AmountCents: number; Kind: string; Status: string; Reason: string; ProviderRefundID?: string }[];
      Jobs?: { ID: number; Kind: string; Status: string; LastError?: string }[];
      PackingVideos?: { ID: number; Filename: string }[];
    };
  }>(`/ops/orders/${encodeURIComponent(orderNumber)}`);

  const [actionModal, setActionModal] = useState<OrderActionModalState>(null);
  const [carrier, setCarrier] = useState('');
  const [tracking, setTracking] = useState('');
  const ndrDates = upcomingDeliveryDates(4);
  const [ndrDate, setNdrDate] = useState<string>(ndrDates[0]?.value ?? '');
  const [rtoPassed, setRtoPassed] = useState<boolean>(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  const downloadVideo = async (vidId: number, filename: string) => {
    setError('');
    try {
      const dir = new Directory(Paths.cache, 'packing-videos');
      if (!dir.exists) dir.create({ intermediates: true });
      const target = new File(dir, `${vidId}-${filename.replace(/[^a-zA-Z0-9._-]/g, '_')}`);
      const headers: Record<string, string> = {};
      if (account?.token) headers.Authorization = `Bearer ${account.token}`;
      await File.downloadFileAsync(
        `${catalogOrigin()}/api/v1/mobile/ops/orders/${encodeURIComponent(orderNumber)}/packing-video/${vidId}`,
        target,
        { headers, idempotent: true },
      );
      await Sharing.shareAsync(target.uri);
    } catch (e) {
      setError((e as Error).message);
    }
  };

  return (
    <>
      <Alert>{error}</Alert>
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={query}>
        {({ view }) => (
          <>
            <Card>
              <View style={workspaceStyles.between}>
                <Subheading>{view.Number}</Subheading>
                <StatusBadge status={view.Status} />
              </View>
              <DetailRow label="Payment" value={statusLabel(view.Payment)} />
              {view.Sellers?.map((s) => (
                <DetailRow key={s.SellerID} label={s.Name} value={`${statusLabel(s.Status)} · ${s.DeliveryMethod || 'shiprocket'}`} />
              ))}
            </Card>

            {view.Packages?.length ? (
              <Card>
                <Subheading>Packages ({view.Packages.length})</Subheading>
                {view.Packages.map((p) => {
                  const st = p.Status.toLowerCase();
                  return (
                    <View key={p.ID} style={{ gap: 6, paddingTop: 8, borderTopWidth: 0.5, borderTopColor: colors.border }}>
                      <View style={workspaceStyles.between}>
                        <Text style={workspaceStyles.emphasis}>Package #{p.ID}</Text>
                        <StatusBadge status={p.Status} />
                      </View>
                      {p.AWB || p.Courier ? <DetailRow label="Carrier" value={`${p.Courier || 'Courier'} · ${p.AWB || ''}`} /> : null}
                      <View style={workspaceStyles.row}>
                        {p.DeliveryMethod === 'manual' && (st === 'in_transit' || st === 'out_for_delivery') ? (
                          <Action
                            compact
                            label="Mark delivered"
                            onPress={() => {
                              setCarrier(p.Courier || 'Manual');
                              setTracking(p.AWB || `DEL-${p.ID}`);
                              setActionModal({
                                action: 'manual_delivered',
                                packageId: p.ID,
                                title: `Mark package #${p.ID} delivered`,
                                needsCarrier: true,
                              });
                            }}
                          />
                        ) : null}
                        {st === 'ndr' || p.NDRRequestPending ? (
                          <>
                            <Action
                              compact
                              secondary
                              label="NDR reattempt"
                              onPress={() =>
                                setActionModal({ action: 'ndr_reattempt', packageId: p.ID, title: `Request NDR reattempt #${p.ID}` })
                              }
                            />
                            <Action
                              compact
                              danger
                              label="NDR return"
                              onPress={() =>
                                setActionModal({
                                  action: 'ndr_return',
                                  packageId: p.ID,
                                  title: `Return package #${p.ID} to seller`,
                                  danger: true,
                                })
                              }
                            />
                          </>
                        ) : null}
                        {st === 'rto' ? (
                          <Action
                            compact
                            label="Inspect RTO"
                            onPress={() =>
                              setActionModal({ action: 'inspect_rto', packageId: p.ID, title: `Record RTO inspection #${p.ID}` })
                            }
                          />
                        ) : null}
                      </View>
                    </View>
                  );
                })}
              </Card>
            ) : null}

            {view.Refunds?.length ? (
              <Card>
                <Subheading>Refunds ({view.Refunds.length})</Subheading>
                {view.Refunds.map((rf) => (
                  <View key={rf.ID} style={{ gap: 6, paddingTop: 8, borderTopWidth: 0.5, borderTopColor: colors.border }}>
                    <View style={workspaceStyles.between}>
                      <Text style={workspaceStyles.emphasis}>
                        Refund #{rf.ID} · {money(rf.AmountCents)}
                      </Text>
                      <StatusBadge status={rf.Status} />
                    </View>
                    {rf.Reason ? <Copy>{rf.Reason}</Copy> : null}
                    <View style={workspaceStyles.row}>
                      {rf.Status === 'requested' ? (
                        <>
                          <Action
                            compact
                            label="Approve refund"
                            onPress={() =>
                              setActionModal({ action: 'approve_refund', refundId: rf.ID, title: `Approve refund #${rf.ID}` })
                            }
                          />
                          <Action
                            compact
                            danger
                            label="Reject refund"
                            onPress={() =>
                              setActionModal({
                                action: 'reject_refund',
                                refundId: rf.ID,
                                title: `Reject refund #${rf.ID}`,
                                danger: true,
                              })
                            }
                          />
                        </>
                      ) : null}
                      {rf.Status === 'failed' ? (
                        <Action
                          compact
                          label="Retry failed refund"
                          onPress={() =>
                            setActionModal({ action: 'retry_failed_refund', refundId: rf.ID, title: `Retry refund #${rf.ID}` })
                          }
                        />
                      ) : null}
                    </View>
                  </View>
                ))}
              </Card>
            ) : null}

            {view.Cases?.length ? (
              <Card>
                <Subheading>Operational cases ({view.Cases.length})</Subheading>
                {view.Cases.map((c) => (
                  <View key={c.ID} style={{ gap: 6, paddingTop: 8, borderTopWidth: 0.5, borderTopColor: colors.border }}>
                    <View style={workspaceStyles.between}>
                      <Text style={workspaceStyles.emphasis}>{statusLabel(c.Kind)}</Text>
                      <StatusBadge status={c.Status} />
                    </View>
                    <Copy>{c.Reason}</Copy>
                    {c.Status === 'open' ? (
                      <View style={workspaceStyles.row}>
                        <Action
                          compact
                          secondary
                          label="Assign case"
                          onPress={() => setActionModal({ action: 'assign_case', caseId: c.ID, title: `Assign case #${c.ID}` })}
                        />
                        <Action
                          compact
                          label="Resolve case"
                          onPress={() => setActionModal({ action: 'resolve_case', caseId: c.ID, title: `Resolve case #${c.ID}` })}
                        />
                      </View>
                    ) : null}
                  </View>
                ))}
              </Card>
            ) : null}

            {view.PackingVideos?.length ? (
              <Card>
                <Subheading>Packing videos ({view.PackingVideos.length})</Subheading>
                {view.PackingVideos.map((v) => (
                  <View key={v.ID} style={workspaceStyles.between}>
                    <Text style={[workspaceStyles.muted, { flex: 1 }]} numberOfLines={1}>
                      {v.Filename}
                    </Text>
                    <Action compact secondary label="Download" onPress={() => void downloadVideo(v.ID, v.Filename)} />
                  </View>
                ))}
              </Card>
            ) : null}

            {view.Jobs?.length ? (
              <Card>
                <Subheading>Background order jobs ({view.Jobs.length})</Subheading>
                {view.Jobs.map((j) => (
                  <View key={j.ID} style={{ gap: 6, paddingTop: 8, borderTopWidth: 0.5, borderTopColor: colors.border }}>
                    <View style={workspaceStyles.between}>
                      <Text style={workspaceStyles.emphasis}>
                        #{j.ID} · {statusLabel(j.Kind)}
                      </Text>
                      <StatusBadge status={j.Status} />
                    </View>
                    {j.LastError ? <Alert>{j.LastError}</Alert> : null}
                    {j.Status === 'failed' || j.Status === 'queued' ? (
                      <Action
                        compact
                        secondary
                        label="Retry job"
                        onPress={() => setActionModal({ action: 'retry_job', caseId: j.ID, title: `Retry job #${j.ID}` })}
                      />
                    ) : null}
                  </View>
                ))}
              </Card>
            ) : null}
          </>
        )}
      </ReadResult>

      <ConfirmActionModal
        visible={!!actionModal}
        title={actionModal?.title ?? 'Confirm action'}
        message="Provide an audit reason (min 10 chars for carrier/RTO actions, min 4 otherwise)."
        confirmLabel="Apply"
        danger={actionModal?.danger}
        requireReason
        minReasonLength={actionModal?.action === 'manual_delivered' || actionModal?.action === 'inspect_rto' ? 10 : 4}
        busy={busy}
        extraContent={
          actionModal?.needsCarrier ? (
            <>
              <Field label="Carrier" value={carrier} onChangeText={setCarrier} />
              <Field label="Tracking / reference" value={tracking} onChangeText={setTracking} />
            </>
          ) : actionModal?.action === 'ndr_reattempt' && ndrDates.length ? (
            <ChipBar value={ndrDate} onChange={setNdrDate} options={ndrDates} />
          ) : actionModal?.action === 'inspect_rto' ? (
            <ChipBar
              value={rtoPassed ? 'pass' : 'fail'}
              onChange={(v) => setRtoPassed(v === 'pass')}
              options={[
                { label: 'Passed · Restockable', value: 'pass' },
                { label: 'Failed · Damaged', value: 'fail' },
              ]}
            />
          ) : undefined
        }
        onCancel={() => setActionModal(null)}
        onConfirm={(reason) => {
          if (!actionModal) return;
          setBusy(true);
          setError('');
          void request(`/ops/orders/${encodeURIComponent(orderNumber)}/v2-action`, {
            method: 'POST',
            body: {
              Action: actionModal.action,
              CaseID: actionModal.caseId ?? 0,
              PackageID: actionModal.packageId ?? 0,
              RefundID: actionModal.refundId ?? 0,
              Carrier: carrier.trim(),
              Tracking: tracking.trim(),
              ...(actionModal.action === 'ndr_reattempt' ? { PreferredDate: ndrDate } : {}),
              InspectionPassed: actionModal.action === 'inspect_rto' ? rtoPassed : false,
              Reason: reason,
              Key: makeIdempotencyKey('ops-ord'),
            },
          })
            .then(() => {
              hapticSuccess();
              setNotice(`Applied ${statusLabel(actionModal.action)}.`);
              setActionModal(null);
              return query.refetch();
            })
            .catch((e: Error) => {
              hapticError();
              setError(e.message);
            })
            .finally(() => setBusy(false));
        }}
      />
    </>
  );
}
