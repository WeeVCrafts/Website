import Feather from '@expo/vector-icons/Feather';
import { router, useIsFocused } from 'expo-router';
import type { ComponentProps } from 'react';
import { Image, Pressable, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { colors, fonts } from '@/ui/theme';
import { isCompanyRole, sectionTitle, type Role, type Section } from './roles';
import { useAccount } from './session';
import { AccountAvatar, Action, Alert, Card, StudioContext, Subheading, WorkspacePage } from './ui';

type Icon = keyof typeof Feather.glyphMap;
type OperationsRole = Extract<Role, 'shipping_support' | 'admin' | 'super_admin'>;
type Destination = Section | 'more';

const tabs: Record<OperationsRole, [Destination, string, Icon][]> = {
  shipping_support: [
    ['support', 'Support', 'headphones'],
    ['confirmations', 'Confirmations', 'check-circle'],
    ['overview', 'Overview', 'home'],
    ['more', 'More', 'menu'],
  ],
  admin: [
    ['overview', 'Overview', 'home'],
    ['marketplaceOrders', 'Orders', 'package'],
    ['sellers', 'Sellers', 'users'],
    ['support', 'Support', 'headphones'],
    ['more', 'More', 'menu'],
  ],
  super_admin: [
    ['overview', 'Overview', 'home'],
    ['finance', 'Finance', 'credit-card'],
    ['users', 'Users', 'users'],
    ['systemHealth', 'Health', 'activity'],
    ['more', 'More', 'menu'],
  ],
};

const groups: Record<OperationsRole, [string, [Section, string, Icon][]][]> = {
  shipping_support: [
    ['Queues', [['support', 'Support queue', 'headphones'], ['confirmations', 'Seller confirmations', 'check-circle'], ['overview', 'Operations overview', 'home']]],
    ['Account & security', [['profile', 'My profile & password', 'user'], ['notifications', 'Notifications', 'bell'], ['sessions', 'Devices & sessions', 'smartphone'], ['privacy', 'Privacy centre', 'lock']]],
  ],
  admin: [
    ['Marketplace', [['marketplaceOrders', 'Marketplace orders', 'package'], ['sellers', 'Sellers', 'users'], ['catalogModeration', 'Products & approvals', 'grid'], ['opsInventory', 'Marketplace inventory', 'layers'], ['customers', 'Customers directory', 'user']]],
    ['Operations & finance', [['support', 'Support queue', 'headphones'], ['confirmations', 'Seller confirmations', 'check-circle'], ['deliveryExceptions', 'Delivery exceptions', 'alert-triangle'], ['opsReturns', 'Returns queue', 'rotate-ccw'], ['paymentReviews', 'Payment reviews', 'credit-card'], ['settlements', 'Seller settlements', 'briefcase']]],
    ['Account & security', [['profile', 'My profile & password', 'user'], ['notifications', 'Notifications', 'bell'], ['sessions', 'Devices & sessions', 'smartphone'], ['privacy', 'Privacy centre', 'lock']]],
  ],
  super_admin: [
    ['Queues & reviews', [['marketplaceOrders', 'Marketplace orders', 'package'], ['support', 'Support queue', 'headphones'], ['confirmations', 'Seller confirmations', 'check-circle'], ['deliveryExceptions', 'Delivery exceptions', 'alert-triangle'], ['opsReturns', 'Returns queue', 'rotate-ccw'], ['paymentReviews', 'Payment reviews', 'credit-card'], ['fulfillmentSetup', 'Fulfillment setup reviews', 'truck'], ['internationalCommerce', 'International commerce', 'globe']]],
    ['Marketplace', [['sellers', 'Sellers', 'users'], ['catalogModeration', 'Products & approvals', 'grid'], ['reviewsModeration', 'Review moderation', 'star'], ['opsInventory', 'Marketplace inventory', 'layers'], ['brands', 'Brands', 'award'], ['coupons', 'Coupons & promos', 'tag'], ['customers', 'Customers directory', 'user']]],
    ['Platform controls', [['insights', 'Insights & reports', 'bar-chart-2'], ['users', 'Users & roles', 'users'], ['categories', 'Categories', 'grid'], ['commissions', 'Commission rules', 'percent'], ['payoutControls', 'Payout controls', 'shield'], ['shippingReadiness', 'Shipping readiness', 'truck'], ['readiness', 'Checkout readiness', 'check-square'], ['settings', 'Platform settings', 'settings'], ['emails', 'Email delivery history', 'mail'], ['audit', 'Audit log', 'file-text'], ['systemHealth', 'System health', 'activity']]],
    ['Account & security', [['profile', 'My profile & password', 'user'], ['notifications', 'Notifications', 'bell'], ['sessions', 'Devices & sessions', 'smartphone'], ['privacy', 'Privacy centre', 'lock']]],
  ],
};

export function openOperations(section: Section, params: Record<string, string> = {}) {
  router.push({ pathname: '/workspace/[section]', params: { section, ...params } });
}

export function OpsRow({ icon, label, note, onPress }: { icon: Icon; label: string; note?: string; onPress: () => void }) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={[label, note].filter(Boolean).join(', ')}
      onPress={onPress}
      style={({ pressed }) => [styles.row, pressed && styles.pressed]}
    >
      <View style={styles.icon}>
        <Feather name={icon} size={17} color={colors.forest} />
      </View>
      <View style={{ flex: 1, gap: 3 }}>
        <Text style={styles.label}>{label}</Text>
        {note ? <Text style={styles.note}>{note}</Text> : null}
      </View>
      <Feather name="chevron-right" size={17} color={colors.muted} />
    </Pressable>
  );
}

