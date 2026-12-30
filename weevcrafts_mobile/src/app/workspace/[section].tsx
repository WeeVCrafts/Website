import { StudioPage } from '@/features/workspace/studio';
import { reportScreenError } from '@/platform/monitoring';
import type { ErrorBoundaryProps } from 'expo-router';
import { useQueryClient } from '@tanstack/react-query';
import { Stack, router, useLocalSearchParams } from 'expo-router';
import { type ComponentType, useEffect, useRef, useState } from 'react';
import { SignInView, NotificationsScreen, PrivacyCenterScreen, ProfileAndSecurityScreen, SessionsScreen } from '@/features/workspace/auth';
import { CheckoutScreen, CustomerOrders, ShoppingBag } from '@/features/workspace/customer';
import {
  AddressesScreen,
  CustomerSupportScreen,
  FollowedMakersScreen,
  PaymentsScreen,
  ReturnsScreen,
  ReviewsScreen,
  WishlistScreen,
} from '@/features/workspace/customer-extras';
import {
  BrandsAndCouponsScreen,
  CatalogModerationScreen,
  CustomersDirectoryScreen,
  DeliveryExceptionsScreen,
  EmailHistoryScreen,
  FinanceScreen,
  InsightsScreen,
  MarketplaceOrders,
  OperationsOverview,
  OpsInventoryScreen,
  OpsReturnsScreen,
  PaymentReviewsScreen,
  ReviewsModerationScreen,
  SellerConfirmations,
  SellersDirectoryScreen,
  SettlementsScreen,
  ShippingReadinessMatrixScreen,
  SupportQueue,
} from '@/features/workspace/operations';
import {
  AuditLogScreen,
  CategoriesScreen,
  CommissionsScreen,
  PayoutControlsScreen,
  FulfillmentSetupScreen,
  PlatformSettingsScreen,
  ReadinessScreen,
  SystemHealthScreen,
  UserDirectory,
} from '@/features/workspace/operations-super';
import { canOpenSection, sectionTitle, type Section } from '@/features/workspace/roles';
import { isOperationsRole, OperationsShellPage } from '@/features/workspace/operations-shell';
import {
  PackagingAssistant,
  SellerAnalyticsScreen,
  SellerCatalogScreen,
  SellerConfirmationsScreen,
  SellerEarningsScreen,
  SellerFulfillment,
  SellerInventoryScreen,
  SellerOverviewScreen,
  SellerReturnsScreen,
  SellerSetupScreen,
  SellerSupportScreen,
} from '@/features/workspace/seller';
import { SellerInternationalScreen } from '@/features/workspace/international';
import { InternationalCommerceScreen } from '@/features/workspace/international-ops';
import { useAccount } from '@/features/workspace/session';
import { Action, Card, Copy, Loading, Subheading, WorkspacePage } from '@/features/workspace/ui';

const screens: Record<Section, ComponentType> = {
  // Customer
  cart: ShoppingBag,
  checkout: CheckoutScreen,
  orders: CustomerOrders,
  wishlist: WishlistScreen,
  following: FollowedMakersScreen,
  addresses: AddressesScreen,
  profile: ProfileAndSecurityScreen,
  payments: PaymentsScreen,
  returns: ReturnsScreen,
  reviews: ReviewsScreen,
  customerSupport: CustomerSupportScreen,
  privacy: PrivacyCenterScreen,
  notifications: NotificationsScreen,
  sessions: SessionsScreen,

  // Seller
  sellerOverview: SellerOverviewScreen,
  fulfillment: SellerFulfillment,
  packaging: PackagingAssistant,
  sellerCatalog: SellerCatalogScreen,
  sellerInternational: SellerInternationalScreen,
  sellerInventory: SellerInventoryScreen,
  sellerConfirmations: SellerConfirmationsScreen,
  sellerSupport: SellerSupportScreen,
  sellerReturns: SellerReturnsScreen,
  sellerEarnings: SellerEarningsScreen,
  sellerAnalytics: SellerAnalyticsScreen,
  sellerSetup: SellerSetupScreen,

  // Company Operations
  overview: OperationsOverview,
  support: SupportQueue,
  confirmations: SellerConfirmations,
  marketplaceOrders: MarketplaceOrders,
  sellers: SellersDirectoryScreen,
  catalogModeration: CatalogModerationScreen,
  reviewsModeration: ReviewsModerationScreen,
  opsInventory: OpsInventoryScreen,
  deliveryExceptions: DeliveryExceptionsScreen,
  opsReturns: OpsReturnsScreen,
  finance: FinanceScreen,
  paymentReviews: PaymentReviewsScreen,
  settlements: SettlementsScreen,
  brands: () => <BrandsAndCouponsScreen mode="brands" />,
  coupons: () => <BrandsAndCouponsScreen mode="coupons" />,
  customers: CustomersDirectoryScreen,

  // Super Admin exclusive
  insights: InsightsScreen,
  users: UserDirectory,
  categories: CategoriesScreen,
  commissions: CommissionsScreen,
  payoutControls: PayoutControlsScreen,
  fulfillmentSetup: FulfillmentSetupScreen,
  shippingReadiness: ShippingReadinessMatrixScreen,
  readiness: ReadinessScreen,
  settings: PlatformSettingsScreen,
  emails: EmailHistoryScreen,
  audit: AuditLogScreen,
  systemHealth: SystemHealthScreen,
  internationalCommerce: InternationalCommerceScreen,
};

