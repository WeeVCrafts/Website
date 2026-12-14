const fs = require("fs");
const path = require("path");
const CleanCSS = require("clean-css");
const crypto = require("node:crypto");

const previewFiles = [
  "fonts.css",
  "customer-fonts.css",
  "brand.css",
  "auth-gallery.css",
  "customer-header.css",
  "ui-standards.css",
  "theme.css",
  "utility.css",
  "customer-polish.css",
  "experience.css",
  "storefront-reference.css",
  "homepage-reference.css",
  "admin.css",
  "superadmin.css",
  "fulfillment-guided.css",
  "storefront-editor.css",
  "seller-admin.css",
  "seller-reference.css",
  "support-portal.css",
];

const storefrontHomeFiles = [
  "theme.css",
  "customer-polish.css",
  "ui-standards.css",
  "experience.css",
  "storefront-reference.css",
  "brand.css",
  "auth-gallery.css",
  "customer-header.css",
  "homepage-reference.css",
];

function collectHomeReachableTokens(root) {
  const relPaths = [
    "web/components/components.templ",
    "web/components/helpers.go",
    "web/components/categories.go",
    "web/components/homepage.templ",
    "web/components/homepage.go",
    "web/components/presentation.go",
    "web/components/storefront.templ",
    "web/components/icons.templ",
    "web/pages/storefront.templ",
    "web/pages/home.templ",
    "web/pages/storefront_reference.templ",
    "web/pages/home_products.templ",
    "web/pages/experience.templ",
    "web/assets/js/experience.js",
    "web/assets/js/quick-view.js",
    "web/assets/js/ui-standards.js",
  ];
  let combined = relPaths
    .map((rel) => {
      const full = path.join(root, rel);
      return fs.existsSync(full) ? fs.readFileSync(full, "utf8") : "";
    })
    .join("\n");
  const pagesFile = path.join(root, "web/pages/pages.templ");
  if (fs.existsSync(pagesFile)) {
    const pagesText = fs.readFileSync(pagesFile, "utf8");
    const endIdx = pagesText.indexOf("templ Breadcrumb(");
    combined += "\n" + (endIdx > 0 ? pagesText.slice(0, endIdx) : pagesText);
  }
  const authFile = path.join(root, "web/pages/auth_gallery.templ");
  if (fs.existsSync(authFile)) {
    const authText = fs.readFileSync(authFile, "utf8");
    const startIdx = authText.indexOf("templ GuestLoginDialog(");
    if (startIdx >= 0) combined += "\n" + authText.slice(startIdx);
  }

  const tokens = new Set();
  for (const m of combined.matchAll(/\b(?:class|id)="([^"]+)"/g)) {
    for (const tok of m[1].split(/\s+/)) {
      if (tok) tokens.add(tok);
    }
  }
  for (const m of combined.matchAll(/"([a-zA-Z_-][a-zA-Z0-9 _-]*)"/g)) {
    if (!m[1].includes(" ") || /^[a-z0-9 _-]+$/.test(m[1])) {
      for (const tok of m[1].split(/[\s.,#:\[\]]+/)) {
        if (tok) tokens.add(tok);
      }
    }
  }
  for (const dynamicClass of [
    "storefront-body","homepage-reference","home-page","is-open","is-active","is-compact","is-busy","is-error",
    "ui-busy","quick-view-open","htmx-request","htmx-settling","htmx-indicator","has-overflow","is-ready",
    "is-pending","is-saved","menu-open","sf-hide-mobile","sf-hide-tablet","sf-hide-desktop","home-gifts-band",
    "home-arrivals","home-category-editorial","home-gift-grid","hero-note","storefront-nav","ui-skip-link",
    "cart-seller","cart-seller-head","cart-line","cart-line-copy","cart-line-actions","cart-variant",
    "quantity-control","text-button","badge","price","empty-state","form-message","error","ui-field-error",
    "ui-toast","ui-toast-message","quick-view-loading","quick-view-detail","quick-view-feedback",
    "hero-prev","hero-next","hero-arrow","search-suggestion","search-suggestions","notification-bell",
    "shopping-notification-bell","notification-action","profile-logout","ui-focus-ring"
  ]) {
    tokens.add(dynamicClass);
  }
  return tokens;
}

function splitTopLevelCommas(str) {
  const parts = [];
  let start = 0, p = 0, b = 0;
  for (let i = 0; i < str.length; i++) {
    const ch = str[i];
    if (ch === "(") p++;
    else if (ch === ")") p = Math.max(0, p - 1);
    else if (ch === "[") b++;
    else if (ch === "]") b = Math.max(0, b - 1);
    else if (ch === "," && p === 0 && b === 0) {
      parts.push(str.slice(start, i));
      start = i + 1;
    }
  }
  parts.push(str.slice(start));
  return parts;
}

function isReachableSelector(sel, tokens) {
  const stripped = sel.replace(/::?[a-zA-Z-]+(\([^)]*\))?/g, (match) => {
    if (match.startsWith(":is(") || match.startsWith(":where(")) {
      const inner = match.slice(match.indexOf("(") + 1, -1);
      return splitTopLevelCommas(inner).some((part) => isReachableSelector(part, tokens)) ? "" : ".__UNREACHABLE__";
    }
    return "";
  });
  for (const c of stripped.match(/\.[a-zA-Z_-][a-zA-Z0-9_-]*/g) || []) {
    if (!tokens.has(c.slice(1))) return false;
  }
  for (const id of stripped.match(/#[a-zA-Z_-][a-zA-Z0-9_-]*/g) || []) {
    if (!tokens.has(id.slice(1))) return false;
  }
  return true;
}

function filterMinifiedCSS(css, tokens) {
  let out = "";
  let i = 0;
  const n = css.length;
  while (i < n) {
    const brace = css.indexOf("{", i);
    const semi = css.indexOf(";", i);
    if (semi !== -1 && (brace === -1 || semi < brace)) {
      out += css.slice(i, semi + 1);
      i = semi + 1;
      continue;
    }
    if (brace === -1) break;
    const hdr = css.slice(i, brace);
    let depth = 1;
    let j = brace + 1;
    while (j < n && depth > 0) {
      if (css[j] === "{") depth++;
      else if (css[j] === "}") depth--;
      j++;
    }
    const inner = css.slice(brace + 1, j - 1);
    if (hdr.startsWith("@media") || hdr.startsWith("@supports")) {
      const filteredInner = filterMinifiedCSS(inner, tokens);
      if (filteredInner) out += hdr + "{" + filteredInner + "}";
    } else if (hdr.startsWith("@")) {
      out += hdr + "{" + inner + "}";
    } else {
      const kept = splitTopLevelCommas(hdr).filter((sel) => isReachableSelector(sel, tokens));
      if (kept.length > 0) out += kept.join(",") + "{" + inner + "}";
    }
    i = j;
  }
  return out;
}

const storefrontBundleFiles = [
  "theme.css",
  "utility.css",
  "customer-polish.css",
  "ui-standards.css",
  "experience.css",
  "storefront-reference.css",
  "brand.css",
  "auth-gallery.css",
  "customer-header.css",
];

function minifyPreviewCSS(root = path.resolve(__dirname, ".."), files = previewFiles) {
  for (const file of files) {
    const inputPath = path.join(root, "web", "assets", "css", file);
    const outputPath = path.join(root, "web", "assets", "css", file.replace(/\.css$/, ".min.css"));
    const source = fs.readFileSync(inputPath, "utf8").replace(/url\(["']?(\/assets\/fonts\/[^"')]+\.woff2)["']?\)/g, (_, url) => {
      const bytes=fs.readFileSync(path.join(root,"web","assets",url.slice('/assets/'.length)));
      const version=crypto.createHash('sha256').update(bytes).digest('hex').slice(0,16);
      return `url("${url}?v=${version}")`;
    });
    const result = new CleanCSS({ level: 2 }).minify(source);
    if (result.errors.length > 0) {
      throw new Error(`${file}: ${result.errors.join("; ")}`);
    }
    const minified = `${result.styles}\n`;
    if (!fs.existsSync(outputPath) || fs.readFileSync(outputPath, "utf8") !== minified) fs.writeFileSync(outputPath, minified);
  }

  // Generate consolidated storefront CSS bundle
  let bundleSource = "";
  for (const file of storefrontBundleFiles) {
    const inputPath = path.join(root, "web", "assets", "css", file);
    if (fs.existsSync(inputPath)) {
      bundleSource += fs.readFileSync(inputPath, "utf8") + "\n";
    }
  }
  const bundleResult = new CleanCSS({ level: 2 }).minify(bundleSource);
  if (bundleResult.errors.length > 0) {
    throw new Error(`storefront-bundle: ${bundleResult.errors.join("; ")}`);
  }
  const bundleOutputPath = path.join(root, "web", "assets", "css", "storefront-bundle.min.css");
  const bundleMinified = `${bundleResult.styles}\n`;
  if (!fs.existsSync(bundleOutputPath) || fs.readFileSync(bundleOutputPath, "utf8") !== bundleMinified) {
    fs.writeFileSync(bundleOutputPath, bundleMinified);
  }

  // Generate trimmed, zero-blocking homepage CSS bundle (includes homepage-reference).
  let homeSource = "";
  for (const file of storefrontHomeFiles) {
    const inputPath = path.join(root, "web", "assets", "css", file);
    if (fs.existsSync(inputPath)) {
      homeSource += fs.readFileSync(inputPath, "utf8") + "\n";
    }
  }
  if (homeSource !== "") {
    const homeFull = new CleanCSS({ level: 2 }).minify(homeSource);
    if (homeFull.errors.length > 0) {
      throw new Error(`storefront-home-bundle(full): ${homeFull.errors.join("; ")}`);
    }
    const tokens = collectHomeReachableTokens(root);
    const homeFiltered = filterMinifiedCSS(homeFull.styles, tokens);
    const homeResult = new CleanCSS({ level: 2 }).minify(homeFiltered);
    if (homeResult.errors.length > 0) {
      throw new Error(`storefront-home-bundle(pruned): ${homeResult.errors.join("; ")}`);
    }
    const homeOutputPath = path.join(root, "web", "assets", "css", "storefront-home-bundle.min.css");
    const homeMinified = `${homeResult.styles}\n`;
    if (!fs.existsSync(homeOutputPath) || fs.readFileSync(homeOutputPath, "utf8") !== homeMinified) {
      fs.writeFileSync(homeOutputPath, homeMinified);
    }
  }
}

if (require.main === module) minifyPreviewCSS();

module.exports = { minifyPreviewCSS };
