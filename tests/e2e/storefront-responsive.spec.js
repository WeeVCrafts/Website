const { expect, test } = require('@playwright/test');
const sharp = require('sharp');

const productPath = '/products/layout-gallery';

test.use({ hasTouch: true, reducedMotion: 'reduce' });
test.describe.configure({ timeout: 120_000 });

async function expectPageReflow(page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true);
}

async function swipeLeft(session, x, y) {
  await session.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y }] });
  for (const distance of [25, 65, 105, 145]) {
    await session.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x: x - distance, y }] });
  }
  await session.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
}

async function expectThumbnailToFillFrame(frame, width) {
  const image = frame.locator('img');
  await image.scrollIntoViewIfNeeded();
  await expect.poll(() => image.evaluate(img => img.complete && img.naturalWidth > 0)).toBe(true);
  const { data, info } = await sharp(await frame.screenshot()).removeAlpha().raw().toBuffer({ resolveWithObject: true });
  const x = Math.floor(info.width / 2);
  for (const y of [5, info.height - 6]) {
    const offset = (y * info.width + x) * info.channels;
    expect(data[offset + 1] - data[offset], `photo color at row ${y} at ${width}px`).toBeGreaterThan(60);
  }
}

test('responsive storefront fills homepage and recommendation thumbnails and preserves the full detail photo', async ({ page }) => {
  const body = await sharp({ create: { width: 400, height: 400, channels: 3, background: '#176a42' } }).webp().toBuffer();
  await page.route('**/ceramic-mugs*.webp*', route => route.fulfill({ contentType: 'image/webp', body }));
  await page.goto('/?fixture_delivery=live');
  const card = page.locator('.home-page .product-card[data-product="layout-mug"]').first();
  const frame = card.locator('.product-media');
  const widths = [320, 390, 801, 1440];

  for (const width of widths) {
    await page.setViewportSize({ width, height: 900 });
    await expectThumbnailToFillFrame(frame, width);
    await expectPageReflow(page);
  }

  await card.getByRole('link', { name: 'Ceramic mug' }).press('Enter');
  await expect(page).toHaveURL(/\/products\/layout-mug$/);
  const gallery = page.locator('.gallery-main');
  const photo = gallery.locator('img[data-gallery-media]');
  await expect.poll(() => photo.evaluate(img => img.complete && img.naturalWidth > 0)).toBe(true);
  const bounds = await gallery.boundingBox();
  expect(Math.abs(bounds.width - bounds.height)).toBeLessThan(1);
  await expect(photo).toHaveCSS('object-fit', 'contain');

  await page.goto(productPath);
  const recommendations = page.locator('section').filter({ has: page.getByRole('heading', { name: 'More to explore', exact: true }) });
  const recommendation = recommendations.locator('.product-card[data-product="layout-mug"]');
  for (const width of widths) {
    await page.setViewportSize({ width, height: 900 });
    await expectThumbnailToFillFrame(recommendation.locator('.product-media'), width);
    await expectPageReflow(page);
  }
  await recommendation.getByRole('link', { name: 'Ceramic mug', exact: true }).press('Enter');
  await expect(page).toHaveURL(/\/products\/layout-mug$/);
});

