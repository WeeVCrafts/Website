import Feather from '@expo/vector-icons/Feather';
import { useQuery } from '@tanstack/react-query';
import { Tabs } from 'expo-router';
import type { Cart } from '@/api/customer';
import { useAccount } from '@/features/workspace/session';
import { colors, fonts } from '@/ui/theme';

export default function ShopLayout() {
  const { account, guestRequest } = useAccount();
  const studio = account?.role === 'seller' ? { headerShown:false, tabBarStyle:{ display:'none' as const } } : {};
  const isStaff = Boolean(account && account.role !== 'customer');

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
          title: 'Browse',
          tabBarAccessibilityLabel: 'Browse crafts',
          headerTitle: 'WeevCrafts',
          headerTitleAlign: 'left',
          tabBarIcon: ({ focused, size }) => (
            <Feather name="grid" size={size} color={focused ? colors.forest : colors.muted} />
          ),
        }}
      />
      <Tabs.Screen
        name="search"
        options={{
          title: 'Search',
          tabBarAccessibilityLabel: 'Search marketplace',
          headerShown: false,
          tabBarIcon: ({ focused, size }) => (
            <Feather name="search" size={size} color={focused ? colors.forest : colors.muted} />
          ),
        }}
      />
      <Tabs.Screen
        name="bag"
        options={{
          title: 'Bag',
          tabBarAccessibilityLabel: 'Shopping bag',
          href: isStaff ? null : '/bag',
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
          tabBarAccessibilityLabel: 'Account and workspace',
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
