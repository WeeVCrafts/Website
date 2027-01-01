import { StudioPage, StudioTools } from '@/features/workspace/studio';
import Feather from '@expo/vector-icons/Feather';
import { useQueryClient } from '@tanstack/react-query';
import { router, useLocalSearchParams } from 'expo-router';
import { useState } from 'react';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import { SignInView } from '@/features/workspace/auth';
import { avatarUploadEndpointForRole, pickAndUploadAvatar } from '@/features/workspace/avatar';
import { roleTitle, workspaceFor, type Role, type Section } from '@/features/workspace/roles';
import { useAccount, useWorkspaceQuery } from '@/features/workspace/session';
import { AccountAvatar, Action, Alert, ChipBar, Loading, StatusBadge, WorkspacePage } from '@/features/workspace/ui';
import { hapticError, hapticLight, hapticSuccess } from '@/platform/haptics';
import { colors, fonts } from '@/ui/theme';
import { localizedSectionTitle, supportedLanguages, translate, type SupportedLanguage } from '@/i18n';

const SECTION_ICONS: Partial<Record<Section, keyof typeof Feather.glyphMap>> = {
  cart: 'shopping-bag',
  checkout: 'credit-card',
  orders: 'package',
  wishlist: 'heart',
  following: 'users',
  addresses: 'map-pin',
  returns: 'rotate-ccw',
  reviews: 'star',
  payments: 'credit-card',
  customerSupport: 'message-circle',
  sellerOverview: 'bar-chart-2',
  fulfillment: 'truck',
  packaging: 'box',
  sellerCatalog: 'tag',
  sellerInventory: 'layers',
  sellerConfirmations: 'check-square',
  sellerReturns: 'rotate-ccw',
  sellerEarnings: 'trending-up',
  sellerAnalytics: 'pie-chart',
  sellerSupport: 'headphones',
  sellerSetup: 'sliders',
  overview: 'activity',
  support: 'inbox',
  confirmations: 'check-circle',
  marketplaceOrders: 'clipboard',
  deliveryExceptions: 'alert-triangle',
  opsReturns: 'rotate-ccw',
  sellers: 'briefcase',
  catalogModeration: 'check-square',
  reviewsModeration: 'message-square',
  opsInventory: 'database',
  finance: 'book-open',
  paymentReviews: 'shield',
  settlements: 'send',
  brands: 'award',
  coupons: 'percent',
  customers: 'users',
  insights: 'bar-chart-2',
  users: 'user-check',
  categories: 'folder',
  commissions: 'sliders',
  payoutControls: 'shield',
  fulfillmentSetup: 'package',
  shippingReadiness: 'check-square',
  readiness: 'check-circle',
  settings: 'settings',
  emails: 'mail',
  audit: 'file-text',
  systemHealth: 'cpu',
  profile: 'user',
  notifications: 'bell',
  sessions: 'smartphone',
  privacy: 'lock',
};

const QUICK_SHORTCUTS: Record<Role, { section: Section; label: string }[]> = {
  customer: [
    { section: 'addresses', label: 'Addresses' },
    { section: 'payments', label: 'Payments' },
    { section: 'returns', label: 'Returns & claims' },
    { section: 'customerSupport', label: 'Customer help' },
  ],
  seller: [
    { section: 'fulfillment', label: 'Orders to pack' },
    { section: 'sellerCatalog', label: 'Listings' },
    { section: 'sellerInventory', label: 'Inventory' },
    { section: 'sellerEarnings', label: 'Earnings' },
  ],
  shipping_support: [
    { section: 'overview', label: 'Overview' },
    { section: 'support', label: 'Support queue' },
    { section: 'confirmations', label: 'Confirmations' },
    { section: 'notifications', label: 'Alerts' },
  ],
  admin: [
    { section: 'marketplaceOrders', label: 'Orders' },
    { section: 'support', label: 'Support' },
    { section: 'sellers', label: 'Sellers' },
    { section: 'settlements', label: 'Payouts' },
  ],
  super_admin: [
    { section: 'users', label: 'Users & roles' },
    { section: 'catalogModeration', label: 'Approvals' },
    { section: 'finance', label: 'Finance' },
    { section: 'systemHealth', label: 'System health' },
  ],
};

