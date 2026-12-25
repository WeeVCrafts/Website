/* First-party frontend adapter for the Weevcrafts Go API. */
(function (global) {
  "use strict";
  const ROOT = "/api/v1";
  // Retry one interrupted read only. A failed write may already have committed.
  async function request(url, options = {}, consume = response => response) {
    const read = (options.method || "GET") === "GET";
    const deadline = AbortSignal.timeout(read ? 20000 : 45000);
    let signal = deadline;
    if (options.signal) {
      if (AbortSignal.any) signal = AbortSignal.any([options.signal, deadline]);
      else {
        const combined = new AbortController();
        for (const source of [options.signal, deadline]) {
          if (source.aborted) combined.abort(source.reason);
          else source.addEventListener("abort", () => combined.abort(source.reason), {once:true, signal:combined.signal});
        }
        signal = combined.signal;
      }
    }
    for (let attempt = 0; ; attempt++) {
      if (navigator.onLine === false) throw new TypeError("You’re offline. Reconnect and try again.");
      let delay = 400 + Math.random() * 250;
      try {
        const response = await fetch(url, {...options, signal});
        // A response can disconnect after headers arrive. Consume JSON within
        // the same retry budget, including the original deadline.
        if (!read || attempt || ![502, 503, 504].includes(response.status)) return await consume(response);
        const retryAfter = response.headers.get("Retry-After");
        if (retryAfter) {
          const seconds = Number(retryAfter);
          if (!Number.isFinite(seconds) || seconds > 3 || seconds < 0) return await consume(response);
          delay = Math.max(delay, seconds * 1000) + Math.random() * 250;
        }
        await response.body?.cancel();
      } catch (error) {
        if (options.signal?.aborted) throw error;
        if (deadline.aborted || !(error instanceof TypeError) || !read || attempt) {
          if (deadline.aborted || error instanceof TypeError) {
            throw new TypeError(read ? "Connection interrupted. Please try again." :
              "We couldn’t confirm the change. Check the current status before trying again.");
          }
          throw error;
        }
      }
      await new Promise(resolve => {
        if (signal.aborted) return resolve();
        const finish = () => {
          clearTimeout(timer);
          signal.removeEventListener("abort", finish);
          resolve();
        };
        const timer = setTimeout(finish, delay);
        signal.addEventListener("abort", finish, {once:true});
      });
      if (options.signal?.aborted) throw options.signal.reason || new DOMException("Cancelled", "AbortError");
      if (deadline.aborted) throw new TypeError("Connection interrupted. Please try again.");
    }
  }
  global.weevcraftsRequest = request;
  global.weevcraftsRead = (url, options, consume) => request(url, {...options, method:"GET"}, consume);
  let firebaseLoader = null;

  function loadFirebaseClient() {
    if (global.WeevCraftsFirebase) return Promise.resolve(global.WeevCraftsFirebase);
    if (firebaseLoader) return firebaseLoader;
    const src = document.body?.dataset?.firebaseSrc;
    if (!src) return Promise.resolve(null);
    firebaseLoader = new Promise((resolve) => {
      const s = document.createElement("script");
      s.src = src;
      s.onload = () => resolve(global.WeevCraftsFirebase || null);
      s.onerror = () => resolve(null);
      document.head.appendChild(s);
    });
    return firebaseLoader;
  }
  global.WeevCraftsLoadFirebase = loadFirebaseClient;

  function messageFrom(response, payload) {
    if (typeof payload === "string" && payload && !/[<>]/.test(payload)) return payload;
    const detail = payload && payload.error;
    return (payload && (payload.message || payload.msg || payload.error_description || (typeof detail === "string" ? detail : detail && detail.message))) ||
      (response && response.statusText) || "The request could not be completed.";
  }

  async function readJSON(response) {
    const text = await response.text();
    let body = {};
    if (text) {
      try { body = JSON.parse(text); } catch (_) {
        const error = new Error("The service could not complete this request. Please check the current status and try again.");
        error.status = response.status;
        throw error;
      }
    }
    if (!response.ok) {
      const error = new Error(messageFrom(response, body.error || body));
      error.status = response.status;
      error.code = (body.error || body).code;
      throw error;
    }
    return body;
  }

  function unwrap(payload) {
    return payload && Object.prototype.hasOwnProperty.call(payload, "data") ? payload.data : payload;
  }

  function customerOption(value) {
    return !value || /^default variant$/i.test(value.trim()) ? "Standard" : value;
  }

  function productPhotographURL(source) {
    const value=source||'/assets/images/product-unavailable.svg';
    if(!/^\/media\/products\/[1-9]\d*(?:\?|$)/.test(value))return value;
    const url=new URL(value,global.location.origin);
    url.searchParams.set('v','2');url.searchParams.set('w','640');
    return url.pathname+url.search;
  }
  function normalizeProduct(row) {
    if (!row) return null;
    const seller = Array.isArray(row.seller) ? row.seller[0] : row.seller;
    const variants = row.variants || row.product_variants || [];
    const variant = Array.isArray(variants) ? variants[0] : variants;
    const price = Number(variant && variant.price_cents != null ? variant.price_cents : row.price_cents || 0);
    return {
      id: row.id,
      variantId: (variant && (variant.id || variant.variant_id)) || row.variant_id,
      optionLabel: customerOption((variant && variant.option_label) || row.option_label),
      slug: row.slug || row.product_slug || "",
      name: row.name || row.product_name || "Handmade product",
      description: row.description || "",
      seller: (seller && (seller.display_name || seller.name)) || row.brand || "Independent maker",
      sellerSlug: (seller && seller.slug) || row.seller_slug || "",
      location: (seller && seller.location) || "",
      image: productPhotographURL(row.image_url || row.image),
      priceCents: price,
      compareAtCents: Number(row.compare_at_cents || 0),
      available: Number(variant && variant.inventory_quantity != null ? variant.inventory_quantity : row.available || 0),
      category: (row.category && row.category.name) || row.category_name || "",
      categorySlug: (row.category && row.category.slug) || row.category_slug || "",
      brand: (row.brand && row.brand.name) || row.brand_name || "",
      brandSlug: (row.brand && row.brand.slug) || row.brand_slug || "",
      rating: Number(row.rating || 0),
      reviews: Number(row.review_count || 0)
    };
  }

  function normalizeCartItem(row) {
    if (row.product_slug || row.product_name) {
      return {
        slug: row.product_slug,
        name: row.product_name,
        seller: row.brand || "Independent maker",
        image: productPhotographURL(row.image_url),
        quantity: Number(row.quantity || 0),
        priceCents: Number(row.unit_price_cents || 0),
        variantId: row.variant_id,
        optionLabel: customerOption(row.variant_name || row.option_label),
        available: Number(row.available || 0)
      };
    }
    const variant = Array.isArray(row.variant) ? row.variant[0] : row.variant;
    const product = variant && (Array.isArray(variant.product) ? variant.product[0] : variant.product);
    const normalized = normalizeProduct(Object.assign({}, product || {}, {
      variants: variant ? [variant] : []
    }));
    return Object.assign(normalized || {}, {
      quantity: Number(row.quantity || 0),
      variantId: variant && variant.id
    });
  }

  class CustomBackend {
    constructor() {
      let pageCSRF = "";
      try { pageCSRF = JSON.parse(document.body.getAttribute("hx-headers") || "{}")["X-CSRF-Token"] || ""; }
      catch (_) { pageCSRF = ""; }
      this.base = "";
      this.csrf = pageCSRF;
      this.readController = new AbortController();
      // Cancel startup reads before navigation tears down the old document.
      // Writes remain untouched; the server owns every mutation outcome.
      global.addEventListener('beforeunload',()=>this.readController.abort());
      global.addEventListener('pagehide',()=>this.readController.abort());
      global.addEventListener('pageshow',event=>{if(event.persisted)this.readController=new AbortController();});
      const resumeRead = () => { if (!document.hidden && this.readController.signal.aborted) this.readController=new AbortController(); };
      // A cancelled unsaved-changes navigation can leave this document active.
      global.addEventListener('pointerdown',resumeRead);
      global.addEventListener('keydown',resumeRead);
    }
    async call(path, options) {
      const opts = options || {};
      // Async startup can resume after pagehide. Do not start another read in a
      // discarded document (WebKit reports it as an access-control failure).
      if ((opts.method || 'GET') === 'GET' && this.readController.signal.aborted) {
        throw new DOMException('Page navigation cancelled the read.', 'AbortError');
      }
      const headers = Object.assign({ "Content-Type": "application/json" }, opts.headers || {});
      if (opts.authenticated) headers["X-CSRF-Token"] = this.csrf;
      return request(this.base + path, {
        method: opts.method || "GET", headers, credentials: "include",
        signal: opts.signal || ((opts.method || 'GET') === 'GET' ? this.readController.signal : undefined),
        body: opts.body === undefined ? undefined : JSON.stringify(opts.body)
      }, readJSON);
    }

    async signIn(input) {
      const fb = !input.nativeOnly ? (global.WeevCraftsFirebase || await loadFirebaseClient()) : null;
      if (fb && !input.nativeOnly) return fb.signIn(this, input, () => this.signIn(Object.assign({},input,{nativeOnly:true})));
      const { nativeOnly, authRoot, ...credentials } = input;
      const result = await this.call(ROOT + "/auth/login", { method: "POST", body: credentials });
      this.csrf = result.csrf_token || "";
      return result;
    }

    async otpSend(phone, purpose) {
      return this.call(ROOT + "/auth/otp/send", {
        method: "POST",
        authenticated: true,
        body: { phone: phone || "", purpose: purpose || "register" }
      });
    }

    async otpVerify(phone, purpose, code) {
      return this.call(ROOT + "/auth/otp/verify", {
        method: "POST",
        authenticated: true,
        body: { phone: phone || "", purpose: purpose || "register", code: code || "" }
      });
    }

    async signUp(input) {
      const accountRole = input.accountRole === "seller" ? "seller" : "customer";
      const fb = !input.nativeOnly && accountRole === "customer" && !input.otpVerificationToken ? (global.WeevCraftsFirebase || await loadFirebaseClient()) : null;
      if (fb && !input.nativeOnly && accountRole === "customer" && !input.otpVerificationToken) {
        return fb.signUp(this, input, () => this.signUp(Object.assign({}, input, { nativeOnly: true })));
      }
      const payload = {
        email: input.email,
        password: input.password,
        display_name: input.displayName || "",
        username: input.username || "",
        phone: input.phone || "",
        accepted_terms: input.acceptedTerms === true,
        next: input.next || ""
      };
      if (accountRole === "seller") payload.account_role = "seller";
      if (input.confirmPassword) payload.confirm_password = input.confirmPassword;
      if (input.whatsappSameAsPhone !== undefined) payload.whatsapp_same_as_phone = input.whatsappSameAsPhone === true;
      if (input.whatsappPhone) payload.whatsapp_phone = input.whatsappPhone;
      if (input.otpVerificationToken) payload.otp_verification_token = input.otpVerificationToken;
      if (accountRole === "seller") {
        payload.store_name = input.storeName || "";
        payload.seller_type = input.sellerType || "individual";
        payload.business_registered = input.businessRegistered === true;
        payload.gst_registered = input.gstRegistered === true;
        payload.legal_name = input.legalName || "";
        payload.gstin = input.gstin || "";
        payload.warehouse_line1 = input.warehouseLine1 || "";
        payload.warehouse_line2 = input.warehouseLine2 || "";
        payload.warehouse_city = input.warehouseCity || "";
        payload.warehouse_state = input.warehouseState || "";
        payload.warehouse_postal_code = input.warehousePostalCode || "";
        payload.pickup_same_as_warehouse = input.pickupSameAsWarehouse !== false;
        if (!payload.pickup_same_as_warehouse) {
          payload.pickup_label = input.pickupLabel || "";
          payload.pickup_contact_name = input.pickupContactName || "";
          payload.pickup_phone = input.pickupPhone || "";
          payload.pickup_line1 = input.pickupLine1 || "";
          payload.pickup_line2 = input.pickupLine2 || "";
          payload.pickup_city = input.pickupCity || "";
          payload.pickup_state = input.pickupState || "";
          payload.pickup_postal_code = input.pickupPostalCode || "";
        }
      }
      const result = await this.call(ROOT + "/auth/register", { method: "POST", body: payload });
      this.csrf = result.csrf_token || "";
      return result;
    }

    async recover(email) { const legacy=()=>this.call(ROOT + "/auth/password-reset/request", { method: "POST", body: { email: email } }); return global.WeevCraftsFirebase ? global.WeevCraftsFirebase.recover(email,legacy) : legacy(); }
    async updatePassword(password, token) { const legacy=()=>this.call(ROOT + "/auth/password-reset/confirm", { method: "POST", body: { token: token, password: password } }); return global.WeevCraftsFirebase ? global.WeevCraftsFirebase.action(password,legacy) : legacy(); }
    async verifyEmail(token) { const legacy=()=>this.call(ROOT + "/auth/email-verification/confirm", { method: "POST", body: { token: token } }); return global.WeevCraftsFirebase ? global.WeevCraftsFirebase.action(null,legacy) : legacy(); }

    async signOut() {
      await this.call(ROOT + "/auth/logout", { method: "POST", authenticated: true, body: {} });
      this.csrf = "";
    }

    async currentUser() {
      try { return Boolean(unwrap(await this.call(ROOT + "/auth/session"))); }
      catch (error) { if (error.status === 401) return null; throw error; }
    }

    async products(filters) {
      const input = filters || {};
      const endpoint = input.query ? "/search" : "/products";
      const query = new URLSearchParams();
      if (input.query) query.set("q", input.query);
      const categories = input.categories || [];
      if (input.category && input.category !== "offers" && categories.length <= 1) query.set("category", input.category);
      if (input.sort) query.set("sort", input.sort);
      if (input.limit) query.set("limit", String(input.limit));
      if (input.offset) query.set("offset", String(input.offset));
      const result = await this.call(ROOT + endpoint + (query.size ? "?" + query.toString() : ""));
      let products = (unwrap(result) || []).map(normalizeProduct);
      if (input.category === "offers") products = products.filter((product) => product.compareAtCents > product.priceCents);
      return products;
    }

    async product(slug) { return normalizeProduct(unwrap(await this.call(ROOT + "/products/" + encodeURIComponent(slug)))); }

    async cart(options) {
      const payload = unwrap(await this.call(ROOT + "/cart"));
      if(options?.countsOnly)return {id:payload?.id,items:(payload?.items||[]).map(normalizeCartItem)};
      const items = [];
      for (const item of (payload && payload.items) || []) {
        const product = await this.product(item.product_slug);
        items.push(Object.assign(product, {
          quantity: Number(item.quantity),
          variantId: item.variant_id,
          optionLabel: customerOption(item.variant_name || product.optionLabel),
          priceCents: Number(item.unit_price_cents),
          available: Number(item.available || 0)
        }));
      }
      return { id: payload && payload.id, items: items };
    }

    async changeCart(slug, delta, variantID) {
      await request(this.base + "/ui/cart/" + encodeURIComponent(slug), {
        method: "POST", credentials: "include",
        headers: { "Content-Type": "application/x-www-form-urlencoded", "X-CSRF-Token": this.csrf, "HX-Request": "true" },
        body: new URLSearchParams({ delta: String(delta), variant_id: String(variantID || "") }).toString()
      }).then(async function (response) { if (!response.ok) throw new Error(messageFrom(response, await response.json().catch(function () { return {}; }))); });
    }

    async removeCart(slug, variantID) {
      await request(this.base + "/ui/cart/" + encodeURIComponent(slug), {
        method: "POST", credentials: "include",
        headers: { "Content-Type": "application/x-www-form-urlencoded", "X-CSRF-Token": this.csrf, "HX-Request": "true" },
        body: new URLSearchParams({ remove: "true", variant_id: String(variantID || "") }).toString()
      }).then(async function (response) { if (!response.ok) throw new Error(messageFrom(response, await response.json().catch(function () { return {}; }))); });
    }

    async addCart(slug, quantity, selectedVariantId) {
      const variantId = Number(selectedVariantId) || Number((await this.product(slug))?.variantId);
      if (!variantId) throw new Error("This product is unavailable for your cart.");
      await this.call(ROOT + "/cart/add", {
        method: "POST", authenticated: true,
        body: { variant_id: variantId, quantity: Number(quantity || 1) }
      });
    }
    async moveCartToWishlist(slug, variantID) {
      const response = await request(this.base + "/ui/wishlist/" + encodeURIComponent(slug), {
        method: "POST", credentials: "include",
        headers: { "Content-Type": "application/x-www-form-urlencoded", "X-CSRF-Token": this.csrf, "HX-Request": "true" },
        body: new URLSearchParams({ source: "cart", variant_id: String(variantID || "") }).toString()
      });
      if (!response.ok) throw new Error("The item could not be moved to the wishlist.");
    }

    async wishlistSummary() {
      return unwrap(await this.call(ROOT + "/wishlist")) || [];
    }

    async wishlist() {
      const payload = await this.wishlistSummary();
      const result = [];
      for (let i = 0; i < payload.length; i += 4) {
        result.push(...await Promise.all(payload.slice(i, i + 4).map(item => this.product(item.slug))));
      }
      return result;
    }

    async addWishlist(slug, renderedID) {
      const id = Number(renderedID) || (await this.product(slug))?.id;
      if (!Number.isSafeInteger(id) || id <= 0) throw new Error("This product is unavailable. Refresh the page and try again.");
      await this.call(ROOT + "/wishlist/add", { method: "POST", authenticated: true, body: { product_id: id } });
    }

    async removeWishlist(slug, renderedID) {
      const id = Number(renderedID) || (await this.product(slug))?.id;
      if (!Number.isSafeInteger(id) || id <= 0) throw new Error("This product is unavailable. Refresh the page and try again.");
      await this.call(ROOT + "/wishlist/" + id, { method: "DELETE", authenticated: true });
    }

    async buyNow(slug, quantity, selectedVariantId, key) {
      const variantId = Number(selectedVariantId) || Number((await this.product(slug))?.variantId);
      if(!variantId)throw new Error('Choose an available product option.');
      return unwrap(await this.call(ROOT+'/checkout/intents',{method:'POST',authenticated:true,headers:{'Idempotency-Key':key},body:{variant_id:variantId,quantity:Number(quantity||1)}}));
    }
    async checkout(address, idempotencyKey, couponCode, expectedTotal, cartID, policyRevision, itemsKey, expectedShipping, delivery) {
		return this.checkoutAt("/checkout", address, idempotencyKey, couponCode, expectedTotal, cartID, policyRevision, itemsKey, expectedShipping, delivery);
	}
    async checkoutNoPayment(address, idempotencyKey, couponCode, expectedTotal, cartID, policyRevision, itemsKey, expectedShipping, delivery) {
		return this.checkoutAt("/checkout/no-payment", address, idempotencyKey, couponCode, expectedTotal, cartID, policyRevision, itemsKey, expectedShipping, delivery);
	}
    async checkoutAt(path, address, idempotencyKey, couponCode, expectedTotal, cartID, policyRevision, itemsKey, expectedShipping, delivery) {
      if (!cartID) cartID = unwrap(await this.call(ROOT + "/cart")).id;
	  return this.call(ROOT + path, {
        method: "POST", authenticated: true,
        headers: { "Idempotency-Key": idempotencyKey },
        body: { cart_id: cartID, idempotency_key: idempotencyKey, expected_cart_items_key: itemsKey, address: {
          recipient_name: address.recipient_name, phone: address.phone, line1: address.line1,
          line2: address.line2 || "", city: address.city, state: address.state || address.region || "",
          postal_code: address.postal_code, country_code: address.country_code || "IN"
        }, coupon_code: couponCode || "", use_store_credit: !!document.querySelector('[name="use_store_credit"]')?.checked, expected_credit_cents: global.weevcraftsCreditQuote || 0, expected_shipping_cents: expectedShipping, delivery_speed: delivery?.speed, expedited_makers: delivery?.makers, delivery_by: delivery?.by, expected_delivery_plan_key: delivery?.key, expected_total_cents: expectedTotal, expected_policy_revision: policyRevision, checkout_intent_id: document.querySelector("[data-checkout-intent]")?.dataset.checkoutIntent || undefined }
      });
    }

    async createPayment(orderNumber) {
      return this.call(ROOT + "/orders/" + encodeURIComponent(orderNumber) + "/payment", {
        method: "POST", authenticated: true, body: {}
      });
    }

    async verifyPayment(orderNumber, payment) {
      return this.call(ROOT + "/orders/" + encodeURIComponent(orderNumber) + "/payment/verify", {
        method: "POST", authenticated: true, body: {
          provider_order_id: payment.razorpay_order_id,
          provider_payment_id: payment.razorpay_payment_id,
          signature: payment.razorpay_signature
        }
      });
    }

    async localPayment(orderNumber, action) {
      if (!["capture", "fail", "pending"].includes(action)) throw new Error("Unknown local payment action.");
      const path = action === "capture" ? "/api/v1/payments/demo-capture/" + encodeURIComponent(orderNumber) : "/dev/payments/" + encodeURIComponent(orderNumber) + "/" + action;
      return request(path, {
        method: "POST", credentials: "include", headers: { "X-CSRF-Token": this.csrf }
      }, readJSON);
    }

    async orders() { return unwrap(await this.call(ROOT + "/orders")) || []; }
  }

  async function create() {
    return new CustomBackend();
  }

  global.WeevCraftsBackend = { create: create, normalizeProduct: normalizeProduct, normalizeCartItem: normalizeCartItem };
})(window);
