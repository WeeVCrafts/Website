import type { paths } from './schema';

type ProductResponse =
  paths['/api/v1/products/{slug}']['get']['responses'][200]['content']['application/json'];
export type Product = ProductResponse['data'];
export type Sort = NonNullable<paths['/api/v1/search']['get']['parameters']['query']>['sort'];
export type CatalogFacet = { value: string; label: string; count: number };
export type CatalogPage = {
  products: Product[];
  total: number;
  nextOffset: number | undefined;
  facets?: CatalogFacet[];
};

export type GiftFinderResponse = {
  occasion: string;
  max_price_cents: number;
  postal_code: string;
  needed_by: string;
  delivery_status: 'not_checked' | 'delivery_confirmed' | 'delivery_unavailable' | string;
  products: Product[];
};

export type PublicCategory = {
  slug: string;
  name: string;
  description: string;
  image_url: string;
  display_order: number;
  show_in_navigation: boolean;
  product_count: number;
  in_stock_count?: number;
};

export type PublicMaker = {
  id: number;
  name: string;
  location: string;
  story: string;
  technique: string;
  portrait_url: string;
  hero_image_url?: string;
  specialties?: string[];
  product_count: number;
  rating: string;
  following: boolean;
  follower_count: number;
};

export type PublicReview = {
  id: number;
  rating: number;
  title: string;
  body: string;
  verified_purchase: boolean;
  author: string;
  created_at: string;
  photos: string[];
};

export type PublicHeroLink = {
  label: string;
  url: string;
};

export type PublicHeroSlide = {
  id: string;
  title: string;
  text: string;
  kicker?: string;
  image: string;
  mobile_image?: string;
  alt?: string;
  button: PublicHeroLink;
  secondary?: PublicHeroLink;
};

export type PublicHeroMotion = {
  transition?: string;
  interval?: number;
  manual?: boolean;
};

export type PublicBootstrap = {
  contract_version?: number;
  storefront_revision?: number;
  featured_products: Product[];
  categories: PublicCategory[];
  hero_slides?: PublicHeroSlide[];
  hero_motion?: PublicHeroMotion;
  settings: {
    support_email?: string;
    shipping_information?: string;
    social_links?: Record<string, string>;
  };
  config: {
    firebase_enabled: boolean;
    checkout_enabled: boolean;
    payment_mode: string;
    razorpay_key_id: string;
    no_payment_demo: boolean;
    local_mode: boolean;
  };
  session: {
    authenticated: boolean;
    cart_count: number;
  };
};

export type PublicPolicies = {
  language?: 'en' | 'hi' | 'te' | string;
  support_email?: string;
  shipping_information?: string;
  sections: { slug: string; title: string; summary: string }[];
  faq: { q: string; a: string }[];
};

export type PublicProductVariant = {
  id: number;
  name: string;
  sku: string;
  price_cents: number;
  compare_at_cents: number;
  has_compare_at: boolean;
  available: number;
  attributes?: Record<string, string> | null;
  media_id?: number | null;
  image_url?: string;
  shipping_weight_g?: number;
  shipping_length_cm?: number;
  shipping_width_cm?: number;
  shipping_height_cm?: number;
  return_class?: string;
};

export type ProductDeliveryCheck = {
  state: string;
  preparation_days?: number;
  transit_days?: number;
  rate_cents?: number;
  rate_expires_at?: string;
};

export type ProductDetailBundle = {
  product: Product;
  preparation_days?: number;
  returnable?: boolean;
  return_window_days?: number;
  return_class?: string;
  delivery?: ProductDeliveryCheck | null;
  variants?: PublicProductVariant[];
  seller: {
    id: number;
    name: string;
    location: string;
    story: string;
    portrait_url: string;
    following: boolean;
  } | null;
  reviews: PublicReview[];
  related_products: Product[];
  wishlisted: boolean;
};

export class CatalogError extends Error {
  readonly status?: number;

  constructor(message: string, status?: number) {
    super(message);
    this.name = 'CatalogError';
    this.status = status;
  }
}

export function catalogOrigin(value = process.env.EXPO_PUBLIC_API_URL): string {
  if (!value?.trim()) throw new CatalogError('The marketplace connection has not been configured.');
  let url: URL;
  try {
    url = new URL(value.trim());
  } catch {
    throw new CatalogError('The marketplace address is invalid.');
  }
  if (
    (url.protocol !== 'https:' && !(url.protocol === 'http:' && __DEV__)) ||
    url.username || url.password || url.search || url.hash || url.pathname !== '/'
  ) {
    throw new CatalogError('The marketplace address must be a secure site origin.');
  }
  return url.origin;
}

export type MediaImageWidth = 320 | 480 | 640 | 960;

const PRODUCT_MEDIA_PATH = /^\/media\/products\/\d+$/;