const GROUPS: { title: string; sections: Section[] }[] = [
  {
    title: 'Shopping',
    sections: ['cart', 'returns', 'reviews', 'following', 'payments'],
  },
  {
    title: 'Studio tools',
    sections: ['sellerOverview', 'packaging', 'sellerAnalytics', 'sellerConfirmations', 'sellerReturns', 'sellerSupport', 'sellerSetup'],
  },
  {
    title: 'Marketplace operations',
    sections: ['overview', 'marketplaceOrders', 'sellers', 'support', 'settlements', 'confirmations', 'deliveryExceptions', 'opsReturns', 'catalogModeration', 'reviewsModeration', 'opsInventory', 'finance', 'paymentReviews', 'brands', 'coupons', 'customers'],
  },
  {
    title: 'Platform control',
    sections: ['insights', 'categories', 'commissions', 'fulfillmentSetup', 'shippingReadiness', 'readiness', 'settings', 'emails', 'audit'],
  },
  {
    title: 'Account & privacy',
    sections: ['profile', 'notifications', 'sessions', 'privacy'],
  },
];

function MenuRow({ section, badgeCount, language }: { section: Section; badgeCount?: number; language: SupportedLanguage }) {
  const icon = SECTION_ICONS[section] ?? 'chevron-right';
  return (
    <Pressable
      accessibilityRole="button" accessibilityLabel={localizedSectionTitle(section, language)}
      onPress={() => {
        hapticLight();
        router.push({ pathname: '/workspace/[section]', params: { section } });
      }}
      style={({ pressed }) => [styles.menuRow, pressed && styles.menuRowPressed]}
    >
      <View style={styles.menuLeft}>
        <Feather name={icon} size={17} color={colors.forest} aria-hidden />
        <Text style={styles.menuLabel}>{localizedSectionTitle(section, language)}</Text>
      </View>
      <View style={{ flexDirection: 'row', alignItems: 'center', gap: 8 }}>
        {badgeCount && badgeCount > 0 ? (
          <View style={styles.rowBadge}>
            <Text style={styles.rowBadgeText}>{badgeCount}</Text>
          </View>
        ) : null}
        <Feather name="chevron-right" size={17} color={colors.muted} aria-hidden />
      </View>
    </Pressable>
  );
}

