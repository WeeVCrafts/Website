import Feather from '@expo/vector-icons/Feather';
import Ionicons from '@expo/vector-icons/Ionicons';
import { useQuery } from '@tanstack/react-query';
import { router, Tabs } from 'expo-router';
import { Image } from 'expo-image';
import { Pressable, StyleSheet, Text, View } from 'react-native';
import type { Cart } from '@/api/customer';
import { catalogOrigin } from '@/api/catalog';
import { useAccount } from '@/features/workspace/session';
import { colors, fonts } from '@/ui/theme';

function CustomerBrand() {
  let logoUri: string | undefined;
  try {
    logoUri = `${catalogOrigin()}/assets/images/brand/weevcrafts-logo.png`;
  } catch {
    logoUri = undefined;
  }
  return (
    <View style={styles.brand} accessible accessibilityLabel="Weevcrafts">
      {logoUri ? <Image source={{ uri: logoUri }} style={styles.brandMark} contentFit="contain" /> : null}
      <Text style={styles.brandWordmark}>Weevcrafts</Text>
    </View>
  );
}

function CustomerHeaderActions({ bagCount, unread }: { bagCount: number; unread: number }) {
  return (
    <View style={styles.headerActions}>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={unread > 0 ? `Notifications, ${unread} unread` : 'Notifications'}
        onPress={() => router.push({ pathname: '/workspace/[section]', params: { section: 'notifications' } })}
        style={styles.headerAction}
      >
        <Feather name="bell" size={18} color={colors.forest} />
        {unread > 0 ? <View style={styles.unreadDot} /> : null}
      </Pressable>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={bagCount > 0 ? `Open shopping bag, ${bagCount} items` : 'Open shopping bag'}
        onPress={() => router.push({ pathname: '/workspace/[section]', params: { section: 'cart' } })}
        style={styles.headerAction}
      >
        <Feather name="shopping-bag" size={18} color={colors.forest} />
        {bagCount > 0 ? <View style={styles.bagBadge}><Text style={styles.bagBadgeText}>{bagCount > 9 ? '9+' : bagCount}</Text></View> : null}
      </Pressable>
    </View>
  );
}

