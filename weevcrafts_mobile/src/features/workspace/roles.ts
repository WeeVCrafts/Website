const sections = {
  // Customer
  cart: 'Shopping bag',
  checkout: 'Checkout',
  orders: 'My orders',
  wishlist: 'Saved items',
  following: 'Followed makers',
  addresses: 'Saved addresses',
  profile: 'Profile & security',
  payments: 'Payments & store credit',
  returns: 'Returns & claims',
  reviews: 'Product reviews',
  customerSupport: 'Customer support',
  privacy: 'Privacy & account deletion',
  notifications: 'Notifications',
  sessions: 'Active sessions',

  // Seller
  sellerOverview: 'Seller dashboard',
  fulfillment: 'Fulfillment',
  packaging: 'Packing assistant',
  sellerCatalog: 'My listings',
  sellerInternational: 'US export catalogue',
  sellerInventory: 'Inventory',
  sellerConfirmations: 'Company confirmations',
  sellerSupport: 'Seller support',
  sellerReturns: 'Seller returns',
  sellerEarnings: 'Earnings & reports',
  sellerAnalytics: 'Store analytics',
  sellerSetup: 'Shop profile & setup',

  // Company Operations (Shipping Support / Admin / Super Admin)
  overview: 'Operations overview',
  support: 'Support queue',
  confirmations: 'Seller confirmations',
  marketplaceOrders: 'Marketplace orders',
  sellers: 'Sellers',
  catalogModeration: 'Products & approvals',
  reviewsModeration: 'Review moderation',
  opsInventory: 'Marketplace inventory',
  deliveryExceptions: 'Delivery exceptions',
  opsReturns: 'Returns queue',
  finance: 'Finance & refunds',
  paymentReviews: 'Payment reviews',
  settlements: 'Seller settlements',
  brands: 'Brands',
  coupons: 'Coupons & promos',
  customers: 'Customers directory',

  // Super Admin exclusive
  insights: 'Insights & reports',
  users: 'Users & roles',
  categories: 'Categories',
  commissions: 'Commission rules',
  payoutControls: 'Payout controls',
  fulfillmentSetup: 'Fulfillment setup reviews',
  shippingReadiness: 'Shipping readiness matrix',
  readiness: 'Checkout readiness',
  settings: 'Platform settings',
  emails: 'Email delivery history',
  audit: 'Audit log',
  systemHealth: 'System health',
  internationalCommerce: 'International commerce',
} as const;

export type Section = keyof typeof sections;
export const sectionTitle = (section: Section) => sections[section];

const workspaces = {
  customer: {
    title: 'Customer account',
    home: '/products',
    sections: [
      'cart',
      'checkout',
      'orders',
      'wishlist',
      'following',
      'addresses',
      'returns',
      'reviews',
      'payments',
      'customerSupport',
      'profile',
      'notifications',
      'sessions',
      'privacy',
    ],
  },
  seller: {
    title: 'Seller studio',
    home: '/seller-admin',
    sections: [
      'sellerOverview',
      'fulfillment',
      'packaging',
      'sellerCatalog',
      'sellerInternational',
      'sellerInventory',
      'sellerConfirmations',
      'sellerReturns',
      'sellerEarnings',
      'sellerAnalytics',
      'sellerSupport',
      'sellerSetup',
      'profile',
      'notifications',
      'sessions',
      'privacy',
    ],
  },
  shipping_support: {
    title: 'Shipping support',
    home: '/admin/support',
    sections: [
      'overview',
      'support',
      'confirmations',
      'profile',
      'notifications',
      'sessions',
    ],
  },
  admin: {
    title: 'Admin workspace',
    home: '/admin',
    sections: [
      'overview',
      'marketplaceOrders',
      'support',
      'confirmations',
      'deliveryExceptions',
      'opsReturns',
      'sellers',
      'catalogModeration',
      'reviewsModeration',
      'opsInventory',
      'finance',
      'paymentReviews',
      'settlements',
      'brands',
      'coupons',
      'customers',
      'profile',
      'notifications',
      'sessions',
    ],
  },
  super_admin: {
    title: 'Super Admin workspace',
    home: '/super-admin',
    sections: [
      'overview',
      'marketplaceOrders',
      'support',
      'confirmations',
      'deliveryExceptions',
      'opsReturns',
      'sellers',
      'catalogModeration',
      'reviewsModeration',
      'opsInventory',
      'finance',
      'paymentReviews',
      'settlements',
      'brands',
      'coupons',
      'customers',
      'insights',
      'users',
      'categories',
      'commissions',
      'payoutControls',
      'fulfillmentSetup',
      'shippingReadiness',
      'readiness',
      'settings',
      'emails',
      'audit',
      'systemHealth',
      'internationalCommerce',
      'profile',
      'notifications',
      'sessions',
    ],
  },
} as const satisfies Record<string, { title: string; home: string; sections: readonly Section[] }>;

export type Role = keyof typeof workspaces;

export const assignableRoles: readonly Role[] = ['customer', 'seller', 'shipping_support', 'admin', 'super_admin'];

export function roleTitle(role: Role): string {
  return workspaces[role].title;
}

export function workspaceFor(role: string) {
  return Object.hasOwn(workspaces, role) ? workspaces[role as Role] : undefined;
}

export function canOpenSection(role: Role, name: string): name is Section {
  const allowed: readonly string[] = workspaces[role].sections;
  return allowed.includes(name);
}

export function isCompanyRole(role?: Role | null): boolean {
  return role === 'shipping_support' || role === 'admin' || role === 'super_admin';
}