export default function AccountScreen() {
  const { resetToken = '', oobCode = '' } = useLocalSearchParams<{ resetToken?: string; oobCode?: string }>();
  const { account, avatarVersion, bumpAvatarVersion, booting, request, refreshSession, sessionNotice, signOut, preferredLanguage, setPreferredLanguage } = useAccount();
  const client = useQueryClient();
  const isOps = account?.role === 'shipping_support' || account?.role === 'admin' || account?.role === 'super_admin';
  const opsDash = useWorkspaceQuery<Record<string, number>>('/ops/dashboard', !!isOps);
  const [groupFilter, setGroupFilter] = useState<'all' | 'ops' | 'platform' | 'account'>('all');
  const [avatarBusy, setAvatarBusy] = useState(false);
  const [avatarNotice, setAvatarNotice] = useState('');
  const [avatarError, setAvatarError] = useState('');

  if (booting) {
    return (
      <WorkspacePage>
        <Loading label="Checking session" />
      </WorkspacePage>
    );
  }

  if (!account) {
    return (
      <WorkspacePage>
        <SignInView key={`${resetToken}:${oobCode}`} initialResetToken={resetToken} initialOobCode={oobCode} />
      </WorkspacePage>
    );
  }

  if (account.role === 'seller') return <StudioPage section="more"><StudioTools /></StudioPage>;

  const role = account.role as Role;
  const workspace = workspaceFor(role);
  const allowed = new Set<Section>(workspace?.sections ?? []);
  const shortcuts = QUICK_SHORTCUTS[role] ?? [];
  const shortcutSet = new Set(shortcuts.map((s) => s.section));
  const profileBase = avatarUploadEndpointForRole(role).replace(/\/avatar$/, '');

  const handleUploadAvatar = async () => {
    if (avatarBusy) return;
    setAvatarBusy(true);
    setAvatarError('');
    setAvatarNotice('');
    try {
      const outcome = await pickAndUploadAvatar(profileBase, request);
      if (outcome === 'uploaded') {
        hapticSuccess();
        setAvatarNotice('Profile photo updated.');
        bumpAvatarVersion();
        await refreshSession();
        await client.invalidateQueries({ queryKey: ['workspace', account.generation, profileBase] });
      }
    } catch (e) {
      hapticError();
      setAvatarError((e as Error).message);
    } finally {
      setAvatarBusy(false);
    }
  };

  return (
    <WorkspacePage>
      <Alert tone="info">{sessionNotice}</Alert>
      <Alert>{avatarError}</Alert>
      <Alert tone="success">{avatarNotice}</Alert>

      {/* Clean profile banner */}
      <View style={styles.profileCard}>
        <AccountAvatar
          role={role}
          hasAvatar={account.hasAvatar}
          displayName={account.displayName}
          avatarVersion={avatarVersion}
          token={account.token}
          size={56}
          showEditBadge
          accessibilityLabel="Change profile photo"
          onPress={() => void handleUploadAvatar()}
        />
        <View style={styles.profileInfo}>
          <Text style={styles.profileName} numberOfLines={1}>
            {account.displayName || 'Account'}
          </Text>
          {role !== 'customer' ? (
            <View style={styles.roleRow}>
              <StatusBadge status={roleTitle(role)} tone="forest" />
            </View>
          ) : null}
          {account.email ? (
            <Text numberOfLines={1} ellipsizeMode="middle" style={styles.email}>
              {account.email}
            </Text>
          ) : null}
          <Text style={styles.editHint} numberOfLines={1}>
            {avatarBusy ? 'Updating photo…' : 'Tap photo to update'}
          </Text>
        </View>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Edit profile and security"
          onPress={() => {
            hapticLight();
            router.push({ pathname: '/workspace/[section]', params: { section: 'profile' } });
          }}
          style={({ pressed }) => [styles.editPill, pressed && { opacity: 0.78 }]}
        >
          <Text style={styles.editPillText}>Edit</Text>
          <Feather name="chevron-right" size={14} color={colors.forest} aria-hidden />
        </Pressable>
      </View>

      {/* 2x2 Quick Grid (Amazon / Flipkart clarity) */}
      <View style={styles.quickGrid}>
        {shortcuts.map((item) => {
          const icon = SECTION_ICONS[item.section] ?? 'grid';
          return (
            <Pressable
              key={item.section}
              accessibilityRole="button"
              onPress={() => {
                hapticLight();
                router.push({ pathname: '/workspace/[section]', params: { section: item.section } });
              }}
              style={({ pressed }) => [styles.quickTile, pressed && { opacity: 0.85 }]}
            >
              <View style={styles.quickIconWrap}>
                <Feather name={icon} size={18} color={colors.forest} aria-hidden />
              </View>
              <Text style={styles.quickLabel} numberOfLines={2}>
                {item.label}
              </Text>
            </Pressable>
          );
        })}
      </View>

      {role === 'super_admin' || role === 'admin' ? (
        <ChipBar
          value={groupFilter}
          onChange={setGroupFilter}
          options={[
            { label: translate('allTools', preferredLanguage), value: 'all' },
            { label: translate('operations', preferredLanguage), value: 'ops' },
            ...(role === 'super_admin' ? [{ label: translate('platformControl', preferredLanguage), value: 'platform' as const }] : []),
            { label: translate('account', preferredLanguage), value: 'account' },
          ]}
        />
      ) : null}

      {GROUPS.map((group) => {
        if (role === 'super_admin' || role === 'admin') {
          if (groupFilter === 'ops' && group.title !== 'Marketplace operations') return null;
          if (groupFilter === 'platform' && group.title !== 'Platform control') return null;
          if (groupFilter === 'account' && group.title !== 'Account & privacy') return null;
        }
        const visible = group.sections.filter((s) => allowed.has(s) && !shortcutSet.has(s));
        if (!visible.length) return null;
        const d = opsDash.data;
        const badgeFor = (s: Section): number | undefined => {
          if (!d) return undefined;
          switch (s) {
            case 'support':
              return (d.open_tickets ?? 0) + (d.in_progress_tickets ?? 0);
            case 'confirmations':
              return d.open_confirmations;
            case 'sellers':
              return d.pending_sellers;
            case 'catalogModeration':
              return d.pending_products;
            case 'reviewsModeration':
              return d.pending_reviews;
            case 'opsReturns':
              return d.pending_returns;
            case 'paymentReviews':
              return d.open_payment_reviews;
            case 'settlements':
              return d.pending_settlements;
            case 'fulfillmentSetup':
              return d.pending_fulfillment_reviews;
            default:
              return undefined;
          }
        };
        return (
          <View key={group.title} style={styles.group}>
            <Text style={styles.groupTitle}>{translate(group.title === 'Shopping' ? 'shopping' : group.title === 'Studio tools' ? 'studioTools' : group.title === 'Marketplace operations' ? 'marketplaceOperations' : 'accountPrivacy', preferredLanguage)}</Text>
            <View style={styles.menuCard}>
              {visible.map((section, idx) => (
                <View key={section}>
                  {idx > 0 ? <View style={styles.divider} /> : null}
                  <MenuRow section={section} badgeCount={badgeFor(section)} language={preferredLanguage} />
                </View>
              ))}
            </View>
          </View>
        );
      })}

      <View style={styles.menuCard}>
        <Pressable
          accessibilityRole="button"
          onPress={() => {
            hapticLight();
            router.push('/policies');
          }}
          style={({ pressed }) => [styles.menuRow, pressed && styles.menuRowPressed]}
        >
          <View style={styles.menuLeft}>
            <Feather name="help-circle" size={17} color={colors.forest} aria-hidden />
            <Text style={styles.menuLabel}>{translate('buyerProtection', preferredLanguage)}</Text>
          </View>
          <Feather name="chevron-right" size={17} color={colors.muted} aria-hidden />
        </Pressable>
      </View>

      <View style={styles.languageCard}>
        <Text style={styles.groupTitle}>{translate('language', preferredLanguage)}</Text>
        <ChipBar
          value={preferredLanguage}
          onChange={(value) => void setPreferredLanguage(value as SupportedLanguage)}
          options={supportedLanguages.map((item) => ({ label: item.nativeLabel, value: item.value }))}
        />
      </View>

      <Action secondary label={translate('signOut', preferredLanguage)} onPress={() => void signOut()} />
    </WorkspacePage>
  );
}

