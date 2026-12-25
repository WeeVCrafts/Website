(function () {
  'use strict';
  function enhanceFulfillment(root) {
    const form = root.querySelector('[data-fulfillment-form]');
    const carrier = form?.elements.namedItem('carrier');
    const custom = form?.querySelector('[data-custom-carrier]');
    if (!carrier || !custom) return;
    const update = () => {
      const needsCustomCarrier = carrier.value === 'Other';
      custom.hidden = !needsCustomCarrier;
      custom.querySelector('input').required = needsCustomCarrier;
    };
    carrier.addEventListener('change', update);
    update();
  }
  document.addEventListener('ui:seller-order-refresh', event => enhanceFulfillment(event.detail));
  document.addEventListener('DOMContentLoaded', () => {
    const form = document.querySelector('[data-product-builder]');
    if (form && form.querySelector('[data-product-step="details"]')) {
      const keys = ['details', 'photos', 'shipping', 'review'];
      const panels = keys.map(key => form.querySelector('[data-product-step="' + key + '"]'));
      const workbenches = Array.from(form.parentElement.querySelectorAll('[data-product-workbench]'));
      const links = Array.from(form.querySelectorAll('[data-product-step-link]'));
      const back = form.querySelector('[data-product-back]'), next = form.querySelector('[data-product-next]');
      const save = form.querySelector('[data-product-save]');
      const saved = Boolean(form.dataset.savedProduct);
      let current = 0, completed = saved ? 3 : 0;
      const parcel = form.querySelector('[data-listing-parcel]');
      const parcelFields = form.querySelector('[data-listing-parcel-fields]');
      const packedWeight = parcelFields?.querySelector('[name=shipping_weight_g]');
      if (packedWeight) packedWeight.min = '100';
      function syncParcel() {
        if (!parcel || !parcelFields) return;
        const custom = parcel.value === 'custom';
        parcelFields.hidden = !custom;
        for (const field of parcelFields.querySelectorAll('input')) {
          field.disabled = !custom;
          field.required = custom;
        }
      }
      parcel?.addEventListener('change', syncParcel);
      syncParcel();
      function review() {
        const target = form.querySelector('[data-product-review]');
        target.replaceChildren();
        const sections = [
          ['details', 'Basics', ['name', 'category_slug', 'description']],
          ['photos', 'Photos and price', ['price_rupees', 'compare_at_rupees', 'image_file']],
          ['shipping', 'Stock and shipping', ['initial_stock', 'listing_parcel', 'shipping_weight_g', 'shipping_length_cm', 'shipping_width_cm', 'shipping_height_cm']]
        ];
        sections.forEach(([key, title, fields]) => {
          const section = document.createElement('section'), heading = document.createElement('h3');
          heading.textContent = title;
          const edit = document.createElement('button'); edit.type = 'button'; edit.className = 'seller-button outline';
          edit.textContent = 'Edit ' + title.toLowerCase(); edit.addEventListener('click', () => show(keys.indexOf(key)));
          const list = document.createElement('dl');
          fields.forEach(name => {
            const field = form.elements.namedItem(name); if (!field || field.disabled || field.type === 'hidden') return;
            const value = field.type === 'file' ? field.files[0]?.name : field.tagName === 'SELECT' ? field.selectedOptions[0]?.textContent : field.value;
            if (!value) return;
            const label = document.createElement('dt'), text = document.createElement('dd');
            label.textContent = field.labels?.[0]?.childNodes[0]?.textContent?.trim() || name;
            text.textContent = value; list.append(label, text);
          });
          if (key === 'photos') {
            const preview = form.querySelector('[data-main-image-preview] img');
            if (preview) section.append(preview.cloneNode());
            else { const empty = document.createElement('p'); empty.textContent = 'No cover selected yet.'; section.append(empty); }
          }
          if (key === 'shipping' && saved) {
            const text = document.createElement('p');
            text.textContent = 'Manage stock in Inventory and packed measurements under Stock & shipping.';
            section.append(text);
          }
          section.append(heading, list, edit); target.append(section);
        });
      }
      function show(index, focus = true) {
        current = index; form.dataset.wizardStep = keys[index];
        panels.forEach((panel, i) => { panel.hidden = i !== index; });
        workbenches.forEach(section => { section.hidden = section.dataset.productWorkbench !== keys[index]; });
        links.forEach((link, i) => {
          link.disabled = i > completed;
          if (i === index) link.setAttribute('aria-current', 'step'); else link.removeAttribute('aria-current');
        });
        back.hidden = index === 0;
        next.hidden = index === 3;
        save.hidden = index === 0 && !saved;
        if (index === 3) review();
        if (focus) {
          const heading = panels[index].querySelector('legend,h2');
          heading.focus({preventScroll:true});
          heading.scrollIntoView({block:'nearest'});
          if (saved) {
            const url = new URL(location.href);
            url.searchParams.set('step', keys[index]);
            url.hash = '';
            history.replaceState(history.state, '', url);
          }
        }
      }
      function advance() {
        const fields = panels[current].querySelectorAll('input,select,textarea');
        if (!window.WVUI.validate({elements: fields})) return;
        completed = Math.max(completed, Math.min(current + 1, 3));
        show(Math.min(current + 1, 3));
      }
      form.querySelector('[data-product-steps]').hidden = false;
      next.addEventListener('click', advance); back.addEventListener('click', () => show(current - 1));
      links.forEach((link, i) => link.addEventListener('click', () => { if (i <= completed) show(i); }));
      form.addEventListener('ui:wizard-next', advance);
      form.addEventListener('ui:invalid', event => {
        const panel = event.target.closest('[data-product-step]');
        if (panel) { const index = keys.indexOf(panel.dataset.productStep); completed = Math.max(completed,index); show(index,false); }
      });
      // The review or publish action works on the saved listing.
      form.addEventListener('input', () => {
        const submit = document.querySelector('[data-review-submit] button');
        if (submit && !submit.disabled) {
          submit.disabled = true;
          const hint = document.createElement('p'); hint.textContent = 'Save your changes to continue.';
          hint.role = 'status'; submit.after(hint);
        }
      });
      const anchorSteps = {'#product-gallery': 'photos', '#product-variants': 'shipping'};
      const aliasSteps = {pricing: 'photos'};
      const requested = new URLSearchParams(location.search).get('step');
      const initial = anchorSteps[location.hash] || aliasSteps[requested] || requested;
      show(saved && keys.includes(initial) ? keys.indexOf(initial) : 0, false);
      window.addEventListener('hashchange', () => {
        const key = anchorSteps[location.hash];
        if (saved && key) {
          show(keys.indexOf(key), false);
          const target = document.getElementById(location.hash.slice(1));
          target?.scrollIntoView({block:'start'});
        }
      });
      if (form.querySelector('.seller-form-error')) {
        completed = 3; show(3, false);
        const serverField = form.querySelector('[data-server-product-field]');
        const field = serverField && form.elements.namedItem(serverField.dataset.serverProductField);
        if (field) {
          field.setCustomValidity(form.querySelector('.seller-form-error').firstChild.textContent.trim());
          field.addEventListener('input', () => field.setCustomValidity(''), {once:true});
        }
        if (window.WVUI.validate(form)) form.querySelector('.seller-form-error').focus();
      }
    }
    function previewStockChange(event) {
      const adjustment = event.target.closest('[data-stock-adjustment]');
      if (!adjustment) return;
      const quantity = adjustment.elements ? adjustment.elements.namedItem('quantity') : adjustment.querySelector('[name="quantity"]');
      const direction = adjustment.elements ? adjustment.elements.namedItem('adjustment_type') : adjustment.querySelector('[name="adjustment_type"]');
      if (!quantity || !direction) return;
      const preview = adjustment.querySelector('[data-stock-preview]'), available = Number(adjustment.dataset.available);
      const count = Number(quantity.value), removing = direction.value === 'remove';
      const tooMany = removing && count > available;
      const message = tooMany ? 'You can remove up to ' + available + ' available units.' : '';
      quantity.setCustomValidity(message);
      preview.textContent = message || (Number.isInteger(count) && count > 0 && count <= Number(quantity.max)
        ? 'Estimated available after save: ' + (available + (removing ? -count : count))
        : '');
    }
    document.addEventListener('input', previewStockChange);
    document.addEventListener('change', previewStockChange);
    refreshInventoryView();
    enhanceFulfillment(document);
  });

  function refreshInventoryView() {
    const view = document.querySelector('[data-inventory-view]');
    if (!view) return;
    const warning = document.querySelector('[data-inventory-refresh-warning]');
    const key = 'weevcrafts.seller.inventory-change';
    const url = new URL(window.location.href);
    if (['Stock adjustment saved.', 'Low stock threshold saved.'].includes(url.searchParams.get('notice'))) {
      try { localStorage.setItem(key, String(Date.now())); } catch (_) { /* Periodic refresh remains available. */ }
    }
    url.searchParams.delete('notice');
    url.searchParams.set('stock_fragment', '1');
    let refreshing = false;
    let latestMarkup = view.innerHTML;
    function hasEdits() {
      if (view.contains(document.activeElement)) return true;
      return Array.from(view.querySelectorAll('input:not([type=hidden]), select')).some(field => {
        if (field instanceof HTMLSelectElement) {
          const initial = Array.from(field.options).find(option => option.defaultSelected) || field.options[0];
          return field.value !== initial?.value;
        }
        return field.value !== field.defaultValue;
      });
    }
    async function refresh() {
      if (refreshing || hasEdits()) return;
      refreshing = true;
      try {
        const response = await fetch(url, {cache: 'no-store', signal: AbortSignal.timeout(8000)});
        if (!response.ok || response.redirected) throw new Error('Stock refresh unavailable');
        const next = new DOMParser().parseFromString(await response.text(), 'text/html').querySelector('[data-inventory-view]');
        if (!next) throw new Error('Stock view unavailable');
        if (!hasEdits() && latestMarkup !== next.innerHTML) {
          latestMarkup = next.innerHTML;
          view.replaceChildren(...next.childNodes);
          window.WVUI?.enhance(view);
        }
        warning.hidden = true;
      } catch (_) {
        warning.hidden = false;
      } finally {
        refreshing = false;
      }
    }
    function refreshWhenVisible() {
      if (document.visibilityState === 'visible') void refresh();
    }
    document.addEventListener('visibilitychange', refreshWhenVisible);
    window.addEventListener('focus', refreshWhenVisible);
    window.addEventListener('storage', event => { if (event.key === key) void refresh(); });
    window.setInterval(refreshWhenVisible, 30000);
  }
})();

