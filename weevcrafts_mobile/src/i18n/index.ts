export type SupportedLanguage = 'en' | 'hi' | 'te';

export const supportedLanguages: { value: SupportedLanguage; label: string; nativeLabel: string }[] = [
  { value: 'en', label: 'English', nativeLabel: 'English' },
  { value: 'hi', label: 'Hindi', nativeLabel: 'हिन्दी' },
  { value: 'te', label: 'Telugu', nativeLabel: 'తెలుగు' },
];

export const languageLocales: Record<SupportedLanguage, string> = {
  en: 'en-IN',
  hi: 'hi-IN',
  te: 'te-IN',
};

const copy: Record<string, Record<SupportedLanguage, string>> = {
  language: { en: 'Language', hi: 'भाषा', te: 'భాష' },
  profileSaved: { en: 'Profile saved.', hi: 'प्रोफ़ाइल सहेजी गई।', te: 'ప్రొఫైల్ సేవ్ చేయబడింది.' },
  myOrders: { en: 'My orders', hi: 'मेरे ऑर्डर', te: 'నా ఆర్డర్లు' },
  returnsClaims: { en: 'Returns & claims', hi: 'रिटर्न और दावे', te: 'రిటర్న్‌లు & క్లెయిమ్‌లు' },
  support: { en: 'Customer support', hi: 'ग्राहक सहायता', te: 'కస్టమర్ సపోర్ట్' },
  standardCommission: { en: 'Marketplace commission is currently disabled for new orders', hi: 'नए ऑर्डर के लिए मार्केटप्लेस कमीशन अभी बंद है', te: 'కొత్త ఆర్డర్‌లకు మార్కెట్‌ప్లేస్ కమీషన్ ప్రస్తుతం నిలిపివేయబడింది' },
  lowestCostReliable: { en: 'Lowest-cost reliable delivery', hi: 'सबसे कम लागत वाली विश्वसनीय डिलीवरी', te: 'అత్యల్ప ధరలో విశ్వసనీయ డెలివరీ' },
  signOut: { en: 'Sign out', hi: 'साइन आउट', te: 'సైన్ అవుట్' },
  browseProducts: { en: 'Browse products', hi: 'उत्पाद देखें', te: 'ఉత్పత్తులను చూడండి' },
  buyerProtection: { en: 'Buyer protection, policies & FAQ', hi: 'खरीदार सुरक्षा, नीतियां और सामान्य प्रश्न', te: 'కొనుగోలుదారు రక్షణ, విధానాలు & ప్రశ్నలు' },
  loadingPolicies: { en: 'Loading marketplace policies', hi: 'मार्केटप्लेस नीतियां लोड हो रही हैं', te: 'మార్కెట్‌ప్లేస్ విధానాలు లోడ్ అవుతున్నాయి' },
  customerCare: { en: 'Customer care', hi: 'ग्राहक सहायता', te: 'కస్టమర్ కేర్' },
  email: { en: 'Email', hi: 'ईमेल', te: 'ఈమెయిల్' },
  handcraftedShippingFallback: { en: 'Handcrafted items ship directly from artisan studios across India.', hi: 'हस्तनिर्मित सामान भारत भर के कारीगर स्टूडियो से सीधे भेजा जाता है।', te: 'హస్తకళ వస్తువులు భారతదేశంలోని కళాకారుల స్టూడియోల నుంచి నేరుగా పంపబడతాయి.' },
  faq: { en: 'Frequently asked questions', hi: 'अक्सर पूछे जाने वाले प्रश्न', te: 'తరచుగా అడిగే ప్రశ్నలు' },
  policyFallback: { en: 'Every Weevcrafts order includes buyer protection, verified artisan fulfilment, and return eligibility according to the published policy.', hi: 'हर Weevcrafts ऑर्डर में खरीदार सुरक्षा, सत्यापित कारीगर पूर्ति और प्रकाशित नीति के अनुसार रिटर्न पात्रता शामिल है।', te: 'ప్రతి Weevcrafts ఆర్డర్‌లో కొనుగోలుదారు రక్షణ, ధృవీకరించిన కళాకారుల పూర్తి మరియు ప్రచురించిన విధానం ప్రకారం రిటర్న్ అర్హత ఉంటాయి.' },
  allTools: { en: 'All tools', hi: 'सभी टूल', te: 'అన్ని సాధనాలు' },
  operations: { en: 'Operations', hi: 'संचालन', te: 'ఆపరేషన్స్' },
  platformControl: { en: 'Platform control', hi: 'प्लेटफ़ॉर्म नियंत्रण', te: 'ప్లాట్‌ఫారమ్ నియంత్రణ' },
  account: { en: 'Account', hi: 'खाता', te: 'ఖాతా' },
  shopping: { en: 'Shopping', hi: 'खरीदारी', te: 'షాపింగ్' },
  studioTools: { en: 'Studio tools', hi: 'स्टूडियो टूल', te: 'స్టూడియో సాధనాలు' },
  marketplaceOperations: { en: 'Marketplace operations', hi: 'मार्केटप्लेस संचालन', te: 'మార్కెట్‌ప్లేస్ ఆపరేషన్స్' },
  accountPrivacy: { en: 'Account & privacy', hi: 'खाता और गोपनीयता', te: 'ఖాతా & గోప్యత' },
  navCart: { en: 'Shopping bag', hi: 'शॉपिंग बैग', te: 'షాపింగ్ బ్యాగ్' },
  navCheckout: { en: 'Checkout', hi: 'चेकआउट', te: 'చెకౌట్' },
  navOrders: { en: 'Orders', hi: 'ऑर्डर', te: 'ఆర్డర్లు' },
  navWishlist: { en: 'Wishlist', hi: 'इच्छा सूची', te: 'విష్‌లిస్ట్' },
  navFollowing: { en: 'Followed makers', hi: 'फ़ॉलो किए गए कारीगर', te: 'అనుసరించిన కళాకారులు' },
  navAddresses: { en: 'Addresses', hi: 'पते', te: 'చిరునామాలు' },
  navReturns: { en: 'Returns & claims', hi: 'रिटर्न और दावे', te: 'రిటర్న్‌లు & క్లెయిమ్‌లు' },
  navReviews: { en: 'Product reviews', hi: 'उत्पाद समीक्षाएं', te: 'ఉత్పత్తి సమీక్షలు' },
  navPayments: { en: 'Payments', hi: 'भुगतान', te: 'చెల్లింపులు' },
  navHelp: { en: 'Customer help', hi: 'ग्राहक सहायता', te: 'కస్టమర్ సహాయం' },
  navListings: { en: 'Listings', hi: 'लिस्टिंग', te: 'లిస్టింగ్‌లు' },
  navInventory: { en: 'Inventory', hi: 'इन्वेंटरी', te: 'ఇన్వెంటరీ' },
  navEarnings: { en: 'Earnings', hi: 'कमाई', te: 'ఆదాయాలు' },
  navOverview: { en: 'Overview', hi: 'अवलोकन', te: 'అవలోకనం' },
  navSupportQueue: { en: 'Support queue', hi: 'सहायता कतार', te: 'సపోర్ట్ క్యూ' },
  navConfirmations: { en: 'Confirmations', hi: 'पुष्टिकरण', te: 'నిర్ధారణలు' },
  navAlerts: { en: 'Notifications & alerts', hi: 'सूचनाएं और अलर्ट', te: 'నోటిఫికేషన్‌లు & అలర్ట్‌లు' },
  navProfile: { en: 'Profile & security', hi: 'प्रोफ़ाइल और सुरक्षा', te: 'ప్రొఫైల్ & భద్రత' },
  navSessions: { en: 'Devices & sessions', hi: 'डिवाइस और सत्र', te: 'పరికరాలు & సెషన్‌లు' },
  navPrivacy: { en: 'Privacy & data', hi: 'गोपनीयता और डेटा', te: 'గోప్యత & డేటా' },
  navUsersRoles: { en: 'Users & roles', hi: 'उपयोगकर्ता और भूमिकाएं', te: 'వినియోగదారులు & పాత్రలు' },
  navApprovals: { en: 'Approvals', hi: 'अनुमोदन', te: 'ఆమోదాలు' },
  navFinance: { en: 'Finance', hi: 'वित्त', te: 'ఫైనాన్స్' },
  navSystemHealth: { en: 'System health', hi: 'सिस्टम स्वास्थ्य', te: 'సిస్టమ్ ఆరోగ్యం' },
};

