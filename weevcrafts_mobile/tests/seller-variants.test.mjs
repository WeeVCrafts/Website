import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

const read = (file) => readFileSync(new URL(file, import.meta.url), 'utf8');

test('seller catalog and product editor support pre-draft variants, photo linking, and restore', () => {
  const sellerSrc = read('../src/features/workspace/seller.tsx');
  assert.match(sellerSrc, /initialVariantName/);
  assert.match(sellerSrc, /stagedVariants/);
  assert.match(sellerSrc, /variants\/\$\{vid\}\/restore/);
  assert.match(sellerSrc, /MediaID:\s*vMediaId/);
  assert.match(sellerSrc, /PreserveVariants:\s*multiVariantMode/);
  assert.match(sellerSrc, /openStudio\('sellerInventory',\s*\{\s*sku:\s*v\.SKU\s*\}\)/);
});

test('public product detail supports selecting variants and switching variant photo', () => {
  const pdpSrc = read('../src/app/products/[slug].tsx');
  assert.match(pdpSrc, /selectedVariantId/);
  assert.match(pdpSrc, /activeVariant\?\.image_url/);
  assert.match(pdpSrc, /showVariantChips/);
});

test('google-auth maps DEVELOPER_ERROR to a clear actionable message', () => {
  const authSrc = read('../src/platform/google-auth.ts');
  assert.match(authSrc, /DEVELOPER_ERROR/);
  assert.match(authSrc, /SHA-1/);
});