export default function ShopLayout() {
  const { account, guestRequest } = useAccount();
  const studio = account?.role === 'seller' ? { headerShown:false, tabBarStyle:{ display:'none' as const } } : {};
  const isStaff = Boolean(account && account.role !== 'customer');
  const customerShell = !isStaff;

  const bagQuery = useQuery({
    queryKey: ['cart', account?.generation ?? 'guest'],
    queryFn: ({ signal }) => guestRequest<Cart>('/cart', { signal }),
    enabled: !isStaff,
    staleTime: 15_000,
  });
  const bagCount = bagQuery.data?.item_count ?? 0;

  return (
    <Tabs
      screenOptions={{
        headerShadowVisible: false,
        headerStyle: { backgroundColor: colors.surface },
        headerTitleStyle: { color: colors.ink, fontFamily: fonts.title, fontSize: 22 },
        tabBarActiveTintColor: colors.forest,
        tabBarInactiveTintColor: colors.muted,
        tabBarStyle: { backgroundColor: colors.surface, borderTopColor: colors.border },
        tabBarLabelStyle: { fontFamily: fonts.strong, fontSize: 11.5 },
        sceneStyle: { backgroundColor: colors.paper },
      }}
    >
      <Tabs.Screen
        name="index"
        options={{
          title: customerShell ? 'Home' : 'Browse',
          tabBarAccessibilityLabel: customerShell ? 'Home and featured crafts' : 'Browse crafts',
          headerTitle: customerShell ? () => <CustomerBrand /> : 'Weevcrafts',
          headerTitleAlign: 'left',
          headerRight: customerShell ? () => <CustomerHeaderActions bagCount={bagCount} unread={account?.unreadCount ?? 0} /> : undefined,
          tabBarIcon: ({ focused, size }) => (
            <Feather name={customerShell ? 'home' : 'grid'} size={size} color={focused ? colors.forest : colors.muted} />
          ),
        }}
      />
      <Tabs.Screen
        name="search"
        options={{
          title: customerShell ? 'Explore' : 'Search',
          tabBarAccessibilityLabel: customerShell ? 'Explore crafts and makers' : 'Search marketplace',
          headerShown: false,
          tabBarIcon: ({ focused, size }) => (
            <Feather name="search" size={size} color={focused ? colors.forest : colors.muted} />
          ),
        }}
      />
      <Tabs.Screen
        name="saved"
        options={{
          title: 'Saved',
          tabBarAccessibilityLabel: 'Saved crafts',
          href: isStaff ? null : undefined,
          headerTitle: customerShell ? () => <CustomerBrand /> : 'Saved',
          headerTitleAlign: 'left',
          headerRight: customerShell ? () => <CustomerHeaderActions bagCount={bagCount} unread={account?.unreadCount ?? 0} /> : undefined,
          tabBarIcon: ({ focused, size }) => (
            <Ionicons name={focused ? 'heart' : 'heart-outline'} size={size} color={focused ? colors.forest : colors.muted} />
          ),
        }}
      />
      <Tabs.Screen
        name="orders"
        options={{
          title: 'Orders',
          tabBarAccessibilityLabel: 'My orders',
          href: isStaff ? null : undefined,
          headerTitle: customerShell ? () => <CustomerBrand /> : 'Orders',
          headerTitleAlign: 'left',
          headerRight: customerShell ? () => <CustomerHeaderActions bagCount={bagCount} unread={account?.unreadCount ?? 0} /> : undefined,
          tabBarIcon: ({ focused, size }) => <Feather name="package" size={size} color={focused ? colors.forest : colors.muted} />,
        }}
      />
      <Tabs.Screen
        name="bag"
        options={{
          title: 'Bag',
          tabBarAccessibilityLabel: 'Shopping bag',
          href: null,
          tabBarBadge: !isStaff && bagCount > 0 ? bagCount : undefined,
          tabBarBadgeStyle: { backgroundColor: colors.clay, color: colors.paper, fontSize: 11 },
          tabBarIcon: ({ focused, size }) => (
            <Feather name="shopping-bag" size={size} color={focused ? colors.forest : colors.muted} />
          ),
        }}
      />
      <Tabs.Screen
        name="workspace-home"
        options={{
          ...studio,
          title: account?.role === 'seller' ? 'Studio' : 'Operations',
          headerTitle: account?.role === 'seller' ? 'Seller Studio' : 'Operations',
          tabBarAccessibilityLabel: account?.role === 'seller' ? 'Seller studio' : 'Operations workspace',
          href: isStaff ? '/workspace-home' : null,
          tabBarIcon: ({ focused, size }) => (
            <Feather
              name={account?.role === 'seller' ? 'package' : 'shield'}
              size={size}
              color={focused ? colors.forest : colors.muted}
            />
          ),
        }}
      />
      <Tabs.Screen
        name="account"
        options={{
          ...studio,
          title: 'Account',
          tabBarAccessibilityLabel: customerShell ? 'Account' : 'Account and workspace',
          headerTitle: customerShell ? () => <CustomerBrand /> : undefined,
          headerTitleAlign: 'left',
          headerRight: customerShell ? () => <CustomerHeaderActions bagCount={bagCount} unread={account?.unreadCount ?? 0} /> : undefined,
          tabBarBadge: account?.unreadCount && account.unreadCount > 0 ? account.unreadCount : undefined,
          tabBarBadgeStyle: { backgroundColor: colors.forest, color: colors.paper, fontSize: 11 },
          tabBarIcon: ({ focused, size }) => (
            <Feather name="user" size={size} color={focused ? colors.forest : colors.muted} />
          ),
        }}
      />
    </Tabs>
  );
}

const styles = StyleSheet.create({
  brand: { flexDirection: 'row', alignItems: 'center', gap: 7 },
  brandMark: { width: 27, height: 27, borderRadius: 8 },
  brandWordmark: { color: colors.forest, fontFamily: fonts.title, fontSize: 20 },
  headerActions: { flexDirection: 'row', alignItems: 'center', gap: 2, marginRight: 4 },
  headerAction: { width: 40, height: 40, alignItems: 'center', justifyContent: 'center', position: 'relative' },
  unreadDot: { position: 'absolute', top: 8, right: 8, width: 7, height: 7, borderRadius: 4, backgroundColor: colors.clay },
  bagBadge: { position: 'absolute', top: 3, right: 2, minWidth: 16, height: 16, borderRadius: 8, paddingHorizontal: 3, alignItems: 'center', justifyContent: 'center', backgroundColor: colors.clay },
  bagBadgeText: { color: colors.surface, fontFamily: fonts.strong, fontSize: 9, lineHeight: 11 },
});
