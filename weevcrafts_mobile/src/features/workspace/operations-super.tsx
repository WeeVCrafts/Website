import * as DocumentPicker from 'expo-document-picker';
import { Directory, File, Paths } from 'expo-file-system';
import * as ImagePicker from 'expo-image-picker';
import * as Sharing from 'expo-sharing';
import { useState } from 'react';
import { StyleSheet, Switch, Text, View } from 'react-native';
import { catalogOrigin, type PublicCategory } from '@/api/catalog';
import type {
  OpsAuditRow,
  OpsEmailDelivery,
  OpsInsights,
  OpsShippingReadinessItem,
  OpsUserRow,
} from '@/api/ops';
import { money } from '@/features/catalog/catalog-grid';
import { hapticError, hapticSuccess } from '@/platform/haptics';
import { colors, fonts } from '@/ui/theme';
import { assignableRoles, roleTitle } from './roles';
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

export function InsightsScreen() {
  const [range, setRange] = useState<'7' | '30' | '90'>('30');
  const query = useWorkspaceQuery<OpsInsights>(`/ops/insights?range=${range}`);

  return (
    <>
      <ChipBar
        value={range}
        onChange={setRange}
        options={[
          { label: 'Last 7 days', value: '7' },
          { label: 'Last 30 days', value: '30' },
          { label: 'Last 90 days', value: '90' },
        ]}
      />
      <ReadResult query={query} empty="Insight data is not available for this period.">
        {(d) => {
          const numberOrNull = (value: unknown) =>
            typeof value === 'number' && Number.isFinite(value) ? value : null;
          const days = numberOrNull(d.days) ?? Number(range);
          const captured = numberOrNull(d.captured_cents);
          const orders = numberOrNull(d.orders_count);
          const activeSellers = numberOrNull(d.sellers_active);
          const pendingSellers = numberOrNull(d.sellers_pending);
          const totalUsers = numberOrNull(d.users_total);
          const refunded = numberOrNull(d.refunded_cents);
          const suspended = numberOrNull(d.suspended_users);
          const failedPayments = numberOrNull(d.failed_payments);
          const trend = Array.isArray(d.revenue_trend)
            ? d.revenue_trend.filter((point) => point && typeof point.label === 'string' && numberOrNull(point.value) !== null)
            : [];
          const roles = Array.isArray(d.role_distribution)
            ? d.role_distribution.filter((slice) => slice && typeof slice.label === 'string' && numberOrNull(slice.value) !== null)
            : [];
          const maxTrend = Math.max(1, ...trend.map((point) => numberOrNull(point.value) ?? 0));
          return (
            <>
              <StatGrid
                items={[
                  { label: `Captured (${days}d)`, value: captured === null ? '—' : money(captured) },
                  { label: `Orders (${days}d)`, value: orders ?? '—' },
                  { label: 'Active sellers', value: activeSellers ?? '—' },
                  { label: 'Pending sellers', value: pendingSellers ?? '—' },
                  { label: 'Total users', value: totalUsers ?? '—' },
                  { label: `Refunded (${days}d)`, value: refunded === null ? '—' : money(refunded) },
                ]}
              />

              <Card>
                <Subheading>Revenue trend (last {days} days)</Subheading>
                {trend.length ? trend.slice(-10).map((pt) => {
                  const value = numberOrNull(pt.value) ?? 0;
                  return (
                    <View key={pt.label} style={superStyles.barRow}>
                      <Text style={superStyles.barLabel}>{pt.label}</Text>
                      <View style={superStyles.barTrack}>
                        <View
                          style={[
                            superStyles.barFill,
                            { width: `${Math.max(value > 0 ? 4 : 0, Math.round((value / maxTrend) * 100))}%` },
                          ]}
                        />
                      </View>
                      <Text style={superStyles.barValue}>{money(value)}</Text>
                    </View>
                  );
                }) : <Copy>No revenue trend data for this period.</Copy>}
              </Card>

              <Card>
                <Subheading>Accounts by role</Subheading>
                {roles.length ? roles.map((slice) => (
                  <DetailRow key={slice.label} label={statusLabel(slice.label)} value={numberOrNull(slice.value) ?? '—'} />
                )) : <Copy>No role distribution data yet.</Copy>}
                <DetailRow label="Suspended accounts" value={suspended ?? '—'} />
                <DetailRow label={`Failed payment attempts (${days}d)`} value={failedPayments ?? '—'} />
              </Card>
            </>
          );
        }}
      </ReadResult>
    </>
  );
}