/* Presentation enhancement: all writes remain owned by existing form handlers. */
(() => {
 'use strict';
 document.addEventListener('DOMContentLoaded', () => {
  const body=document.querySelector('.seller-body');
  if(!body)return;
  const desktop=matchMedia('(min-width:961px)'), toggle=body.querySelector('[data-seller-collapse]');
  const key='weevcrafts.seller.sidebar-collapsed';let collapsed=false;
  try{collapsed=localStorage.getItem(key)==='true';}catch{}
  const tooltip=document.createElement('div');tooltip.className='seller-rail-tooltip';tooltip.hidden=true;tooltip.role='tooltip';tooltip.id='seller-rail-tooltip';body.append(tooltip);
  function hideTip(){tooltip.hidden=true;body.querySelectorAll('[aria-describedby="seller-rail-tooltip"]').forEach(link=>link.removeAttribute('aria-describedby'));}
  function render(){body.classList.toggle('seller-rail',collapsed&&desktop.matches);hideTip();if(toggle){toggle.setAttribute('aria-expanded',String(!collapsed));toggle.setAttribute('aria-label',collapsed?'Expand sidebar':'Collapse sidebar');}window.dispatchEvent(new Event('resize'));}
  toggle?.addEventListener('click',()=>{collapsed=!collapsed;try{localStorage.setItem(key,String(collapsed));}catch{}render();});
  desktop.addEventListener('change',()=>{if(desktop.matches&&body.querySelector('.seller-sidebar.is-open'))body.querySelector('.seller-sidebar-close')?.click();render();});
  function showTip(link){if(!body.classList.contains('seller-rail'))return;hideTip();const rect=link.getBoundingClientRect();tooltip.textContent=link.dataset.tooltip;tooltip.hidden=false;tooltip.style.left=(rect.right+12)+'px';tooltip.style.top=Math.min(innerHeight-tooltip.offsetHeight-8,Math.max(8,rect.top))+'px';link.setAttribute('aria-describedby',tooltip.id);}
  body.querySelectorAll('[data-tooltip]').forEach(link=>{
   const show=()=>showTip(link);
   link.addEventListener('mouseenter',show);link.addEventListener('focus',show);link.addEventListener('mouseleave',()=>{if(document.activeElement!==link)hideTip();});link.addEventListener('blur',hideTip);
  });
  document.addEventListener('keydown',event=>{if(event.key==='Escape')hideTip();});
  window.addEventListener('scroll',()=>{const focused=body.querySelector('[data-tooltip]:focus');if(focused&&body.classList.contains('seller-rail'))showTip(focused);else hideTip();},true);render();
  body.querySelectorAll('[data-dropzone]').forEach(zone=>{
   if(zone.closest('[data-media-upload]'))return;
   const input=zone.querySelector('input[type=file]');if(!input)return;
   const files=document.createElement('span');files.className='seller-upload-files';files.role='status';zone.append(files);
   input.addEventListener('change',()=>{files.textContent=Array.from(input.files,file=>file.name).join(', ');});
   zone.addEventListener('dragover',event=>{event.preventDefault();zone.classList.add('is-dragging');});
   zone.addEventListener('dragleave',()=>zone.classList.remove('is-dragging'));
   zone.addEventListener('drop',event=>{event.preventDefault();zone.classList.remove('is-dragging');if(event.dataTransfer.files.length){input.files=event.dataTransfer.files;input.dispatchEvent(new Event('change',{bubbles:true}));}});
  });
  const profile=body.querySelector('[data-store-profile]');
  if(profile){
   const set=(name,value)=>{const target=body.querySelector('[data-preview-'+name+']');if(target)target.textContent=value;};
   const update=()=>{const name=profile.elements.display_name.value;set('name',name);set('studio',name);set('location',profile.elements.public_location.value);set('story',profile.elements.public_story.value?'Added':'Not added');set('portrait',profile.elements.image_file.files.length||profile.elements.image_url.value?'Added':'Not added');};
   profile.addEventListener('input',update);profile.addEventListener('change',update);update();
  }

  // Seller Studio 6-Step Craft-Aware Wizard, Chart Tooltips, Pickup Dialogs, Bulk Actions & Toggles
  const wizard = document.querySelector('[data-product-builder][data-category-schemas]');
  if (wizard) {
    wizard.dataset.wizardReady = 'true';
    const panes = Array.from(wizard.querySelectorAll('[data-product-step]'));
    const tabs = Array.from(wizard.querySelectorAll('[data-product-step-tab]'));
    const nextBtn = wizard.querySelector('[data-product-next]');
    const prevBtn = wizard.querySelector('[data-product-prev]');
    const catSelect = wizard.elements.namedItem('category_slug');
    const typePills = wizard.querySelector('[data-product-type-pills]');
    const attrGrid = wizard.querySelector('[data-craft-attributes-grid]');
    const parcelSelect = wizard.querySelector('[data-listing-parcel-select]');
    const customParcel = wizard.querySelector('[data-custom-parcel-fields]');
    const reviewBtn = wizard.querySelector('[data-studio-submit-review]');
    let schemas = [];
    try { schemas = JSON.parse(wizard.dataset.categorySchemas || '[]'); } catch {}
    let savedAttrs = {};
    try { savedAttrs = JSON.parse(wizard.dataset.savedCraftAttrs || '{}') || {}; } catch {}
    let savedType = wizard.dataset.savedProductType || '';
    let stepIndex = 1;

    function clearStepError(el) {
      const id = el.dataset.uiError;
      if (id) document.getElementById(id)?.remove();
      el.removeAttribute('aria-invalid');
      delete el.dataset.uiError;
    }

    function validateStep(idx) {
      const pane = panes.find(p => Number(p.dataset.productStep) === idx);
      if (!pane) return true;
      let firstInvalid = null;
      Array.from(pane.querySelectorAll('input, select, textarea')).forEach(field => {
        if (field.form !== wizard || !field.willValidate || field.disabled) return;
        clearStepError(field);
        if (field.checkValidity()) return;
        const msg = document.createElement('span');
        msg.className = 'ui-field-error';
        msg.id = 'sr-err-' + field.name + '-' + Date.now();
        msg.textContent = field.validity.valueMissing ? 'Complete this required field to continue.' : field.validationMessage;
        field.dataset.uiError = msg.id;
        field.setAttribute('aria-invalid', 'true');
        field.insertAdjacentElement('afterend', msg);
        if (!firstInvalid) firstInvalid = field;
      });
      if (firstInvalid) {
        const det = firstInvalid.closest('details');
        if (det) det.open = true;
        firstInvalid.focus();
        firstInvalid.scrollIntoView({ block: 'center', behavior: 'instant' });
        return false;
      }
      return true;
    }

    function updateSummary() {
      const setRev = (k, v) => {
        const el = wizard.querySelector('[data-rev="' + k + '"]');
        if (el) el.textContent = v || '—';
      };
      setRev('name', wizard.elements.namedItem('name')?.value);
      const catOpt = catSelect?.selectedOptions?.[0]?.textContent || '';
      const activeType = wizard.querySelector('input[name="product_type"]:checked')?.value || '';
      setRev('category', [catOpt, activeType].filter(Boolean).join(' · '));
      const pVal = wizard.elements.namedItem('price_rupees')?.value;
      if (pVal) setRev('price', '₹' + pVal);
      setRev('stock', wizard.elements.namedItem('initial_stock')?.value);
      const savedRows = document.querySelectorAll('#product-variants [data-variant-row]').length;
      const stagedRows = wizard.querySelectorAll('[data-draft-variant-list] [data-draft-variant-row]').length;
      if (savedRows > 0) {
        setRev('variants', savedRows + (savedRows === 1 ? ' active option' : ' active options'));
      } else if (stagedRows > 0) {
        setRev('variants', (stagedRows + 1) + ' options staged');
      } else {
        const initName = wizard.elements.namedItem('initial_variant_name')?.value?.trim();
        setRev('variants', initName || '1 default option');
      }
      const preparation = wizard.elements.namedItem('preparation_days');
      setRev('preparation', preparation?.value !== '' ? preparation?.selectedOptions[0]?.textContent : 'Not specified');
      const retChoice = wizard.querySelector('input[name="returnable"]:checked')?.value === '1';
      const retDays = wizard.elements.namedItem('return_window_days')?.value || '7';
      setRev('returns', retChoice ? ('Returnable (' + retDays + ' days after delivery)') : 'Non-returnable (final sale)');
      const wt = wizard.elements.namedItem('shipping_weight_g')?.value;
      setRev('parcel', parcelSelect?.value === 'default' ? 'Studio default parcel' : (wt ? wt + ' g' : 'Custom measurements'));
    }

    function updateMarginCalc() {
      const price = Number(wizard.elements.namedItem('price_rupees')?.value || 0);
      const cost = Number(wizard.elements.namedItem('cost_price_rupees')?.value || 0);
      const grossEl = wizard.querySelector('[data-calc-gross]');
      const feeEl = wizard.querySelector('[data-calc-fee]');
      const netEl = wizard.querySelector('[data-calc-net]');
      const marginEl = wizard.querySelector('[data-calc-margin]');
      if (!grossEl || !feeEl || !netEl || !marginEl) return;
      const fee = Math.floor(Math.round(price * 100) * 15 / 100) / 100;
      const net = Math.max(0, Math.round((price - fee) * 100) / 100);
      grossEl.textContent = '₹' + price.toFixed(0);
      feeEl.textContent = '-₹' + fee.toFixed(2);
      netEl.textContent = '₹' + net.toFixed(2);
      if (price > 0 && cost > 0) {
        const pct = Math.round(((net - cost) / price) * 100);
        marginEl.textContent = pct + '%';
      } else {
        marginEl.textContent = net > 0 ? '85% after fee' : '—';
      }
    }

    function renderCategoryFields() {
      const slug = catSelect?.value || '';
      const schema = schemas.find(s => s.slug === slug) || schemas[0];
      if (!schema) return;
      if (typePills) {
        const checkedBefore = wizard.querySelector('input[name="product_type"]:checked')?.value || savedType;
        typePills.textContent = '';
        (schema.product_types || []).forEach(ptype => {
          const lbl = document.createElement('label');
          lbl.className = 'sr-pill-choice';
          const inp = document.createElement('input');
          inp.type = 'radio';
          inp.name = 'product_type';
          inp.value = ptype;
          if (checkedBefore && checkedBefore.toLowerCase() === ptype.toLowerCase()) inp.checked = true;
          const span = document.createElement('span');
          span.textContent = ptype;
          lbl.append(inp, span);
          typePills.appendChild(lbl);
        });
      }
      if (attrGrid) {
        attrGrid.querySelectorAll('[name^="craft_attr_"]').forEach(el => {
          const k = el.name.replace('craft_attr_', '');
          if (el.value) savedAttrs[k] = el.value;
        });
        attrGrid.textContent = '';
        (schema.fields || []).forEach(field => {
          const lbl = document.createElement('label');
          lbl.textContent = field.label;
          let ctrl;
          if (field.type === 'select' && Array.isArray(field.options) && field.options.length) {
            ctrl = document.createElement('select');
            const emptyOpt = document.createElement('option');
            emptyOpt.value = '';
            emptyOpt.textContent = 'Select ' + field.label;
            ctrl.appendChild(emptyOpt);
            field.options.forEach(opt => {
              const o = document.createElement('option');
              o.value = opt;
              o.textContent = opt;
              if (savedAttrs[field.key] === opt) o.selected = true;
              ctrl.appendChild(o);
            });
          } else {
            ctrl = document.createElement('input');
            ctrl.value = savedAttrs[field.key] || '';
            if (field.placeholder) ctrl.placeholder = field.placeholder;
          }
          ctrl.name = 'craft_attr_' + field.key;
          lbl.appendChild(ctrl);
          attrGrid.appendChild(lbl);
        });
      }
    }

    function syncParcelMode() {
      if (!parcelSelect || !customParcel) return;
      const isCustom = parcelSelect.value === 'custom';
      customParcel.hidden = !isCustom;
      customParcel.querySelectorAll('input').forEach(inp => {
        inp.required = isCustom;
        inp.disabled = !isCustom;
      });
    }

    const returnWindowRow = wizard.querySelector('[data-return-window-row]');
    function syncReturnPolicy() {
      if (!returnWindowRow) return;
      const retEnabled = wizard.querySelector('input[name="returnable"]:checked')?.value === '1';
      returnWindowRow.hidden = !retEnabled;
      const sel = returnWindowRow.querySelector('select[name="return_window_days"]');
      if (sel) sel.disabled = !retEnabled;
    }

    let wizardDirty = false;
    wizard.addEventListener('input', event => {
      if (event.target.type !== 'file') wizardDirty = true;
    });

    function showStep(n) {
      stepIndex = Math.max(1, Math.min(6, Number(n) || 1));
      panes.forEach(p => { p.hidden = Number(p.dataset.productStep) !== stepIndex; });
      const liveExtras = Array.from(wizard.parentElement?.querySelectorAll('[data-product-step-extra]') || []);
      liveExtras.forEach(extra => {
        const savedReady = !extra.hasAttribute('data-has-saved-product') || extra.dataset.hasSavedProduct === 'true';
        extra.hidden = !savedReady || Number(extra.dataset.productStepExtra) !== stepIndex;
      });
      tabs.forEach(t => {
        const active = Number(t.dataset.productStepTab) === stepIndex;
        t.classList.toggle('is-active', active);
        t.setAttribute('aria-selected', String(active));
        t.tabIndex = active ? 0 : -1;
      });
      if (prevBtn) prevBtn.hidden = stepIndex === 1;
      if (nextBtn) nextBtn.hidden = stepIndex === 6;
      if (reviewBtn) reviewBtn.hidden = stepIndex !== 6;
      if (stepIndex === 6) updateSummary();
    }

    const draftList = wizard.querySelector('[data-draft-variant-list]');
    const draftTpl = wizard.querySelector('[data-draft-variant-template]');
    const addDraftBtn = wizard.querySelector('[data-add-draft-variant]');
    function renumberDraftVariants() {
      if (!draftList) return;
      draftList.querySelectorAll('[data-draft-variant-row]').forEach((row, idx) => {
        const heading = row.querySelector('[data-draft-variant-heading]');
        if (heading) heading.textContent = 'Additional Option #' + (idx + 2);
      });
    }
    addDraftBtn?.addEventListener('click', () => {
      if (!draftList || !draftTpl) return;
      const frag = draftTpl.content.cloneNode(true);
      const priceInput = frag.querySelector('[name="variant_row_price_rupees[]"]');
      const basePrice = wizard.elements.namedItem('price_rupees')?.value;
      if (priceInput && basePrice) priceInput.value = basePrice;
      draftList.appendChild(frag);
      renumberDraftVariants();
      draftList.lastElementChild?.querySelector('input')?.focus();
    });
    draftList?.addEventListener('click', e => {
      const rem = e.target.closest('[data-remove-draft-variant]');
      if (!rem) return;
      rem.closest('[data-draft-variant-row]')?.remove();
      renumberDraftVariants();
    });
    wizard.addEventListener('click', e => {
      const jump = e.target.closest('[data-jump-step]');
      if (!jump) return;
      e.preventDefault();
      showStep(jump.dataset.jumpStep);
      const target = document.getElementById('product-variants');
      target?.scrollIntoView({ block: 'start' });
    });
    document.addEventListener('submit', async event => {
      const vForm = event.target.closest('#product-variants [data-variant-form]');
      if (!vForm || !wizardDirty || vForm.dataset.wizardConfirmed === 'true') return;
      event.preventDefault();
      const proceed = window.WVUI?.confirmAction
        ? await window.WVUI.confirmAction('You have unsaved product changes in the main form. Continue and reload without saving them?', event.submitter, 'Continue without saving', { cancelLabel: 'Stay and save', intent: 'warning' })
        : confirm('You have unsaved product changes in the main form. Continue without saving them?');
      if (proceed) {
        vForm.dataset.wizardConfirmed = 'true';
        vForm.requestSubmit(event.submitter);
        delete vForm.dataset.wizardConfirmed;
      }
    });

    nextBtn?.addEventListener('click', () => {
      if (!validateStep(stepIndex)) return;
      showStep(stepIndex + 1);
    });
    prevBtn?.addEventListener('click', () => showStep(stepIndex - 1));
    tabs.forEach((tab, index) => {
      tab.addEventListener('click', () => showStep(tab.dataset.productStepTab));
      tab.addEventListener('keydown', event => {
        const moves = { ArrowRight: (index + 1) % tabs.length,
          ArrowLeft: (index - 1 + tabs.length) % tabs.length, Home: 0, End: tabs.length - 1 };
        if (!Object.hasOwn(moves, event.key)) return;
        event.preventDefault();
        const target = tabs[moves[event.key]];
        showStep(target.dataset.productStepTab);
        target.focus();
      });
    });
    catSelect?.addEventListener('change', renderCategoryFields);
    parcelSelect?.addEventListener('change', syncParcelMode);
    wizard.querySelectorAll('input[name="returnable"]').forEach(el => el.addEventListener('change', syncReturnPolicy));

    wizard.addEventListener('input', event => {
      if (event.target.type !== 'file') updateMarginCalc();
    });
    wizard.addEventListener('change', updateMarginCalc);

    wizard.addEventListener('ui:invalid', e => {
      const pane = e.target.closest('[data-product-step]');
      if (pane) showStep(pane.dataset.productStep);
    });

    renderCategoryFields();
    syncParcelMode();
    syncReturnPolicy();
    updateMarginCalc();
    const step = new URLSearchParams(location.search).get('step');
    const steps = { basics: 1, photos: 1, details: 2, variants: 3, pricing: 4, shipping: 5, review: 6 };
    const hashStep = location.hash === '#product-variants' ? 3 : 0;
    const variantErr = document.getElementById('variant-error');
    const errorField = wizard.querySelector('[data-server-product-field]');
    const invalid = errorField && wizard.elements.namedItem(errorField.dataset.serverProductField);
    const errorStep = variantErr ? 3 : (invalid?.closest('[data-product-step]')?.dataset.productStep || (errorField?.dataset.serverProductField?.startsWith('variant_') ? 3 : 0));
    showStep(errorStep || hashStep || (wizard.dataset.savedProduct && (steps[step] || Number(step))) || 1);
    if (variantErr) variantErr.focus({ preventScroll: false });
    window.addEventListener('hashchange', () => {
      if (location.hash === '#product-variants' && wizard.dataset.savedProduct) {
        showStep(3);
      }
    });
  }

  // Interactive SVG Chart Hover & Focus Readout
  document.querySelectorAll('[data-sales-chart]').forEach(chart => {
    const readout = chart.closest('.sr-chart-card')?.querySelector('[data-chart-hover-readout]');
    if (!readout) return;
    const setPoint = pt => {
      readout.textContent = `${pt.dataset.pointLabel}: ${pt.dataset.pointValue} · ${pt.dataset.pointOrders}`;
    };
    chart.querySelectorAll('[data-chart-point]').forEach(pt => {
      pt.addEventListener('mouseenter', () => setPoint(pt));
      pt.addEventListener('focus', () => setPoint(pt));
    });
  });

  // Order Accept + Pickup Modal & Reject Order Modal Triggers
  document.addEventListener('click', e => {
    const acceptBtn = e.target.closest('[data-order-accept]');
    if (acceptBtn) {
      const numEl = document.getElementById('pickup-order-number');
      const revEl = document.getElementById('pickup-order-revision');
      const subEl = document.getElementById('pickup-dialog-subtitle');
      if (numEl) numEl.value = acceptBtn.dataset.orderAccept || '';
      if (revEl) revEl.value = acceptBtn.dataset.orderRevision || '0';
      const pickupForm = numEl?.form;
      const verified = pickupForm?.querySelector('[data-verified-pickup]');
      const editable = pickupForm?.querySelector('[data-editable-pickup]');
      const location = acceptBtn.dataset.orderShiprocketPickup || '';
      if (subEl) subEl.textContent = `Order #${acceptBtn.dataset.orderAccept}`;
      if (verified) {
        verified.hidden = !location;
        verified.textContent = location ? `Shiprocket pickup from checkout: ${location}` : '';
      }
      if (editable) {
        editable.hidden = editable.disabled = Boolean(location);
        editable.style.display = location ? 'none' : '';
      }
      if (location) document.getElementById('pickup-edited-flag').value = '0';
      else pickupForm?.dispatchEvent(new Event('change'));
    }
    const rejectBtn = e.target.closest('[data-order-reject]');
    if (rejectBtn) {
      const rNum = document.getElementById('reject-order-number');
      const rRev = document.getElementById('reject-order-revision');
      if (rNum) rNum.value = rejectBtn.dataset.orderReject || '';
      if (rRev) rRev.value = rejectBtn.dataset.orderRevision || '0';
    }
  }, true);

  const pickupForm = document.querySelector('[data-pickup-confirm-form]');
  if (pickupForm) {
    const customBox = pickupForm.querySelector('[data-custom-pickup-fields]');
    const editFlag = document.getElementById('pickup-edited-flag');
    const syncPickupInputs = () => {
      const customSelected = pickupForm.querySelector('[data-pickup-custom-toggle]')?.checked || !pickupForm.querySelector('[data-pickup-preset]');
      if (customBox) {
        customBox.hidden = !customSelected;
        customBox.querySelectorAll('input[name="pickup_contact_name"],input[name="pickup_postal_code"],input[name="pickup_line1"],input[name="pickup_city"],input[name="pickup_state"]').forEach(inp => {
          inp.required = customSelected;
        });
      }
      if (editFlag) editFlag.value = customSelected ? '1' : '0';
    };
    pickupForm.addEventListener('change', syncPickupInputs);
    syncPickupInputs();
  }

  // Bulk Product Selection
  const bulkForm = document.querySelector('[data-bulk-products-form]');
  if (bulkForm) {
    const idsInput = bulkForm.querySelector('[data-bulk-ids-input]');
    const countLabel = bulkForm.querySelector('[data-bulk-count-label]');
    const selectAll = document.querySelector('[data-select-all-products]');
    const boxes = () => Array.from(document.querySelectorAll('[data-product-select]'));
    const syncBulk = () => {
      const chosen = boxes().filter(b => b.checked).map(b => b.value);
      bulkForm.hidden = chosen.length === 0;
      if (idsInput) idsInput.value = chosen.join(',');
      if (countLabel) countLabel.textContent = `${chosen.length} selected`;
    };
    selectAll?.addEventListener('change', () => { boxes().forEach(b => { b.checked = selectAll.checked; }); syncBulk(); });
    document.addEventListener('change', e => { if (e.target.matches('[data-product-select]')) syncBulk(); });
  }

  // Settings GST Toggle & Storefront Copy Link
  document.querySelectorAll('[data-gst-toggle]').forEach(cb => {
    const grp = cb.closest('form')?.querySelector('[data-gstin-group]');
    const inp = grp?.querySelector('input[name="gstin"]');
    if (!grp || !inp) return;
    const sync = () => {
      grp.hidden = !cb.checked;
      inp.disabled = !cb.checked;
      inp.required = cb.checked;
    };
    cb.addEventListener('change', sync);
    sync();
  });

  document.querySelectorAll('[data-copy-link]').forEach(btn => {
    btn.addEventListener('click', async () => {
      const path = btn.dataset.copyLink || '/';
      const full = new URL(path, location.origin).href;
      try {
        await navigator.clipboard.writeText(full);
        btn.textContent = 'Link Copied!';
      } catch {
        btn.textContent = full;
      }
    });
  });
 });
})();