const sectionCopy: Record<string, string> = {
  cart: 'navCart',
  checkout: 'navCheckout',
  orders: 'navOrders',
  wishlist: 'navWishlist',
  following: 'navFollowing',
  addresses: 'navAddresses',
  returns: 'navReturns',
  reviews: 'navReviews',
  payments: 'navPayments',
  customerSupport: 'navHelp',
  sellerCatalog: 'navListings',
  sellerInventory: 'navInventory',
  sellerEarnings: 'navEarnings',
  overview: 'navOverview',
  support: 'navSupportQueue',
  confirmations: 'navConfirmations',
  notifications: 'navAlerts',
  profile: 'navProfile',
  sessions: 'navSessions',
  privacy: 'navPrivacy',
  users: 'navUsersRoles',
  catalogModeration: 'navApprovals',
  finance: 'navFinance',
  systemHealth: 'navSystemHealth',
};

export function translate(key: string, language: SupportedLanguage = 'en'): string {
  return copy[key]?.[language] ?? copy[key]?.en ?? key;
}

export function localizedSectionTitle(section: string, language: SupportedLanguage): string {
  const key = sectionCopy[section];
  if (key) return translate(key, language);
  return section
    .replace(/([A-Z])/g, ' $1')
    .replace(/^./, (c) => c.toUpperCase())
    .trim();
}

