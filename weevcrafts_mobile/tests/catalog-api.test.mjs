import assert from 'node:assert/strict';
import { afterEach, test } from 'node:test';
import { CatalogError, catalogOrigin, getPublicBootstrap, getPublicMakers, getPublicPolicies, getCatalogPage, getProduct, getPublicProductDetail, productImageURL } from '../src/api/catalog.ts';

globalThis.__DEV__ = false;
const originalOrigin = process.env.EXPO_PUBLIC_API_URL;
const originalFetch = globalThis.fetch;

afterEach(() => {
  globalThis.fetch = originalFetch;
  globalThis.__DEV__ = false;
  if (originalOrigin === undefined) delete process.env.EXPO_PUBLIC_API_URL;
  else process.env.EXPO_PUBLIC_API_URL = originalOrigin;
});

const product = {
  id: 1, variant_id: 4, sku: 'BOWL-1', slug: 'clay-bowl', brand: 'Example Studio', name: 'Clay bowl',
  description: 'Handmade bowl', category_slug: 'home', category_name: 'Home', price_cents: 125000,
  compare_at_cents: 0, has_compare_at: false, rating: 0, review_count: 0,
  delivery_label: '', image_url: '/media/products/1', swatches: null, available: 2,
};

test('catalog requests use the configured Go origin, encoded search and no cookies', async () => {
  process.env.EXPO_PUBLIC_API_URL = 'https://stage.example';
  globalThis.fetch = async (url, options) => {
    const request = new URL(url);
    assert.equal(request.origin, 'https://stage.example');
    assert.equal(request.pathname, '/api/v1/search');
    assert.equal(request.searchParams.get('q'), 'bowl & cup');
    assert.equal(request.searchParams.get('sort'), 'price_asc');
    assert.equal(request.searchParams.get('offset'), '24');
    assert.equal(options.credentials, 'omit');
    return Response.json({ data: [product], total: 27 });
  };
  const result = await getCatalogPage('bowl & cup', 'price_asc', 24, new AbortController().signal);
  assert.deepEqual(result, { products: [product], total: 27, nextOffset: 25 });
});

test('catalog forwards an explicit US country for approval-aware listing', async () => {
  process.env.EXPO_PUBLIC_API_URL = 'https://stage.example';
  globalThis.fetch = async (url) => {
    const request = new URL(url);
    assert.equal(request.searchParams.get('country_code'), 'US');
    return Response.json({ data: [], total: 0 });
  };
  await getCatalogPage('', undefined, 0, new AbortController().signal, undefined, undefined, false, 'US');
});

test('public product detail forwards the selected country for approved retail pricing', async () => {
  process.env.EXPO_PUBLIC_API_URL = 'https://stage.example';
  globalThis.fetch = async (url) => {
    const request = new URL(url);
    assert.equal(request.searchParams.get('country_code'), 'US');
    return Response.json({ data: { product, related_products: [], reviews: [] } });
  };
  const result = await getPublicProductDetail('clay-bowl', new AbortController().signal, undefined, { countryCode: 'US' });
  assert.equal(result.product.slug, 'clay-bowl');
});

test('Go null slices produce a truthful empty catalog', async () => {
  process.env.EXPO_PUBLIC_API_URL = 'https://stage.example';
  globalThis.fetch = async () => Response.json({ data: null, total: 0, facets: null });
  const result = await getCatalogPage('', undefined, 0, new AbortController().signal);
  assert.deepEqual(result, { products: [], total: 0, nextOffset: undefined });
});

test('invalid data and unavailable products produce distinguishable failures', async () => {
  process.env.EXPO_PUBLIC_API_URL = 'https://stage.example';
  globalThis.fetch = async () => Response.json({ data: [{ ...product, price_cents: '125000' }] });
  await assert.rejects(getProduct('clay-bowl', new AbortController().signal), /unexpected product response/);
  globalThis.fetch = async () => Response.json({}, { status: 404 });
  await assert.rejects(
    getProduct('clay-bowl', new AbortController().signal),
    (error) => error instanceof CatalogError && error.status === 404,
  );
});

test('origin and media URLs enforce production HTTPS and resolve backend-relative photos', () => {
  process.env.EXPO_PUBLIC_API_URL = 'https://stage.example';
  assert.throws(() => catalogOrigin('http://stage.example'), /secure site origin/);
  assert.throws(() => catalogOrigin('https://stage.example/api'), /secure site origin/);
  assert.equal(productImageURL(product.image_url), 'https://stage.example/media/products/1');
  assert.equal(productImageURL(product.image_url, 480), 'https://stage.example/media/products/1?v=3&w=480');
  assert.equal(productImageURL('/media/products/1?v=2', 960), 'https://stage.example/media/products/1?v=2&w=960');
  assert.equal(productImageURL('/media/products/1?w=320', 960), 'https://stage.example/media/products/1?w=320');
  assert.equal(productImageURL('/media/storefront/hero-123', 960), 'https://stage.example/media/storefront/hero-123?v=3&w=960');
  assert.equal(productImageURL('/media/storefront/hero-123', 640), 'https://stage.example/media/storefront/hero-123');
  assert.equal(productImageURL('/assets/images/customer/craft.webp', 480), 'https://stage.example/assets/images/customer/craft.webp');
  assert.equal(productImageURL('https://cdn.example/photo.jpg', 480), 'https://cdn.example/photo.jpg');
  assert.equal(productImageURL(''), undefined);
  assert.equal(productImageURL('javascript:alert(1)'), undefined);
  assert.equal(productImageURL('https://secret:secret@stage.example/photos/1'), undefined);
  globalThis.__DEV__ = true;
  assert.equal(catalogOrigin('http://127.0.0.1:8080'), 'http://127.0.0.1:8080');
});

test('compact home accepts legacy servers and requests only eight maker previews', async () => {
  process.env.EXPO_PUBLIC_API_URL = 'https://stage.example';
  const signal = new AbortController().signal;
  const legacy = { categories: [], featured_products: [product], settings: {}, config: {}, session: {} };
  globalThis.fetch = async url => {
    assert.equal(new URL(url).searchParams.get('compact'), '1');
    return Response.json({ data: legacy });
  };
  assert.deepEqual(await getPublicBootstrap(signal), legacy);
  globalThis.fetch = async url => {
    assert.equal(new URL(url).searchParams.get('limit'), '8');
    return Response.json({ data: [] });
  };
  assert.deepEqual(await getPublicMakers(signal, undefined, 8), []);
  globalThis.fetch = async () => Response.json({ data: { ...legacy, categories: 'wrong' } });
  await assert.rejects(getPublicBootstrap(signal), /marketplace home/);
});

test('public policies request the selected regional language', async () => {
  process.env.EXPO_PUBLIC_API_URL = 'https://stage.example';
  globalThis.fetch = async url => {
    const request = new URL(url);
    assert.equal(request.pathname, '/api/v1/mobile/public/policies');
    assert.equal(request.searchParams.get('lang'), 'te');
    return Response.json({ data: { language: 'te', sections: [], faq: [] } });
  };
  const result = await getPublicPolicies(new AbortController().signal, 'te');
  assert.equal(result.language, 'te');
});