const styles = StyleSheet.create({
  profileCard: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 12,
    backgroundColor: colors.surface,
    borderRadius: 16,
    padding: 16,
    shadowColor: '#000',
    shadowOpacity: 0.035,
    shadowRadius: 8,
    shadowOffset: { width: 0, height: 2 },
  },
  avatar: {
    width: 48,
    height: 48,
    borderRadius: 24,
    backgroundColor: colors.forest,
    alignItems: 'center',
    justifyContent: 'center',
  },
  avatarText: { fontFamily: fonts.title, fontSize: 20, color: colors.surface },
  profileInfo: { flex: 1, gap: 3 },
  profileName: { fontFamily: fonts.title, fontSize: 20, color: colors.ink },
  email: { fontFamily: fonts.body, fontSize: 13, color: colors.muted },
  editHint: { fontFamily: fonts.body, fontSize: 11.5, color: colors.muted, marginTop: 1 },
  roleRow: { flexDirection: 'row', alignItems: 'center' },
  editPill: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 2,
    paddingHorizontal: 11,
    paddingVertical: 7,
    borderRadius: 999,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.border,
    backgroundColor: colors.paper,
    minHeight: 34,
  },
  editPillText: { fontFamily: fonts.strong, fontSize: 12.5, color: colors.forest },
  quickGrid: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 10,
  },
  quickTile: {
    width: '48.3%',
    backgroundColor: colors.surface,
    borderRadius: 14,
    paddingHorizontal: 11,
    paddingVertical: 12,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    shadowColor: '#000',
    shadowOpacity: 0.035,
    shadowRadius: 6,
    shadowOffset: { width: 0, height: 2 },
  },
  quickIconWrap: {
    width: 30,
    height: 30,
    borderRadius: 8,
    backgroundColor: colors.surfaceSoft,
    alignItems: 'center',
    justifyContent: 'center',
  },
  quickLabel: { flex: 1, fontFamily: fonts.strong, fontSize: 12.5, lineHeight: 16, color: colors.ink },
  group: { gap: 6 },
  groupTitle: { fontFamily: fonts.strong, fontSize: 13, color: colors.muted, paddingLeft: 4 },
  menuCard: {
    borderRadius: 14,
    backgroundColor: colors.surface,
    overflow: 'hidden',
    shadowColor: '#000',
    shadowOpacity: 0.03,
    shadowRadius: 6,
    shadowOffset: { width: 0, height: 2 },
  },
  languageCard: {
    gap: 8,
    padding: 14,
    borderRadius: 14,
    backgroundColor: colors.surface,
  },
  menuRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    paddingHorizontal: 14,
    paddingVertical: 13,
    minHeight: 48,
  },
  menuRowPressed: { backgroundColor: colors.paper },
  menuLeft: { flexDirection: 'row', alignItems: 'center', gap: 11, flex: 1 },
  menuLabel: { fontFamily: fonts.strong, fontSize: 14.5, color: colors.ink },
  rowBadge: {
    backgroundColor: '#FCECE8',
    borderRadius: 999,
    paddingHorizontal: 8,
    paddingVertical: 2,
  },
  rowBadgeText: {
    fontFamily: fonts.strong,
    fontSize: 11.5,
    color: colors.clay,
  },
  divider: { height: StyleSheet.hairlineWidth, backgroundColor: colors.border, marginLeft: 42 },
});