export function cleanDisplayText(value?: string | null): string {
  if (!value) return '';
  return value
    .replace(/[\u{1F300}-\u{1FAFF}\u{2600}-\u{27BF}\uFE0F\u200D]/gu, '')
    .replace(/\s+/g, ' ')
    .trim();
}

export function formatDisplayBrand(value?: string | null, fallback = 'Weevcrafts'): string {
  const cleaned = cleanDisplayText(value);
  if (!cleaned) return fallback;
  if (/^weev\s*crafts$/i.test(cleaned)) return 'Weevcrafts';
  return cleaned.replace(/(^|\s)([a-z])([a-z]*)/g, (match, prefix: string, first: string, rest: string, offset: number) => {
    const word = first + rest;
    if (offset > 0 && /^(of|and|by|the|for|in|at|on)$/i.test(word)) return prefix + word.toLowerCase();
    return prefix + first.toUpperCase() + rest;
  });
}

export function formatINR(cents: number, language: SupportedLanguage = 'en'): string {
  const locale = languageLocales[language] ?? languageLocales.en;
  const formatter = new Intl.NumberFormat(locale, {
    style: 'currency',
    currency: 'INR',
    maximumFractionDigits: cents % 100 === 0 ? 0 : 2,
  });
  return formatter.format(cents / 100);
}

export function formatCurrency(cents: number, currency: 'INR' | 'USD' = 'INR', language: SupportedLanguage = 'en'): string {
  const locale = currency === 'USD' ? 'en-US' : (languageLocales[language] ?? languageLocales.en);
  const formatter = new Intl.NumberFormat(locale, {
    style: 'currency',
    currency,
    maximumFractionDigits: cents % 100 === 0 ? 0 : 2,
  });
  return formatter.format(cents / 100);
}