let lastWorkspaceReport = 0;
export function ErrorBoundary({error,retry}: ErrorBoundaryProps) {
  const { request, account } = useAccount();
  useEffect(() => {
    reportScreenError(error);
    if (!account || Date.now()-lastWorkspaceReport < 60000) return;
    lastWorkspaceReport = Date.now();
    void request('/diagnostics/workspace-error', {method:'POST'}).catch(() => {});
  }, [error, account, request]);
  return <WorkspacePage>
    <Card>
      <Subheading>This screen could not load</Subheading>
      <Copy>Try again or return to your workspace. Check the latest status before repeating an action.</Copy>
      <Action label="Try again" onPress={() => void retry()} />
      <Action secondary label="Go to Account" onPress={() => router.replace('/account')} />
    </Card>
  </WorkspacePage>;
}

export default function WorkspaceSectionScreen() {
  const params = useLocalSearchParams<{ section?: string | string[]; intent?: string }>();
  const section = Array.isArray(params.section) ? params.section[0] ?? '' : params.section ?? '';
  const { account, booting } = useAccount();
  const client = useQueryClient();
  const [refreshing, setRefreshing] = useState(false);
  const [redirecting, setRedirecting] = useState(false);
  const enteredAsGuest = useRef(!account);

  const isKnownSection = Object.hasOwn(screens, section);
  const title = isKnownSection ? sectionTitle(section as Section) : 'Account';
  const operationsRole = account && isOperationsRole(account.role) ? account.role : null;
  const isOperationsMore = section === 'more' && operationsRole !== null;
  const restricted = !!account && ((!isKnownSection && !isOperationsMore) || (!isOperationsMore && !canOpenSection(account.role, section)));

  useEffect(() => {
    if (!booting && restricted && enteredAsGuest.current) {
      setRedirecting(true);
      router.replace('/account');
    }
  }, [booting, restricted]);

  const onRefresh = () => {
    setRefreshing(true);
    void client
      .invalidateQueries({
        predicate: (q) =>
          q.queryKey[0] === 'workspace' || q.queryKey[0] === 'cart' || q.queryKey[0] === 'bootstrap',
      })
      .finally(() => setRefreshing(false));
  };

  if (booting) {
    return (
      <>
        <Stack.Screen options={{ title }} />
        <WorkspacePage>
          <Loading label="Checking account session" />
        </WorkspacePage>
      </>
    );
  }

  // Guests can view and edit their local/guest Shopping Bag directly.
  if (!account && section === 'cart') {
    return (
      <>
        <Stack.Screen options={{ title: sectionTitle('cart') }} />
        <ShoppingBag onRefresh={onRefresh} refreshing={refreshing} />
      </>
    );
  }

  if (!account) {
    return (
      <>
        <Stack.Screen options={{ title: 'Sign in' }} />
        <WorkspacePage>
          <SignInView />
        </WorkspacePage>
      </>
    );
  }

  if (redirecting) {
    return (
      <>
        <Stack.Screen options={{ title: 'Account' }} />
        <WorkspacePage>
          <Loading label="Opening account workspace" />
        </WorkspacePage>
      </>
    );
  }

  if (restricted) {
    return (
      <>
        <Stack.Screen options={{ title: 'Access restricted' }} />
        <WorkspacePage>
          <Card accent>
            <Subheading>Not available for {account.role.replace(/_/g, ' ')}</Subheading>
            <Copy>
              This section is outside your current role permissions. Switch back to your account workspace to continue.
            </Copy>
            <Action label="Go to Account" onPress={() => router.replace('/account')} />
          </Card>
        </WorkspacePage>
      </>
    );
  }

  if (section === 'cart') return (
    <>
      <Stack.Screen options={{ title }} />
      <ShoppingBag onRefresh={onRefresh} refreshing={refreshing} />
    </>
  );

  if (section === 'checkout') return (
    <>
      <Stack.Screen options={{ title: 'Secure checkout' }} />
      <CheckoutScreen key={`${account.generation}:${params.intent ?? ''}`} />
    </>
  );

  if (isOperationsMore) return (
    <>
      <Stack.Screen options={{ headerShown: false }} />
      <OperationsShellPage role={operationsRole!} section="more" onRefresh={onRefresh} refreshing={refreshing}>{null}</OperationsShellPage>
    </>
  );

  const Screen = screens[section as Section];
  if (account.role === 'seller') return (
    <>
      <Stack.Screen options={{headerShown:false}} />
      <StudioPage section={section as Section} onRefresh={onRefresh} refreshing={refreshing}>
        <Screen />
      </StudioPage>
    </>
  );

  if (isOperationsRole(account.role)) return (
    <>
      <Stack.Screen options={{ headerShown: false }} />
      <OperationsShellPage role={account.role} section={section as Section} onRefresh={onRefresh} refreshing={refreshing}>
        <Screen />
      </OperationsShellPage>
    </>
  );

  return (
    <>
      <Stack.Screen options={{ title }} />
      <WorkspacePage onRefresh={onRefresh} refreshing={refreshing}>
        <Screen />
      </WorkspacePage>
    </>
  );
}