export function productImageURL(image: string, width?: MediaImageWidth): string | undefined {
  if (!image.trim()) return undefined;
  try {
    const origin = catalogOrigin();
    const url = new URL(image, origin);
    if (url.username || url.password) return undefined;
    if (url.protocol !== 'https:' && !(__DEV__ && url.origin === origin)) {
      return undefined;
    }
    if (width && url.origin === origin) {
      const isProductPhoto = PRODUCT_MEDIA_PATH.test(url.pathname);
      const isStorefrontPhoto = url.pathname.startsWith('/media/storefront/') && width !== 640;
      if ((isProductPhoto || isStorefrontPhoto) && !url.searchParams.has('w')) {
        if (!url.searchParams.has('v')) {
          url.searchParams.set('v', '3');
        }
        url.searchParams.set('w', String(width));
      }
    }
    return url.href;
  } catch {
    return undefined;
  }
}

const timeoutMs = 12_000;
const pageSize = 24;

async function fetchJSON(
  path: string,
  signal: AbortSignal,
  token?: string,
): Promise<unknown> {
  const origin = catalogOrigin();
  const request = new AbortController();
  const cancel = () => request.abort();
  if (signal.aborted) cancel();
  signal.addEventListener('abort', cancel, { once: true });
  const timeout = setTimeout(cancel, timeoutMs);
  const headers: Record<string, string> = { Accept: 'application/json' };
  if (token) headers.Authorization = 'Bearer ' + token;
  try {
    const response = await fetch(origin + path, {
      headers,
      credentials: 'omit',
      signal: request.signal,
    });
    if (!response.ok) {
      throw new CatalogError(
        response.status === 404 ? 'This product is no longer available.' : 'The marketplace is temporarily unavailable.',
        response.status,
      );
    }
    return await response.json();
  } catch (error) {
    if (signal.aborted || error instanceof CatalogError) throw error;
    throw new CatalogError(
      request.signal.aborted ? 'The marketplace took too long to respond.' : 'Could not connect to the marketplace.',
      503,
    );
  } finally {
    clearTimeout(timeout);
    signal.removeEventListener('abort', cancel);
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null;
}

function isProduct(value: unknown): value is Product {
  if (!isRecord(value)) return false;
  const textFields = ['sku', 'slug', 'brand', 'name', 'description', 'category_slug', 'category_name', 'delivery_label', 'image_url'];
  const wholeFields = ['id', 'variant_id', 'price_cents', 'compare_at_cents', 'review_count', 'available'];
  return (
    textFields.every((key) => typeof value[key] === 'string') &&
    wholeFields.every((key) => Number.isSafeInteger(value[key]) && Number(value[key]) >= 0) &&
    typeof value.slug === 'string' && value.slug.length > 0 &&
    typeof value.name === 'string' && value.name.trim().length > 0 &&
    typeof value.rating === 'number' && Number.isFinite(value.rating) &&
    typeof value.has_compare_at === 'boolean' &&
    (value.swatches === null || value.swatches === undefined || (Array.isArray(value.swatches) && value.swatches.every((item) => typeof item === 'string')))
  );
}

export async function getProduct(slug: string, signal: AbortSignal): Promise<Product> {
  if (!slug.trim() || /[/\\]/.test(slug) || slug === '.' || slug === '..') {
    throw new CatalogError('This product is no longer available.', 404);
  }
  const result = await fetchJSON('/api/v1/products/' + encodeURIComponent(slug), signal);
  if (!isRecord(result) || !isProduct(result.data)) {
    throw new CatalogError('The marketplace returned an unexpected product response.');
  }
  return result.data;
}

export async function getPublicProductDetail(
  slug: string,
  signal: AbortSignal,
  token?: string,
  opts?: { pin?: string; variantId?: number; quantity?: number; countryCode?: 'IN' | 'US' },
): Promise<ProductDetailBundle> {
  if (!slug.trim() || /[/\\]/.test(slug) || slug === '.' || slug === '..') {
    throw new CatalogError('This product is no longer available.', 404);
  }
  const params = new URLSearchParams();
  if (opts?.pin?.trim()) params.set('pin', opts.pin.trim());
  if (opts?.variantId) params.set('variant_id', String(opts.variantId));
  if (opts?.quantity && opts.quantity > 0) params.set('quantity', String(opts.quantity));
  if (opts?.countryCode) params.set('country_code', opts.countryCode);
  const qs = params.toString();
  const result = await fetchJSON(
    '/api/v1/mobile/public/products/' + encodeURIComponent(slug) + (qs ? '?' + qs : ''),
    signal,
    token,
  );
  if (!isRecord(result) || !isRecord(result.data) || !isRecord(result.data.product)) {
    throw new CatalogError('The marketplace returned an unexpected product response.');
  }
  const data = result.data as unknown as ProductDetailBundle;
  return {
    product: data.product,
    preparation_days: data.preparation_days,
    returnable: data.returnable,
    return_window_days: data.return_window_days,
    return_class: data.return_class,
    delivery: data.delivery ?? null,
    variants: Array.isArray(data.variants) ? data.variants : [],
    seller: data.seller ?? null,
    reviews: Array.isArray(data.reviews) ? data.reviews : [],
    related_products: Array.isArray(data.related_products) ? data.related_products : [],
    wishlisted: Boolean(data.wishlisted),
  };
}

export async function getCatalogPage(
  query: string,
  sort: Sort,
  offset: number,
  signal: AbortSignal,
  category?: string,
  price?: string,
  stocked?: boolean,
	countryCode?: 'IN' | 'US',
): Promise<CatalogPage> {
  const parameters = new URLSearchParams({ limit: String(pageSize), offset: String(offset) });
  if (query) parameters.set('q', query);
  if (sort) parameters.set('sort', sort);
  if (category) parameters.set('category', category);
  if (price) parameters.set('price', price);
  if (stocked) parameters.set('availability', 'in-stock');
	if (countryCode) parameters.set('country_code', countryCode);

  const result = await fetchJSON('/api/v1/search?' + parameters.toString(), signal);
  if (
    !isRecord(result) ||
    !Number.isSafeInteger(result.total) ||
    Number(result.total) < 0 ||
    (result.data !== null && !(Array.isArray(result.data) && result.data.every(isProduct)))
  ) {
    throw new CatalogError('The marketplace returned an unexpected catalog response.');
  }

  const products = result.data ?? [];
  const total = Number(result.total);
  const next = offset + products.length;
  const facets = Array.isArray(result.facets) ? (result.facets as CatalogFacet[]) : undefined;
  return {
    products,
    total,
    nextOffset: next < total && next <= 10_000 && products.length > 0 ? next : undefined,
    ...(facets ? { facets } : {}),
  };
}

export async function getGiftFinder(
  input: { occasion?: string; maxPriceRupees?: string; postalCode?: string; neededBy?: string },
  signal: AbortSignal,
): Promise<GiftFinderResponse> {
  const params = new URLSearchParams();
  if (input.occasion) params.set('occasion', input.occasion);
  if (input.maxPriceRupees) params.set('max_price', input.maxPriceRupees);
  if (input.postalCode) params.set('postal_code', input.postalCode);
  if (input.neededBy) params.set('needed_by', input.neededBy);
  const result = await fetchJSON('/api/v1/mobile/public/gift-finder?' + params.toString(), signal);
  if (!isRecord(result) || !isRecord(result.data) || !Array.isArray(result.data.products) || !result.data.products.every(isProduct)) {
    throw new CatalogError('The marketplace returned an unexpected gift finder response.');
  }
  return result.data as unknown as GiftFinderResponse;
}

export async function getPublicBootstrap(signal: AbortSignal, token?: string): Promise<PublicBootstrap> {
  const result = await fetchJSON('/api/v1/mobile/public/bootstrap?compact=1', signal, token);
  if (!isRecord(result) || !isRecord(result.data) ||
      !Array.isArray(result.data.categories) || !Array.isArray(result.data.featured_products) ||
      !isRecord(result.data.settings) || !isRecord(result.data.config) || !isRecord(result.data.session)) {
    throw new CatalogError('Could not load marketplace home.');
  }
  return result.data as unknown as PublicBootstrap;
}

export async function getPublicCategories(signal: AbortSignal): Promise<PublicCategory[]> {
  const result = await fetchJSON('/api/v1/mobile/public/categories', signal);
  if (!isRecord(result) || !Array.isArray(result.data)) return [];
  return result.data as PublicCategory[];
}

export async function getPublicMakers(signal: AbortSignal, token?: string, limit?: number): Promise<PublicMaker[]> {
  const result = await fetchJSON('/api/v1/mobile/public/makers' + (limit ? '?limit=' + limit : ''), signal, token);
  if (!isRecord(result) || !Array.isArray(result.data)) return [];
  return result.data as PublicMaker[];
}

export async function getPublicMakerDetail(
  id: number | string,
  signal: AbortSignal,
  token?: string,
): Promise<{ maker: PublicMaker; products: Partial<Product>[] }> {
  const result = await fetchJSON('/api/v1/mobile/public/makers/' + encodeURIComponent(String(id)), signal, token);
  if (!isRecord(result) || !isRecord(result.data)) {
    throw new CatalogError('Maker studio not found.', 404);
  }
  return result.data as { maker: PublicMaker; products: Partial<Product>[] };
}

export async function getPublicPolicies(signal: AbortSignal, language: 'en' | 'hi' | 'te' = 'en'): Promise<PublicPolicies> {
  const result = await fetchJSON('/api/v1/mobile/public/policies?lang=' + encodeURIComponent(language), signal);
  if (!isRecord(result) || !isRecord(result.data)) {
    throw new CatalogError('Policies could not be loaded.');
  }
  return result.data as PublicPolicies;
}
