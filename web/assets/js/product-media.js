document.addEventListener("DOMContentLoaded", function () {
  document.addEventListener("click", function (event) {
    var button = event.target.closest("[data-print-kind]");
    if (!button || button.disabled) return;
    document.body.dataset.printKind = button.dataset.printKind;
    window.print();
    window.setTimeout(function () { delete document.body.dataset.printKind; }, 500);
  });
  var builder = document.querySelector("[data-product-builder]");
  var selector = builder && builder.querySelector('[name="category_slug"]');
  var categoryName = builder && builder.querySelector("[data-category-name]");
  function updateCategoryName() {
    if (!selector || !categoryName) return;
    categoryName.value = selector.options[selector.selectedIndex]?.text || "";
  }
  if (selector) { selector.addEventListener("change", updateCategoryName); updateCategoryName(); }

  document.querySelectorAll("[data-product-media]").forEach(function (panel) {
    var input = panel.querySelector("[data-media-file]");
    var uploadButton = panel.querySelector("[data-media-upload]");
    var status = panel.querySelector("[data-media-status]");
    var selection = panel.querySelector("[data-media-selection]");
    if (!input || !status) return;
    var previewURLs = [];
    var savedDraftURL = '';
    function validateFiles(files) {
      if (files.some(function (file) { return !['image/jpeg', 'image/png', 'image/webp', 'video/mp4', 'video/webm'].includes(file.type); })) {
        status.textContent = 'Choose a JPEG, PNG, WebP, MP4 or WebM file.'; input.focus(); return false;
      }
      if (files.some(function (file) { return file.size <= 0 || file.size > 25 * 1024 * 1024; })) {
        status.textContent = 'Product media must be 25 MB or smaller.'; input.focus(); return false;
      }
      return true;
    }
    function previewFiles() {
      if (!selection) return;
      previewURLs.forEach(function (url) { URL.revokeObjectURL(url); }); previewURLs = [];
      selection.replaceChildren();
      Array.from(input.files || []).forEach(function (file,index) {
        var figure = document.createElement('figure');
        var caption = document.createElement('figcaption');
        var supported=['image/jpeg','image/png','image/webp','video/mp4','video/webm'].includes(file.type);
        caption.textContent = file.name + ' · ' + (file.size / 1024 / 1024).toFixed(2) + ' MiB · ' + (supported?'Selected':'Unsupported type');
        if(!supported || index>=6 || file.size>10*1024*1024){figure.append(caption);selection.append(figure);return;}
        var preview = document.createElement(file.type.startsWith("video/") ? "video" : "img");
        preview.className = "product-media-square";
        if (preview.tagName === "VIDEO") {preview.controls = true;preview.preload='metadata';}
        else preview.alt = "Selected product image preview";
        preview.src = URL.createObjectURL(file);
        previewURLs.push(preview.src);
        figure.append(preview, caption); selection.appendChild(figure);
      });
    }
    input.addEventListener("change", previewFiles);
    var dropzone = panel.querySelector("[data-media-drop]");
    if (dropzone) {
      ["dragenter", "dragover"].forEach(function (name) { dropzone.addEventListener(name, function (event) { event.preventDefault(); dropzone.classList.add("is-dragging"); }); });
      ["dragleave", "drop"].forEach(function (name) { dropzone.addEventListener(name, function (event) { event.preventDefault(); dropzone.classList.remove("is-dragging"); }); });
      dropzone.addEventListener("drop", function (event) { if (!input.disabled && event.dataTransfer?.files) { input.files = event.dataTransfer.files; input.dispatchEvent(new Event("change", { bubbles: true })); } });
    }

    async function uploadFile(file, productID) {
      async function responseError(response, fallback) {
        try {
          var payload = await response.json();
          return payload.error?.message || payload.message || fallback;
        } catch (error) {
          return fallback;
        }
      }
      var headers = { "Content-Type": "application/json", "X-CSRF-Token": panel.dataset.csrfToken };
      status.textContent = "Preparing secure media upload...";
      var prepare = await fetch("/api/v1/seller/products/media-url", { method: "POST", credentials: "same-origin", headers: headers, body: JSON.stringify({ product_id: Number(productID), content_type: file.type, byte_size: file.size }) });
      var prepared = await prepare.json();
      if (!prepare.ok || !prepared.data) throw new Error("Media upload could not be prepared.");
      var mediaID = Number(prepared.data.id);
      try {
        status.textContent = "Uploading " + file.name + "...";
        var stored = await fetch(prepared.data.upload_url, { method: "PUT", credentials: "same-origin", headers: { "Content-Type": file.type, "X-CSRF-Token": panel.dataset.csrfToken }, body: file });
        if (!stored.ok) throw new Error(await responseError(stored, "Media could not be stored. Check the storage connection and try again."));
        status.textContent = "Verifying " + file.name + "...";
        var done = await fetch("/api/v1/seller/products/media-finalize", { method: "POST", credentials: "same-origin", headers: headers, body: JSON.stringify({ media_id: mediaID }) });
        var finalized = await done.json();
        if (!done.ok || !finalized.data) throw new Error(await responseError(done, "Uploaded media did not pass verification."));
      } catch (error) {
        await fetch("/api/v1/seller/products/media-delete", { method: "POST", credentials: "same-origin", headers: headers, body: JSON.stringify({ media_id: mediaID }) }).catch(function () {});
        throw error;
      }
    }

    if (builder && panel.dataset.productId === "") {
      builder.addEventListener("submit", async function (event) {
        if (!input.files?.length) return;
        event.preventDefault();
        if (savedDraftURL) { window.location.assign(savedDraftURL); return; }
        updateCategoryName();
        var files = Array.from(input.files);
        if (!validateFiles(files)) return;
        var submit = builder.querySelector('[type="submit"]');
        submit.disabled = true;
        builder.dataset.saving = 'true'; window.WVUI.busy(submit, true); panel.setAttribute('aria-busy', 'true');
        try {
          status.textContent = "Saving product draft...";
          var response = await fetch(builder.action, { method: "POST", body: new FormData(builder), credentials: "same-origin" });
          var match = response.url.match(/\/seller-admin\/products\/(\d+)\/edit/);
          if (!response.ok || !match) throw new Error("Product draft could not be saved. Review the listing details and try again.");
          savedDraftURL = response.url;
          for (var index = 0; index < files.length; index++) await uploadFile(files[index], match[1]);
          window.location.assign(response.url);
        } catch (error) {
          status.textContent = error.message || "Media upload failed. Please try again.";
          if (savedDraftURL) {
            status.append(' Your product draft is saved. Open it to review uploaded files and add the remaining media. ');
            var link = document.createElement('a'); link.href = savedDraftURL; link.textContent = 'Open saved draft'; status.append(link);
            // The product already exists. Never offer a second create submission.
            submit.textContent = 'Open saved draft'; builder.dataset.discarded = 'true';
          }
          submit.disabled = false;
          delete builder.dataset.saving;
        } finally {
          window.WVUI.busy(submit, false); panel.removeAttribute('aria-busy');
        }
      });
    }
    if (uploadButton) uploadButton.addEventListener("click", async function () {
      var files = Array.from(input.files || []);
      var productID = panel.dataset.productId;
      if (!files.length || !productID) { status.textContent = "Save this product draft before uploading images."; input.focus(); return; }
      if (!validateFiles(files)) return;
      uploadButton.disabled = true;
      input.disabled=true;
      window.WVUI.busy(uploadButton, true); panel.setAttribute('aria-busy', 'true');
      try { for (var index = 0; index < files.length; index++) {
        await uploadFile(files[index], productID);
        // Only retry files that have not already been finalized.
        var remaining = new DataTransfer();
        files.slice(index + 1).forEach(function(file) { remaining.items.add(file); });
        input.files=remaining.files; previewFiles();
      } status.textContent = files.length === 1 && files[0].type.startsWith("video/") ? "Product video saved." : files.length === 1 ? "Product image saved." : "Product media saved."; window.setTimeout(function () { window.location.reload(); }, 1000); }
      catch (error) { status.textContent = error.message || "Media upload failed. Please try again."; }
      finally { uploadButton.disabled = false; input.disabled=false; window.WVUI.busy(uploadButton, false); panel.removeAttribute('aria-busy'); }
    });
    panel.querySelectorAll("[data-media-delete]").forEach(function (button) {
      button.addEventListener("click", async function () {
        if (!await window.WVUI.confirmAction("Remove this product media? Removal from a published listing requires approval.", button, "Remove media", {intent:'danger'})) return;
        button.disabled = true; status.textContent = "Removing product image...";
        try {
          var result = await fetch("/api/v1/seller/products/media-delete", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json", "X-CSRF-Token": panel.dataset.csrfToken }, body: JSON.stringify({ media_id: Number(button.dataset.mediaId) }) }).then(function (response) { return response.json(); });
          if (!result.data) throw new Error("Image could not be removed.");
          if (result.data.status === "removal_in_review") {
            status.textContent = "Removal sent for review. This file stays on the listing until approval.";
            return;
          }
          window.location.reload();
        } catch (error) { status.textContent = error.message || "Media removal failed."; button.disabled = false; }
      });
    });
  });

  // Seller Studio Step 1 Media Dropzone: Compression, Auto-Draft, Progress, Retry, Reorder & Cover selection.
  document.querySelectorAll("[data-media-upload]").forEach(function (stage) {
    if (stage.dataset.studioMediaBound === "true") return;
    stage.dataset.studioMediaBound = "true";
    var form = stage.closest("form");
    var fileInput = stage.querySelector("[data-media-file]");
    var cameraInput = stage.querySelector("[data-media-camera]");
    var dropzone = stage.querySelector("[data-dropzone]");
    var progressBox = stage.querySelector("[data-media-progress]");
    var gallery = stage.querySelector("[data-media-gallery]");
    var autosaveUrl = form && form.dataset.autosaveUrl ? form.dataset.autosaveUrl : "/api/v1/seller/products/autosave";
    var uploadUrl = stage.dataset.uploadUrl || "/api/v1/seller/products/media-url";
    var finalizeUrl = stage.dataset.uploadFinalize || "/api/v1/seller/products/media-finalize";
    var deleteUrl = stage.dataset.uploadDelete || "/api/v1/seller/products/media-delete";
    var reorderUrl = stage.dataset.uploadReorder || "/api/v1/seller/products/media-reorder";
    var primaryUrl = stage.dataset.uploadPrimary || "/api/v1/seller/products/media-primary";

    function csrfToken() {
      var tok = form && form.querySelector('input[name="csrf_token"]');
      return tok ? tok.value : "";
    }

    function currentProductID() {
      return Number(stage.dataset.mediaProduct || (form && form.dataset.savedProduct) || 0);
    }

    function setProductID(id, stock, variantID) {
      stage.dataset.mediaProduct = String(id);
      if (form) {
        form.dataset.savedProduct = String(id);
        var stockBefore = form.elements.namedItem("initial_stock_before");
        if (stockBefore && Number.isInteger(stock)) stockBefore.value = String(stock);
        var stockVariant = form.elements.namedItem("initial_stock_variant");
        if (stockVariant && variantID) stockVariant.value = variantID;
        if (!form.action.includes("/edit")) {
          form.action = "/seller-admin/products/" + id + "/edit";
        }
      }
      var statusBadge = document.querySelector("[data-autosave-status]");
      if (statusBadge) statusBadge.textContent = "Draft saved (#" + id + ")";
      void syncVariantsSectionAfterAutosave(id);
    }

    async function syncVariantsSectionAfterAutosave(id) {
      try {
        var res = await fetch("/seller-admin/products/" + encodeURIComponent(id) + "/edit?step=3", {
          credentials: "same-origin",
          headers: { Accept: "text/html" }
        });
        if (!res.ok) return;
        var doc = new DOMParser().parseFromString(await res.text(), "text/html");
        var freshSection = doc.getElementById("product-variants");
        var currentSection = document.getElementById("product-variants");
        if (freshSection && currentSection) {
          var stepNow = form?.querySelector('[data-product-step="3"]');
          var onVariantsStep = stepNow && !stepNow.hidden;
          freshSection.hidden = !onVariantsStep;
          currentSection.replaceWith(freshSection);
          window.WVUI?.enhance?.(freshSection);
        }
        var unsavedBox = form?.querySelector("[data-unsaved-primary-option]");
        if (unsavedBox) unsavedBox.hidden = true;
        var draftBox = form?.querySelector("[data-draft-variants]");
        if (draftBox) {
          draftBox.querySelectorAll("input, select, textarea").forEach(function (el) { el.disabled = true; });
          draftBox.hidden = true;
        }
      } catch (_) {}
    }

    var draftPromise = null;
    var uploadsInProgress = 0;
    form?.addEventListener("submit", function (event) {
      if (!uploadsInProgress) return;
      event.preventDefault();
      event.stopImmediatePropagation();
      if (progressBox) progressBox.scrollIntoView({block: "nearest"});
    }, true);

    async function ensureProductDraft() {
      var id = currentProductID();
      if (id > 0) return id;
      if (draftPromise) return draftPromise;
      var attrs = {};
      if (form) {
        form.querySelectorAll('[name^="craft_attr_"]').forEach(function (el) {
          if (el.value && el.value.trim()) attrs[el.name.replace("craft_attr_", "")] = el.value.trim();
        });
      }
      var ptypeEl = form && form.querySelector('input[name="product_type"]:checked');
      var prepRaw = form?.elements.namedItem("preparation_days")?.value;
      var retChecked = form?.querySelector('input[name="returnable"]:checked');
      var retWinRaw = form?.elements.namedItem("return_window_days")?.value;
      var payload = {
        product_id: 0,
        name: form?.elements.namedItem("name")?.value || "",
        category_slug: form?.elements.namedItem("category_slug")?.value || "",
        product_type: ptypeEl ? ptypeEl.value : "",
        craft_attributes: attrs,
        sku: form?.elements.namedItem("sku")?.value || "",
        description: form?.elements.namedItem("description")?.value || "",
        price_rupees: form?.elements.namedItem("price_rupees")?.value || "1",
        initial_stock: form?.elements.namedItem("initial_stock")?.value || "0",
        initial_variant_name: form?.elements.namedItem("initial_variant_name")?.value || "",
        initial_variant_attributes: (function () {
          var va = {};
          var vc = form?.elements.namedItem("initial_variant_color")?.value?.trim();
          var vs = form?.elements.namedItem("initial_variant_size")?.value?.trim();
          if (vc) va.color = vc;
          if (vs) va.size = vs;
          return va;
        })(),
        variants: (function () {
          var rows = [];
          form?.querySelectorAll("[data-draft-variant-row]").forEach(function (row) {
            if (row.closest("template")) return;
            var vName = row.querySelector('[name="variant_row_name[]"]')?.value?.trim() || "";
            var vColor = row.querySelector('[name="variant_row_color[]"]')?.value?.trim() || "";
            var vSize = row.querySelector('[name="variant_row_size[]"]')?.value?.trim() || "";
            var vSku = row.querySelector('[name="variant_row_sku[]"]')?.value?.trim() || "";
            var vPrice = row.querySelector('[name="variant_row_price_rupees[]"]')?.value?.trim() || "";
            var vComp = row.querySelector('[name="variant_row_compare_at_rupees[]"]')?.value?.trim() || "";
            var vCost = row.querySelector('[name="variant_row_cost_price_rupees[]"]')?.value?.trim() || "";
            var vStock = row.querySelector('[name="variant_row_initial_stock[]"]')?.value?.trim() || "0";
            if (!vName && !vColor && !vSize && !vSku && !vPrice) return;
            var va = {};
            if (vColor) va.color = vColor;
            if (vSize) va.size = vSize;
            rows.push({
              name: vName, sku: vSku, price_rupees: vPrice, compare_at_rupees: vComp,
              cost_price_rupees: vCost, initial_stock: vStock, attributes: va
            });
          });
          return rows;
        })()
      };
      if (prepRaw !== undefined && prepRaw !== "" && Number.isInteger(Number(prepRaw))) {
        payload.preparation_days = Number(prepRaw);
      }
      if (retChecked) {
        payload.returnable = retChecked.value === "1";
        if (payload.returnable && retWinRaw && Number.isInteger(Number(retWinRaw))) {
          payload.return_window_days = Number(retWinRaw);
        }
      }
      draftPromise = (async function () {
        var res = await fetch(autosaveUrl, {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken() },
          body: JSON.stringify(payload)
        });
        var data = await res.json().catch(function () { return {}; });
        if (!res.ok || !data.data || !data.data.product_id) {
          throw new Error((data.error && data.error.message) || "Save your title and category or click Save product draft first.");
        }
        setProductID(data.data.product_id, data.data.stock, data.data.variant_id);
        return data.data.product_id;
      })();
      try {
        return await draftPromise;
      } finally {
        draftPromise = null;
      }
    }

    function compressImageIfNeeded(file) {
      return new Promise(function (resolve) {
        if (!file || !/^image\/(jpeg|png|webp)$/.test(file.type) || file.size <= 450 * 1024) {
          resolve(file);
          return;
        }
        var img = new Image();
        var objUrl = URL.createObjectURL(file);
        img.onload = function () {
          URL.revokeObjectURL(objUrl);
          var maxDim = 1600;
          var w = img.width, h = img.height;
          if (w <= maxDim && h <= maxDim && file.size <= 900 * 1024) {
            resolve(file);
            return;
          }
          var scale = Math.min(1, maxDim / Math.max(w, h));
          var canvas = document.createElement("canvas");
          canvas.width = Math.max(1, Math.round(w * scale));
          canvas.height = Math.max(1, Math.round(h * scale));
          var ctx = canvas.getContext("2d");
          if (!ctx) { resolve(file); return; }
          ctx.drawImage(img, 0, 0, canvas.width, canvas.height);
          var targetType = file.type === "image/png" ? "image/png" : "image/jpeg";
          canvas.toBlob(function (blob) {
            if (blob && blob.size > 0 && blob.size < file.size) {
              resolve(new File([blob], file.name, { type: targetType }));
            } else {
              resolve(file);
            }
          }, targetType, 0.86);
        };
        img.onerror = function () { URL.revokeObjectURL(objUrl); resolve(file); };
        img.src = objUrl;
      });
    }

    function uploadBytesWithProgress(targetUrl, bytesFile, onProgress) {
      return new Promise(function (resolve, reject) {
        var xhr = new XMLHttpRequest();
        xhr.open("PUT", targetUrl, true);
        xhr.withCredentials = true;
        xhr.setRequestHeader("Content-Type", bytesFile.type);
        xhr.setRequestHeader("X-CSRF-Token", csrfToken());
        xhr.upload.onprogress = function (e) {
          if (e.lengthComputable && typeof onProgress === "function") {
            onProgress(Math.round((e.loaded / e.total) * 100));
          }
        };
        xhr.onload = function () {
          if (xhr.status >= 200 && xhr.status < 300) resolve();
          else reject(new Error("Upload failed (" + xhr.status + ")"));
        };
        xhr.onerror = function () { reject(new Error("Network interruption during upload")); };
        xhr.send(bytesFile);
      });
    }

    function appendGalleryTile(record) {
      if (!gallery || !record || !record.id) return;
      var wrap = document.createElement("div");
      wrap.className = "sr-media-thumb";
      wrap.dataset.mediaItem = String(record.id);
      var previewURL = "/media/products/" + encodeURIComponent(record.id) + "/preview";
      if ((record.content_type || "").startsWith("video/")) {
        var vid = document.createElement("video");
        vid.src = previewURL;
        vid.preload = "metadata";
        vid.muted = true;
        vid.playsInline = true;
        wrap.appendChild(vid);
      } else {
        var im = document.createElement("img");
        im.src = previewURL;
        im.alt = "Uploaded product media";
        im.width = 120;
        im.height = 120;
        wrap.appendChild(im);
      }
      if (record.is_primary) {
        var b = document.createElement("span");
        b.className = "sr-cover-badge";
        b.textContent = "Cover";
        wrap.appendChild(b);
      }
      var actions = document.createElement("div");
      actions.className = "sr-media-actions";
      if (!(record.content_type || "").startsWith("video/") && !record.is_primary) {
        var coverBtn = document.createElement("button");
        coverBtn.type = "button";
        coverBtn.className = "sr-media-btn";
        coverBtn.dataset.mediaPrimary = String(record.id);
        coverBtn.textContent = "★ Cover";
        actions.appendChild(coverBtn);
      }
      var leftBtn = document.createElement("button");
      leftBtn.type = "button";
      leftBtn.className = "sr-media-btn";
      leftBtn.dataset.mediaMove = "left";
      leftBtn.dataset.mediaId = String(record.id);
      leftBtn.textContent = "←";
      var rightBtn = document.createElement("button");
      rightBtn.type = "button";
      rightBtn.className = "sr-media-btn";
      rightBtn.dataset.mediaMove = "right";
      rightBtn.dataset.mediaId = String(record.id);
      rightBtn.textContent = "→";
      var delBtn = document.createElement("button");
      delBtn.type = "button";
      delBtn.className = "sr-media-btn danger";
      delBtn.dataset.mediaDelete = String(record.id);
      delBtn.textContent = "×";
      actions.append(leftBtn, rightBtn, delBtn);
      wrap.appendChild(actions);
      gallery.appendChild(wrap);
      if (!(record.content_type || "").startsWith("video/")) {
        var optionCount = gallery.querySelectorAll("[data-media-item]").length;
        document.querySelectorAll("select[data-variant-media-select]").forEach(function (sel) {
          if (sel.querySelector('option[value="' + String(record.id) + '"]')) return;
          var opt = document.createElement("option");
          opt.value = String(record.id);
          opt.textContent = "Photo " + optionCount + (record.is_primary ? " (Cover)" : "");
          sel.appendChild(opt);
        });
      }
    }

    async function processSingleFile(rawFile) {
      var row = document.createElement("div");
      row.className = "sr-upload-row";
      var label = document.createElement("span");
      label.textContent = rawFile.name;
      var bar = document.createElement("progress");
      bar.max = 100;
      bar.value = 5;
      var state = document.createElement("small");
      state.textContent = "Preparing...";
      row.append(label, bar, state);
      progressBox?.appendChild(row);

      async function attempt() {
        uploadsInProgress++;
        try {
          await upload();
        } finally {
          uploadsInProgress--;
        }
      }

      async function upload() {
        state.textContent = "Optimizing...";
        var optimized = await compressImageIfNeeded(rawFile);
        var pid = await ensureProductDraft();
        state.textContent = "Allocating...";
        var prepRes = await fetch(uploadUrl, {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken() },
          body: JSON.stringify({ product_id: pid, content_type: optimized.type, byte_size: optimized.size })
        });
        var prepJson = await prepRes.json().catch(function () { return {}; });
        if (!prepRes.ok || !prepJson.data) {
          throw new Error((prepJson.error && prepJson.error.message) || "Upload preparation rejected");
        }
        await uploadBytesWithProgress(prepJson.data.upload_url, optimized, function (pct) {
          bar.value = pct;
          state.textContent = pct + "%";
        });
        state.textContent = "Finalizing...";
        var finRes = await fetch(finalizeUrl, {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken() },
          body: JSON.stringify({ media_id: prepJson.data.id })
        });
        var finJson = await finRes.json().catch(function () { return {}; });
        if (!finRes.ok || !finJson.data) {
          throw new Error((finJson.error && finJson.error.message) || "Verification failed");
        }
        bar.value = 100;
        appendGalleryTile(finJson.data);
        row.remove();
      }

      try {
        await attempt();
      } catch (err) {
        state.textContent = err.message || "Failed";
        row.classList.add("is-error");
        var retry = document.createElement("button");
        retry.type = "button";
        retry.className = "seller-button outline sr-btn-sm";
        retry.textContent = "Retry";
        retry.addEventListener("click", function () {
          retry.remove();
          row.classList.remove("is-error");
          bar.value = 10;
          attempt().catch(function (e2) {
            state.textContent = e2.message || "Failed";
            row.classList.add("is-error");
            row.appendChild(retry);
          });
        });
        row.appendChild(retry);
      }
    }

    function handleFiles(fileList) {
      Array.from(fileList || []).slice(0, 8).forEach(function (file) {
        processSingleFile(file);
      });
    }

    fileInput?.addEventListener("change", function () {
      if (fileInput.files && fileInput.files.length) {
        handleFiles(fileInput.files);
        fileInput.value = "";
      }
    });
    cameraInput?.addEventListener("change", function () {
      if (cameraInput.files && cameraInput.files.length) {
        handleFiles(cameraInput.files);
        cameraInput.value = "";
      }
    });
    if (dropzone) {
      dropzone.addEventListener("keydown", function (event) {
        if (event.target === dropzone && (event.key === "Enter" || event.key === " ")) {
          event.preventDefault();
          fileInput?.click();
        }
      });
      dropzone.addEventListener("dragover", function (e) { e.preventDefault(); dropzone.classList.add("is-dragging"); });
      dropzone.addEventListener("dragleave", function () { dropzone.classList.remove("is-dragging"); });
      dropzone.addEventListener("drop", function (e) {
        e.preventDefault();
        dropzone.classList.remove("is-dragging");
        if (e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files.length) {
          handleFiles(e.dataTransfer.files);
        }
      });
    }

    gallery?.addEventListener("click", async function (e) {
      var delBtn = e.target.closest("[data-media-delete]");
      var coverBtn = e.target.closest("[data-media-primary]");
      var moveBtn = e.target.closest("[data-media-move]");
      var pid = currentProductID();

      if (delBtn) {
        var mid = Number(delBtn.dataset.mediaDelete);
        delBtn.disabled = true;
        var res = await fetch(deleteUrl, {
          method: "POST", credentials: "same-origin",
          headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken() },
          body: JSON.stringify({ media_id: mid })
        });
        if (res.ok) {
          delBtn.closest("[data-media-item]")?.remove();
        } else {
          delBtn.disabled = false;
        }
        return;
      }

      if (coverBtn && pid > 0) {
        var coverID = Number(coverBtn.dataset.mediaPrimary);
        var pRes = await fetch(primaryUrl, {
          method: "POST", credentials: "same-origin",
          headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken() },
          body: JSON.stringify({ product_id: pid, media_id: coverID })
        });
        if (pRes.ok) {
          var tile = coverBtn.closest("[data-media-item]");
          gallery.querySelectorAll(".sr-cover-badge").forEach(function (b) { b.remove(); });
          if (tile) {
            var badge = document.createElement("span");
            badge.className = "sr-cover-badge";
            badge.textContent = "Cover";
            tile.appendChild(badge);
            coverBtn.remove();
            gallery.prepend(tile);
          }
        }
        return;
      }

      if (moveBtn && pid > 0) {
        var tileToMove = moveBtn.closest("[data-media-item]");
        if (!tileToMove) return;
        if (moveBtn.dataset.mediaMove === "left" && tileToMove.previousElementSibling) {
          gallery.insertBefore(tileToMove, tileToMove.previousElementSibling);
        } else if (moveBtn.dataset.mediaMove === "right" && tileToMove.nextElementSibling) {
          gallery.insertBefore(tileToMove.nextElementSibling, tileToMove);
        }
        var orderIDs = Array.from(gallery.querySelectorAll("[data-media-item]")).map(function (el) {
          return Number(el.dataset.mediaItem);
        }).filter(function (n) { return n > 0; });
        if (orderIDs.length) {
          await fetch(reorderUrl, {
            method: "POST", credentials: "same-origin",
            headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken() },
            body: JSON.stringify({ product_id: pid, media_ids: orderIDs })
          });
        }
      }
    });
  });
});