export function UserDirectory() {
  const { account, request } = useAccount();
  const [search, setSearch] = useState('');
  const [roleFilter, setRoleFilter] = useState<'all' | string>('all');
  const [statusFilter, setStatusFilter] = useState<'all' | 'active' | 'suspended'>('all');
  const [visibleLimit, setVisibleLimit] = useState(25);

  const [createOpen, setCreateOpen] = useState(false);
  const [newEmail, setNewEmail] = useState('');
  const [newName, setNewName] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [newRole, setNewRole] = useState<string>('customer');
  const [newReason, setNewReason] = useState('');

  const [selected, setSelected] = useState<OpsUserRow | null>(null);
  const [editEmail, setEditEmail] = useState('');
  const [editName, setEditName] = useState('');
  const [editStatus, setEditStatus] = useState<'active' | 'suspended'>('active');
  const [editPassword, setEditPassword] = useState('');
  const [editReason, setEditReason] = useState('');
  const [targetRole, setTargetRole] = useState<string>('shipping_support');

  const [roleModal, setRoleModal] = useState<{ user: OpsUserRow; role: string; grant: boolean } | null>(null);
  const [deleteModal, setDeleteModal] = useState<OpsUserRow | null>(null);
  const [repairModal, setRepairModal] = useState<OpsUserRow | null>(null);

  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');

  const qParam = search.trim() ? `?q=${encodeURIComponent(search.trim())}` : '';
  const query = useWorkspaceQuery<OpsUserRow[]>(`/ops/users${qParam}`);

  const openManage = (u: OpsUserRow) => {
    setSelected(u);
    setEditEmail(u.Email);
    setEditName(u.DisplayName);
    setEditStatus(u.Status === 'suspended' ? 'suspended' : 'active');
    setEditPassword('');
    setEditReason('');
    setTargetRole(u.Roles?.[0] ?? 'shipping_support');
  };

  const createUser = async () => {
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request('/ops/users', {
        method: 'POST',
        body: {
          email: newEmail.trim().toLowerCase(),
          display_name: newName.trim(),
          password: newPassword,
          role: newRole,
          reason: newReason.trim() || 'Created by Super Admin via mobile',
        },
      });
      hapticSuccess();
      setNotice(`Account created for ${newEmail.trim().toLowerCase()}.`);
      setCreateOpen(false);
      setNewEmail('');
      setNewName('');
      setNewPassword('');
      setNewReason('');
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const updateUser = async () => {
    if (!selected) return;
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request(`/ops/users/${selected.ID}`, {
        method: 'PATCH',
        body: {
          email: editEmail.trim().toLowerCase(),
          display_name: editName.trim(),
          status: editStatus,
          ...(editPassword ? { password: editPassword } : {}),
          reason: editReason.trim() || 'Updated by Super Admin via mobile',
        },
      });
      hapticSuccess();
      setNotice(`Updated account for ${editEmail.trim().toLowerCase()}.`);
      setSelected(null);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const applyRole = async (reason: string) => {
    if (!roleModal) return;
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request(`/ops/users/${roleModal.user.ID}/roles`, {
        method: 'POST',
        body: { role: roleModal.role, grant: roleModal.grant, reason },
      });
      hapticSuccess();
      setNotice(
        `${roleModal.grant ? 'Granted' : 'Revoked'} ${roleTitle(roleModal.role as never)} on ${roleModal.user.Email}. Active sessions invalidated.`,
      );
      setRoleModal(null);
      setSelected(null);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const deleteUser = async (reason: string) => {
    if (!deleteModal) return;
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request(`/ops/users/${deleteModal.ID}`, { method: 'DELETE', body: { reason } });
      hapticSuccess();
      setNotice(`Deleted user ${deleteModal.Email}.`);
      setDeleteModal(null);
      setSelected(null);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const repairSeller = async () => {
    if (!repairModal) return;
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request(`/ops/users/${repairModal.ID}/repair-seller`, { method: 'POST' });
      hapticSuccess();
      setNotice(`Verified seller profile for ${repairModal.DisplayName || repairModal.Email}.`);
      setRepairModal(null);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const exportCsv = async () => {
    if (!account) return;
    setErr('');
    try {
      const dir = new Directory(Paths.cache, 'exports');
      if (!dir.exists) dir.create({ intermediates: true });
      const file = new File(dir, `weevcrafts-users-${Date.now()}.csv`);
      const downloaded = await File.downloadFileAsync(
        `${catalogOrigin()}/api/v1/mobile/ops/users/export.csv${qParam}`,
        file,
        { headers: { Authorization: `Bearer ${account.token}` } },
      );
      await Sharing.shareAsync(downloaded.uri, { mimeType: 'text/csv', dialogTitle: 'Export users CSV' });
    } catch (e) {
      setErr((e as Error).message || 'CSV export failed.');
    }
  };

  return (
    <>
      <SearchField
        value={search}
        onChangeText={setSearch}
        placeholder="Search by email, username, or name…"
        accessibilityLabel="Search users"
      />
      <ChipBar
        value={roleFilter}
        onChange={setRoleFilter}
        options={[
          { label: 'All roles', value: 'all' },
          ...assignableRoles.map((r) => ({ label: roleTitle(r).replace(' workspace', ''), value: r })),
        ]}
      />
      <ChipBar
        value={statusFilter}
        onChange={setStatusFilter}
        options={[
          { label: 'All statuses', value: 'all' },
          { label: 'Active', value: 'active' },
          { label: 'Suspended', value: 'suspended' },
        ]}
      />
      <View style={workspaceStyles.row}>
        <Action compact label="+ Create user" onPress={() => setCreateOpen(true)} />
        <Action compact secondary label="Export CSV" onPress={() => void exportCsv()} />
      </View>
      <Alert>{err}</Alert>
      <Alert tone="success">{notice}</Alert>

      <ReadResult query={query} empty="No user accounts match.">
        {(items) => {
          const filtered = items.filter((u) => {
            if (statusFilter !== 'all' && u.Status !== statusFilter) return false;
            if (roleFilter !== 'all' && !(u.Roles ?? []).includes(roleFilter)) return false;
            return true;
          });
          if (!filtered.length) return <Card><Copy>No matching accounts in this filter.</Copy></Card>;
          return (
            <>
              {filtered.slice(0, visibleLimit).map((u) => (
                <Card key={u.ID}>
                  <View style={workspaceStyles.between}>
                    <Subheading>{u.DisplayName || u.Email}</Subheading>
                    <StatusBadge status={u.Status} />
                  </View>
                  <DetailRow label="Email" value={u.Email} />
                  {u.Username ? <DetailRow label="Username" value={`@${u.Username}`} /> : null}
                  <DetailRow
                    label="Role"
                    value={u.Roles?.length ? u.Roles.map((r) => statusLabel(r)).join(', ') : 'Unassigned'}
                  />
                  {u.LastActiveAt ? (
                    <DetailRow label="Last active" value={new Date(u.LastActiveAt).toLocaleDateString()} />
                  ) : null}
                  <Action compact secondary label="Manage user & roles" onPress={() => openManage(u)} />
                </Card>
              ))}
              {filtered.length > visibleLimit ? (
                <Action
                  secondary
                  label={`Show more (${filtered.length - visibleLimit} remaining)`}
                  onPress={() => setVisibleLimit((n) => n + 25)}
                />
              ) : null}
            </>
          );
        }}
      </ReadResult>

      <SheetModal
        visible={createOpen}
        title="Create user account"
        subtitle="Creates an active customer, seller, or company operator."
        onClose={() => setCreateOpen(false)}
      >
        <Field label="Email" value={newEmail} onChangeText={setNewEmail} autoCapitalize="none" keyboardType="email-address" />
        <Field label="Display name" value={newName} onChangeText={setNewName} />
        <Field
          label="Initial password"
          hint="Minimum 12 characters"
          value={newPassword}
          onChangeText={setNewPassword}
          secureTextEntry
        />
        <ChipBar
          value={newRole}
          onChange={setNewRole}
          options={assignableRoles.map((r) => ({ label: roleTitle(r), value: r }))}
        />
        <Field label="Audit reason" value={newReason} onChangeText={setNewReason} placeholder="Staff onboarding" />
        <Action
          label={busy ? 'Creating…' : 'Create user'}
          disabled={busy || !newEmail.trim() || !newName.trim() || newPassword.length < 12}
          onPress={() => void createUser()}
        />
      </SheetModal>

      <SheetModal
        visible={!!selected}
        title={selected?.DisplayName || selected?.Email || 'Manage account'}
        subtitle={selected ? `User #${selected.ID} · ${selected.Email}` : undefined}
        onClose={() => setSelected(null)}
      >
        {selected ? (
          <>
            <Subheading>Profile & access status</Subheading>
            <Field label="Email" value={editEmail} onChangeText={setEditEmail} autoCapitalize="none" keyboardType="email-address" />
            <Field label="Display name" value={editName} onChangeText={setEditName} />
            <ChipBar
              value={editStatus}
              onChange={setEditStatus}
              options={[
                { label: 'Active', value: 'active' },
                { label: 'Suspended', value: 'suspended' },
              ]}
            />
            <Field
              label="Reset password (optional)"
              hint="Leave blank to keep current password (min 12 chars if changed)"
              value={editPassword}
              onChangeText={setEditPassword}
              secureTextEntry
            />
            <Field label="Audit reason" value={editReason} onChangeText={setEditReason} placeholder="Reason for account update" />
            <Action
              label={busy ? 'Saving…' : 'Save account changes'}
              disabled={busy || !editEmail.trim() || !editName.trim() || (editPassword.length > 0 && editPassword.length < 12)}
              onPress={() => void updateUser()}
            />

            <View style={superStyles.divider} />
            <Subheading>Role assignment (1 active role rule)</Subheading>
            <ChipBar
              value={targetRole}
              onChange={setTargetRole}
              options={assignableRoles.map((r) => ({ label: roleTitle(r), value: r }))}
            />
            <View style={workspaceStyles.row}>
              <Action
                compact
                label="Grant role"
                onPress={() => setRoleModal({ user: selected, role: targetRole, grant: true })}
              />
              {(selected.Roles ?? []).map((r) => (
                <Action
                  key={r}
                  compact
                  secondary
                  label={`Revoke ${statusLabel(r)}`}
                  onPress={() => setRoleModal({ user: selected, role: r, grant: false })}
                />
              ))}
            </View>

            <View style={superStyles.divider} />
            <View style={workspaceStyles.row}>
              <Action compact secondary label="Repair seller profile" onPress={() => setRepairModal(selected)} />
              {selected.ID !== account?.userId ? (
                <Action compact danger label="Delete user" onPress={() => setDeleteModal(selected)} />
              ) : null}
            </View>
          </>
        ) : null}
      </SheetModal>

      <ConfirmActionModal
        visible={!!roleModal}
        title={roleModal?.grant ? 'Assign role' : 'Revoke role'}
        message={`${roleModal?.grant ? 'Grant' : 'Revoke'} ${roleModal?.role ?? ''} for ${roleModal?.user.Email ?? ''}? Existing sessions will be signed out immediately.`}
        confirmLabel="Confirm"
        requireReason
        busy={busy}
        onCancel={() => setRoleModal(null)}
        onConfirm={(reason) => void applyRole(reason)}
      />

      <ConfirmActionModal
        visible={!!repairModal}
        title="Repair seller profile"
        message={`Ensure an active seller studio record exists for ${repairModal?.DisplayName || repairModal?.Email || ''}?`}
        confirmLabel="Verify seller"
        busy={busy}
        onCancel={() => setRepairModal(null)}
        onConfirm={() => void repairSeller()}
      />

      <ConfirmActionModal
        visible={!!deleteModal}
        title="Delete user account"
        danger
        message={`Permanently delete ${deleteModal?.Email ?? ''}? This cannot be undone.`}
        confirmLabel="Delete user"
        requireReason
        busy={busy}
        onCancel={() => setDeleteModal(null)}
        onConfirm={(reason) => void deleteUser(reason)}
      />
    </>
  );
}

export function CategoriesScreen() {
  const { request } = useAccount();
  const [search, setSearch] = useState('');
  const [modalOpen, setModalOpen] = useState(false);
  const [editingSlug, setEditingSlug] = useState<string | null>(null);
  const [slug, setSlug] = useState('');
  const [name, setName] = useState('');
  const [order, setOrder] = useState('10');
  const [showNav, setShowNav] = useState(true);
  const [reason, setReason] = useState('');
  const [pickedImage, setPickedImage] = useState<{ uri: string; name: string; type: string } | null>(null);

  const [assignCat, setAssignCat] = useState<PublicCategory | null>(null);
  const [catProdSearch, setCatProdSearch] = useState('');
  const [assignBusy, setAssignBusy] = useState(false);

  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');

  const query = useWorkspaceQuery<{ expected_release: number; categories: PublicCategory[] }>('/ops/categories');
  const catProdsQuery = useWorkspaceQuery<{
    products: { id: number; name: string; slug: string; category_slug: string; assigned?: boolean }[];
    total: number;
  }>(
    assignCat ? `/ops/categories/${encodeURIComponent(assignCat.slug)}/products?q=${encodeURIComponent(catProdSearch.trim())}` : '',
    !!assignCat,
  );

  const openCreate = () => {
    setEditingSlug(null);
    setSlug('');
    setName('');
    setOrder('10');
    setShowNav(true);
    setReason('');
    setPickedImage(null);
    setModalOpen(true);
  };

  const openEdit = (cat: PublicCategory) => {
    setEditingSlug(cat.slug);
    setSlug(cat.slug);
    setName(cat.name);
    setOrder(String(cat.display_order));
    setShowNav(cat.show_in_navigation);
    setReason('');
    setPickedImage(null);
    setModalOpen(true);
  };

  const pickCategoryImage = async () => {
    const perm = await ImagePicker.requestMediaLibraryPermissionsAsync();
    if (!perm.granted) {
      setErr('Photo library permission is required to choose a category image.');
      return;
    }
    const res = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ['images'], quality: 0.85 });
    if (res.canceled || !res.assets[0]) return;
    const a = res.assets[0];
    setPickedImage({
      uri: a.uri,
      name: a.fileName || 'category.jpg',
      type: a.mimeType || 'image/jpeg',
    });
  };

  const saveCategory = async () => {
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      const expRel = query.data?.expected_release ?? 0;
      if (editingSlug) {
        await request(`/ops/categories/${encodeURIComponent(editingSlug)}`, {
          method: 'PATCH',
          body: {
            name: name.trim(),
            display_order: Number(order || '10'),
            show_in_navigation: showNav,
            expected_release: expRel,
            reason: reason.trim() || 'Updated category via mobile super admin',
          },
        });
        setNotice(`Category "${name.trim()}" updated.`);
      } else if (pickedImage) {
        const form = new FormData();
        form.append('slug', slug.trim().toLowerCase());
        form.append('name', name.trim());
        form.append('display_order', String(Number(order || '10')));
        form.append('show_in_navigation', String(showNav));
        form.append('expected_release', String(expRel));
        form.append('reason', reason.trim() || 'Added category via mobile super admin');
        form.append('image_file', pickedImage as unknown as Blob);
        await request('/ops/categories', { method: 'POST', body: form });
        setNotice(`Category "${name.trim()}" published.`);
      } else {
        await request('/ops/categories', {
          method: 'POST',
          body: {
            slug: slug.trim().toLowerCase(),
            name: name.trim(),
            display_order: Number(order || '10'),
            show_in_navigation: showNav,
            expected_release: expRel,
            reason: reason.trim() || 'Added category via mobile super admin',
          },
        });
        setNotice(`Category "${name.trim()}" published.`);
      }
      hapticSuccess();
      setModalOpen(false);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const assignProduct = async (productId: number, intent: 'assign' | 'remove') => {
    if (!assignCat || assignBusy) return;
    setAssignBusy(true);
    setErr('');
    try {
      await request(`/ops/categories/${encodeURIComponent(assignCat.slug)}/products`, {
        method: 'POST',
        body: {
          product_ids: [productId],
          intent,
          reason: `Category ${intent} via mobile super admin`,
        },
      });
      hapticSuccess();
      await catProdsQuery.refetch();
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setAssignBusy(false);
    }
  };

  const q = search.trim().toLowerCase();

  return (
    <>
      <SearchField value={search} onChangeText={setSearch} placeholder="Filter categories…" />
      <Action compact label="+ New category" onPress={openCreate} />
      <Alert>{err}</Alert>
      <Alert tone="success">{notice}</Alert>

      <ReadResult query={query} empty="No categories match.">
        {(data) => {
          const list = (data.categories ?? []).filter(
            (c) => !q || c.name.toLowerCase().includes(q) || c.slug.toLowerCase().includes(q),
          );
          if (!list.length) return <Card><Copy>No categories match.</Copy></Card>;
          return list.map((c) => (
            <Card key={c.slug}>
              <View style={workspaceStyles.between}>
                <Subheading>{c.name}</Subheading>
                <StatusBadge status={c.show_in_navigation ? 'published' : 'hidden'} />
              </View>
              <DetailRow label="Slug" value={c.slug} />
              <DetailRow label="Display order" value={`#${c.display_order}`} />
              <DetailRow label="Products" value={c.product_count ?? 0} />
              <View style={workspaceStyles.row}>
                <Action compact secondary label="Edit" onPress={() => openEdit(c)} />
                <Action compact secondary label="Products" onPress={() => setAssignCat(c)} />
              </View>
            </Card>
          ));
        }}
      </ReadResult>

      <SheetModal
        visible={modalOpen}
        title={editingSlug ? `Edit ${editingSlug}` : 'Publish storefront category'}
        onClose={() => setModalOpen(false)}
      >
        {!editingSlug ? (
          <Field label="Slug" value={slug} onChangeText={setSlug} autoCapitalize="none" placeholder="bamboo-crafts" />
        ) : null}
        <Field label="Display name" value={name} onChangeText={setName} placeholder="Bamboo crafts" />
        <Field label="Display order" value={order} onChangeText={setOrder} keyboardType="number-pad" />
        <View style={workspaceStyles.between}>
          <Text style={workspaceStyles.emphasis}>Show in navigation</Text>
          <Switch value={showNav} onValueChange={setShowNav} trackColor={{ false: colors.border, true: colors.forest }} />
        </View>
        {!editingSlug ? (
          <Action
            compact
            secondary
            label={pickedImage ? `Image: ${pickedImage.name}` : 'Choose category image'}
            onPress={() => void pickCategoryImage()}
          />
        ) : null}
        <Field label="Audit reason" value={reason} onChangeText={setReason} placeholder="Storefront update" />
        <Action
          label={busy ? 'Saving…' : editingSlug ? 'Save changes' : 'Publish category'}
          disabled={busy || (!editingSlug && !slug.trim()) || !name.trim()}
          onPress={() => void saveCategory()}
        />
      </SheetModal>

      <SheetModal
        visible={!!assignCat}
        title={assignCat ? `Products in ${assignCat.name}` : 'Category products'}
        onClose={() => setAssignCat(null)}
      >
        <SearchField value={catProdSearch} onChangeText={setCatProdSearch} placeholder="Search catalog products…" />
        <ReadResult query={catProdsQuery} empty="No products found.">
          {({ products }) =>
            (products ?? []).slice(0, 30).map((p) => {
              const inCat = p.category_slug === assignCat?.slug || p.assigned;
              return (
                <View key={p.id} style={superStyles.listRow}>
                  <View style={{ flex: 1 }}>
                    <Text style={superStyles.rowTitle}>{p.name}</Text>
                    <Copy>{p.slug}</Copy>
                  </View>
                  <Action
                    compact
                    secondary={!inCat}
                    label={inCat ? 'In category' : 'Assign'}
                    disabled={assignBusy || inCat}
                    onPress={() => void assignProduct(p.id, 'assign')}
                  />
                </View>
              );
            })
          }
        </ReadResult>
      </SheetModal>
    </>
  );
}

type CommissionPayload = {
  Records?: { ID?: string; Name?: string; Category?: string; BasisPoints?: number; Active?: boolean }[];
  records?: { id?: string; name?: string; category_slug?: string; basis_points?: number; active?: boolean }[];
  Items?: { ID?: string; Name?: string; Category?: string; BasisPoints?: number; Active?: boolean }[];
  items?: { id?: string; name?: string; category_slug?: string; basis_points?: number; active?: boolean }[];
};

type CommissionException = {
  id?: number;
  scope?: 'product' | 'seller' | string;
  product_id?: number;
  seller_id?: number;
  product_name?: string;
  seller_name?: string;
  basis_points?: number;
  active?: boolean;
  reason?: string;
};

type CommissionExceptionPayload = {
  records?: CommissionException[];
  Records?: CommissionException[];
  default_basis_points?: number;
};

export function CommissionsScreen() {
  const { request } = useAccount();
  const [search, setSearch] = useState('');
  const [modalOpen, setModalOpen] = useState(false);
  const [editId, setEditId] = useState<string | null>(null);
  const [name, setName] = useState('');
  const [categorySlug, setCategorySlug] = useState('');
  const [basisPoints, setBasisPoints] = useState('1500');
  const [active, setActive] = useState(true);
  const [reason, setReason] = useState('');
  const [exceptionOpen, setExceptionOpen] = useState(false);
  const [exceptionScope, setExceptionScope] = useState<'product' | 'seller'>('product');
  const [exceptionProductID, setExceptionProductID] = useState('');
  const [exceptionSellerID, setExceptionSellerID] = useState('');
  const [exceptionBasisPoints, setExceptionBasisPoints] = useState('1500');
  const [exceptionActive, setExceptionActive] = useState(true);
  const [exceptionReason, setExceptionReason] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<{ id: string; title: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');

  const query = useWorkspaceQuery<CommissionPayload>('/ops/commissions');
  const exceptionQuery = useWorkspaceQuery<CommissionExceptionPayload>('/ops/commission-exceptions');

  const openCreate = () => {
    setEditId(null);
    setName('');
    setCategorySlug('');
    setBasisPoints('1500');
    setActive(true);
    setReason('');
    setModalOpen(true);
  };

  const openEdit = (r: { id: string; title: string; cat: string; bp: number; isActive: boolean }) => {
    setEditId(r.id);
    setName(r.title);
    setCategorySlug(r.cat === 'All categories' ? '' : r.cat);
    setBasisPoints(String(r.bp));
    setActive(r.isActive);
    setReason('');
    setModalOpen(true);
  };

  const saveRule = async () => {
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      const payload = {
        name: name.trim(),
        category_slug: categorySlug.trim().toLowerCase(),
        basis_points: Number(basisPoints || '1500'),
        active,
        reason: reason.trim() || 'Updated marketplace commission schedule',
      };
      if (editId) {
        await request(`/ops/commissions/${encodeURIComponent(editId)}`, { method: 'PATCH', body: payload });
        setNotice(`Commission rule "${name.trim()}" updated.`);
      } else {
        await request('/ops/commissions', { method: 'POST', body: payload });
        setNotice('Commission rule created.');
      }
      hapticSuccess();
      setModalOpen(false);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const confirmDelete = async () => {
    if (!deleteTarget) return;
    setBusy(true);
    setErr('');
    try {
      await request(`/ops/commissions/${encodeURIComponent(deleteTarget.id)}`, { method: 'DELETE' });
      hapticSuccess();
      setNotice(`Removed commission rule "${deleteTarget.title}".`);
      setDeleteTarget(null);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const q = search.trim().toLowerCase();
  const exceptions = exceptionQuery.data?.records ?? exceptionQuery.data?.Records ?? [];

  const saveException = async () => {
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request('/ops/commission-exceptions', {
        method: 'POST',
        body: {
          scope: exceptionScope,
          product_id: exceptionScope === 'product' ? Number(exceptionProductID) : 0,
          seller_id: Number(exceptionSellerID || 0),
          basis_points: Number(exceptionBasisPoints || '1500'),
          active: exceptionActive,
          reason: exceptionReason.trim() || 'Scoped commission exception',
        },
      });
      hapticSuccess();
      setNotice(`${exceptionScope === 'product' ? 'Product' : 'Seller'} commission exception saved.`);
      setExceptionOpen(false);
      setExceptionProductID('');
      setExceptionSellerID('');
      setExceptionReason('');
      await exceptionQuery.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const deleteException = async (item: CommissionException) => {
    if (!item.id || (item.scope !== 'product' && item.scope !== 'seller')) return;
    setBusy(true);
    setErr('');
    try {
      await request(`/ops/commission-exceptions/${item.scope}/${item.id}`, { method: 'DELETE' });
      hapticSuccess();
      setNotice('Commission exception removed.');
      await exceptionQuery.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <SearchField value={search} onChangeText={setSearch} placeholder="Filter commission rules…" />
      <Action compact label="+ New commission rule" onPress={openCreate} />
      <Action compact secondary label="+ Product / seller exception" onPress={() => setExceptionOpen(true)} />
      <Alert>{err}</Alert>
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={exceptionQuery} empty="No product or seller exceptions configured.">
        {() => exceptions.length ? (
          <Card>
            <Subheading>Scoped exceptions</Subheading>
            <Copy>Priority: product, seller, category, then the standard 15% default.</Copy>
            {exceptions.map((item) => (
              <View key={`${item.scope}-${item.id}`} style={superStyles.listRow}>
                <View style={{ flex: 1 }}>
                  <Text style={superStyles.rowTitle}>{item.scope === 'product' ? `Product #${item.product_id}` : `Seller #${item.seller_id}`}</Text>
                  <Copy>{`${((item.basis_points ?? 1500) / 100).toFixed(2)}% · ${item.active === false ? 'paused' : 'active'}`}</Copy>
                </View>
                <Action compact danger label="Remove" disabled={busy} onPress={() => void deleteException(item)} />
              </View>
            ))}
          </Card>
        ) : null}
      </ReadResult>
      <ReadResult query={query} empty="No commission rules match.">
        {(data) => {
          const list = (data.Records ?? data.records ?? data.Items ?? data.items ?? []).filter((r: Record<string, unknown>) => {
            if (!q) return true;
            const t = String(r.Name ?? r.name ?? '').toLowerCase();
            const c = String(r.Category ?? r.category_slug ?? '').toLowerCase();
            return t.includes(q) || c.includes(q);
          });
          if (!list.length) return <Card><Copy>No commission rules match.</Copy></Card>;
          return list.map((r: Record<string, unknown>, i: number) => {
            const id = String(r.ID ?? r.id ?? i);
            const title = String(r.Name ?? r.name ?? `Rule #${id}`);
            const bp = Number(r.BasisPoints ?? r.basis_points ?? 0);
            const cat = String(r.Category ?? r.category_slug ?? '') || 'All categories';
            const isActive = Boolean(r.Active ?? r.active);
            return (
              <Card key={id}>
                <View style={workspaceStyles.between}>
                  <Subheading>{title}</Subheading>
                  <StatusBadge status={isActive ? 'active' : 'hidden'} />
                </View>
                <DetailRow label="Category" value={cat} />
                <DetailRow label="Rate" value={`${(bp / 100).toFixed(2)}% (${bp} bps)`} />
                <View style={workspaceStyles.row}>
                  <Action compact secondary label="Edit" onPress={() => openEdit({ id, title, cat, bp, isActive })} />
                  <Action compact danger label="Delete" onPress={() => setDeleteTarget({ id, title })} />
                </View>
              </Card>
            );
          });
        }}
      </ReadResult>

      <SheetModal
        visible={modalOpen}
        title={editId ? 'Edit commission rule' : 'New commission rule'}
        onClose={() => setModalOpen(false)}
      >
        <Field label="Rule name" value={name} onChangeText={setName} placeholder="Standard Textiles 15%" />
        <Field label="Category slug (blank for default)" value={categorySlug} onChangeText={setCategorySlug} autoCapitalize="none" />
        <Field label="Basis points (1500 = 15%)" value={basisPoints} onChangeText={setBasisPoints} keyboardType="number-pad" />
        <View style={workspaceStyles.between}>
          <Text style={workspaceStyles.emphasis}>Active</Text>
          <Switch value={active} onValueChange={setActive} trackColor={{ false: colors.border, true: colors.forest }} />
        </View>
        <Field label="Audit reason" value={reason} onChangeText={setReason} placeholder="Policy update" />
        <Action label={busy ? 'Saving…' : 'Save rule'} disabled={busy || !name.trim()} onPress={() => void saveRule()} />
      </SheetModal>

      <SheetModal visible={exceptionOpen} title="New scoped commission exception" onClose={() => setExceptionOpen(false)}>
        <ChipBar
          value={exceptionScope}
          onChange={(value) => setExceptionScope(value as 'product' | 'seller')}
          options={[{ label: 'Product', value: 'product' }, { label: 'Seller', value: 'seller' }]}
        />
        {exceptionScope === 'product' ? <Field label="Product ID" value={exceptionProductID} onChangeText={setExceptionProductID} keyboardType="number-pad" /> : null}
        <Field label="Seller ID" value={exceptionSellerID} onChangeText={setExceptionSellerID} keyboardType="number-pad" />
        <Field label="Basis points (900–1500)" value={exceptionBasisPoints} onChangeText={setExceptionBasisPoints} keyboardType="number-pad" />
        <View style={workspaceStyles.between}>
          <Text style={workspaceStyles.emphasis}>Active</Text>
          <Switch value={exceptionActive} onValueChange={setExceptionActive} trackColor={{ false: colors.border, true: colors.forest }} />
        </View>
        <Field label="Audit reason" value={exceptionReason} onChangeText={setExceptionReason} placeholder="Approved seller agreement" />
        <Action label={busy ? 'Saving…' : 'Save exception'} disabled={busy || (exceptionScope === 'product' ? !exceptionProductID.trim() : !exceptionSellerID.trim())} onPress={() => void saveException()} />
      </SheetModal>

      <ConfirmActionModal
        visible={!!deleteTarget}
        title="Delete commission rule"
        danger
        message={`Remove commission rule "${deleteTarget?.title ?? ''}"?`}
        confirmLabel="Delete rule"
        busy={busy}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={() => void confirmDelete()}
      />
    </>
  );
}

type PayoutControlPayload = {
  records?: { seller_id: number; seller_name?: string; weekly_limit_cents?: number; automatic_enabled?: boolean; emergency_paused?: boolean; pause_reason?: string }[];
  default_weekly_limit_cents?: number;
  window?: string;
};

export function PayoutControlsScreen() {
  const { request } = useAccount();
  const query = useWorkspaceQuery<PayoutControlPayload>('/ops/payout-controls');
  const [sellerID, setSellerID] = useState('');
  const [limitRupees, setLimitRupees] = useState('10000');
  const [automatic, setAutomatic] = useState(true);
  const [paused, setPaused] = useState(false);
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');

  const save = async () => {
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request('/ops/payout-controls', {
        method: 'POST',
        body: {
          seller_id: Number(sellerID),
          weekly_limit_cents: Math.max(0, Math.round(Number(limitRupees || '10000') * 100)),
          automatic_enabled: automatic,
          emergency_paused: paused,
          pause_reason: reason.trim(),
        },
      });
      hapticSuccess();
      setNotice(`Payout control saved for seller #${sellerID}.`);
      setSellerID('');
      setReason('');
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
      <Card accent>
        <Subheading>Automatic payout guardrails</Subheading>
        <Copy>Default: ₹10,000 per seller per Wednesday–Tuesday window. Pending, approved and in-flight batches count toward the cap; emergency pause stops dispatch while reconciliation continues.</Copy>
        <Field label="Seller ID" value={sellerID} onChangeText={setSellerID} keyboardType="number-pad" />
        <Field label="Weekly limit (₹)" value={limitRupees} onChangeText={setLimitRupees} keyboardType="number-pad" />
        <View style={workspaceStyles.between}><Text style={workspaceStyles.emphasis}>Automatic payouts enabled</Text><Switch value={automatic} onValueChange={setAutomatic} trackColor={{ false: colors.border, true: colors.forest }} /></View>
        <View style={workspaceStyles.between}><Text style={workspaceStyles.emphasis}>Emergency pause</Text><Switch value={paused} onValueChange={setPaused} trackColor={{ false: colors.border, true: colors.clay }} /></View>
        <Field label="Pause / change reason" value={reason} onChangeText={setReason} placeholder="Required when pausing" />
        <Action label={busy ? 'Saving…' : 'Save payout control'} disabled={busy || !sellerID.trim() || (paused && reason.trim().length < 10)} onPress={() => void save()} />
      </Card>
      <Alert>{err}</Alert>
      <Alert tone="success">{notice}</Alert>
      <ReadResult query={query} empty="No seller payout controls found.">
        {(data) => (data.records ?? []).map((item) => (
          <Card key={item.seller_id}>
            <View style={workspaceStyles.between}><Subheading>{item.seller_name || `Seller #${item.seller_id}`}</Subheading><StatusBadge status={item.emergency_paused ? 'paused' : item.automatic_enabled === false ? 'manual' : 'active'} /></View>
            <DetailRow label="Weekly cap" value={money(item.weekly_limit_cents ?? 1000000)} />
            {item.pause_reason ? <DetailRow label="Reason" value={item.pause_reason} /> : null}
          </Card>
        ))}
      </ReadResult>
    </>
  );
}

type SetupSubmissionRow = {
  ID: number;
  SellerID: number;
  VariantID: number;
  Kind: string;
  Status: string;
  Revision: number;
  Seller?: string;
  Product?: string;
  Note?: string;
  Payload?: Record<string, unknown>;
};

export function FulfillmentSetupScreen() {
  const { request } = useAccount();
  const [history, setHistory] = useState<'pending' | 'confirmed'>('pending');
  const [inspectId, setInspectId] = useState<number | null>(null);
  const [modal, setModal] = useState<{ item: SetupSubmissionRow; approve: boolean } | null>(null);
  const [batchModal, setBatchModal] = useState(false);

  const [setupSheet, setSetupSheet] = useState<'shipping' | 'tax' | 'parcel' | null>(null);
  const [sellerId, setSellerId] = useState('');
  const [variantId, setVariantId] = useState('');
  const [pickupLocation, setPickupLocation] = useState('');
  const [postalCode, setPostalCode] = useState('');
  const [hsn, setHsn] = useState('');
  const [rateBP, setRateBP] = useState('500');
  const [returnClass, setReturnClass] = useState('textile_craft');
  const [weightG, setWeightG] = useState('500');
  const [lengthCM, setLengthCM] = useState('20');
  const [widthCM, setWidthCM] = useState('15');
  const [heightCM, setHeightCM] = useState('10');
  const [setupReason, setSetupReason] = useState('');

  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');

  const query = useWorkspaceQuery<{ items: SetupSubmissionRow[] | null }>(
    `/ops/fulfillment-reviews?history=${history}`,
  );
  const detailQuery = useWorkspaceQuery<{
    submission: SetupSubmissionRow;
    defaults?: Record<string, unknown>;
    current_invoice?: Record<string, unknown>;
  }>(inspectId ? `/ops/fulfillment-reviews/${inspectId}` : '', !!inspectId);

  const review = async (note: string) => {
    if (!modal) return;
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request(`/ops/fulfillment-reviews/${modal.item.ID}/review`, {
        method: 'POST',
        body: { revision: modal.item.Revision, approve: modal.approve, review_note: note },
      });
      hapticSuccess();
      setNotice(`Submission #${modal.item.ID} ${modal.approve ? 'approved' : 'rejected'}.`);
      setModal(null);
      setInspectId(null);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const batchApproveTax = async (note: string) => {
    const items = (query.data?.items ?? []).filter((s) => (s.Kind ?? '').toLowerCase().includes('tax'));
    if (!items.length) return;
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      const revisions: Record<number, number> = {};
      for (const s of items) revisions[s.ID] = s.Revision;
      await request('/ops/fulfillment-reviews/batch-tax', {
        method: 'POST',
        body: { revisions, review_note: note },
      });
      hapticSuccess();
      setNotice(`Approved ${items.length} matching tax submission(s).`);
      setBatchModal(false);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const saveDirectSetup = async () => {
    if (!setupSheet) return;
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      const sid = Number(sellerId);
      const vid = Number(variantId);
      if (setupSheet === 'shipping') {
        await request('/ops/setup/save-shipping', {
          method: 'POST',
          body: { seller_id: sid, pickup_location: pickupLocation.trim(), postal_code: postalCode.trim(), reason: setupReason.trim() || 'Super admin shipping setup' },
        });
      } else if (setupSheet === 'tax') {
        await request('/ops/setup/save-tax', {
          method: 'POST',
          body: { seller_id: sid, variant_id: vid, hsn: hsn.trim(), rate_basis_points: Number(rateBP || '0'), return_class: returnClass, reason: setupReason.trim() || 'Super admin tax setup' },
        });
      } else {
        await request('/ops/setup/save-parcel', {
          method: 'POST',
          body: {
            seller_id: sid,
            variant_id: vid,
            parcel: {
              WeightGrams: Number(weightG || '500'),
              LengthCM: Number(lengthCM || '20'),
              WidthCM: Number(widthCM || '15'),
              HeightCM: Number(heightCM || '10'),
            },
          },
        });
      }
      hapticSuccess();
      setNotice(`Saved ${setupSheet} setup.`);
      setSetupSheet(null);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const pendingTaxCount = (query.data?.items ?? []).filter((s) => (s.Kind ?? '').toLowerCase().includes('tax')).length;

  return (
    <>
      <ChipBar
        value={history}
        onChange={setHistory}
        options={[
          { label: 'Needs review', value: 'pending' },
          { label: 'Confirmed', value: 'confirmed' },
        ]}
      />
      <View style={workspaceStyles.row}>
        <Action compact secondary label="Set shipping" onPress={() => setSetupSheet('shipping')} />
        <Action compact secondary label="Set tax/class" onPress={() => setSetupSheet('tax')} />
        <Action compact secondary label="Set parcel" onPress={() => setSetupSheet('parcel')} />
        {history === 'pending' && pendingTaxCount > 0 ? (
          <Action compact label={`Batch approve tax (${pendingTaxCount})`} onPress={() => setBatchModal(true)} />
        ) : null}
      </View>
      <Alert>{err}</Alert>
      <Alert tone="success">{notice}</Alert>

      <ReadResult query={query} empty="No fulfillment setup submissions in this view.">
        {(data) => {
          const items = data.items ?? [];
          if (!items.length) return <Card><Copy>No fulfillment setup submissions in this view.</Copy></Card>;
          return items.map((s) => (
            <Card key={s.ID}>
              <View style={workspaceStyles.between}>
                <Subheading>{s.Seller || `Seller #${s.SellerID}`}</Subheading>
                <StatusBadge status={s.Status} />
              </View>
              <DetailRow label="Type" value={statusLabel(s.Kind)} />
              {s.Product ? <DetailRow label="Product" value={s.Product} /> : null}
              <DetailRow label="Revision" value={`#${s.Revision}`} />
              {s.Note ? <Copy>{s.Note}</Copy> : null}
              <View style={workspaceStyles.row}>
                <Action compact secondary label="Inspect" onPress={() => setInspectId(s.ID)} />
                {history === 'pending' ? (
                  <>
                    <Action compact label="Approve" onPress={() => setModal({ item: s, approve: true })} />
                    <Action compact danger label="Reject" onPress={() => setModal({ item: s, approve: false })} />
                  </>
                ) : null}
              </View>
            </Card>
          ));
        }}
      </ReadResult>

      <SheetModal visible={!!inspectId} title={`Submission #${inspectId ?? ''}`} onClose={() => setInspectId(null)}>
        <ReadResult query={detailQuery}>
          {(d) => (
            <>
              <DetailRow label="Seller" value={d.submission.Seller || `#${d.submission.SellerID}`} />
              <DetailRow label="Kind" value={statusLabel(d.submission.Kind)} />
              <DetailRow label="Status" value={statusLabel(d.submission.Status)} />
              {d.submission.Product ? <DetailRow label="Product" value={d.submission.Product} /> : null}
              {d.submission.Payload ? (
                <Card accent>
                  <Subheading>Submitted data</Subheading>
                  {Object.entries(d.submission.Payload ?? {}).map(([k, v]) => (
                    <DetailRow key={k} label={statusLabel(k)} value={typeof v === 'object' ? JSON.stringify(v) : String(v)} />
                  ))}
                </Card>
              ) : null}
              {d.submission.Status === 'pending' ? (
                <View style={workspaceStyles.row}>
                  <Action compact label="Approve" onPress={() => setModal({ item: d.submission, approve: true })} />
                  <Action compact danger label="Reject" onPress={() => setModal({ item: d.submission, approve: false })} />
                </View>
              ) : null}
            </>
          )}
        </ReadResult>
      </SheetModal>

      <SheetModal
        visible={!!setupSheet}
        title={setupSheet === 'shipping' ? 'Save seller pickup' : setupSheet === 'tax' ? 'Save tax & return class' : 'Save variant parcel'}
        onClose={() => setSetupSheet(null)}
      >
        <Field label="Seller ID" value={sellerId} onChangeText={setSellerId} keyboardType="number-pad" />
        {setupSheet !== 'shipping' ? (
          <Field label="Variant ID" value={variantId} onChangeText={setVariantId} keyboardType="number-pad" />
        ) : null}
        {setupSheet === 'shipping' ? (
          <>
            <Field label="Shiprocket pickup location" value={pickupLocation} onChangeText={setPickupLocation} />
            <Field label="Pickup PIN code" value={postalCode} onChangeText={setPostalCode} keyboardType="number-pad" maxLength={6} />
          </>
        ) : null}
        {setupSheet === 'tax' ? (
          <>
            <Field label="HSN code" value={hsn} onChangeText={setHsn} keyboardType="number-pad" />
            <Field label="GST basis points (500 = 5%, 1200 = 12%)" value={rateBP} onChangeText={setRateBP} keyboardType="number-pad" />
            <ChipBar
              value={returnClass}
              onChange={setReturnClass}
              options={[
                { label: 'Textile craft (7d returnable)', value: 'textile_craft' },
                { label: 'Fragile art (48h claim only)', value: 'fragile_art' },
              ]}
            />
          </>
        ) : null}
        {setupSheet === 'parcel' ? (
          <>
            <Field label="Weight (grams)" value={weightG} onChangeText={setWeightG} keyboardType="number-pad" />
            <Field label="Length (cm)" value={lengthCM} onChangeText={setLengthCM} keyboardType="number-pad" />
            <Field label="Width (cm)" value={widthCM} onChangeText={setWidthCM} keyboardType="number-pad" />
            <Field label="Height (cm)" value={heightCM} onChangeText={setHeightCM} keyboardType="number-pad" />
          </>
        ) : null}
        {setupSheet !== 'parcel' ? (
          <Field label="Audit reason" value={setupReason} onChangeText={setSetupReason} placeholder="Super admin configuration" />
        ) : null}
        <Action label={busy ? 'Saving…' : 'Save'} disabled={busy || !sellerId.trim()} onPress={() => void saveDirectSetup()} />
      </SheetModal>

      <ConfirmActionModal
        visible={!!modal}
        title={modal?.approve ? 'Approve fulfillment setup' : 'Reject fulfillment setup'}
        danger={modal?.approve === false}
        message={`Record review for submission #${modal?.item.ID ?? ''}?`}
        confirmLabel={modal?.approve ? 'Approve' : 'Reject'}
        requireReason
        reasonLabel="Review note"
        busy={busy}
        onCancel={() => setModal(null)}
        onConfirm={(note) => void review(note)}
      />

      <ConfirmActionModal
        visible={batchModal}
        title="Batch approve tax profiles"
        message={`Approve all ${pendingTaxCount} pending tax submissions in this view?`}
        confirmLabel="Approve all"
        requireReason
        reasonLabel="Batch review note"
        busy={busy}
        onCancel={() => setBatchModal(false)}
        onConfirm={(note) => void batchApproveTax(note)}
      />
    </>
  );
}

type FreightOverview = {
  MonitoringSince?: string; Activity?: {Name:string;Attempts:number;Failures:number;LastIssue?:string;LastIssueAt?:string}[];
  MatchedSellerOrders: number; CustomerShipping: number; CarrierCost: number; ShippingDiscount: number;
  Variants: number; Wrapped: number; Missing: number; Cartons: number;
  PendingInvoices: number; Discrepancies: number; MissingCosts: number;
  Booked: number; Material: number; Billed: number; WeightCharges: number;
  MatchedBill: number; MatchedBooking: number;
  Review?: { AWB: string; Courier: string; Booked: number; Billed: number; Invoiced: boolean }[] | null;
};

function FreightReview({ data, refresh }: { data: FreightOverview; refresh: () => void }) {
  const { request } = useAccount();
  const [statement, setStatement] = useState('');
  const [importing, setImporting] = useState(false);
  const [awb, setAwb] = useState('');
  const [reference, setReference] = useState('');
  const [kind, setKind] = useState('invoice');
  const [amount, setAmount] = useState('');
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const save = async () => {
    if (busy) return;
    setBusy(true);
    try {
      if (importing) {
        const result = await request<{lines:number}>('/ops/shipping-readiness', {method:'POST', body:{Statement:statement,Confirmed:true}});
        setStatement(''); setMessage(String(result.lines)+' lines matched. Existing entries were skipped.'); refresh(); return;
      }
      const [whole, fraction = ''] = amount.split('.');
      await request('/ops/shipping-readiness', { method: 'POST', body: {
        Tracking: awb.trim(), Key: reference.trim(), Kind: kind,
        FreightCents: Number(whole) * 100 + Number(fraction.padEnd(2, '0')),
      } });
      setReference('');
      setAmount('');
      setAwb('');
      setMessage('Statement entry saved.');
      refresh();
    } catch {
      setMessage(importing ? 'Import unconfirmed. Check the statement rows and retry with the original references.' : 'Entry unconfirmed. Check the AWB and invoice line before retrying with the same reference.');
    } finally {
      setConfirm(false); setImporting(false);
      setBusy(false);
    }
  };
  return (
    <Card>
      <Subheading>Shipping costs and packing</Subheading>
      {data.MonitoringSince ? <Copy>Activity since server start · {data.MonitoringSince}. Includes declined requests and retries.</Copy> : null}
      {data.Activity?.map(s => <DetailRow key={s.Name} label={s.Name} value={(s.Name==='Mobile workspace errors'?String(s.Failures):s.Failures+' failed of '+s.Attempts)+(s.LastIssue?' · '+s.LastIssue+' · '+s.LastIssueAt:'')}/>) }
      <Copy>{data.Wrapped} of {data.Variants} wrapped · {data.Missing} missing measurements · {data.Cartons} boxes</Copy>
      <Copy>{data.PendingInvoices} awaiting invoices · {data.Discrepancies} flagged · {data.MissingCosts} incomplete costs</Copy>
      <DetailRow label="Recorded bookings" value={money(data.Booked)} />
      <DetailRow label="Net statements" value={money(data.Billed)} />
      <DetailRow label="Weight charges" value={money(data.WeightCharges)} />
      <DetailRow label="Known materials" value={money(data.Material)} />
      <DetailRow label="Matched bills vs bookings" value={`${money(data.MatchedBill)} vs ${money(data.MatchedBooking)}`} />
      {data.MatchedSellerOrders > 0 ? <Copy>For {data.MatchedSellerOrders} fully invoiced seller orders · Customer shipping after refunds {money(data.CustomerShipping)} · Carrier {money(data.CarrierCost)} · Discounts {money(data.ShippingDiscount)}</Copy> : null}
      {data.Review?.map(row => (
        <Action key={row.AWB} secondary label={`${row.Courier} · ${row.AWB} · ${row.Invoiced ? money(row.Billed) : 'Awaiting invoice'}`} onPress={() => setAwb(row.AWB)} />
      ))}
      <Copy>Paste or import CSV with header awb,reference,kind,amount_inr. Up to 500 lines. Use invoice, weight, rto or credit and positive amounts.</Copy>
      <Action
        compact
        secondary
        label="Import CSV file"
        disabled={busy}
        onPress={() => {
          void DocumentPicker.getDocumentAsync({ type: ['text/csv', 'text/plain', '*/*'], copyToCacheDirectory: true })
            .then(async (res) => {
              if (res.canceled || !res.assets[0]) return;
              const file = new File(res.assets[0].uri);
              const text = await file.text();
              setStatement(text);
            })
            .catch(() => setMessage('Could not read selected CSV file.'));
        }}
      />
      <Field multiline autoCapitalize="none" autoCorrect={false} label="Freight statement CSV" value={statement} onChangeText={setStatement} />
      <Action label="Match statement" disabled={busy || !statement.trim()} onPress={() => setImporting(true)} />
      <ConfirmActionModal visible={importing} title="Verify statement" busy={busy} confirmLabel="Import"
        message="I verified the carrier statement. A conflicting row cancels this batch. Matching entries are skipped."
        onCancel={() => setImporting(false)} onConfirm={() => void save()} />
      <Field label="AWB" value={awb} onChangeText={setAwb} />
      <Field label="Invoice and line reference" value={reference} onChangeText={setReference} />
      <ChipBar value={kind} onChange={setKind} options={[
        {label:'Base freight', value:'invoice'}, {label:'Weight', value:'weight'},
        {label:'Return to origin', value:'rto'}, {label:'Credit', value:'credit'},
      ]} />
      <Field label="Amount (₹)" keyboardType="decimal-pad" value={amount} onChangeText={setAmount} />
      {message ? <Copy>{message}</Copy> : null}
      <Action label="Record statement line" disabled={busy || !awb.trim() || !reference.trim() || !/^\d{1,7}(\.\d{1,2})?$/.test(amount) || Number(amount)<=0 || Number(amount)>1000000} onPress={() => setConfirm(true)} />
      <ConfirmActionModal visible={confirm} title="Confirm statement entry" busy={busy} confirmLabel="Record"
        message={`Verify ${reference} for AWB ${awb} · ${kind} ₹${amount}. Credits reduce costs. No money moves.`}
        onCancel={() => setConfirm(false)} onConfirm={() => void save()} />
    </Card>
  );
}

export function ShippingReadinessMatrixScreen() {
  const [search, setSearch] = useState('');
  const [before, setBefore] = useState<number>(0);
  const query = useWorkspaceQuery<{ items: OpsShippingReadinessItem[] | null; next_before?: number; freight?: FreightOverview }>(
    `/ops/shipping-readiness?q=${encodeURIComponent(search.trim())}${before ? `&before=${before}` : ''}`,
  );

  return (
    <>
      <SearchField
        value={search}
        onChangeText={(v) => {
          setBefore(0);
          setSearch(v);
        }}
        placeholder="Search product or SKU…"
      />
      {query.data?.freight ? <FreightReview data={query.data.freight} refresh={() => void query.refetch()} /> : null}
      <ReadResult query={query} empty="No SKU readiness rows match.">
        {({ items, next_before }) => {
          const list = items ?? [];
          if (!list.length) return <Card><Copy>No SKU readiness rows match.</Copy></Card>;
          return (
            <>
              {list.map((item) => (
                <Card key={item.VariantID}>
                  <View style={workspaceStyles.between}>
                    <Subheading>{item.Product}</Subheading>
                    <StatusBadge status={item.LiveReady ? 'ready' : 'pending'} />
                  </View>
                  <DetailRow label="Seller" value={item.Seller} />
                  <DetailRow label="SKU · Stock" value={`${item.SKU} · ${item.Stock}`} />
                  <DetailRow label="Parcel" value={`${item.WeightGrams}g · ${item.LengthCM}×${item.WidthCM}×${item.HeightCM} cm`} />
                  <DetailRow
                    label="Checks"
                    value={`Pickup ${item.PickupReady ? '✓' : '✕'} · Invoice ${item.InvoiceReady ? '✓' : '✕'} · Tax ${item.TaxReady ? '✓' : '✕'}`}
                  />
                  {item.LiveBlocker ? <Alert>{item.LiveBlocker}</Alert> : null}
                </Card>
              ))}
              {next_before ? (
                <Action secondary label="Load next variants" onPress={() => setBefore(next_before)} />
              ) : null}
            </>
          );
        }}
      </ReadResult>
    </>
  );
}

type ReadinessPayload = {
  ready: boolean;
  paused?: boolean;
  checkout_enabled?: boolean;
  policy_published?: boolean;
  checked_at: string;
  summary: string;
  checks?: { label: string; status: string; detail: string }[];
  issues: { id: number; seller_id?: number; code: string; detail: string; opened_at?: string }[];
};

export function ReadinessScreen() {
  const { request } = useAccount();
  const [policyModal, setPolicyModal] = useState<{ action: string; label: string; danger?: boolean } | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');
  const query = useWorkspaceQuery<ReadinessPayload>('/ops/checkout-readiness');

  const triggerCheck = async () => {
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request('/ops/checkout-readiness/check', { method: 'POST' });
      hapticSuccess();
      setNotice('Checkout readiness verification queued.');
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const applyPolicyAction = async (reason: string) => {
    if (!policyModal) return;
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request('/ops/policy', {
        method: 'POST',
        body: { mode: 'policy', action: policyModal.action, reason },
      });
      hapticSuccess();
      setNotice(`${policyModal.label} completed.`);
      setPolicyModal(null);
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
      <ReadResult query={query} empty="Checkout readiness data is unavailable.">
        {(r) => (
          <>
            <Card accent>
              <View style={workspaceStyles.between}>
                <Subheading>Checkout readiness</Subheading>
                <StatusBadge status={r.paused ? 'suspended' : r.ready ? 'ready' : 'pending'} />
              </View>
              <Copy>{r.summary || 'Monitors live seller tax, shipping, and parcel completeness.'}</Copy>
              {r.checked_at && !r.checked_at.startsWith('0001') ? (
                <DetailRow label="Last checked" value={r.checked_at.slice(0, 19).replace('T', ' ')} />
              ) : null}
              <View style={workspaceStyles.row}>
                <Action label={busy ? 'Queuing…' : 'Run readiness check'} disabled={busy} onPress={() => void triggerCheck()} />
                {!r.policy_published ? (
                  <Action
                    compact
                    secondary
                    label="Publish returns policy"
                    onPress={() => setPolicyModal({ action: 'publish_policy', label: 'Publish returns policy' })}
                  />
                ) : null}
                {r.paused ? (
                  <Action
                    compact
                    label="Resume checkout"
                    onPress={() => setPolicyModal({ action: 'resume_checkout', label: 'Resume checkout' })}
                  />
                ) : (
                  <Action
                    compact
                    danger
                    label="Pause shipping"
                    onPress={() => setPolicyModal({ action: 'pause_shipping', label: 'Emergency pause shipping', danger: true })}
                  />
                )}
              </View>
            </Card>

            {r.checks?.length ? (
              <Card>
                <Subheading>Launch & integration checks</Subheading>
                {r.checks.map((c) => (
                  <View key={c.label} style={superStyles.checkItem}>
                    <View style={workspaceStyles.between}>
                      <Text style={superStyles.rowTitle}>{c.label}</Text>
                      <StatusBadge status={c.status === 'Passed' ? 'ready' : 'pending'} />
                    </View>
                    <Copy>{c.detail}</Copy>
                  </View>
                ))}
              </Card>
            ) : null}

            {(r.issues ?? []).map((issue) => (
              <Card key={issue.id}>
                <View style={workspaceStyles.between}>
                  <Subheading>{statusLabel(issue.code)}</Subheading>
                  {issue.seller_id ? <Copy>Seller #{issue.seller_id}</Copy> : null}
                </View>
                <Copy>{issue.detail}</Copy>
              </Card>
            ))}
          </>
        )}
      </ReadResult>

      <ConfirmActionModal
        visible={!!policyModal}
        title={policyModal?.label || 'Confirm policy action'}
        danger={policyModal?.danger}
        message={`Apply "${policyModal?.label ?? ''}" to the live marketplace configuration?`}
        confirmLabel="Apply"
        requireReason
        busy={busy}
        onCancel={() => setPolicyModal(null)}
        onConfirm={(reason) => void applyPolicyAction(reason)}
      />
    </>
  );
}

type SettingsPayload = {
  settings: {
    SupportEmail: string;
    ShippingInformation: string;
    InstagramURL: string;
    FacebookURL: string;
    YouTubeURL: string;
    XURL: string;
    WhatsAppURL: string;
  };
};

export function PlatformSettingsScreen() {
  const { request } = useAccount();
  const query = useWorkspaceQuery<SettingsPayload>('/ops/settings');
  const [supportEmail, setSupportEmail] = useState<string | null>(null);
  const [shippingInfo, setShippingInfo] = useState<string | null>(null);
  const [instagram, setInstagram] = useState<string | null>(null);
  const [facebook, setFacebook] = useState<string | null>(null);
  const [youtube, setYoutube] = useState<string | null>(null);
  const [xUrl, setXUrl] = useState<string | null>(null);
  const [whatsapp, setWhatsapp] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');

  const s = query.data?.settings;
  const effSupport = supportEmail ?? s?.SupportEmail ?? '';
  const effShipping = shippingInfo ?? s?.ShippingInformation ?? '';
  const effIg = instagram ?? s?.InstagramURL ?? '';
  const effFb = facebook ?? s?.FacebookURL ?? '';
  const effYt = youtube ?? s?.YouTubeURL ?? '';
  const effX = xUrl ?? s?.XURL ?? '';
  const effWa = whatsapp ?? s?.WhatsAppURL ?? '';

  const save = async () => {
    setBusy(true);
    setErr('');
    setNotice('');
    try {
      await request('/ops/settings', {
        method: 'PUT',
        body: {
          SupportEmail: effSupport.trim(),
          ShippingInformation: effShipping.trim(),
          InstagramURL: effIg.trim(),
          FacebookURL: effFb.trim(),
          YouTubeURL: effYt.trim(),
          XURL: effX.trim(),
          WhatsAppURL: effWa.trim(),
        },
      });
      hapticSuccess();
      setNotice('Storefront settings saved.');
      setSupportEmail(null);
      setShippingInfo(null);
      setInstagram(null);
      setFacebook(null);
      setYoutube(null);
      setXUrl(null);
      setWhatsapp(null);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <ReadResult query={query} empty="Platform settings are unavailable.">
      {() => (
        <Card accent>
          <Subheading>Storefront & social settings</Subheading>
          <Alert>{err}</Alert>
          <Alert tone="success">{notice}</Alert>
          <Field
            label="Support email"
            value={effSupport}
            onChangeText={setSupportEmail}
            autoCapitalize="none"
            keyboardType="email-address"
          />
          <Field label="Shipping information" value={effShipping} onChangeText={setShippingInfo} multiline />
          <Field label="Instagram URL" value={effIg} onChangeText={setInstagram} autoCapitalize="none" />
          <Field label="Facebook URL" value={effFb} onChangeText={setFacebook} autoCapitalize="none" />
          <Field label="YouTube URL" value={effYt} onChangeText={setYoutube} autoCapitalize="none" />
          <Field label="X (Twitter) URL" value={effX} onChangeText={setXUrl} autoCapitalize="none" />
          <Field label="WhatsApp support URL" value={effWa} onChangeText={setWhatsapp} autoCapitalize="none" />
          <Action label={busy ? 'Saving…' : 'Save settings'} disabled={busy} onPress={() => void save()} />
        </Card>
      )}
    </ReadResult>
  );
}

export function EmailHistoryScreen() {
  const [orderSearch, setOrderSearch] = useState('');
  const query = useWorkspaceQuery<OpsEmailDelivery[]>(
    `/ops/emails?order=${encodeURIComponent(orderSearch.trim())}`,
  );

  return (
    <>
      <SearchField
        value={orderSearch}
        onChangeText={setOrderSearch}
        placeholder="Filter by order number (e.g. WC25...)"
      />
      <ReadResult query={query} empty="No email deliveries recorded in the last 30 days.">
        {(items) =>
          items.map((row) => (
            <Card key={row.ID}>
              <View style={workspaceStyles.between}>
                <Subheading>{row.OrderNumber || 'Account / System'}</Subheading>
                <StatusBadge status={row.State} />
              </View>
              <DetailRow label="Kind" value={statusLabel(row.Kind)} />
              {row.ProviderID ? <DetailRow label="Provider ID" value={row.ProviderID} /> : null}
              <DetailRow label="Started" value={row.StartedAt?.slice(0, 19).replace('T', ' ') || '—'} />
            </Card>
          ))
        }
      </ReadResult>
    </>
  );
}

export function AuditLogScreen() {
  const [search, setSearch] = useState('');
  const [limit, setLimit] = useState(40);
  const [detail, setDetail] = useState<OpsAuditRow | null>(null);
  const query = useWorkspaceQuery<OpsAuditRow[]>('/ops/audit');
  const q = search.trim().toLowerCase();

  return (
    <>
      <SearchField
        value={search}
        onChangeText={setSearch}
        placeholder="Filter by action, resource, or actor ID…"
      />
      <ReadResult query={query} empty="No audit events recorded.">
        {(items) => {
          const filtered = items.filter(
            (a) =>
              !q ||
              a.Action.toLowerCase().includes(q) ||
              a.ResourceType.toLowerCase().includes(q) ||
              a.ActorID.toLowerCase().includes(q) ||
              a.ResourceID.toLowerCase().includes(q),
          );
          if (!filtered.length) return <Card><Copy>No matching audit events.</Copy></Card>;
          return (
            <>
              {filtered.slice(0, limit).map((a) => (
                <Card key={a.ID}>
                  <View style={workspaceStyles.between}>
                    <Subheading>{a.Action}</Subheading>
                    <Copy>Actor #{a.ActorID}</Copy>
                  </View>
                  <DetailRow label="Resource" value={`${a.ResourceType} #${a.ResourceID}`} />
                  <DetailRow label="Time" value={a.CreatedAt.slice(0, 19).replace('T', ' ')} />
                  <Action compact secondary label="Details" onPress={() => setDetail(a)} />
                </Card>
              ))}
              {filtered.length > limit ? (
                <Action secondary label={`Show more (${filtered.length - limit})`} onPress={() => setLimit((n) => n + 40)} />
              ) : null}
            </>
          );
        }}
      </ReadResult>

      <SheetModal visible={!!detail} title={detail?.Action || 'Audit event'} onClose={() => setDetail(null)}>
        {detail ? (
          <>
            <DetailRow label="Event ID" value={`#${detail.ID}`} />
            <DetailRow label="Actor" value={`#${detail.ActorID}`} />
            <DetailRow label="Resource" value={`${detail.ResourceType} #${detail.ResourceID}`} />
            <DetailRow label="Request ID" value={detail.RequestID || '—'} />
            <DetailRow label="Timestamp" value={detail.CreatedAt} />
            <Card accent>
              <Subheading>Metadata</Subheading>
              <Copy>{detail.Metadata || '{}'}</Copy>
            </Card>
          </>
        ) : null}
      </SheetModal>
    </>
  );
}

type SystemHealthPayload = {
  probes: Record<string, string>;
  payment_mode?: string;
  environment?: string;
  db_pool?: { total_conns: number; idle_conns: number; acquired_conns: number } | null;
  jobs: { id: number; kind: string; status: string; attempts: number; last_error: string; next_run_at?: string }[];
};

export function SystemHealthScreen() {
  const { request } = useAccount();
  const query = useWorkspaceQuery<SystemHealthPayload>('/ops/system-health');
  const [busyId, setBusyId] = useState<number | null>(null);
  const [err, setErr] = useState('');
  const [notice, setNotice] = useState('');

  const retryJob = async (jobId: number) => {
    setBusyId(jobId);
    setErr('');
    setNotice('');
    try {
      await request(`/ops/system-health/jobs/${jobId}/retry`, { method: 'POST' });
      hapticSuccess();
      setNotice(`Job #${jobId} re-queued.`);
      await query.refetch();
    } catch (e) {
      hapticError();
      setErr((e as Error).message);
    } finally {
      setBusyId(null);
    }
  };

  return (
    <ReadResult query={query} empty="System health data is unavailable.">
      {(h) => (
        <>
          <Alert>{err}</Alert>
          <Alert tone="success">{notice}</Alert>
          <StatGrid
            items={[
              ...Object.entries(h.probes ?? {}).map(([k, v]) => ({
                label: statusLabel(k),
                value: statusLabel(v),
              })),
              ...(h.environment ? [{ label: 'Environment', value: statusLabel(h.environment) }] : []),
              ...(h.payment_mode ? [{ label: 'Payment mode', value: statusLabel(h.payment_mode) }] : []),
            ]}
          />
          {h.db_pool ? (
            <Card>
              <Subheading>PostgreSQL connection pool</Subheading>
              <DetailRow label="Total connections" value={h.db_pool.total_conns} />
              <DetailRow label="Acquired" value={h.db_pool.acquired_conns} />
              <DetailRow label="Idle" value={h.db_pool.idle_conns} />
            </Card>
          ) : null}
          <SectionHeader title="Background job queue" subtitle={`${(h.jobs ?? []).length} recent job(s)`} />
          {(h.jobs ?? []).length ? (
            (h.jobs ?? []).map((j) => (
              <Card key={j.id}>
                <View style={workspaceStyles.between}>
                  <Subheading>{j.kind}</Subheading>
                  <StatusBadge status={j.status} />
                </View>
                <DetailRow label="Job ID · Attempts" value={`#${j.id} · ${j.attempts}`} />
                {j.next_run_at ? (
                  <DetailRow label="Next run" value={j.next_run_at.slice(0, 19).replace('T', ' ')} />
                ) : null}
                {j.last_error ? <Alert>{j.last_error}</Alert> : null}
                {j.status === 'failed' || j.last_error ? (
                  <Action
                    compact
                    secondary
                    label={busyId === j.id ? 'Re-queuing…' : 'Retry job now'}
                    disabled={busyId === j.id}
                    onPress={() => void retryJob(j.id)}
                  />
                ) : null}
              </Card>
            ))
          ) : (
            <Card><Copy>No background jobs in queue.</Copy></Card>
          )}
        </>
      )}
    </ReadResult>
  );
}

const superStyles = StyleSheet.create({
  divider: {
    height: StyleSheet.hairlineWidth,
    backgroundColor: colors.border,
    marginVertical: 4,
  },
  barRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
  },
  barLabel: {
    width: 48,
    fontFamily: fonts.body,
    fontSize: 12,
    color: colors.muted,
  },
  barTrack: {
    flex: 1,
    height: 8,
    borderRadius: 4,
    backgroundColor: colors.paper,
    overflow: 'hidden',
  },
  barFill: {
    height: 8,
    borderRadius: 4,
    backgroundColor: colors.forest,
  },
  barValue: {
    width: 72,
    textAlign: 'right',
    fontFamily: fonts.strong,
    fontSize: 12,
    color: colors.ink,
  },
  listRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    paddingVertical: 6,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: colors.border,
  },
  rowTitle: {
    fontFamily: fonts.strong,
    fontSize: 14,
    color: colors.ink,
  },
  checkItem: {
    gap: 4,
    paddingTop: 8,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.border,
  },
});