export function OperationsTools({ role }: { role: OperationsRole }) {
  const { signOut, sessionNotice } = useAccount();
  return (
    <>
      <Alert tone="info">{sessionNotice}</Alert>
      {groups[role].map(([heading, items]) => (
        <View key={heading} style={{ gap: 9 }}>
          <Subheading>{heading}</Subheading>
          <Card>{items.map(([section, label, icon]) => <OpsRow key={section} label={label} icon={icon} onPress={() => openOperations(section)} />)}</Card>
        </View>
      ))}
      <Action secondary label="Browse marketplace" onPress={() => router.navigate('/')} />
      <Action secondary label="Sign out" onPress={() => void signOut()} />
    </>
  );
}

export function OperationsShellPage({
  role,
  section,
  children,
  ...refresh
}: ComponentProps<typeof WorkspacePage> & { role: OperationsRole; section: Destination }) {
  const { account, avatarVersion } = useAccount();
  const focused = useIsFocused();
  const roleLabel = role === 'super_admin' ? 'SUPER ADMIN' : role === 'shipping_support' ? 'SHIPPING SUPPORT' : 'ADMIN';
  const title = section === 'overview' ? 'Operations overview' : section === 'more' ? 'Operations tools' : sectionTitle(section);
  const active = tabs[role].some(([id]) => id === section) ? section : 'more';
  const switchTab = (id: Destination) => {
    if (id === 'more') {
      if (section === 'more') return;
      router.push({ pathname: '/workspace/[section]', params: { section: 'more' } });
      return;
    }
    if (id === section) return;
    router.replace({ pathname: '/workspace/[section]', params: { section: id } });
  };

  return (
    <StudioContext.Provider value>
      <SafeAreaView aria-hidden={!focused} style={styles.page}>
        <WorkspacePage key={`${role}:${section}`} {...refresh}>
          <View style={styles.header}>
            {section !== 'overview' && section !== 'more' ? (
              <Pressable accessibilityLabel="Go back" accessibilityRole="button" style={styles.back} onPress={() => (router.canGoBack() ? router.back() : router.replace('/account'))}>
                <Feather name="arrow-left" size={20} color={colors.forest} />
              </Pressable>
            ) : (
              <Image source={require('../../../assets/mark.png')} style={styles.mark} />
            )}
            <Text style={styles.brand}>WeevCrafts</Text>
            <Pressable accessibilityRole="button" accessibilityLabel="Notifications" style={styles.button} onPress={() => openOperations('notifications')}>
              <Feather name="bell" size={17} color={colors.forest} />
              {account?.unreadCount ? <View style={styles.dot} /> : null}
            </Pressable>
            <Pressable accessibilityRole="button" accessibilityLabel="Profile" style={styles.button} onPress={() => openOperations('profile')}>
              {account?.hasAvatar ? (
                <AccountAvatar
                  role={role}
                  hasAvatar
                  displayName={account.displayName}
                  avatarVersion={avatarVersion}
                  token={account.token}
                  size={28}
                />
              ) : (
                <Feather name="user" size={17} color={colors.forest} />
              )}
            </Pressable>
          </View>
          <Text style={styles.kicker}>{roleLabel}</Text>
          <Text accessibilityRole="header" style={styles.title}>{title}</Text>
          {section === 'more' ? <OperationsTools role={role} /> : children}
        </WorkspacePage>
        <View style={styles.tabs}>
          {tabs[role].map(([id, label, icon]) => {
            const selected = active === id;
            const color = selected ? colors.clay : colors.muted;
            return (
              <Pressable key={id} accessibilityRole="tab" accessibilityLabel={label} accessibilityState={{ selected }} style={styles.tab} onPress={() => switchTab(id)}>
                <Feather name={icon} color={color} size={16} />
                <Text style={[styles.tabLabel, { color }]}>{label}</Text>
              </Pressable>
            );
          })}
        </View>
      </SafeAreaView>
    </StudioContext.Provider>
  );
}

export function isOperationsRole(role: Role | undefined | null): role is OperationsRole {
  return !!role && isCompanyRole(role) && (role === 'shipping_support' || role === 'admin' || role === 'super_admin');
}

const styles = StyleSheet.create({
  page: { flex: 1, backgroundColor: colors.paper },
  header: { flexDirection: 'row', alignItems: 'center', marginBottom: 6 },
  mark: { width: 32, height: 32 },
  brand: { flex: 1, fontFamily: fonts.title, fontSize: 22, color: colors.forest, marginLeft: 8 },
  button: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center' },
  back: { width: 44, height: 44, justifyContent: 'center' },
  dot: { position: 'absolute', top: 9, right: 10, width: 7, height: 7, borderRadius: 4, backgroundColor: colors.clay },
  kicker: { fontFamily: fonts.strong, color: colors.clay, fontSize: 11, letterSpacing: 1.6, marginTop: 4 },
  title: { fontFamily: fonts.title, fontSize: 30, lineHeight: 39, color: colors.forest, marginBottom: 7 },
  tabs: { flexDirection: 'row', borderTopWidth: 1, borderColor: colors.border, backgroundColor: colors.surface },
  tab: { flex: 1, alignItems: 'center', justifyContent: 'center', gap: 5, minHeight: 58, paddingVertical: 7 },
  tabLabel: { fontFamily: fonts.strong, fontSize: 11, textAlign: 'center' },
  row: { minHeight: 52, flexDirection: 'row', alignItems: 'center', gap: 10 },
  icon: { width: 40, height: 40, backgroundColor: colors.surfaceSoft, borderRadius: 12, alignItems: 'center', justifyContent: 'center' },
  pressed: { opacity: 0.65 },
  label: { fontFamily: fonts.strong, color: colors.ink, fontSize: 15 },
  note: { fontFamily: fonts.body, color: colors.muted, fontSize: 13 },
});
