import { DMSans_400Regular } from '@expo-google-fonts/dm-sans/400Regular';
import { DMSans_600SemiBold } from '@expo-google-fonts/dm-sans/600SemiBold';
import { PlayfairDisplay_600SemiBold } from '@expo-google-fonts/playfair-display/600SemiBold';
import { QueryClient, QueryClientProvider, focusManager } from '@tanstack/react-query';
import { useFonts } from 'expo-font';
import { Stack, router } from 'expo-router';
import * as SplashScreen from 'expo-splash-screen';
import { StatusBar } from 'expo-status-bar';
import { useEffect, useState } from 'react';
import { AppState, Linking, Platform, View } from 'react-native';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import { CatalogError } from '@/api/catalog';
import { SessionProvider, useAccount } from '@/features/workspace/session';
import { subscribeNotificationTaps } from '@/platform/notifications';
import { startMonitoring } from '@/platform/monitoring';
import { colors, fonts } from '@/ui/theme';

startMonitoring();
void SplashScreen.preventAutoHideAsync().catch(() => {});

function routeIncomingURL(rawUrl: string) {
  try {
    const url = rawUrl.startsWith('/') ? new URL(rawUrl, 'https://weevcrafts.com') : new URL(rawUrl);
    if (url.username || url.password || url.port ||
        (url.protocol !== 'weevcrafts:' && !['https://weevcrafts.com', 'https://www.weevcrafts.com'].includes(url.origin))) return;
    const p =
      url.protocol === 'weevcrafts:' && url.host
        ? `/${url.host}${url.pathname === '/' ? '' : url.pathname}`
        : url.pathname;
    if (p.startsWith('/products/')) {
      const slug = decodeURIComponent(p.slice('/products/'.length)).split('/')[0];
      if (slug) router.push({ pathname: '/products/[slug]', params: { slug } });
      return;
    }
    if (p === '/makers' || p === '/makers/') {
      router.push('/makers');
      return;
    }
    if (p.startsWith('/makers/')) {
      const id = decodeURIComponent(p.slice('/makers/'.length)).split('/')[0];
      if (id) router.push({ pathname: '/makers/[id]', params: { id } });
      return;
    }
    if (p.startsWith('/orders/')) {
      const orderNumber = decodeURIComponent(p.slice('/orders/'.length)).split('/')[0];
      router.push({ pathname: '/workspace/[section]', params: { section: 'orders', ...(orderNumber ? { orderNumber } : {}) } });
      return;
    }
    if (p === '/cart' || p === '/bag') {
      router.push('/bag');
      return;
    }
    if (p === '/reset-password') {
      const token = url.searchParams.get('token') || '';
      const oobCode = url.searchParams.get('oobCode') || '';
      router.push({ pathname: '/account', params: { ...(token ? { resetToken: token } : {}), ...(oobCode ? { oobCode } : {}) } });
      return;
    }
    if (p === '/account/reviews' || p === '/account/reviews/') {
      router.push({ pathname: '/workspace/[section]', params: { section: 'reviews' } });
      return;
    }
    if (p.startsWith('/policies') || p.startsWith('/support')) {
      router.push('/policies');
      return;
    }
  } catch {
    // Ignore malformed external links.
  }
}

function RootShell({ fontsReady }: { fontsReady: boolean }) {
  const { booting } = useAccount();
  const [layoutReady, setLayoutReady] = useState(false);
  const [forceReady, setForceReady] = useState(false);

  useEffect(() => {
    if (fontsReady && !booting && layoutReady) {
      void SplashScreen.hideAsync().catch(() => {});
    }
  }, [fontsReady, booting, layoutReady]);

  useEffect(() => {
    const failsafe = setTimeout(() => {
      setForceReady(true);
      void SplashScreen.hideAsync().catch(() => {});
    }, 5000);
    return () => clearTimeout(failsafe);
  }, []);

  useEffect(() => {
    const unsubTap = subscribeNotificationTaps((linkUrl) => {
      routeIncomingURL(linkUrl);
    });
    const linkSub = Linking.addEventListener('url', ({ url }) => {
      routeIncomingURL(url);
    });
    void Linking.getInitialURL().then((initial) => {
      if (initial) routeIncomingURL(initial);
    });
    return () => {
      unsubTap();
      linkSub.remove();
    };
  }, []);

  if (!fontsReady && !forceReady) return null;

  return (
    <View style={{ flex: 1, backgroundColor: colors.paper }} onLayout={() => setLayoutReady(true)}>
      <StatusBar style="dark" />
      <Stack
        screenOptions={{
          headerStyle: { backgroundColor: colors.paper },
          headerTintColor: colors.ink,
          headerShadowVisible: false,
          headerTitleStyle: { fontFamily: fonts.title, fontSize: 21 },
          contentStyle: { backgroundColor: colors.paper },
        }}
      >
        <Stack.Screen name="(shop)" options={{ title: 'Weevcrafts', headerShown: false }} />
        <Stack.Screen name="products/[slug]" options={{ title: 'Craft details' }} />
        <Stack.Screen name="makers/index" options={{ title: 'Meet the makers' }} />
        <Stack.Screen name="makers/[id]" options={{ title: 'Artisan studio' }} />
        <Stack.Screen name="gift-finder" options={{ title: 'Gift finder' }} />
        <Stack.Screen name="compare" options={{ title: 'Compare crafts' }} />
        <Stack.Screen name="policies" options={{ title: 'Policies & Support' }} />
        <Stack.Screen name="workspace/[section]" options={{ title: 'Workspace' }} />
      </Stack>
    </View>
  );
}

export default function RootLayout() {
  const [loaded, fontError] = useFonts({
    [fonts.body]: DMSans_400Regular,
    [fonts.strong]: DMSans_600SemiBold,
    [fonts.title]: PlayfairDisplay_600SemiBold,
  });

  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            staleTime: 30_000,
            retry: (count, error) =>
              count < 1 && error instanceof CatalogError && error.status !== undefined && error.status >= 500,
          },
        },
      }),
  );

  useEffect(() => {
    if (Platform.OS === 'web') return;
    const listener = AppState.addEventListener('change', (state) => focusManager.setFocused(state === 'active'));
    return () => listener.remove();
  }, []);

  return (
    <SafeAreaProvider>
      <QueryClientProvider client={queryClient}>
        <SessionProvider>
          <RootShell fontsReady={loaded || Boolean(fontError)} />
        </SessionProvider>
      </QueryClientProvider>
    </SafeAreaProvider>
  );
}