test('responsive storefront New arrivals View all fills listing photo frames', async ({ page }) => {
  const body = await sharp({ create: { width: 400, height: 400, channels: 3, background: '#176a42' } }).webp().toBuffer();
  await page.route('**/ceramic-mugs*.webp*', route => route.fulfill({ contentType: 'image/webp', body }));
  await page.goto('/?fixture_delivery=live');

  const listingPath = '/products?sort=newest&availability=in-stock';
  await page.getByRole('link', { name: 'View all', exact: true }).and(page.locator(`a[href="${listingPath}"]`)).press('Enter');
  await expect(page).toHaveURL(/\/products\?sort=newest&availability=in-stock$/);
  await expect(page.getByLabel('Sort by')).toHaveValue('newest');
  await expect(page.getByRole('link', { name: 'Remove In stock' })).toBeVisible();
  const card = page.locator('#listing-results .product-card[data-product="layout-mug"]');

  for (const width of [320, 390, 768, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    await expectThumbnailToFillFrame(card.locator('.product-media'), width);
    await expectPageReflow(page);
  }
  await card.getByRole('link', { name: 'Ceramic mug', exact: true }).press('Enter');
  await expect(page).toHaveURL(/\/products\/layout-mug$/);
});

test('responsive storefront gallery fits square, portrait and landscape photos to the frame', async ({ page }) => {
  const photos = [
    { name: 'ceramic-mugs', width: 400, height: 400 },
    { name: 'terracotta-planter', width: 400, height: 600 },
    { name: 'terracotta-lamp', width: 600, height: 400 },
  ];
  for (const { name, width, height } of photos) {
    const body = await sharp({ create: { width, height, channels: 3, background: '#2b6f53' } }).webp().toBuffer();
    await page.route(`**/${name}*.webp*`, route => route.fulfill({ contentType: 'image/webp', body }));
  }

  await page.goto(productPath);
  const frame = page.locator('.gallery-main');
  const thumbs = page.locator('[data-gallery-select]');
  for (const width of [320, 390, 683, 720, 721, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    for (const [index, photo] of photos.entries()) {
      await thumbs.nth(index).press('Enter');
      const image = frame.locator('img[data-gallery-media]:visible');
      await expect.poll(() => image.evaluate(img => img.complete && img.naturalWidth > 0 && img.currentSrc)).toContain(photo.name);
      const bounds = await frame.boundingBox();
      const imageBounds = await image.boundingBox();
      expect(Math.abs(bounds.height - bounds.width * photo.height / photo.width)).toBeLessThan(1);
      for (const edge of ['x', 'y', 'width', 'height']) {
        expect(Math.abs(bounds[edge] - imageBounds[edge])).toBeLessThan(1);
      }
    }
    await expectPageReflow(page);
  }
});

test('responsive storefront gallery uses a bounded rail and keeps the single-photo state', async ({ page }) => {
  await page.goto(productPath, { waitUntil: 'domcontentloaded' });
  const rail = page.locator('.gallery > .thumbs');
  const buttons = rail.locator('[data-gallery-select]');
  await expect(buttons).toHaveCount(11);
  for (const width of [320, 390, 720, 721, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    await expect(rail).toHaveCSS('flex-direction', width <= 720 ? 'row' : 'column');
    const first = await buttons.first().boundingBox();
    const second = await buttons.nth(1).boundingBox();
    if (width <= 720) {
      expect(Math.abs(first.y - second.y)).toBeLessThan(1);
      expect(second.x).toBeGreaterThan(first.x);
      expect(first.width).toBeGreaterThanOrEqual(44);
      expect(first.height).toBeGreaterThanOrEqual(44);
      expect(await rail.evaluate(el => el.scrollWidth > el.clientWidth)).toBe(true);
    } else {
      expect(second.y).toBeGreaterThan(first.y);
      expect(Math.abs(first.x - second.x)).toBeLessThan(1);
    }
    await expectPageReflow(page);
  }
  await page.setViewportSize({ width: 320, height: 844 });
  await page.goto('/products/layout-mug', { waitUntil: 'domcontentloaded' });
  await expect(page.locator('[data-gallery-select]')).toHaveCount(1);
  await expect(page.locator('[data-gallery-controls]')).toBeHidden();
  await expect(page.locator('[data-gallery-zoom]')).toBeEnabled();
});

test('responsive storefront gallery reveals selected media and uses photo-only Zoom', async ({ page, browserName }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(productPath, { waitUntil: 'domcontentloaded' });
  const rail = page.locator('.gallery > .thumbs');
  const first = rail.getByRole('button', { name: 'Show image 1 of 11', exact: true });
  const scale = rail.getByRole('button', { name: /show scale and dimensions guide/i });
  const zoom = page.locator('[data-gallery-zoom]');
  const status = page.locator('[data-gallery-status]');
  const purchaseBar = page.locator('.mobile-buy-bar');
  await expect(purchaseBar.getByRole('button', { name: 'Add to cart' })).toBeInViewport();
  await expect(purchaseBar.getByRole('button', { name: 'Buy now' })).toBeInViewport();

  if (browserName === 'chromium') {
    const session = await page.context().newCDPSession(page);
    const frame = page.locator('.gallery-main');
    await frame.scrollIntoViewIfNeeded();
    const frameBox = await frame.boundingBox();
    await swipeLeft(session, frameBox.x + frameBox.width - 52, frameBox.y + frameBox.height / 2);
    await expect(page.locator('[data-gallery-count]')).toHaveText('2 / 11');
    await rail.scrollIntoViewIfNeeded();
    const railBox = await rail.boundingBox();
    await swipeLeft(session, railBox.x + railBox.width - 52, railBox.y + railBox.height / 2);
    await expect.poll(() => rail.evaluate(el => el.scrollLeft)).toBeGreaterThan(10);
    await session.detach();
  }

  await first.press('End');
  await expect(scale).toBeFocused();
  await expect(scale).toBeInViewport({ ratio: 1 });
  await expect(scale).toHaveAttribute('aria-pressed', 'true');
  await expect(status).toHaveText('Showing scale and dimensions guide 11 of 11');
  await expect(zoom).toBeHidden();
  await expect.poll(() => rail.evaluate(el => el.scrollLeft)).toBeGreaterThan(10);

  await scale.press('ArrowLeft');
  const video = rail.getByRole('button', { name: /show video 10 of 11/i });
  await expect(video).toBeFocused();
  await expect(page.locator('video[data-gallery-media]')).toBeVisible();
  await expect(zoom).toBeHidden();
  await page.locator('[data-gallery-next]').tap();
  await expect(scale).toHaveAttribute('aria-pressed', 'true');

  await scale.press('Home');
  await expect(first).toBeFocused();
  await expect(first).toBeInViewport({ ratio: 1 });
  await expect.poll(() => rail.evaluate(el => el.scrollLeft)).toBeLessThanOrEqual(1);
  await expect(zoom).toBeEnabled();
  await zoom.press('Enter');
  await expect(page.locator('.media-lightbox img')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(zoom).toBeFocused();
  await expectPageReflow(page);
});

test('responsive storefront hero keeps the photograph clear and leaves controls usable', async ({ page }) => {
  await page.goto('/', { waitUntil: 'domcontentloaded' });
  const hero = page.locator('[data-hero]');
  const slide = hero.locator('[data-hero-slide]').first();
  const copy = slide.locator('.hero-copy');
  await expect(hero).toHaveAttribute('data-playing', 'false');
  for (const width of [320, 390, 599, 600, 800, 801, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    await expect(copy).toHaveCSS('background-image', 'none');
    const overlays = await slide.evaluate(el => ['::before', '::after'].map(pseudo => getComputedStyle(el, pseudo).backgroundImage));
    expect(overlays).toEqual(['none', 'none']);
    if (width <= 599) {
      const photo = slide.locator('.hero-image img');
      await expect(photo).toHaveCSS('filter', 'none');
      await expect(photo).toHaveCSS('opacity', '1');
      const photoBox = await photo.boundingBox();
      const copyBox = await copy.boundingBox();
      expect(photoBox.height).toBeGreaterThan(150);
      expect(copyBox.y).toBeGreaterThanOrEqual(photoBox.y + photoBox.height - 1);
      await expect(copy.locator('h1')).toHaveCSS('color', 'rgb(18, 63, 50)');
      await expect(copy.locator('h1 em')).toHaveCSS('color', 'rgb(157, 64, 49)');
      const slideBox = await slide.boundingBox();
      const controlsBox = await hero.locator('[data-hero-controls]').boundingBox();
      expect(controlsBox.y).toBeGreaterThanOrEqual(slideBox.y + slideBox.height - 1);
      for (const link of await copy.getByRole('link').all()) await link.click({ trial: true });
    }
    await expectPageReflow(page);
  }

  await page.setViewportSize({ width: 390, height: 844 });
  const selectors = hero.locator('[data-hero-select]');
  await expect(selectors).toHaveCount(5);
  for (let index = 0; index < 5; index++) {
    await selectors.nth(index).tap();
    await expect(selectors.nth(index)).toHaveAttribute('aria-pressed', 'true');
    const activeSlide = hero.locator('[data-hero-slide]').nth(index);
    await expect(activeSlide).toBeVisible();
    const activePhoto = activeSlide.locator('.hero-image img');
    await expect.poll(() => activePhoto.evaluate(img => img.complete && img.naturalWidth > 0)).toBe(true);
    const activePhotoBox = await activePhoto.boundingBox();
    const activeCopyBox = await activeSlide.locator('.hero-copy').boundingBox();
    expect(activeCopyBox.y).toBeGreaterThanOrEqual(activePhotoBox.y + activePhotoBox.height - 1);
    await expect(activeSlide.locator('.hero-actions a').first()).toBeInViewport();
    for (const link of await activeSlide.locator('.hero-actions a').all()) await link.click({ trial: true });
    expect(await activeSlide.evaluate(el => el.getAnimations().length)).toBe(0);
  }
  await hero.getByRole('button', { name: 'Next collection' }).press('Enter');
  await expect(selectors.first()).toHaveAttribute('aria-pressed', 'true');
  await page.route('**/products', route => route.fulfill({ body: 'Fixture catalog' }));
  await hero.getByRole('link', { name: 'Shop collections' }).tap();
  await expect(page).toHaveURL(/\/products$/);
});
