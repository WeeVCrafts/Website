(function (global) {
  "use strict";

  const ICON_PATHS = {
    visibility: "M480.0 623.0Q548 623 595.5 575.5Q643 528 643.0 460.0Q643 392 595.5 344.5Q548 297 480.0 297.0Q412 297 364.5 344.5Q317 392 317.0 460.0Q317 528 364.5 575.5Q412 623 480.0 623.0ZM480.0 568.0Q435 568 403.5 536.5Q372 505 372.0 460.0Q372 415 403.5 383.5Q435 352 480.0 352.0Q525 352 556.5 383.5Q588 415 588.0 460.0Q588 505 556.5 536.5Q525 568 480.0 568.0ZM62 460Q115 332 228.5 256.0Q342 180 480.0 180.0Q618 180 731.5 256.0Q845 332 898 460Q845 588 731.5 664.0Q618 740 480.0 740.0Q342 740 228.5 664.0Q115 588 62 460ZM480 460Q480 460 480.0 460.0Q480 460 480.0 460.0Q480 460 480.0 460.0Q480 460 480 460Q480 460 480.0 460.0Q480 460 480.0 460.0Q480 460 480.0 460.0Q480 460 480 460ZM832 460Q782 359 687.5 299.5Q593 240 480.0 240.0Q367 240 272.5 299.5Q178 359 128 460Q178 561 272.5 620.5Q367 680 480.0 680.0Q593 680 687.5 620.5Q782 561 832 460Z",
    visibility_off: "M631 519 586 474Q595 424 557.5 384.5Q520 345 466 354L421 309Q435 303 449.0 300.0Q463 297 480 297Q548 297 595.5 344.5Q643 392 643 460Q643 477 640.0 491.5Q637 506 631 519ZM758 643 714 602Q752 573 781.5 538.5Q811 504 832 460Q782 359 688.5 299.5Q595 240 480 240Q451 240 423.0 244.0Q395 248 368 256L321 209Q359 194 398.5 187.0Q438 180 480 180Q621 180 734.0 257.5Q847 335 898 460Q876 514 841.0 560.5Q806 607 758 643ZM790 875 629 714Q598 726 560.5 733.0Q523 740 480 740Q339 740 226.5 662.5Q114 585 62 460Q84 407 119.0 361.0Q154 315 196 282L85 170L127 127L833 833ZM238 324Q206 349 176.5 384.5Q147 420 128 460Q178 561 271.5 620.5Q365 680 480 680Q507 680 534.0 675.5Q561 671 580 666L530 614Q519 618 506.0 620.5Q493 623 480 623Q412 623 364.5 575.5Q317 528 317 460Q317 448 319.5 434.5Q322 421 326 410ZM541 429Q541 429 541.0 429.0Q541 429 541 429Q541 429 541.0 429.0Q541 429 541 429Q541 429 541.0 429.0Q541 429 541 429ZM409 495Q409 495 409.0 495.0Q409 495 409 495Q409 495 409.0 495.0Q409 495 409 495Q409 495 409.0 495.0Q409 495 409 495Z",
    favorite: "M480 813 436 773Q336 683 271.0 618.0Q206 553 168.0 502.5Q130 452 115.0 410.5Q100 369 100 326Q100 241 157.5 183.5Q215 126 300 126Q352 126 399.0 150.5Q446 175 480 221Q514 175 561.0 150.5Q608 126 660 126Q745 126 802.5 183.5Q860 241 860 326Q860 369 845.0 410.5Q830 452 792.0 502.5Q754 553 689.0 618.0Q624 683 524 773ZM480 732Q576 646 638.0 584.0Q700 522 736.0 476.5Q772 431 786.0 396.0Q800 361 800 326Q800 266 760.0 226.0Q720 186 660 186Q613 186 572.5 213.0Q532 240 509 288H451Q427 239 387.0 212.5Q347 186 300 186Q240 186 200.0 226.0Q160 266 160 326Q160 361 174.0 396.0Q188 431 224.0 476.5Q260 522 322.0 583.5Q384 645 480 732Z",
    favorite_border: "M480 813 436 773Q336 683 271.0 618.0Q206 553 168.0 502.5Q130 452 115.0 410.5Q100 369 100 326Q100 241 157.5 183.5Q215 126 300 126Q352 126 399.0 150.5Q446 175 480 221Q514 175 561.0 150.5Q608 126 660 126Q745 126 802.5 183.5Q860 241 860 326Q860 369 845.0 410.5Q830 452 792.0 502.5Q754 553 689.0 618.0Q624 683 524 773ZM480 732Q576 646 638.0 584.0Q700 522 736.0 476.5Q772 431 786.0 396.0Q800 361 800 326Q800 266 760.0 226.0Q720 186 660 186Q613 186 572.5 213.0Q532 240 509 288H451Q427 239 387.0 212.5Q347 186 300 186Q240 186 200.0 226.0Q160 266 160 326Q160 361 174.0 396.0Q188 431 224.0 476.5Q260 522 322.0 583.5Q384 645 480 732Z",
    person: "M480.0 468.0Q422 468 381.0 427.0Q340 386 340.0 328.0Q340 270 381.0 229.0Q422 188 480.0 188.0Q538 188 579.0 229.0Q620 270 620.0 328.0Q620 386 579.0 427.0Q538 468 480.0 468.0ZM180 772V683Q180 654 196.0 629.0Q212 604 239 590Q298 561 358.5 546.5Q419 532 480 532Q541 532 601.5 546.5Q662 561 721 590Q748 604 764.0 629.0Q780 654 780 683V772ZM240 712H720V683Q720 671 713.0 661.0Q706 651 694 644Q642 619 588.5 605.5Q535 592 480 592Q425 592 371.5 605.5Q318 619 266 644Q254 651 247.0 661.0Q240 671 240 683ZM480.0 408.0Q513 408 536.5 384.5Q560 361 560.0 328.0Q560 295 536.5 271.5Q513 248 480.0 248.0Q447 248 423.5 271.5Q400 295 400.0 328.0Q400 361 423.5 384.5Q447 408 480.0 408.0Z",
    shopping_bag: "M252 860Q222 860 201.0 839.0Q180 818 180 788V332Q180 302 201.0 281.0Q222 260 252 260H330V250Q330 188 374.0 144.0Q418 100 480 100Q542 100 586.0 144.0Q630 188 630 250V260H708Q738 260 759.0 281.0Q780 302 780 332V788Q780 818 759.0 839.0Q738 860 708 860ZM252 800H708Q712 800 716.0 796.0Q720 792 720 788V332Q720 328 716.0 324.0Q712 320 708 320H630V410Q630 423 621.5 431.5Q613 440 600.0 440.0Q587 440 578.5 431.5Q570 423 570 410V320H390V410Q390 423 381.5 431.5Q373 440 360.0 440.0Q347 440 338.5 431.5Q330 423 330 410V320H252Q248 320 244.0 324.0Q240 328 240 332V788Q240 792 244.0 796.0Q248 800 252 800ZM390 260H570V250Q570 212 544.0 186.0Q518 160 480.0 160.0Q442 160 416.0 186.0Q390 212 390 250Z",
    storefront: "M831 439V758Q831 788 810.0 809.0Q789 830 758 830H203Q173 830 152.0 809.0Q131 788 131 758V438Q106 418 94.0 386.5Q82 355 94 318L134 186Q142 161 161.5 145.5Q181 130 207 130H753Q780 130 799.0 145.0Q818 160 826 185L867 318Q879 355 867.0 386.5Q855 418 831 439ZM569 410Q601 410 617.5 390.0Q634 370 631 347L607 190H511V348Q511 373 528.0 391.5Q545 410 569 410ZM389 410Q416 410 433.5 391.5Q451 373 451 348V190H354L330 348Q327 370 343.5 390.0Q360 410 389 410ZM211 410Q233 410 249.0 394.5Q265 379 269 356L292 190H207Q201 190 197.0 193.0Q193 196 191 202L153 332Q145 357 160.0 383.5Q175 410 211 410ZM751 410Q783 410 800.5 384.5Q818 359 809 332L768 201Q766 195 762.5 192.5Q759 190 752 190H669L693 356Q696 379 712.0 394.5Q728 410 751 410ZM203 770H758Q764 770 767.5 766.5Q771 763 771 758V466Q764 469 759.5 469.5Q755 470 751 470Q724 470 703.5 460.0Q683 450 663 429Q647 448 624.0 459.0Q601 470 571 470Q546 470 523.5 459.5Q501 449 481 429Q462 449 438.5 459.5Q415 470 391 470Q364 470 340.5 460.0Q317 450 299 429Q273 454 252.0 462.0Q231 470 211 470Q206 470 201.0 469.5Q196 469 191 466V758Q191 763 194.5 766.5Q198 770 203 770Z"
  };

  function svgIconMarkup(name) {
    const path = ICON_PATHS[name];
    return path ? '<svg class="ui-icon-svg" viewBox="0 0 960 960" width="24" height="24" fill="currentColor" aria-hidden="true" focusable="false"><path d="' + path + '"/></svg>' : '';
  }

  function iconHTML(name) {
    return '<span class="material-symbols-outlined" data-icon="' + name + '" aria-hidden="true">' + svgIconMarkup(name) + '</span>';
  }

  function setIcon(el, name) {
    if (!el) return;
    el.dataset.icon = name;
    const svg = svgIconMarkup(name);
    if (svg) el.innerHTML = svg;
    else el.textContent = name;
  }

  const { create } = global.WeevCraftsBackend;
  const SHOPPING_CHECKOUT_KEY = "weevcrafts.checkout.idempotency.v1";
  const checkoutIntent=document.querySelector('[data-checkout-intent]')?.dataset.checkoutIntent||'';
  const CHECKOUT_KEY=SHOPPING_CHECKOUT_KEY+(checkoutIntent?':'+checkoutIntent:'');
  let backend = null;
  let backendError = null;
  let authenticated = Boolean(document.querySelector('form[action="/logout"], [data-checkout-signed-in]'));
  let razorpayLoader = null;
  let drawerRestoreFocus = null;
  let checkoutInFlight = false;

  function promptLogin(destination, trigger) {
    const dialog = document.getElementById("guest-login-dialog");
    const next = typeof destination === "string" && destination.startsWith("/") && !destination.startsWith("//") && !destination.includes("\\") ? destination : "/products";
    if (!dialog) { global.location.assign("/login?next=" + encodeURIComponent(next)); return; }
    if (!dialog.dataset.authBound) {
      dialog.dataset.authBound = "true";
      dialog.querySelectorAll('[data-auth-close]').forEach(button=>button.addEventListener('click',()=>dialog.close()));
      dialog.addEventListener('keydown',event=>{
        if(event.key!=='Tab')return;
        const controls=Array.from(dialog.querySelectorAll('a[href],button:not(:disabled),input:not(:disabled),[tabindex="0"]')).filter(element=>element.getClientRects().length && !element.closest('[hidden]'));
        const first=controls[0],last=controls[controls.length-1];
        if(event.shiftKey && document.activeElement===first){event.preventDefault();last?.focus();}
        else if(!event.shiftKey && document.activeElement===last){event.preventDefault();first?.focus();}
      });
      // Native Escape/backdrop dismissal never performs a protected action.
      dialog.addEventListener('click',event=>{if(event.target===dialog)dialog.close();});
      dialog.addEventListener('close',()=>{
        // Dismissed credentials and linking proof never linger in a hidden modal.
        dialog.querySelectorAll('form').forEach(form=>form.reset());
        dialog.querySelectorAll('[data-password-toggle]').forEach(button=>{
          const input=document.getElementById(button.getAttribute('aria-controls'));
          if(input)input.type='password';
          button.setAttribute('aria-pressed','false');button.setAttribute('aria-label','Show '+(button.dataset.passwordLabel||'password'));
          setIcon(button.querySelector('.material-symbols-outlined'), 'visibility');
        });
        dialog.querySelectorAll('[data-backend-form-message],[data-firebase-status],[data-firebase-link]').forEach(element=>{element.hidden=true;});
        dialog.querySelectorAll('[data-ui-error]').forEach(field=>{
          const id=field.dataset.uiError;document.getElementById(id)?.remove();
          const descriptions=(field.getAttribute('aria-describedby')||'').split(' ').filter(value=>value && value!==id);
          if(descriptions.length)field.setAttribute('aria-describedby',descriptions.join(' '));else field.removeAttribute('aria-describedby');
          field.removeAttribute('aria-invalid');delete field.dataset.uiError;
        });
        global.WeevCraftsFirebase?.cancelLink(dialog);
        const origin=dialog._restoreFocus;
        if(origin?.isConnected && origin.getClientRects().length && !origin.closest('[inert]'))origin.focus({preventScroll:true});
        else document.querySelector('.menu-toggle')?.focus({preventScroll:true});
      });
    }
    dialog._restoreFocus=trigger || document.activeElement;
    dialog.querySelector('[name="next"]').value=next;
    dialog.querySelector('[data-firebase-google-panel]').dataset.authNext=next;
    dialog.querySelectorAll('[data-auth-route]').forEach(link=>{link.href=link.dataset.authRoute+'?next='+encodeURIComponent(next);});
    const menu = document.getElementById("mobile-menu");
    if (menu?.open) menu.close();
    if (!dialog.open) dialog.showModal();
    if (global.WeevCraftsFirebase) {
      global.WeevCraftsFirebase.enhanceGoogle(dialog);
    } else if (typeof global.WeevCraftsLoadFirebase === "function") {
      global.WeevCraftsLoadFirebase().then(() => global.WeevCraftsFirebase?.enhanceGoogle(dialog)).catch(() => {});
    }
    dialog.querySelector('[aria-label="Close sign-in prompt"]').focus();
  }

  const esc = (value) => String(value == null ? "" : value).replace(/[&<>"']/g, (char) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", "\"": "&quot;", "'": "&#39;"
  })[char]);
  const money = (cents) => "INR " + (Number(cents || 0) / 100).toLocaleString("en-IN", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  let checkoutQuoteCurrency = "INR";
  const checkoutMoney = (cents, currency = checkoutQuoteCurrency) => {
    const value = Number(cents || 0) / 100;
    const usd = currency === "USD";
    return (usd ? "$" : "₹") + value.toLocaleString(usd ? "en-US" : "en-IN", {
      useGrouping: false,
      minimumFractionDigits: Number(cents) % 100 === 0 ? 0 : 2,
      maximumFractionDigits: 2
    });
  };
  const unwrap = (value) => value && Object.prototype.hasOwnProperty.call(value, "data") ? value.data : value;

  function notice(message, error) {
    let target = document.querySelector("[data-backend-message]");
    if (!target || target.getClientRects().length === 0) target = document.getElementById("ui-toast");
    if (!target) {
      target = document.createElement("div");
      target.id = "ui-toast";
      target.setAttribute("role", "status");
      target.setAttribute("aria-live", "polite");
      document.body.appendChild(target);
    }
    target.textContent = message;
    target.classList.toggle("is-error", Boolean(error));
  }

  function ensureBackend() {
    if (backend) return backend;
    if (backendError) throw backendError;
    throw new Error("The storefront backend has not been configured.");
  }

  function markReady(element) {
    if (element) element.dataset.backendReady = "true";
  }

  function orderDate(value) {
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? "Date unavailable" : date.toLocaleDateString("en-IN", { year: "numeric", month: "short", day: "numeric" });
  }

  function updateCustomerSidebar(user) {
    const profile = document.querySelector(".account-sidebar .profile-mini");
    if (!profile) return;
    const email = user && typeof user === "object" ? user.email || "" : "";
    const name = user && typeof user === "object" ? user.user_metadata?.display_name || user.display_name || user.name || (email ? email.split("@")[0] : "Signed-in customer") : "Signed-in customer";
    const initials = String(name).trim().split(/\s+/).slice(0, 2).map((part) => part.charAt(0).toUpperCase()).join("") || "WC";
    const avatar = profile.querySelector(".avatar");
    const label = profile.querySelector("b");
    const emailLabel = profile.querySelector("small");
    if (avatar) avatar.textContent = initials;
    if (label) label.textContent = name;
    if (emailLabel) emailLabel.textContent = email;
  }

  function orderMarkup(order, compact) {
    const items = order.items || [];
    const status = String(order.status || "pending_payment").replaceAll("_", " ");
    const orderNumber = order.order_number || order.orderNumber || "Order";
    const paymentStatus = order.payment_status || order.paymentStatus || (String(order.status || "").toLowerCase() === "paid" ? "captured" : "pending");
    const first = items[0];
    return "<article class=\"order-card compact-order\"><header><div><p class=\"eyebrow\">" + esc(status) + "</p><h2><a href=\"/orders/" + encodeURIComponent(orderNumber) + "\">" + esc(orderNumber) + "</a></h2><small>Placed on " + esc(orderDate(order.created_at || order.createdAt)) + " | Payment " + esc(paymentStatus) + "</small></div><div><strong>" + money(order.total_cents || order.totalCents) + "</strong><span class=\"status\">" + esc(status) + "</span></div></header><div class=\"compact-order-item\">" + (first ? "<img src=\"" + esc(first.image || first.image_url || "/assets/images/product-unavailable.svg") + "\" alt=\"" + esc(first.name || first.product_name || "Handmade product") + "\" width=\"160\" height=\"173\"/><span>" + esc(first.name || first.product_name || "Handmade product") + "<small>" + items.length + " item" + (items.length === 1 ? "" : "s") + "</small></span>" : "<span>Order items</span>") + "</div></article>";
  }

  async function hydrateOrders() {
    const host = document.querySelector("[data-backend-orders]");
    if (!host) return;
    if (host.hasAttribute("data-server-orders")) { markReady(host); return; }
    const tabs = document.querySelector(".account-intro nav.tabs");
    if (tabs) tabs.style.visibility = "hidden";
    try {
      const user = await requireUser();
      if (user && typeof user === "object") updateCustomerSidebar(user);
      let orders = await ensureBackend().orders();
      const allOrders = orders;
      document.querySelectorAll(".account-intro nav.tabs a").forEach((anchor) => {
        const tabStatus = new URL(anchor.href).searchParams.get("status") || "";
        const count = !tabStatus ? allOrders.length : tabStatus === "active" ? allOrders.filter((order) => !["delivered", "cancelled", "refunded"].includes(order.status)).length : tabStatus === "delivered" ? allOrders.filter((order) => order.status === "delivered").length : allOrders.filter((order) => ["cancelled", "refunded"].includes(order.status)).length;
        anchor.textContent = anchor.textContent.replace(/\s*\(\d+\)$/, "") + " (" + count + ")";
      });
      const status = new URLSearchParams(global.location.search).get("status") || "";
      if (status === "active") orders = orders.filter((order) => !["delivered", "cancelled", "refunded"].includes(order.status));
      else if (status === "delivered") orders = orders.filter((order) => order.status === "delivered");
      else if (status === "cancelled") orders = orders.filter((order) => ["cancelled", "refunded"].includes(order.status));
      host.innerHTML = orders.length ? orders.map((order) => orderMarkup(order, true)).join("") : "<div class=\"empty-state\"><h2>No orders in this view</h2><p>Your orders will appear here after checkout.</p><a class=\"primary-button\" href=\"/products\">Browse products</a></div>";
    } catch (error) {
      document.querySelectorAll(".account-intro nav.tabs a").forEach((anchor) => { anchor.textContent = anchor.textContent.replace(/\s*\(\d+\)$/, ""); });
      host.innerHTML = "<div class=\"empty-state\" role=\"alert\"><h2>Orders unavailable</h2><p>" + esc(error.message) + "</p><a class=\"primary-button\" href=\"/login\">Sign in</a></div>";
    } finally {
      if (tabs) tabs.style.visibility = "";
      markReady(host);
    }
  }


  function normalizeCart(payload) {
    const data = unwrap(payload) || {};
    const items = (data.items || []).map((item) => {
      if (item.slug && item.name) return item;
      return global.WeevCraftsBackend.normalizeCartItem(item);
    }).filter((item) => item && item.slug);
    return { id: data.id, items: items };
  }

  function cartItemCount(items) {
    return items.reduce((sum, item) => sum + Number(item.quantity || 0), 0);
  }

  function updateBadges(cart, wishlist) {
    const cartCount = document.querySelector("#cart-count em");
    if (cart) {
      const count = cartItemCount(cart.items);
      if (cartCount) { cartCount.textContent = String(count); cartCount.hidden = Number(count) <= 0; cartCount.closest('a').setAttribute('aria-label','Cart, '+count+' items'); }
      markReady(document.getElementById("cart-count"));
    }
    if (wishlist) updateWishlistCount(wishlist.length);
  }

  function updateWishlistCount(count) {
    const link = document.getElementById('wishlist-count');
    const counter = link?.querySelector('em');
    if (counter) {
      counter.textContent = String(count);
      counter.hidden = Number(count) <= 0;
    }
    if (link) {
      link.setAttribute('aria-label', 'Wishlist, ' + count + ' items');
      link.classList.toggle('is-active', count > 0);
      const icon = link.querySelector('.material-symbols-outlined');
      if (icon) setIcon(icon, count > 0 ? 'favorite' : 'favorite_border');
      markReady(link);
    }
    document.querySelectorAll('[data-backend-wishlist-count]').forEach(label => {
      label.textContent = (count === 1 ? '1 item' : count + ' items') + ' in your wishlist';
      markReady(label);
    });
  }

  function openCartDrawer(trigger) {
    const drawer = document.querySelector("[data-backend-cart-drawer]");
    if (!drawer) return;
    drawerRestoreFocus = trigger || document.activeElement;
    if (!drawer.open && typeof drawer.showModal === "function") drawer.showModal();
    else if (!drawer.open) drawer.setAttribute("open", "");
    requestAnimationFrame(function () {
      drawer.querySelector("[data-cart-drawer-close]")?.focus({ preventScroll: true });
    });
  }

  function closeCartDrawer() {
    const drawer = document.querySelector("[data-backend-cart-drawer]");
    if (!drawer) return;
    if (drawer.open && typeof drawer.close === "function") drawer.close();
    else drawer.removeAttribute("open");
    if (drawerRestoreFocus && typeof drawerRestoreFocus.focus === "function") drawerRestoreFocus.focus({ preventScroll: true });
    drawerRestoreFocus = null;
  }

  let cartRefresh = 0;
  // A cached older adapter may still be active during an asset update.
  function readStorefront(url, options, consume) {
    if (global.weevcraftsRead) return global.weevcraftsRead(url, options, consume);
    return fetch(url, {...options, signal: options.signal || AbortSignal.timeout(20000)}).then(consume);
  }
  async function readQuote(response) {
    try { return {response, body: await response.json()}; }
    catch (error) {
      if (error instanceof SyntaxError) return {response, body:null};
      throw error;
    }
  }
  async function readMarkup(response) {
    return {response, html: await response.text()};
  }

  async function hydrateCart() {
    const request = ++cartRefresh;
    const {response, html} = await readStorefront('/cart', { credentials: 'same-origin', cache: 'no-store' }, readMarkup);
    if (response.redirected && new URL(response.url).pathname === '/login') {
      throw Object.assign(new Error('Sign in again to see your cart.'), { status: 401 });
    }
    if (!response.ok) throw new Error('Could not load the latest cart. Open your cart to review it.');
    const latest = new DOMParser().parseFromString(html, 'text/html');
    const nextCart = latest.querySelector('[data-backend-cart]');
    const count = latest.querySelector('#cart-count em')?.textContent;
    if (request !== cartRefresh) return;
    if (!nextCart) throw new Error('Could not load the latest cart. Open your cart to review it.');
    const label = document.querySelector('[data-backend-cart-count]');
    const nextLabel = latest.querySelector('[data-backend-cart-count]');
    if (label && nextLabel) label.textContent = nextLabel.textContent;
    const badge = document.querySelector('#cart-count em');
    if (badge && count != null) {
      badge.textContent = count;
      badge.hidden = Number(String(count).trim()) <= 0;
      badge.closest('a')?.setAttribute('aria-label', 'Cart, ' + count + ' items');
    }
    const cart = document.querySelector('[data-backend-cart]');
    if (cart) {
      cart.className = nextCart.className;
      cart.replaceChildren(...nextCart.childNodes);
      global.htmx?.process(cart);
      global.WVUI?.enhance(cart);
      markReady(cart);
    }
  }

  let countsRequest = 0, wishlistRevision = 0;
  const wishlistState = new Map();
  const wishlistPending = new Set();
  let wishlistSnapshot = null;
  const transientRead = error => error.name !== 'AbortError' &&
    (error instanceof TypeError || error.status === 408 || error.status === 429 || error.status >= 500);

  async function refreshCounts() {
    if (!backend || !authenticated || document.hidden) return;
    const request = ++countsRequest, revision = wishlistRevision;
    // A count failure must never disable mutations or invalidate usable SSR data.
    const read = async (load, apply) => {
      for (let attempt = 0; attempt < 2; attempt++) {
        try {
          const value = await load();
          if (request === countsRequest) apply(value);
          return;
        } catch (error) {
          if (attempt || !transientRead(error) || request !== countsRequest) return;
          await new Promise(resolve => global.setTimeout(resolve, 1000));
          if (request !== countsRequest || document.hidden || backend.readController.signal.aborted) return;
        }
      }
    };
    await Promise.all([
      read(() => backend.cart({countsOnly:true}), cart => updateBadges(normalizeCart(cart), null)),
      document.body.dataset.wishlistEnabled === 'false' ? Promise.resolve() :
        read(() => backend.wishlistSummary(), items => {
          if (revision !== wishlistRevision || wishlistPending.size) return;
          wishlistSnapshot = new Set(items.map(item => item.slug));
          wishlistState.forEach((_, slug) => wishlistState.set(slug, wishlistSnapshot.has(slug)));
          updateWishlistCount(items.length);
          reconcileWishlistHearts();
        })
    ]);
  }

  async function requireUser() {
    const user = await ensureBackend().currentUser();
    if (!user) {
      authenticated = false;
      const error = new Error("Sign in to save a cart, wishlist, or order.");
      error.status = 401;
      throw error;
    }
    return user;
  }

  function syncWishlistHearts(slug, saved) {
    wishlistState.set(slug, saved);
    document.querySelectorAll(".heart, .gallery-heart").forEach(function (button) {
      const path = button.getAttribute("hx-post") || "";
      const buttonSlug = button.dataset.productSlug || (path.startsWith("/ui/wishlist/") ? decodeURIComponent(path.slice(13)) : "");
      if (buttonSlug !== slug) return;
      button.dataset.productSlug = slug;
      button.dataset.backendAction = saved ? "wishlist-remove" : "wishlist-add";
      button.classList.toggle("is-active", saved);
      button.classList.remove('is-saved');
      button.setAttribute("aria-pressed", String(saved));
      const name = button.dataset.productName || button.closest("article")?.querySelector("h3")?.textContent || document.querySelector('.detail-copy h1')?.textContent || "product";
      button.setAttribute("aria-label", (saved ? "Remove " : "Save ") + name + (saved ? " from wishlist" : " to wishlist"));
      let values = {};
      try { values = JSON.parse(button.getAttribute('hx-vals') || '{}'); } catch (_) { /* Keep the button usable. */ }
      if (saved) values.source = 'wishlist'; else delete values.source;
      button.setAttribute('hx-vals', JSON.stringify(values));
      const icon = button.querySelector(".material-symbols-outlined");
      if (icon) setIcon(icon, saved ? "favorite" : "favorite_border");
    });
  }

  function wishlistSlug(button) {
    const path = button.getAttribute('hx-post') || '';
    return button.dataset.productSlug || (path.startsWith('/ui/wishlist/') ? decodeURIComponent(path.slice(13)) : '');
  }

  function wishlistBusy(slug, active) {
    document.querySelectorAll('.heart, .gallery-heart, .saved-card .text-button').forEach(button => {
      if (wishlistSlug(button) !== slug) return;
      if (active && !button.disabled) {
        button.dataset.wishlistPending = 'true';
        button.disabled = true;
        global.WVUI?.busy(button, true);
        button.setAttribute('aria-busy', 'true');
      } else if (!active && button.dataset.wishlistPending) {
        delete button.dataset.wishlistPending;
        button.disabled = false;
        global.WVUI?.busy(button, false);
        button.removeAttribute('aria-busy');
      }
    });
  }

  function reconcileWishlistHearts() {
    const slugs = new Set();
    document.querySelectorAll('.heart, .gallery-heart').forEach(button => {
      const slug = wishlistSlug(button);
      if (!slug) return;
      if (!wishlistState.has(slug)) wishlistState.set(slug, wishlistSnapshot ? wishlistSnapshot.has(slug) : button.getAttribute('aria-pressed') === 'true');
      slugs.add(slug);
    });
    slugs.forEach(slug => {
      syncWishlistHearts(slug, wishlistState.get(slug));
      if (wishlistPending.has(slug)) wishlistBusy(slug, true);
    });
  }

  function commitWishlist(slug, saved) {
    const previous = wishlistState.get(slug);
    ++wishlistRevision;
    syncWishlistHearts(slug, saved);
    if (wishlistSnapshot) { if (saved) wishlistSnapshot.add(slug); else wishlistSnapshot.delete(slug); }
    const counter = document.querySelector('#wishlist-count em');
    const count = counter ? Number(counter.textContent) : NaN;
    if (Number.isFinite(count) && typeof previous === 'boolean' && previous !== saved) updateWishlistCount(Math.max(0, count + (saved ? 1 : -1)));
  }

  function removeSavedCard(slug, trigger) {
    const root = document.getElementById('wishlist-grid');
    if (!root) return;
    const cards = Array.from(root.querySelectorAll('.saved-card'));
    const card = cards.find(item => item.dataset.product === slug);
    if (!card) return;
    const focused = card.contains(document.activeElement) || card.contains(trigger);
    const index = cards.indexOf(card);
    card.remove();
    const remaining = Array.from(root.querySelectorAll('.saved-card'));
    if (!remaining.length) root.innerHTML = '<div class="empty-state"><h2>Your wishlist is empty</h2><p>Save pieces you love and they will appear here.</p><a class="primary-button" href="/products">Discover handmade finds</a></div>';
    if (focused) (remaining[Math.min(index, remaining.length - 1)]?.querySelector('button') || root.querySelector('.empty-state a'))?.focus();
  }

  const cartPending = new Set();
  async function runAction(action, slug, delta, selectedVariantId, triggerElement) {
    const api = ensureBackend();
    if (action === "cart-add") {
      const quantity = Number(delta || document.getElementById("detail-quantity")?.value || 1);
      await api.addCart(slug, quantity, selectedVariantId);
      try { global.sessionStorage.setItem('weevcrafts.cart.added', '1'); } catch (_) { /* Cart update already succeeded. */ }
      global.sessionStorage.removeItem(SHOPPING_CHECKOUT_KEY);
      global.WVQuickView?.close();
      global.location.assign('/cart');
      return;
    }
    if (action === "cart-buy") {
      // Keep this request key on the trigger for uncertain-response retries.
      const purchaseSelection=JSON.stringify([slug,selectedVariantId,Number(delta || document.getElementById('detail-quantity')?.value || 1)]);
      if(triggerElement.dataset.purchaseSelection!==purchaseSelection){triggerElement.dataset.purchaseKey=global.crypto.randomUUID();triggerElement.dataset.purchaseSelection=purchaseSelection;}
      triggerElement.dataset.purchaseKey ||= global.crypto.randomUUID();
      const intent=await api.buyNow(slug,Number(delta || document.getElementById('detail-quantity')?.value || 1),selectedVariantId,triggerElement.dataset.purchaseKey);
      global.WVQuickView?.close();
      delete triggerElement.dataset.purchaseKey;delete triggerElement.dataset.purchaseSelection;
      global.location.assign(intent.checkout_url);
      return;
    }
    if (action === "cart-change") {
      await requireUser();
      await api.changeCart(slug, Number(delta), selectedVariantId);
      global.sessionStorage.removeItem(SHOPPING_CHECKOUT_KEY);
      await hydrateCart();
      return;
    }
    if (action === "cart-remove") {
      await requireUser();
      await api.removeCart(slug, selectedVariantId);
      global.sessionStorage.removeItem(SHOPPING_CHECKOUT_KEY);
      await hydrateCart();
      return;
    }
    if (action === "wishlist-add" || action === "wishlist-remove") {
      const saved = action === "wishlist-add";
      const id = triggerElement.dataset.productId;
      if (saved) await api.addWishlist(slug, id);
      else {
        await api.removeWishlist(slug, id);
        removeSavedCard(slug, triggerElement);
      }
      notice(saved ? "Saved to your wishlist." : "Removed from your wishlist.", false);
      return;
    }
    if (action === "wishlist-move") {
      await requireUser();
      await api.moveCartToWishlist(slug, selectedVariantId);
      commitWishlist(slug, true);
      void refreshCounts();
      global.sessionStorage.removeItem(SHOPPING_CHECKOUT_KEY);
      await hydrateCart();
      notice("Moved to your wishlist.", false);
      return;
    }
    if (action === "wishlist-to-cart") {
      await requireUser();
      await api.addCart(slug, 1);
      await api.removeWishlist(slug);
      commitWishlist(slug, false);
      global.sessionStorage.removeItem(SHOPPING_CHECKOUT_KEY);
      global.location.assign('/cart');
    }
  }

  function formData(form) {
    return Object.fromEntries(new FormData(form).entries());
  }

  function showFormMessage(form, text, error) {
    let target = form.querySelector("[data-backend-form-message]");
    if (!target) {
      target = document.createElement("p");
      target.dataset.backendFormMessage = "true";
      target.setAttribute("role", "status"); target.tabIndex=-1;
      form.appendChild(target);
    }
    target.textContent = text;
    target.hidden = false;
    target.setAttribute('role',error?'alert':'status');
    target.classList.toggle("is-error", Boolean(error));
    if(error){target.focus({preventScroll:true});target.scrollIntoView({block:'nearest'});}
  }

  async function submitAuth(form) {
    if (form.dataset.submitting === "true") return;
    if (form.dataset.backendAuth === "register") form.elements.username.value = form.elements.username.value.trim();
    if (global.WVUI && !global.WVUI.validate(form)) return;
    form.dataset.submitting = "true";
    const authButton = form.querySelector('button[type="submit"]');
    if (authButton) {authButton.disabled = true; global.WVUI?.busy(authButton,true);}
    const action = form.dataset.backendAuth;
    const values = formData(form);
    const message=form.querySelector('[data-backend-form-message]');
    if(message){message.hidden=true;message.textContent='';}
    try {
      const api = backend || await create();
      if(!backend){backend=api;global.weevcraftsBackend=api;backendError=null;}
      if (action === "login") {
        const result = await api.signIn({ email: values.email, password: values.password, remember: values.remember === "on", next: values.next || "", authRoot: form.closest('[data-auth-surface]') });
        global.location.assign(result.redirect_to || "/");
      } else if (action === "register") {
        const isSeller = form.querySelector('[name="account_role"]:checked')?.value === "seller";
        if ((isSeller || values.confirm_password) && values.confirm_password !== values.password) {
          throw new Error("Password and confirm password must match.");
        }
        if (isSeller && !values.otp_verification_token) {
          throw new Error("Verify your mobile phone number with OTP before creating your seller account.");
        }
        const result = await api.signUp({
          accountRole: isSeller ? "seller" : "customer",
          email: values.email,
          password: values.password,
          confirmPassword: values.confirm_password || "",
          displayName: values.display_name,
          username: values.username.trim(),
          authRoot: form.closest("[data-auth-surface]"),
          phone: values.phone,
          whatsappSameAsPhone: form.elements.whatsapp_same_as_phone ? form.elements.whatsapp_same_as_phone.checked : true,
          whatsappPhone: values.whatsapp_phone || "",
          otpVerificationToken: values.otp_verification_token || "",
          storeName: values.store_name || "",
          sellerType: values.seller_type || "individual",
          businessRegistered: Boolean(form.elements.business_registered?.checked),
          gstRegistered: Boolean(form.elements.gst_registered?.checked),
          legalName: values.legal_name || "",
          gstin: values.gstin || "",
          warehouseLine1: values.warehouse_line1 || "",
          warehouseLine2: values.warehouse_line2 || "",
          warehouseCity: values.warehouse_city || "",
          warehouseState: values.warehouse_state || "",
          warehousePostalCode: values.warehouse_postal_code || "",
          pickupSameAsWarehouse: form.elements.pickup_same_as_warehouse ? form.elements.pickup_same_as_warehouse.checked : true,
          pickupLabel: values.pickup_label || "",
          pickupContactName: values.pickup_contact_name || "",
          pickupPhone: values.pickup_phone || "",
          pickupLine1: values.pickup_line1 || "",
          pickupLine2: values.pickup_line2 || "",
          pickupCity: values.pickup_city || "",
          pickupState: values.pickup_state || "",
          pickupPostalCode: values.pickup_postal_code || "",
          acceptedTerms: values.consent === "on",
          next: values.next || ""
        });
        const data = unwrap(result) || result;
        if (data && (data.access_token || result.csrf_token)) global.location.assign(result.redirect_to || "/");
        else showFormMessage(form, "Check your email to verify your new account.", false);
      } else if (action === "recover") {
        await api.recover(values.email);
        showFormMessage(form, "If this email has a password, we’ll send a reset link. If you only sign in with Google, recover your password through Google.", false);
      } else if (action === "reset") {
        if (values.password !== values.confirm_password) throw new Error("The passwords do not match.");
        const hash = new URLSearchParams(global.location.hash.replace(/^#/, ""));
        const query = new URLSearchParams(global.location.search);
        await api.updatePassword(values.password, values.token || query.get("token") || hash.get("access_token") || hash.get("token") || "");
        global.history.replaceState(null, "", global.location.pathname);
        const status = document.createElement("p");
        status.setAttribute("role", "status");
        status.textContent = "Password updated. You can now sign in.";
        status.tabIndex = -1;
        form.replaceWith(status);
        status.focus();
      } else if (action === "verify") {
        await api.verifyEmail(values.token || new URLSearchParams(global.location.search).get("token") || "");
        showFormMessage(form, "Your email has been verified. You can now sign in.", false);
      }
    } catch (error) {
      showFormMessage(form, error.message, true);
      if (action === "register" && ["USERNAME_TAKEN", "USERNAME_INVALID", "USERNAME_REQUIRED"].includes(error.code)) {
        const username = form.elements.username;
        username.setAttribute("aria-invalid", "true");
        username.setAttribute("aria-describedby", username.id + "-hint register-feedback");
        username.focus();
        username.addEventListener("input", () => {
          username.removeAttribute("aria-invalid");
          username.setAttribute("aria-describedby", username.id + "-hint");
          form.querySelector("[data-backend-form-message]").hidden = true;
        }, {once: true});
      }
    } finally {
      form.dataset.submitting = "false";
      if (authButton) {authButton.disabled = false; global.WVUI?.busy(authButton,false);}
    }
  }

  function paymentReceipt(orderNumber, message, localSimulator) {
    // Confirmation always reads the committed payment/order state from the server.
    const outcome = ['pending','incomplete','verification-unavailable','provider-unavailable','recovery'].includes(message) ? message : 'pending';
    global.location.assign("/orders/" + encodeURIComponent(orderNumber) + "/confirmation?payment=" + outcome);
  }

  function loadRazorpay() {
    if (global.Razorpay) return Promise.resolve();
    if (razorpayLoader) return razorpayLoader;
    razorpayLoader = new Promise((resolve, reject) => {
      const script = document.createElement("script");
      const fail = () => { clearTimeout(timer); script.remove(); razorpayLoader = null; reject(new Error("The payment provider could not be reached. Your order is saved. Check its status before trying again.")); };
      const timer = setTimeout(fail,20000);
      script.src = "https://checkout.razorpay.com/v1/checkout.js";
      script.async = true;
      script.onload = () => { clearTimeout(timer); if (global.Razorpay) resolve(); else fail(); };
      script.onerror = fail;
      document.head.appendChild(script);
    });
    return razorpayLoader;
  }

  async function beginPayment(orderNumber) {
    const config = document.getElementById("checkout-payment-config");
    const mode = config && config.dataset.paymentMode;
    const intent = unwrap(await ensureBackend().createPayment(orderNumber)) || {};
    if (mode === "local") {
      await ensureBackend().localPayment(orderNumber, "capture");
      global.location.assign("/orders/" + encodeURIComponent(orderNumber) + "/confirmation");
      return;
    }
    const key = config && config.dataset.paymentPublicKey;
    if (!key || !intent.provider_order_id || !intent.amount_cents || !intent.currency) {
      throw new Error("The payment provider returned incomplete checkout details.");
    }
    await loadRazorpay();
    const checkout = new global.Razorpay({
      key: key,
      amount: Number(intent.amount_cents),
      currency: intent.currency,
      name: "Weevcrafts",
      description: "Handmade goods from independent makers",
      order_id: intent.provider_order_id,
      prefill: {name: document.querySelector('#checkout-address-form [name="recipient_name"]')?.value || config?.dataset.contactName || '', contact: document.querySelector('#checkout-address-form [name="phone"]')?.value || config?.dataset.contactPhone || '', email: config?.dataset.contactEmail || ''},
      theme: { color: "#1f4b3a" },
      modal: { ondismiss: () => paymentReceipt(orderNumber, "incomplete", false) },
      handler: async function (response) {
        try {
          await ensureBackend().verifyPayment(orderNumber, response);
          paymentReceipt(orderNumber, "pending", false);
        } catch (error) {
          paymentReceipt(orderNumber, "verification-unavailable", false);
        }
      }
    });
    checkout.on("payment.failed", function () {
      notice("This payment attempt was not completed. You can retry in the payment window. Your saved order remains the same.", true);
    });
    checkout.open();
  }

  let quotedShippingPIN = "";
  let checkoutDeliverySpeed = "standard";
  const expeditedMakers = new Set();
  let reviewedDeliveryBy = "";
  let checkingDeliveryDate = false;
  const deliveryByField = () => document.querySelector("[data-checkout-delivery-by]");
  let checkoutDeliveryPlan = "";

  let cartDeliveryRequest;
  document.addEventListener("input", event => {
    const form = event.target.closest("[data-cart-delivery]");
    if (!form) return;
    cartDeliveryRequest?.abort();
    const summary = form.closest(".cart-summary");
    summary.querySelector("[data-cart-delivery-cost]").textContent = "Check your PIN";
    summary.querySelector("[data-cart-delivery-total]").textContent = "—";
    form.querySelector("[data-cart-delivery-status]").textContent = "";
  });
  document.addEventListener("submit", async event => {
    const form = event.target.closest("[data-cart-delivery]");
    if (!form) return;
    event.preventDefault();
    cartDeliveryRequest?.abort();
    const request = new AbortController();
    cartDeliveryRequest = request;
    const pin = form.elements.namedItem("postal_code").value.trim();
    const summary = form.closest(".cart-summary");
    const status = form.querySelector("[data-cart-delivery-status]");
    const cost = summary.querySelector("[data-cart-delivery-cost]");
    const total = summary.querySelector("[data-cart-delivery-total]");
    cost.textContent = "Checking…";
    total.textContent = "—";
    status.textContent = "Checking delivery for this cart.";
    try {
      const query = new URLSearchParams({ postal_code: pin });
      const {response, body} = await readStorefront("/api/v1/checkout/quote?" + query, {
        credentials: "same-origin", cache: "no-store", signal: request.signal
      }, readQuote);
      if (request.signal.aborted || !form.isConnected) return;
      const quote = unwrap(body);
      if (!response.ok || quote?.delivery_state !== "confirmed" || quote.shipping_pending) {
        status.textContent = body?.error?.message || "Delivery could not be estimated for this PIN.";
        cost.textContent = "Unavailable";
        return;
      }
      const currency = quote?.currency === "USD" ? "USD" : "INR";
      cost.textContent = checkoutMoney(quote.shipping_cents - (quote.shipping_support_cents || 0), currency);
      total.textContent = checkoutMoney(quote.total_cents, currency);
      status.textContent = "Checkout confirms the delivery fee.";
    } catch (_) {
      if (request.signal.aborted || !form.isConnected) return;
      cost.textContent = "Unavailable";
      status.textContent = "Could not check delivery. Please try again.";
    }
  });

  function resetCheckoutShipping() {
    checkoutQuoteCurrency = "INR";
    quotedShippingPIN = "";
    document.querySelectorAll("[data-shipping-support]").forEach(row => { row.hidden = true; });
    reviewedDeliveryBy = "";
    checkoutDeliverySpeed = "standard";
    expeditedMakers.clear();
    checkoutDeliveryPlan = "";
    updateCheckoutDeliveryOptions([]);
    updateCheckoutDelivery(null);
    document.querySelectorAll("[data-quote-shipping], [data-quote-total], [data-quote-cash]").forEach(element => {
      element.textContent = element.hasAttribute("data-quote-shipping") ? (document.querySelector("[data-checkout-country]")?.value === "US" ? "Calculated at checkout" : "Calculated with your PIN") : "—";
      delete element.dataset.cents;
    });
    const ddp = document.querySelector("[data-quote-ddp]");
    if (ddp) ddp.hidden = true;
    const payLabel = document.querySelector("[data-checkout-pay-label]");
    if (payLabel) payLabel.textContent = "Review total to pay";
  }

  function updateMakerDelivery(shipments = []) {
    const byVariant = new Map(shipments.map(shipment => [String(shipment.variant_id), shipment]));
    document.querySelectorAll('.checkout-maker-group').forEach(group => {
      const label = group.querySelector('[data-checkout-maker-delivery]');
      const shipment = Array.from(group.querySelectorAll('[data-checkout-delivery-variant]'))
        .map(line => byVariant.get(line.dataset.checkoutDeliveryVariant)).find(Boolean);
      if (!label) return;
      label.hidden = !shipment;
      label.textContent = '';
      if (!shipment) return;
      const days = shipment.transit_days;
      label.textContent = `Shipping ${checkoutMoney(shipment.shipping_cents)}${shipment.parcel_count > 1 ? ` · ${shipment.parcel_count} parcels` : ''}${days > 0 ? ` · about ${days} ${days === 1 ? 'day' : 'days'} in transit` : ''}`;
      const option = shipment.alternative;
      if (option) {
        const button = document.createElement("button");
        button.type = "button";
        button.className = "text-link";
        button.textContent = (shipment.expedited ? "Use standard" : "Get faster delivery") +
          " · " + checkoutMoney(option.shipping_cents) + " · " + option.transit_days + " days in transit";
        button.setAttribute("aria-label", (shipment.maker || "Shipment") + " · " + button.textContent);
        button.addEventListener("click", async () => {
          const id = shipment.variant_id;
          button.disabled = true;
          if (shipment.expedited) expeditedMakers.delete(id);
          else expeditedMakers.add(id);
          try {
            await previewCheckoutQuote();
            label.querySelector("button")?.focus();
          } catch (error) {
            if (button.isConnected) {
              if (shipment.expedited) expeditedMakers.add(id);
              else expeditedMakers.delete(id);
              button.disabled = false;
              notice(error.message, true);
            }
          }
        });
        label.append(document.createElement("br"), button);
      }
      const parcels = shipment.parcels || [];
      if (parcels.length > 1 || parcels[0]?.arrival) {
        for (const [i, parcel] of parcels.entries()) {
          const detail = document.createElement('span');
          const arrival = parcel.arrival ? 'Estimated arrival ' + new Date(parcel.arrival + 'T12:00:00').toLocaleDateString('en-IN', {day:'numeric',month:'short'}) :
            parcel.transit_days ? parcel.transit_days + ' days in transit' : '';
          detail.textContent = [
            parcels.length > 1 ? 'Parcel ' + (i + 1) + ' · ' + checkoutMoney(parcel.shipping_cents) : '',
            parcels.length > 1 ? parcel.contents.join(', ') : '', arrival
          ].filter(Boolean).join(' · ');
          label.append(document.createElement('br'), detail);
        }
      }
    });
    const saving = document.querySelector("[data-checkout-box-saving]");
    if (saving) {
      const messages = shipments.filter(shipment => shipment.included_with_variant_id).map(shipment => {
        const id = CSS.escape(String(shipment.included_with_variant_id));
        const item = document.querySelector(`[data-checkout-delivery-variant="${id}"] [data-checkout-item-name]`);
        return item ? `No extra shipping for the second item when it ships with ${item.textContent}.` : "";
      }).filter(Boolean);
      const savings = shipments.reduce((total, shipment) => total + (shipment.shipping_savings_cents || 0), 0);
      if (savings > 0) messages.unshift(`Save ${checkoutMoney(savings)} on delivery by shipping items together, compared with shipping them individually.`);
      saving.hidden = messages.length === 0;
      saving.textContent = messages.join(" ");
    }
  }

  function deliveryDateLabel(date) {
    return new Intl.DateTimeFormat("en-IN", {weekday:"short", day:"numeric", month:"short", timeZone:"UTC"})
      .format(new Date(`${date}T00:00:00Z`));
  }

  function updateCheckoutDelivery(quote) {
    updateMakerDelivery(quote?.delivery_shipments);
    const readiness = document.querySelector("[data-checkout-readiness]");
    if (readiness) {
      const date = quote?.ready_to_ship_by;
      readiness.hidden = !date;
      readiness.querySelector("span").textContent = date
        ? "Estimated by " + new Intl.DateTimeFormat("en-IN", { weekday: "short", day: "numeric", month: "short", timeZone: "UTC" }).format(new Date(date + "T00:00:00Z"))
        : "";
    }
    const feedback = document.querySelector("[data-checkout-delivery-feedback]");
    const detail = document.querySelector("[data-checkout-delivery-detail]");
    const days = quote?.delivery_transit_days;
    const estimated = Number.isInteger(days) && days > 0;
    const estimate = quote?.estimated_arrival ? "Estimated arrival by " + deliveryDateLabel(quote.estimated_arrival)
      : estimated ? "Estimated transit: " + days + (days === 1 ? " day" : " days") : "";
    if (detail) {
      detail.hidden = !estimate;
      detail.querySelector("[data-checkout-delivery-summary]").textContent = estimate;
    }
    if (feedback) {
      const assisted = quote?.delivery_state === "assisted";
      const ddp = quote?.destination_country === "US" && quote?.delivery_state === "confirmed";
      feedback.textContent = assisted
        ? "A live delivery estimate is unavailable. You can continue with assisted delivery."
        : ddp ? "DDP delivery confirmed. Import duties and delivery charges are included in this total."
        : estimate || (quote?.delivery_state === "confirmed" ? "Delivery is available to this PIN." : "");
    }
  }

  function updateCheckoutDeliveryOptions(options) {
    const select = document.querySelector("[data-checkout-delivery-speed]");
    if (!select) return;
    select.closest("label").hidden = options.length < 2 || expeditedMakers.size > 0;
    select.replaceChildren(...options.map(option => {
      const name = option.speed === "faster" ? "Faster delivery" : "Cheapest standard";
      const days = option.transit_days;
      return new Option(name + " · " + checkoutMoney(option.shipping_cents) + (days ? " · " + days + (days === 1 ? " day" : " days") : ""), option.speed);
    }));
    if (options.length) select.value = checkoutDeliverySpeed;
    const cards = document.querySelector("[data-checkout-delivery-cards]");
    if (!cards) return;
    const focusedSpeed = cards.contains(document.activeElement) ? document.activeElement.value : "";
    cards.hidden = select.closest("label").hidden;
    cards.querySelectorAll("label").forEach(label => label.remove());
    for (const option of options) {
      const label = document.createElement("label");
      const radio = document.createElement("input");
      radio.type = "radio";
      radio.name = "checkout-delivery-option";
      radio.value = option.speed;
      radio.checked = option.speed === select.value;
      radio.addEventListener("change", () => {
        select.value = radio.value;
        select.dispatchEvent(new Event("change", { bubbles: true }));
      });
      const text = document.createElement("span");
      const heading = document.createElement("strong");
      heading.textContent = option.speed === "faster" ? "Faster delivery" : "Standard delivery";
      text.append(heading);
      if (option.transit_days > 0) {
        const estimate = document.createElement("small");
        estimate.textContent = "Estimated transit · " + option.transit_days + (option.transit_days === 1 ? " day" : " days");
        text.append(estimate);
      }
      const price = document.createElement("strong");
      price.textContent = checkoutMoney(option.shipping_cents);
      label.append(radio, text, price);
      cards.append(label);
      if (option.speed === focusedSpeed && !cards.hidden) radio.focus({ preventScroll: true });
    }

  }

  const pendingCheckoutQuotes = new Map();

  async function previewCheckoutQuote() {
    clearCheckoutErrors();
    const code = document.getElementById("checkout-coupon-code")?.value.trim() || "";
    const pinField = document.querySelector('#checkout-address-form [name="postal_code"]');
    const pin = pinField?.value.trim() || '';
    const useCredit=!!document.querySelector('[name="use_store_credit"]')?.checked;
    const country = (document.querySelector('#checkout-address-form [name="country_code"]')?.value || "IN").toUpperCase();
    const deliveryBy = deliveryByField()?.value || "";
    const speed = pin && !deliveryBy ? checkoutDeliverySpeed : "standard";
    const makers = Array.from(expeditedMakers).sort().join(",");
    const query = new URLSearchParams({coupon_code: code, use_store_credit: String(useCredit), delivery_speed: speed, country_code: country});
    if (pin) query.set("postal_code", pin);
    if (makers) query.set("expedited_makers", makers);
    if (deliveryBy) query.set("delivery_by", deliveryBy);
    if (checkoutIntent) query.set("intent", checkoutIntent);
    const key = query.toString();
    if (!pendingCheckoutQuotes.has(key)) {
      const request = readStorefront("/api/v1/checkout/quote?" + key, {
        credentials: "same-origin", cache: "no-store"
      }, readQuote)
        .finally(() => pendingCheckoutQuotes.delete(key));
      pendingCheckoutQuotes.set(key, request);
    }
    const { response, body } = await pendingCheckoutQuotes.get(key);
    if (makers !== Array.from(expeditedMakers).sort().join(",") || pin !== (pinField?.value.trim() || "") ||
        code !== (document.getElementById("checkout-coupon-code")?.value.trim() || "") ||
        useCredit !== !!document.querySelector('[name="use_store_credit"]')?.checked ||
        country !== (document.querySelector('#checkout-address-form [name="country_code"]')?.value || "IN").toUpperCase() ||
        deliveryBy !== (deliveryByField()?.value || "") ||
        (pin && !deliveryBy && speed !== checkoutDeliverySpeed)) {
      throw new Error("Your checkout details changed. Check the current details and try again.");
    }
    if (!response.ok || !body) {
      const error = new Error(body?.error?.message || "Could not preview checkout. Please try again.");
      error.status = response.status;
      error.code = body?.error?.code;
      throw error;
    }
    const quote = unwrap(body);
    checkoutQuoteCurrency = quote?.currency === "USD" ? "USD" : "INR";
    const layout = document.querySelector("[data-checkout-item-count]");
    if (layout && (quote.cart_items_key
      ? quote.cart_items_key !== layout.dataset.checkoutItemsKey
      : Number.isInteger(quote.item_count) && quote.item_count !== Number(layout.dataset.checkoutItemCount))) {
      const error = new Error("Your cart changed. Return to your cart to review the current items.");
      error.code = "CART_CHANGED";
      throw error;
    }
    updateCheckoutDelivery(pin ? quote : null);
    checkoutDeliveryPlan = quote.delivery_plan_key || "";
    quote.delivery_speed = speed;
    quote.expedited_makers = makers || undefined;
    quote.delivery_by = deliveryBy;
    reviewedDeliveryBy = deliveryBy;
    if (deliveryBy) deliveryByField().removeAttribute("aria-invalid");
    updateCheckoutDeliveryOptions(quote.delivery_options || []);
    quotedShippingPIN = quote.shipping_pending ? "" : pin;
    global.weevcraftsPolicyRevision=quote.policy_revision;
    global.weevcraftsCreditQuote=quote.credit_cents||0;
    document.querySelectorAll('[data-quote-credit]').forEach(el=>{el.textContent=checkoutMoney(quote.credit_cents||0);});
    document.querySelectorAll('[data-quote-credit-available]').forEach(el=>{el.textContent=checkoutMoney(quote.credit_available_cents||0);});
    document.querySelectorAll('[data-quote-cash]').forEach(el=>{el.textContent=checkoutMoney(quote.cash_due_cents);});
    const support = quote.shipping_support_cents || 0;
    document.querySelectorAll("[data-shipping-support]").forEach(row => {
      row.hidden = !support;
      row.querySelector("b").textContent = "−" + checkoutMoney(support);
    });
    for (const field of ["subtotal", "shipping", "discount", "total"]) {
      const elements = document.querySelectorAll("[data-quote-" + field + "]");
      elements.forEach((element) => { element.textContent = checkoutMoney(quote[field + "_cents"] - (field === "discount" ? support : 0)); element.dataset.cents = String(quote[field + "_cents"]); });
    }
    const ddp = quote?.ddp;
    const ddpRow = document.querySelector("[data-quote-ddp]");
    if (ddpRow) {
      const isUSD = checkoutQuoteCurrency === "USD" && ddp;
      ddpRow.hidden = !isUSD;
      if (isUSD) {
        ddpRow.querySelector("[data-quote-ddp-duty]").textContent = checkoutMoney(ddp.duty_minor);
        ddpRow.querySelector("[data-quote-ddp-tax]").textContent = checkoutMoney(ddp.tax_minor);
        ddpRow.querySelector("[data-quote-ddp-brokerage]").textContent = checkoutMoney(ddp.brokerage_minor);
      }
    }
    const discountRow = document.querySelector("[data-checkout-discount-row]");
    if (discountRow) discountRow.hidden = quote.discount_cents <= support;
    document.querySelectorAll("[data-checkout-credit-row], [data-checkout-cash-row]").forEach(row => {
      row.hidden = !(quote.credit_cents > 0);
    });
    const payLabel = document.querySelector("[data-checkout-pay-label]");
    if (payLabel) payLabel.textContent = quote.cash_due_cents===0 ? "Confirm prepaid order" : "Pay " + checkoutMoney(quote.cash_due_cents);
    if (quote.shipping_pending) resetCheckoutShipping();
    return quote;
  }

  function clearCheckoutFieldError(id) {
    const message = document.getElementById(id);
    if (!message || message.hidden) return;
    message.hidden = true;
    message.textContent = "";
    message.parentElement.querySelector("input")?.removeAttribute("aria-invalid");
  }

  function clearCheckoutErrors() {
    clearCheckoutFieldError("checkout-postal-error");
    const pinRecovery = document.querySelector("[data-checkout-pin-recovery]");
    if (pinRecovery) pinRecovery.hidden = true;
    clearCheckoutFieldError("checkout-coupon-error");
    document.querySelectorAll("[data-checkout-error-recovery]").forEach(recovery => {
      recovery.hidden = true;
    });
  }

  async function showCheckoutError(error, feedback) {
    if (error.status === 401 || (error.status === 403 && !(await ensureBackend().currentUser().catch(() => true)))) {
      authenticated = false;
      promptLogin(global.location.pathname + global.location.search, document.activeElement);
      return;
    }
    if (["DELIVERY_DATE_INVALID", "DELIVERY_DATE_UNAVAILABLE"].includes(error.code)) {
      const field = deliveryByField();
      const status = document.querySelector("[data-checkout-date-status]");
      if (field && status) {
        resetCheckoutShipping();
        updateCheckoutDelivery(null);
        const checkoutPage = global.Alpine.$data(document.getElementById("page"));
        if (checkoutPage.checkoutStep === 1) {
          checkoutPage.checkoutStep = 2;
          if (feedback) feedback.textContent = "";
          await global.Alpine.nextTick();
        }
        field.closest("details").open = true;
        field.setAttribute("aria-invalid", "true");
        status.textContent = error.message;
        field.focus();
        return;
      }
    }
    if (["PIN_INVALID", "PIN_OUTSIDE_COVERAGE", "PIN_UNSERVICEABLE", "COUPON_INVALID"].includes(error.code)) {
      const couponError = error.code === "COUPON_INVALID";
      const message = document.getElementById(couponError ? "checkout-coupon-error" : "checkout-postal-error");
      const field = message?.parentElement.querySelector("input");
      if (field) {
        if (couponError) {
          const summary = message.closest("details");
          if (summary) summary.open = true;
        }
        if (feedback) feedback.textContent = "";
        message.textContent = error.message;
        message.hidden = false;
        field.setAttribute("aria-invalid", "true");
        if (!couponError) {
          updateCheckoutDelivery(null);
          const pinRecovery = document.querySelector("[data-checkout-pin-recovery]");
          if (pinRecovery) pinRecovery.hidden = error.code === "PIN_INVALID";
          global.Alpine.$data(document.getElementById("page")).checkoutStep = 1;
          await global.Alpine.nextTick();
        }
        field.focus();
        return;
      }
    }
    if (["CART_EMPTY", "CART_CHANGED", "ITEMS_UNAVAILABLE", "PARCEL_UNAVAILABLE", "INSUFFICIENT_STOCK"].includes(error.code) ||
        (error.code === "CART_UNAVAILABLE" && checkoutIntent)) {
      const step = global.Alpine.$data(document.getElementById("page")).checkoutStep;
      const recovery = document.querySelector('.checkout-card[data-step="' + step + '"] [data-checkout-error-recovery]');
      if (recovery) {
        if (feedback) feedback.textContent = "";
        recovery.hidden = false;
        const message = recovery.querySelector("[data-checkout-error-message]");
        message.textContent = checkoutIntent && error.code !== "CART_CHANGED"
          ? "This Buy Now checkout has expired or the item is unavailable. Your shopping cart is saved."
          : error.message;
        message.focus();
        return;
      }
    }
    if (feedback) feedback.textContent = error.message;
    else notice(error.message, true);
  }

  global.addEventListener("online", async () => {
    const form = document.getElementById("checkout-address-form");
    const action = document.querySelector('[data-backend-action="checkout"]');
    if (!form || !action || action.disabled || action.dataset.orderCreated || !form.checkValidity()) return;
    // Never replace an unresolved order’s reviewed quote or retry key.
    try {
      if (global.sessionStorage.getItem(CHECKOUT_KEY)) return;
      await previewCheckoutQuote();
    } catch (error) { await showCheckoutError(error); }
  });

  async function checkout() {
    const button = document.querySelector('[data-backend-action="checkout"], [data-backend-action="checkout-no-payment"]');
    const noPaymentDemo = button && button.dataset.backendAction === "checkout-no-payment";
    const form = document.getElementById("checkout-address-form");
    if (!button || !form || !global.WVUI.validate(form)) return;
    await requireUser();
    clearCheckoutErrors();
    const couponInput = document.getElementById("checkout-coupon-code");
    const acceptedCoupon = couponInput ? couponInput.value.trim() : "";
    const totalElement = document.querySelector("[data-quote-total]");
    const previousTotal = totalElement?.dataset.cents || (totalElement ? String(Math.round(Number(totalElement.textContent.replace(/[^0-9.]/g, "")) * 100)) : undefined);
    const previousShipping = document.querySelector("[data-quote-shipping]")?.dataset.cents;
    const values = formData(form);
    const resolvedState = (values.state || values.region || "").trim();
    const resolvedCity = (values.city || "").trim();
    const resolvedPhone = (values.phone || "").trim();
    const resolvedPostal = (values.postal_code || "").replace(/[\s-]/g, "").trim();
    const address = {
      recipient_name: (values.recipient_name || "").trim(),
      phone: resolvedPhone,
      line1: (values.line1 || "").trim(),
      line2: (values.line2 || "").trim(),
      city: resolvedCity,
      state: resolvedState,
      postal_code: resolvedPostal,
      country_code: (values.country_code || "IN").toUpperCase()
    };
    const summary = document.querySelector("[data-checkout-address-summary]");
    if (summary) summary.textContent = [address.recipient_name, address.line1, address.city, address.state, address.postal_code].filter(Boolean).join(" · ");
    const deliveryBy = deliveryByField()?.value || "";
    if (checkingDeliveryDate || (deliveryBy && deliveryBy !== reviewedDeliveryBy)) {
      deliveryByField().focus();
      return;
    }
    const fingerprint = JSON.stringify({ address, makers: Array.from(expeditedMakers).sort().join(",") || undefined, couponCode: acceptedCoupon, useCredit:!!document.querySelector('[name="use_store_credit"]')?.checked, ...(checkoutDeliverySpeed === "faster" ? {deliverySpeed: "faster"} : {}), ...(deliveryBy ? {deliveryBy} : {}) });
    let pending = null;
    try { pending = JSON.parse(global.sessionStorage.getItem(CHECKOUT_KEY)); } catch (_) { /* Invalid stored draft. */ }
    const retry = pending && pending.fingerprint === fingerprint && pending.key && pending.quote;
    const previousDeliveryPlan = checkoutDeliveryPlan;
    const currentQuote = retry ? pending.quote : await previewCheckoutQuote();
    global.weevcraftsCreditQuote=currentQuote.credit_cents||0;
    if (currentQuote.shipping_pending) return;
    if (!retry && (previousTotal !== undefined && previousTotal !== String(currentQuote.total_cents) ||
        previousShipping !== undefined && previousShipping !== String(currentQuote.shipping_cents) ||
        previousDeliveryPlan && previousDeliveryPlan !== currentQuote.delivery_plan_key)) {
      notice("Your delivery quote has changed. Review the updated delivery and total, then place your order again.", true);
      return;
    }
    if (!retry) {
      pending = { fingerprint, key: global.crypto.randomUUID(), cartID: currentQuote.cart_id, quote: currentQuote };
      global.sessionStorage.setItem(CHECKOUT_KEY, JSON.stringify(pending));
    }
    button.disabled = true; global.WVUI?.busy(button,true);
    let orderNumber = "";
    try {
      // The order transaction saves this address once, including idempotent retries.
      const couponCode = acceptedCoupon;
      const key = pending.key;
      const backend = ensureBackend();
      const placeOrder = noPaymentDemo ? backend.checkoutNoPayment : backend.checkout;
      const delivery = {makers: currentQuote.expedited_makers, speed: currentQuote.delivery_speed, key: currentQuote.delivery_plan_key, by: currentQuote.delivery_by || undefined};
      const result = unwrap(await placeOrder.call(backend, address, key, couponCode.trim(), currentQuote.total_cents, pending.cartID, currentQuote.policy_revision, currentQuote.cart_items_key, currentQuote.shipping_cents, delivery)) || {};
      orderNumber = result.order_number || result.orderNumber || "";
      if (!orderNumber) throw new Error("The order was created, but the server did not return its number. Open your orders to check its status.");
      button.dataset.orderCreated='true';
      global.sessionStorage.removeItem(CHECKOUT_KEY);
      const cartBadge = document.querySelector("#cart-count em");
      if (cartBadge && !checkoutIntent) { cartBadge.textContent = "0"; cartBadge.hidden = true; cartBadge.closest('a').setAttribute('aria-label','Cart, 0 items'); markReady(document.getElementById("cart-count")); }
      if (result.status==='paid') {
        paymentReceipt(orderNumber,'pending',false);
      } else if (noPaymentDemo) {
        paymentReceipt(orderNumber, "Your order is saved with payment pending. No payment was collected.", false);
      } else {
        try {
          await beginPayment(orderNumber);
        } catch (paymentError) {
          paymentReceipt(orderNumber, ["PAYMENT_RECOVERY_PENDING", "PAYMENT_RECOVERY_REVIEW"].includes(paymentError.code) ? "recovery" : "provider-unavailable", false);
        }
      }
    } catch (error) {
      if (["QUOTE_CHANGED", "COUPON_INVALID", "INSUFFICIENT_STOCK", "ITEMS_UNAVAILABLE", "PARCEL_UNAVAILABLE", "CART_EMPTY", "SHIPPING_QUOTE_UNAVAILABLE", "DELIVERY_UNAVAILABLE", "DELIVERY_DATE_INVALID", "DELIVERY_DATE_UNAVAILABLE"].includes(error.code)) global.sessionStorage.removeItem(CHECKOUT_KEY);
      if (orderNumber) {
        paymentReceipt(orderNumber, error.message + " Your order is saved; check its current status before trying again.", false);
      } else {
        if (error instanceof TypeError) {
          notice("We could not confirm whether your order was saved. Keep this page open and try again; the same request will be checked before creating another order.", true);
        } else {
          await showCheckoutError(error);
        }
      }
    } finally {
      if (!orderNumber) {
        button.disabled = false; global.WVUI?.busy(button,false);
      }
    }
  }

  function bindActions() {
    const dateField = deliveryByField();
    if (dateField) {
      const dateStatus = document.querySelector("[data-checkout-date-status]");
      const clearDate = document.querySelector("[data-checkout-clear-date]");
      let refreshID = 0;
      const checkDate = async () => {
        const id = ++refreshID;
        checkingDeliveryDate = true;
        resetCheckoutShipping();
        updateCheckoutDelivery(null);
        dateField.removeAttribute("aria-invalid");
        clearDate.hidden = !dateField.value;
        dateStatus.textContent = "Checking available delivery…";
        try {
          const quote = await previewCheckoutQuote();
          if (id === refreshID) {
            dateStatus.textContent = quote.estimated_arrival ? "Lowest-priced delivery for your requested date. Arrival is estimated." : "";
          }
        } catch (error) {
          if (id === refreshID) await showCheckoutError(error, dateStatus);
        } finally {
          if (id === refreshID) checkingDeliveryDate = false;
        }
      };
      dateField.addEventListener("change", checkDate);
      document.querySelector("[data-checkout-saturday]")?.addEventListener("click", () => {
        const india = new Date(Date.now() + 330 * 60000);
        india.setUTCDate(india.getUTCDate() + ((6 - india.getUTCDay() + 7) % 7 || 7));
        dateField.value = india.toISOString().slice(0, 10);
        checkDate();
      });
      clearDate.addEventListener("click", () => {
        dateField.value = "";
        dateField.focus();
        checkDate();
      });
    }
    document.querySelector("[data-checkout-delivery-speed]")?.addEventListener("change", async event => {
      const cards = document.querySelector("[data-checkout-delivery-cards]");
      if (cards?.disabled) return;
      const restoreOptionFocus = cards?.contains(document.activeElement);
      if (cards) cards.disabled = true;
      expeditedMakers.clear();
      checkoutDeliverySpeed = event.target.value;
      checkoutDeliveryPlan = "";
      try {
        await previewCheckoutQuote();
      } catch (error) {
        checkoutDeliverySpeed = "standard";
        try { await previewCheckoutQuote(); } catch (_) { resetCheckoutShipping(); }
        notice(error.message, true);
      } finally {
        if (cards) {
          cards.disabled = false;
          if (restoreOptionFocus && !cards.hidden && document.activeElement === document.body) {
            cards.querySelector("input:checked")?.focus({ preventScroll: true });
          }
        }
      }
    });
    const checkoutSummary = document.querySelector(".checkout-summary-disclosure");
    if (checkoutSummary) {
      const narrow = global.matchMedia("(max-width: 860px)");
      checkoutSummary.open = true;
      narrow.addEventListener("change", event => { checkoutSummary.open = !event.matches; });
    }
    const checkPIN = document.querySelector("[data-checkout-check-pin]");
    const deliveryFeedback = document.querySelector("[data-checkout-delivery-feedback]");
    checkPIN?.addEventListener("click", async () => {
      const field = document.querySelector('#checkout-address-form [name="postal_code"]');
      if (checkPIN.disabled || !field?.reportValidity()) return;
      checkPIN.disabled = true;
      global.WVUI?.busy(checkPIN, true);
      deliveryFeedback.textContent = "Checking delivery…";
      try {
        const quote = await previewCheckoutQuote();
        if (!quote.delivery_state) deliveryFeedback.textContent = "A live delivery estimate is unavailable. Try again or continue to review.";
      } catch (error) {
        await showCheckoutError(error, deliveryFeedback);
      } finally {
        checkPIN.disabled = false;
        global.WVUI?.busy(checkPIN, false);
      }
    });
    document.querySelector('[data-checkout-step="1"]')?.addEventListener("click", async () => {
      global.Alpine.$data(document.getElementById("page")).checkoutStep = 1;
      await global.Alpine.nextTick();
      document.querySelector('.checkout-card[data-step="1"] h2')?.focus();
    });
    const reviewButton=document.querySelector('[data-checkout-review]');
    reviewButton?.addEventListener('click',async(event)=>{
      const form=document.getElementById('checkout-address-form');
      if(reviewButton.disabled || checkPIN?.disabled || !global.WVUI.validate(form))return;
      reviewButton.disabled=true;global.WVUI?.busy(reviewButton,true);
      const feedback=document.querySelector('[data-checkout-address-feedback]');
      try{
        if(feedback)feedback.textContent='Checking delivery and your final total…';
        if (checkPIN) checkPIN.disabled = true;
        await previewCheckoutQuote();
        global.Alpine.$data(document.getElementById('page')).checkoutStep=2;
        if(feedback)feedback.textContent='';
        await global.Alpine.nextTick();
        if (event.isTrusted) requestAnimationFrame(()=>{const heading=document.querySelector('.checkout-card[data-step="2"] h2');if(heading){heading.tabIndex=-1;heading.focus();}});
      }catch(error){await showCheckoutError(error, feedback);}
      finally{reviewButton.disabled=false;if(checkPIN)checkPIN.disabled=false;global.WVUI?.busy(reviewButton,false);}
    });
    const saveAddress=document.querySelector('[data-checkout-save-address]');
    saveAddress?.addEventListener('click',async()=>{
      const form=document.getElementById('checkout-address-form');const feedback=document.querySelector('[data-checkout-address-feedback]');
      if(saveAddress.disabled||!global.WVUI.validate(form))return;
      saveAddress.disabled=true;global.WVUI?.busy(saveAddress,true);
      try{
        const response=await fetch('/account/addresses',{method:'POST',credentials:'same-origin',body:new URLSearchParams(new FormData(form)),signal:AbortSignal.timeout(20000)});
        if(response.redirected&&new URL(response.url).pathname==='/login')throw Error('Your session ended. Your address entries remain here. Sign in before saving.');
        if(!response.ok)throw Error('Address could not be saved. Your entries remain here. Check your saved addresses before retrying.');
        feedback.textContent='Address saved for later. Your checkout is still here.';
      }catch(error){feedback.textContent=error.message;}
      finally{saveAddress.disabled=false;global.WVUI?.busy(saveAddress,false);}
    });
    document.addEventListener('click',async event=>{
      const button=event.target.closest('[data-retry-payment]');
      if (!button || button.disabled) return;
      button.disabled=true; global.WVUI?.busy(button,true);
      try { await beginPayment(button.dataset.retryPayment); }
      catch(error) {
        if (["PAYMENT_RECOVERY_PENDING", "PAYMENT_RECOVERY_REVIEW"].includes(error.code)) {
          paymentReceipt(button.dataset.retryPayment, "recovery", false);
        } else {
          notice(error.message, true);
        }
      }
      finally { button.disabled=false; global.WVUI?.busy(button,false); }
    });
    const quoteButton = document.querySelector("[data-preview-quote]");
    const removeCoupon = document.querySelector("[data-remove-checkout-coupon]");
    const couponInput = document.getElementById("checkout-coupon-code");
    function updateCouponControl() {
      if (removeCoupon && couponInput) removeCoupon.hidden = !couponInput.value.trim();
      clearCheckoutFieldError("checkout-coupon-error");
    }
    async function updateCouponQuote(button) {
      if (quoteButton.disabled) return;
      quoteButton.disabled = true;
      global.WVUI?.busy(button, true);
      try { await previewCheckoutQuote(); notice("Checkout total updated.", false); }
      catch (error) { await showCheckoutError(error); }
      finally { quoteButton.disabled = false; global.WVUI?.busy(button, false); }
    }
    quoteButton?.addEventListener("click", () => updateCouponQuote(quoteButton));
    couponInput?.addEventListener("input", updateCouponControl);
    removeCoupon?.addEventListener("click", () => {
      if (quoteButton.disabled) return;
      couponInput.value = "";
      updateCouponControl();
      couponInput.focus();
      updateCouponQuote(removeCoupon);
    });
    const checkoutAddressForm = document.getElementById("checkout-address-form");
    if (checkoutAddressForm) {
      const liveRates = !!document.querySelector("[data-checkout-live-rates]");
      const countryField = checkoutAddressForm.elements.namedItem("country_code");
      const postalField = checkoutAddressForm.elements.namedItem("postal_code");
      const stateField = checkoutAddressForm.elements.namedItem("state");
      const applyCountryFields = () => {
        const us = (countryField?.value || "IN").toUpperCase() === "US";
        const label = checkoutAddressForm.querySelector("[data-postal-label]");
        if (label) label.textContent = us ? "ZIP code" : "Postal code";
        if (postalField) {
          postalField.pattern = us ? "[0-9]{5}([0-9]{4})?" : "[1-9][0-9]{5}";
          postalField.minLength = us ? 5 : 6;
          postalField.maxLength = us ? 9 : 6;
          postalField.title = us ? "Enter a valid five or nine-digit US ZIP code" : "Enter a valid six-digit Indian PIN code";
          postalField.inputMode = "numeric";
        }
        if (stateField) stateField.removeAttribute("list");
        if (!us && stateField) stateField.setAttribute("list", "indian-states");
      };
      countryField?.addEventListener("change", () => {
        applyCountryFields();
        resetCheckoutShipping();
        updateCheckoutDelivery(null);
        updateSummary();
      });
      applyCountryFields();
      const updateSummary = function () {
        const values = formData(checkoutAddressForm);
        if (liveRates && quotedShippingPIN && quotedShippingPIN !== (values.postal_code || "").trim()) {
          resetCheckoutShipping();
          updateCheckoutDelivery(null);
        }
        const summary = document.querySelector("[data-checkout-address-summary]");
        if (summary) summary.textContent = [values.recipient_name, values.line1, values.city, values.state || values.region, values.postal_code].filter(Boolean).join(" · ") || "Enter your delivery address";
        const deliveryLocation = document.querySelector('.header-main .location small');
        if (deliveryLocation) deliveryLocation.textContent = [values.city, values.state || values.region].filter(Boolean).join(', ') || 'Choose delivery location';
      };
      checkoutAddressForm.addEventListener("input", event => {
        if (event.target.name === "postal_code") {
          clearCheckoutFieldError("checkout-postal-error");
          const pinRecovery = document.querySelector("[data-checkout-pin-recovery]");
          if (pinRecovery) pinRecovery.hidden = true;
          updateCheckoutDelivery(null);
        }
        updateSummary();
      });
      checkoutAddressForm.addEventListener("change", function () {
        queueMicrotask(() => {
          clearCheckoutFieldError("checkout-postal-error");
          updateCheckoutDelivery(null);
          updateSummary();
        });
      });
      updateSummary();
    }
    const savedAddressSelect = document.querySelector("[data-checkout-address-select]");
    if (savedAddressSelect) {
      const addressForm = document.getElementById("checkout-address-form");
      if (addressForm) {
        addressForm.addEventListener("input", function (event) {
          if (event.target !== savedAddressSelect) savedAddressSelect.value = "";
          if (event.target.name === "state") {
            const reg = addressForm.elements.namedItem("region");
            if (reg) reg.value = event.target.value;
          } else if (event.target.name === "region") {
            const st = addressForm.elements.namedItem("state");
            if (st) st.value = event.target.value;
          }
        });
      }
      savedAddressSelect.addEventListener("change", function () {
        const option = savedAddressSelect.selectedOptions[0];
        if (!option) return;
        if (!option.value) {
          const form = document.getElementById("checkout-address-form");
          ["line1","line2","city","state","region","postal_code"].forEach(name => { const field=form?.elements.namedItem(name); if(field) field.value=""; });
          form?.dispatchEvent(new Event("change", {bubbles:true}));
          form?.elements.namedItem("line1")?.focus();
          return;
        }
        const form = document.getElementById("checkout-address-form");
        if (!form) return;
        const fields = {
          recipient_name: option.dataset.name,
          phone: option.dataset.phone,
          line1: option.dataset.line1,
          line2: option.dataset.line2,
          city: option.dataset.city,
          state: option.dataset.state,
          postal_code: option.dataset.postalCode,
          country_code: option.dataset.countryCode || "IN"
        };
        for (const [name, value] of Object.entries(fields)) {
          const field = form.elements.namedItem(name);
          if (field) field.value = value || "";
        }
        const regionField = form.elements.namedItem("region");
        if (regionField) regionField.value = option.dataset.state || "";
        const stateField = form.elements.namedItem("state");
        if (stateField) stateField.value = option.dataset.state || "";
        form.dispatchEvent(new Event("change", {bubbles:true}));
      });
    }
    document.addEventListener('cancel',function(event){
      if(event.target.matches('[data-backend-cart-drawer]')) {
        event.preventDefault();
        closeCartDrawer();
      }
    },true);
    document.addEventListener("click", async function (event) {
      if(event.target.matches('[data-backend-cart-drawer]')) closeCartDrawer();
      const link = event.target.closest("a[href]");
      if (!authenticated && link && !link.closest("#guest-login-dialog") && event.button===0 && !event.ctrlKey && !event.metaKey && !event.shiftKey && !event.altKey && link.target!=='_blank' && !link.hasAttribute('download')) {
        const target = new URL(link.href, global.location.href);
        if (target.origin === global.location.origin && /^\/(cart|checkout|orders|wishlist|account|tracking|returns|payments|notifications)(\/|$)/.test(target.pathname)) {
          event.preventDefault();
          event.stopImmediatePropagation();
          promptLogin(target.pathname + target.search,link);
          return;
        }
      }
      const cartDrawerClose = event.target.closest("[data-cart-drawer-close]");
      if (cartDrawerClose) {
        event.preventDefault();
        closeCartDrawer();
        return;
      }
      const accountPrefill = event.target.closest('[data-checkout-prefill="account"]');
      if (accountPrefill) {
        event.preventDefault();
        const form = document.getElementById("checkout-address-form");
        if (!form) return;
        const name = form.elements.namedItem("recipient_name");
        const phone = form.elements.namedItem("phone");
        if (name && accountPrefill.dataset.name) name.value = accountPrefill.dataset.name;
        if (phone && accountPrefill.dataset.phone) phone.value = accountPrefill.dataset.phone;
        form.dispatchEvent(new Event("input", { bubbles: true }));
        form.elements.namedItem("line1")?.focus();
        const status = form.querySelector("[data-checkout-prefill-status]");
        if (status) status.textContent = "Account details added. Add your delivery address to continue.";
        return;
      }
      const passwordToggle = event.target.closest("[data-password-toggle]");
      if (passwordToggle) {
        event.preventDefault();
        const input = passwordToggle.parentElement && passwordToggle.parentElement.querySelector("input");
        if (!input) return;
        const visible = input.type === "password";
        input.type = visible ? "text" : "password";
        passwordToggle.setAttribute("aria-pressed", String(visible));
        passwordToggle.setAttribute("aria-label", (visible ? "Hide " : "Show ") + (passwordToggle.dataset.passwordLabel || "password"));
        const icon = passwordToggle.querySelector(".material-symbols-outlined");
        if (icon) setIcon(icon, visible ? "visibility_off" : "visibility");
        input.focus({ preventScroll: true });
        return;
      }
      const localPaymentButton = event.target.closest("[data-local-payment]");
      if (localPaymentButton) {
        event.preventDefault();
        localPaymentButton.disabled = true; global.WVUI?.busy(localPaymentButton,true);
        try {
          await ensureBackend().localPayment(localPaymentButton.dataset.orderNumber, localPaymentButton.dataset.localPayment);
          global.location.assign("/orders/" + encodeURIComponent(localPaymentButton.dataset.orderNumber));
        } catch (error) {
          localPaymentButton.disabled = false; global.WVUI?.busy(localPaymentButton,false);
          notice(error.message, true);
        }
        return;
      }
      const checkoutButton = event.target.closest('[data-backend-action="checkout"], [data-backend-action="checkout-no-payment"]');
      if (checkoutButton) {
        event.preventDefault();
        if (!authenticated) { event.stopImmediatePropagation(); promptLogin("/checkout",checkoutButton); return; }
        if(checkoutInFlight || checkoutButton.disabled)return;
        checkoutInFlight=true;checkoutButton.disabled=true;global.WVUI?.busy(checkoutButton,true);
        try { await checkout(); } catch (error) { await showCheckoutError(error); }
        finally {
          checkoutInFlight=false;
          if(!checkoutButton.dataset.orderCreated){checkoutButton.disabled=false;global.WVUI?.busy(checkoutButton,false);}
        }
        return;
      }
      const element = event.target.closest("[data-backend-action], [hx-post]");
      if (!element) return;
      let action = element.dataset.backendAction;
      let slug = element.dataset.productSlug || "";
      let delta = element.dataset.delta || "";
      let selectedVariantId = element.dataset.variantId || "";
      if (!action || !slug) {
        const path = element.getAttribute("hx-post") || "";
        const match = path.match(/^\/ui\/(cart|wishlist)\/([^/?#]+)/);
        if (!match) return;
        slug = decodeURIComponent(match[2]);
        const values = element.getAttribute("hx-vals");
        let extras = {};
        try { extras = values ? JSON.parse(values) : {}; } catch (_) { extras = {}; }
        selectedVariantId = extras.variant_id || selectedVariantId;
        if (match[1] === "cart") {
          action = extras.remove ? "cart-remove" : extras.delta ? "cart-change" : element.closest(".saved-card") ? "wishlist-to-cart" : extras.intent === "buy" ? "cart-buy" : "cart-add";
          delta = extras.delta || document.getElementById("detail-quantity")?.value || "1";
        } else {
          action = action || (extras.source === "cart" ? "wishlist-move" : extras.source === "wishlist" ? "wishlist-remove" : "wishlist-add");
        }
      }
      if (!authenticated) {
        event.preventDefault();
        event.stopImmediatePropagation();
        const detailOption=selectedVariantId||document.querySelector('#detail-variant')?.value||'';
        const preserved=new URLSearchParams();if(detailOption)preserved.set('variant_id',detailOption);if(delta)preserved.set('quantity',delta);
        const loginTrigger = element.closest('#product-quick-view') ? global.WVQuickView?.close() : event.target.closest('button,a');
        promptLogin(slug ? "/products/" + encodeURIComponent(slug)+(preserved.size?'?'+preserved:'') : "/cart", loginTrigger);
        return;
      }
      if (backendError) {
        event.preventDefault();
        event.stopImmediatePropagation();
        notice(backendError.message, true);
        return;
      }
      if (!backend) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      const detailActions = element.closest(".detail-actions, .mobile-buy-bar");
      selectedVariantId = selectedVariantId || (detailActions ? document.querySelector("#detail-variant")?.value : undefined);
      if (element.dataset.pending === "true") return;
      const wishlistToggle = action === "wishlist-add" || action === "wishlist-remove";
      if (wishlistToggle && wishlistPending.has(slug)) return;
      const cartMutation = ['cart-add','cart-buy','cart-change','cart-remove','wishlist-move','wishlist-to-cart'].includes(action);
      const cartKey = slug + ':' + (selectedVariantId || 'default');
      if (cartMutation && cartPending.has(cartKey)) return;
      if (cartMutation) cartPending.add(cartKey);
      const previousSaved = wishlistState.get(slug) ?? action === "wishlist-remove";
      if (wishlistToggle) {
        commitWishlist(slug, action === "wishlist-add");
        wishlistPending.add(slug);
        wishlistBusy(slug, true);
      }
      const row=element.closest('.cart-line');
      const rowIndex=row?Array.from(document.querySelectorAll('.cart-items .cart-line')).indexOf(row):-1;
      const affected=row||element.closest('.detail-copy')||element.closest('.mobile-buy-bar');
      const peers=(detailActions?Array.from(document.querySelectorAll('.detail-actions button,.mobile-buy-bar button')):affected?Array.from(affected.querySelectorAll('button')):[]).filter(button=>!button.disabled);
      peers.forEach(button=>button.disabled=true);if(row)row.setAttribute('aria-busy','true');
      element.dataset.pending = "true";
      element.setAttribute("aria-busy", "true"); global.WVUI?.busy(element,true);
      if ("disabled" in element) element.disabled = true;
      const measureShoppingAction = wishlistToggle || cartMutation;
      const startedAt = measureShoppingAction ? performance.now() : 0;
      try {
        await runAction(action, slug, delta, selectedVariantId, element);
        if (row && !element.isConnected) {
          const rows=Array.from(document.querySelectorAll('.cart-items .cart-line'));
          const same=Array.from(document.querySelectorAll('.cart-items [data-product-slug]')).find(button=>button.dataset.productSlug===slug && (!selectedVariantId || button.dataset.variantId===String(selectedVariantId)) && button.dataset.backendAction===action && (!delta || button.dataset.delta===String(delta)));
          const destination=same||rows[Math.min(rowIndex,rows.length-1)]?.querySelector('button')||document.querySelector('.cart-items .empty-state a');
          destination?.focus();
        }
        if(action==='cart-change')notice('Cart quantity updated.',false);
        if(action==='cart-remove')notice('Item removed from your cart.',false);
      }
      catch (error) {
        if (wishlistToggle) commitWishlist(slug, previousSaved);
        if (error.status === 401 || (error.status === 403 && !(await backend?.currentUser().catch(() => true)))) {
          authenticated = false;
          promptLogin(global.location.pathname + global.location.search, element);
        } else notice(error.message, true);
        const quickFeedback = element.closest('[data-quick-product]')?.querySelector('[data-quick-feedback]');
        if (quickFeedback) quickFeedback.textContent = error.message;
      }
      finally {
        if (measureShoppingAction) {
          performance.measure('weevcrafts:' + action, { start: startedAt, end: performance.now() });
        }
        if (wishlistToggle) {
          wishlistPending.delete(slug);
          wishlistBusy(slug, false);
          ++wishlistRevision;
          void refreshCounts();
        }
        if (cartMutation) cartPending.delete(cartKey);
        peers.forEach(button=>{if(button.isConnected)button.disabled=false;});row?.removeAttribute('aria-busy');
        delete element.dataset.pending;
        element.removeAttribute("aria-busy"); global.WVUI?.busy(element,false);
        if ("disabled" in element) element.disabled = false;
        const variant=document.querySelector('#detail-variant');
        if (variant) variant.dispatchEvent(new Event('change',{bubbles:true}));
      }
    }, true);

    function initRegistrationStudio() {
      const form = document.querySelector("form[data-register-form]");
      if (!form || form.dataset.regStudioBound === "true") return;
      form.dataset.regStudioBound = "true";
      const roleRadios = Array.from(form.querySelectorAll('[name="account_role"]'));
      const sellerPanel = form.querySelector("[data-seller-register-panel]");
      const otpPanel = form.querySelector("[data-otp-panel]");
      const otpSendBtn = form.querySelector("[data-otp-send]");
      const otpVerifyBtn = form.querySelector("[data-otp-verify]");
      const otpCodeInput = form.querySelector("[data-otp-code]");
      const otpTokenInput = form.querySelector("[data-otp-token]");
      const otpStatus = form.querySelector("[data-otp-status]");
      const waCheckbox = form.querySelector("[data-whatsapp-same]");
      const waWrap = form.querySelector("[data-whatsapp-wrap]");
      const gstCheckbox = form.querySelector("[data-gst-registered]");
      const gstFields = form.querySelector("[data-gst-fields]");
      const pickupCheckbox = form.querySelector("[data-pickup-same]");
      const pickupFields = form.querySelector("[data-pickup-fields]");
      const confirmPw = form.querySelector('[name="confirm_password"]');

      function syncVisibility() {
        const isSeller = form.querySelector('[name="account_role"]:checked')?.value === "seller";
        if (sellerPanel) {
          sellerPanel.hidden = !isSeller;
          sellerPanel.querySelectorAll('input,select').forEach(el => { el.disabled = !isSeller; });
        }
        if (otpPanel) otpPanel.hidden = !isSeller && !(otpTokenInput && otpTokenInput.value);
        if (otpSendBtn) otpSendBtn.hidden = !isSeller && !(otpTokenInput && otpTokenInput.value);
        if (confirmPw) confirmPw.required = isSeller;
        if (waWrap && waCheckbox) {
          waWrap.hidden = waCheckbox.checked;
          waWrap.querySelectorAll('input').forEach(el => { el.disabled = waCheckbox.checked; el.required = !waCheckbox.checked; });
        }
        if (gstFields && gstCheckbox) {
          const showGST = isSeller && gstCheckbox.checked;
          gstFields.hidden = !showGST;
          gstFields.querySelectorAll('input').forEach(el => { el.disabled = !showGST; el.required = showGST; });
        }
        if (pickupFields && pickupCheckbox) {
          const showPU = isSeller && !pickupCheckbox.checked;
          pickupFields.hidden = !showPU;
          pickupFields.querySelectorAll('input,select').forEach(el => {
            el.disabled = !showPU;
            if (["pickup_line1", "pickup_city", "pickup_state", "pickup_postal_code"].includes(el.name)) el.required = showPU;
          });
        }
      }
      roleRadios.forEach(r => r.addEventListener("change", syncVisibility));
      waCheckbox?.addEventListener("change", syncVisibility);
      gstCheckbox?.addEventListener("change", syncVisibility);
      pickupCheckbox?.addEventListener("change", syncVisibility);
      syncVisibility();

      let cooldownTimer = null;
      otpSendBtn?.addEventListener("click", async event => {
        event.preventDefault();
        const phone = (form.elements.phone?.value || "").trim();
        if (!phone) { otpStatus.textContent = "Enter your phone number first."; form.elements.phone?.focus(); return; }
        otpSendBtn.disabled = true;
        try {
          const api = backend || await create();
          if (!backend) { backend = api; global.weevcraftsBackend = api; }
          const res = unwrap(await api.otpSend(phone, "register"));
          otpStatus.textContent = res.dev_preview_code
            ? "Code sent (local dev code: " + res.dev_preview_code + ")."
            : "6-digit verification code sent to your mobile number.";
          if (res.dev_preview_code && otpCodeInput && !otpCodeInput.value) otpCodeInput.value = res.dev_preview_code;
          let remaining = Number(res.resend_in_seconds || 60);
          clearInterval(cooldownTimer);
          cooldownTimer = setInterval(() => {
            remaining -= 1;
            if (remaining <= 0) {
              clearInterval(cooldownTimer);
              otpSendBtn.disabled = false;
              otpSendBtn.textContent = "Resend OTP";
            } else {
              otpSendBtn.textContent = "Resend (" + remaining + "s)";
            }
          }, 1000);
          otpCodeInput?.focus();
        } catch (err) {
          otpSendBtn.disabled = false;
          otpStatus.textContent = err.message || "Could not send OTP.";
        }
      });

      otpVerifyBtn?.addEventListener("click", async event => {
        event.preventDefault();
        const phone = (form.elements.phone?.value || "").trim();
        const code = (otpCodeInput?.value || "").trim();
        if (!phone || code.length !== 6) {
          otpStatus.textContent = "Enter the 6-digit OTP code sent to your phone.";
          otpCodeInput?.focus();
          return;
        }
        otpVerifyBtn.disabled = true;
        try {
          const api = backend || await create();
          if (!backend) { backend = api; global.weevcraftsBackend = api; }
          const res = unwrap(await api.otpVerify(phone, "register", code));
          if (otpTokenInput) otpTokenInput.value = res.verification_token || "";
          otpStatus.textContent = "Phone verified via OTP.";
          otpStatus.classList.add("auth-otp-verified");
          if (otpVerifyBtn.closest(".auth-otp-verify-row")) otpVerifyBtn.closest(".auth-otp-verify-row").hidden = true;
          clearInterval(cooldownTimer);
          if (otpSendBtn) { otpSendBtn.textContent = "Verified"; otpSendBtn.disabled = true; }
        } catch (err) {
          otpVerifyBtn.disabled = false;
          otpStatus.textContent = err.message || "Incorrect or expired OTP code.";
        }
      });
    }
    initRegistrationStudio();

    document.addEventListener("submit", function (event) {
      const form = event.target.closest("form[data-backend-auth]");
      if (form?.dataset.backendAuth) { event.preventDefault(); event.stopImmediatePropagation(); submitAuth(form); return; }
      // Search/filter GETs are owned by their existing HTMX forms. Ordinary
      // links stay native, including modified clicks, history and new tabs.
    }, true);
    document.addEventListener("htmx:beforeRequest", function (event) {
      if (!backend || !authenticated) return;
      const target = event.detail && event.detail.target;
      const path = event.detail && event.detail.pathInfo && event.detail.pathInfo.requestPath;
      if (path && (path.startsWith("/ui/cart/") || path.startsWith("/ui/wishlist/"))) {
        event.preventDefault();
        notice("This action could not be completed. Please try again.", true);
      }
    });
    // Suggestions likewise use the maintained /ui/search-suggest response,
    // debounce and latest-request cancellation, not a second JSON renderer.
  }

  function startOrderStatusRefresh() {
    let region = document.querySelector("[data-order-status-region]");
    if (!region || !region.dataset.orderNumber) return;
    let timer = null;
    let busy = false;
    let paused = false;
    const refresh = async () => {
      if (busy || paused || document.visibilityState !== "visible") return;
      busy = true;
      try {
        const {response, html} = await readStorefront("/ui/orders/status?order=" + encodeURIComponent(region.dataset.orderNumber), { headers: { Accept: "text/html" }, credentials: "same-origin" }, readMarkup);
        if (!response.ok) throw new Error("refresh failed");
        const parsed = document.createRange().createContextualFragment(html);
        const next = parsed.querySelector("[data-order-status-region]");
        if (next) {
          const active = document.activeElement;
          if (!region.contains(active)) { region.replaceWith(next); region = next; }
        } else throw new Error("refresh failed");
        let state = document.querySelector("[data-order-refresh-state]");
        if (state) { state.querySelector("[data-order-refresh-message]")?.replaceChildren(document.createTextNode("Last updated " + new Date().toLocaleTimeString())); state.classList.remove("is-error"); const retry = state.querySelector("[data-order-refresh-retry]"); if (retry) retry.hidden = true; }
      } catch (_) {
        const state = document.querySelector("[data-order-refresh-state]");
        if (state) { state.querySelector("[data-order-refresh-message]")?.replaceChildren(document.createTextNode("Live update unavailable")); state.classList.add("is-error"); const retry = state.querySelector("[data-order-refresh-retry]"); if (retry) retry.hidden = false; }
      } finally {
        busy = false;
      }
    };
    const schedule = () => { if (timer) global.clearInterval(timer); timer = global.setInterval(refresh, 15000); };
    const state = document.createElement("p");
    state.className = "order-refresh-state";
    state.dataset.orderRefreshState = "true";
    state.setAttribute("role", "status");
    const message = document.createElement("span");
    message.dataset.orderRefreshMessage = "true";
    message.textContent = "Live updates every 15 seconds";
    state.appendChild(message);
    const retry = document.createElement("button");
    retry.type = "button";
    retry.className = "text-button order-refresh-retry";
    retry.dataset.orderRefreshRetry = "true";
    retry.textContent = "Retry";
    retry.hidden = true;
    retry.addEventListener("click", refresh);
    state.appendChild(retry);
    const pause = document.createElement("button");
    pause.type = "button"; pause.className = "text-button"; pause.textContent = "Pause updates";
    pause.addEventListener("click", () => {
      paused = !paused; pause.textContent = paused ? "Resume updates" : "Pause updates";
      message.textContent = paused ? "Live updates paused" : "Live updates every 15 seconds";
      if (!paused) refresh();
    });
    state.appendChild(pause);
    region.parentElement?.insertBefore(state, region);
    document.addEventListener("visibilitychange", () => { if (document.visibilityState === "visible") refresh(); });
    refresh();
    schedule();
  }

  function growthStorage(scope) {
    const key = "weevcrafts.growth.v1:" + (document.body.dataset.market === "US" ? "US:" : "") + (scope && scope !== "0" ? scope : "guest");
    try { return JSON.parse(global.localStorage.getItem(key) || "{}"); } catch (_) { return {}; }
  }

  function saveGrowthStorage(scope, value) {
    try { global.localStorage.setItem("weevcrafts.growth.v1:" + (document.body.dataset.market === "US" ? "US:" : "") + (scope && scope !== "0" ? scope : "guest"), JSON.stringify(value)); } catch (_) { /* Private mode keeps the page usable. */ }
  }

  function growthSnapshot(root) {
    if (!root?.dataset.backendProduct) return null;
    return {
      slug: root.dataset.backendProduct,
      name: root.dataset.productName || "Handmade craft",
      image: root.dataset.productImage || "/assets/images/product-unavailable.svg",
      price: Number(root.dataset.productPriceCents || 0),
      compareAt: Number(root.dataset.productCompareAtCents || 0),
      seller: root.dataset.productSeller || "Indian maker",
      category: root.dataset.productCategory || "Crafts",
      available: Number(root.dataset.productAvailable || 0),
    };
  }

  function growthCard(product, compact) {
    const image = esc(product.image || "/assets/images/product-unavailable.svg");
    const name = esc(product.name || "Handmade craft");
    const slug = encodeURIComponent(product.slug || "");
    const price = document.body.dataset.market === "US" ? "USD " + (Number(product.price || 0) / 100).toFixed(2) : money(product.price || 0);
    return '<article class="product-card growth-card"><div class="product-media"><a href="/products/' + slug + '"><img src="' + image + '" alt="' + name + '" loading="lazy" width="320" height="400"/></a></div><div class="product-copy"><h3><a href="/products/' + slug + '">' + name + '</a></h3><p>By ' + esc(product.seller || "Indian maker") + '</p><div class="price"><strong>' + price + '</strong></div>' + (compact ? '' : '<small>' + (product.available > 0 ? 'In stock' : 'Currently unavailable') + '</small>') + '</div></article>';
  }

  function initGrowthExperiments() {
    const root = document.querySelector("[data-backend-product]");
    if (!root) return;
    const scope = root.dataset.growthScope || "guest";
    const snapshot = growthSnapshot(root);
    if (!snapshot) return;
    const state = growthStorage(scope);
    state.recent = [snapshot].concat(Array.isArray(state.recent) ? state.recent.filter(item => item && item.slug !== snapshot.slug) : []).slice(0, 8);
    if (!Array.isArray(state.compare)) state.compare = [];
    saveGrowthStorage(scope, state);

    const recentSection = document.querySelector("[data-recently-viewed]");
    const recentGrid = document.querySelector("[data-recently-viewed-grid]");
    if (recentSection && recentGrid && state.recent.length > 1) {
      recentGrid.innerHTML = state.recent.slice(1, 5).map(item => growthCard(item, true)).join("");
      recentSection.hidden = false;
    }

    const compareButton = document.querySelector("[data-product-compare]");
    const compareDialog = document.querySelector("[data-growth-compare-dialog]");
    const compareGrid = document.querySelector("[data-growth-compare-grid]");
    const renderCompare = () => {
      const current = growthStorage(scope);
      const compare = Array.isArray(current.compare) ? current.compare : [];
      if (compareButton) {
        const selected = compare.some(item => item.slug === snapshot.slug);
        compareButton.setAttribute("aria-pressed", String(selected));
        compareButton.lastChild.textContent = selected ? " Remove from compare" : " Compare craft";
      }
      if (compareGrid) compareGrid.innerHTML = compare.length ? compare.map(item => growthCard(item, false)).join("") : '<p class="empty-state">Choose Compare craft on a product page to build a private shortlist.</p>';
    };
    renderCompare();
    document.querySelector("[data-growth-compare-open]")?.addEventListener("click", () => {
      if (typeof compareDialog?.showModal === "function") compareDialog.showModal();
      else compareDialog?.setAttribute("open", "");
      renderCompare();
    });
    compareButton?.addEventListener("click", () => {
      const current = growthStorage(scope);
      const compare = Array.isArray(current.compare) ? current.compare : [];
      const existing = compare.some(item => item.slug === snapshot.slug);
      if (existing) current.compare = compare.filter(item => item.slug !== snapshot.slug);
      else if (compare.length < 3) current.compare = [snapshot].concat(compare);
      else { notice("You can compare up to three crafts at a time.", true); return; }
      saveGrowthStorage(scope, current); renderCompare();
    });
    document.querySelector("[data-growth-compare-close]")?.addEventListener("click", () => compareDialog?.close());
    document.querySelector("[data-clear-growth-history]")?.addEventListener("click", () => {
      saveGrowthStorage(scope, { recent: [], compare: [] });
      if (recentSection) recentSection.hidden = true;
      renderCompare();
      notice("Recently viewed and compare history cleared.");
    });
    document.querySelector("[data-stock-alert]")?.addEventListener("click", async event => {
      const button = event.currentTarget;
      if (root.dataset.authenticated !== "true") { promptLogin(global.location.pathname, button); return; }
      button.disabled = true;
      const form = new URLSearchParams({ csrf_token: root.dataset.csrfToken || "", intent: button.dataset.alertActive === "true" ? "unsubscribe" : "subscribe" });
      try {
        const response = await fetch(button.dataset.stockAlertUrl, { method: "POST", headers: { "Content-Type": "application/x-www-form-urlencoded", Accept: "application/json" }, credentials: "same-origin", body: form });
        if (!response.ok) throw new Error("The stock alert could not be saved.");
        const active = button.dataset.alertActive !== "true";
        button.dataset.alertActive = String(active);
        button.lastChild.textContent = active ? " Alert on — unsubscribe" : " Notify me when available";
        notice(active ? "We will notify you when this craft is back in stock." : "Stock alert removed.");
      } catch (error) { notice(error.message || "The stock alert could not be saved.", true); }
      finally { button.disabled = false; }
    });
  }

  async function start() {
    if(document.body.dataset.storefrontPreviewId)return;
    if (/^\/orders\/[^/]+\/confirmation$/.test(global.location.pathname)) {
      const url = new URL(global.location.href);
      if (url.searchParams.has("notice")) {
        url.searchParams.delete("notice");
        global.history.replaceState(null, "", url.pathname + url.search + url.hash);
      }
    }
    const siteHeader = document.querySelector('.site-header');
    if (siteHeader) {
      const updateHeader = () => {
        const compact = true;
        siteHeader.classList.toggle('is-compact', compact);
        siteHeader.querySelector('.header-main')?.classList.toggle('is-compact', compact);
      };
      // One stable toolbar at every scroll position.
      updateHeader();
    }
    const cartConfirmation = document.querySelector("[data-cart-add-confirmation]");
    if (cartConfirmation) {
      try {
        if (global.sessionStorage.getItem("weevcrafts.cart.added") === "1") {
          global.sessionStorage.removeItem("weevcrafts.cart.added");
          cartConfirmation.hidden = false;
        }
      } catch (_) { /* The rendered cart is usable without storage. */ }
    }
    bindActions();
    initGrowthExperiments();
    reconcileWishlistHearts();
    document.addEventListener('htmx:afterSettle', reconcileWishlistHearts);
    document.addEventListener('htmx:historyRestore', reconcileWishlistHearts);
    try {
      backend = await create();
      global.weevcraftsBackend = backend;
    } catch (error) {
      backendError = error;
      global.weevcraftsBackendError = error;
      return;
    }
    if (authenticated && document.querySelector("[data-checkout-returning]")) {
      await global.Alpine.nextTick();
      const address = document.getElementById("checkout-address-form");
      if (address?.checkValidity() && document.querySelector("[data-checkout-address-select]")?.value) {
        document.querySelector("[data-checkout-review]")?.click();
      }
    }
    // The server-rendered session is authoritative for this document. Optional
    // startup reads are isolated from adapter creation and from one another.
    void refreshCounts();
    try {
      if (global.location.pathname === "/deals") {
        const offerBadge = document.querySelector(".deals-banner .badge");
        if (offerBadge) offerBadge.textContent = "Current catalog offers";
      }
      const verification = document.querySelector("[data-backend-verification]");
      if (verification) {
        const user = await backend.currentUser();
        const message = verification.querySelector("p");
        if (message) message.textContent = user ? "Your sign-in is ready. Continue to your account." : "Use the verification link sent to your email, then sign in to continue.";
        const continueLink = document.querySelector("[data-backend-verification-continue]");
        if (user && continueLink) { continueLink.href = "/orders"; continueLink.textContent = "View your orders"; }
      }
      // Catalog and product markup is rendered from the Go services before
      // this script runs. Keep that response authoritative; only mutations
      // and account state go through the JSON API.
      // Fresh cart/wishlist pages are already server-rendered. Hydrate only
      // after a mutation or when opening the drawer; avoid replacing usable
      // rows (and their focus/geometry) during initial navigation.
      if (global.location.pathname === "/orders") void hydrateOrders().catch(() => {});
      startOrderStatusRefresh();
      try {
        const authNotice = global.sessionStorage.getItem("weevcrafts_auth_notice");
        if (authNotice) {
          global.sessionStorage.removeItem("weevcrafts_auth_notice");
          notice(authNotice, true);
        }
      } catch (_) { /* Storage can be disabled by the browser. */ }
    } catch (_) { /* Preserve rendered content when an optional startup read fails. */ }
  }

  // The adapter renews its read controller in its own pageshow listener. Run
  // after every listener so a restored document does not reuse an aborted read.
  global.addEventListener('pageshow', event => {
    if (event.persisted && backend) global.setTimeout(() => { void refreshCounts(); }, 0);
  });
  document.addEventListener('change', async event => {
    if (!event.target.matches('[data-use-store-credit]')) return;
    try { await previewCheckoutQuote(); } catch(error) { await showCheckoutError(error); }
  });
  document.addEventListener('visibilitychange', () => { if (!document.hidden) void refreshCounts(); });

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start, { once: true });
  else start();
})(window);
