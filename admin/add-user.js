/*
 * Alt8Mail Admin Portal — add-user workbench.
 *
 * A draggable, minimizable, refresh-safe creation flow. The draft lives on the
 * server under the signed-in administrator's preferences, keyed by the active
 * tenant, so it survives a refresh and a different browser. Passwords are
 * never included in the draft.
 */
(function () {
  "use strict";

  var STATE_KEY = "a8m_admin_add_user_state";
  var DRAFT_API = "me/user-draft";
  var current = null;
  var saveTimer = null;
  var drag = null;

  function q(selector) { return document.querySelector(selector); }
  function qa(selector) { return Array.from(document.querySelectorAll(selector)); }
  function store(value) { try { if (value) localStorage.setItem(STATE_KEY, value); else localStorage.removeItem(STATE_KEY); } catch (error) { /* private mode */ } }
  function readState() { try { return localStorage.getItem(STATE_KEY); } catch (error) { return null; } }
  function openState() { return readState() === "open"; }
  function minimizedState() { return readState() === "minimized"; }

  function draftFields() {
    var form = q("#newUserForm");
    if (!form || typeof userFormBody !== "function") return {};
    var body = userFormBody(form);
    delete body.password;
    delete body.passwordConfirm;
    return body;
  }

  function progress() {
    var form = q("#newUserForm");
    if (!form) return { percent: 0, step: "Identity" };
    var name = form.querySelector('[data-user-field="name"]')?.value.trim();
    var username = form.querySelector('[data-user-field="username"]')?.value.trim();
    var domain = form.querySelector('[data-user-field="domain"]')?.value.trim();
    var filled = [name, username, domain].filter(Boolean).length;
    var percent = Math.round((filled / 3) * 100);
    var step = filled < 1 ? "Identity" : filled < 3 ? "Mailbox address" : "Access and review";
    return { percent: percent, step: step };
  }

  function fieldsProgress(fields) {
    if (!fields) return 0;
    var filled = [fields.name, fields.username, fields.domain].filter(function (value) { return String(value || "").trim(); }).length;
    return Math.round((filled / 3) * 100);
  }

  function updateProgress() {
    var value = progress();
    var percent = q("#addUserPercent");
    var step = q("#addUserStep");
    var track = q(".modal-progress-track span");
    if (percent) percent.textContent = value.percent + "%";
    if (step) step.textContent = "Draft · " + value.step;
    if (track) track.style.width = value.percent + "%";
    var dockPercent = q("[data-dock-percent]");
    if (dockPercent) dockPercent.textContent = value.percent + "% complete";
  }

  function draftState(message, tone) {
    var node = q("#addUserDraftState");
    if (!node) return;
    node.textContent = message;
    node.dataset.tone = tone || "";
  }

  async function loadDraft() {
    try {
      var data = await api(DRAFT_API);
      return data.draft || null;
    } catch (error) {
      return null;
    }
  }

  function debounceSave() {
    updateProgress();
    draftState("Saving…", "muted");
    clearTimeout(saveTimer);
    saveTimer = setTimeout(persist, 280);
  }

  async function persist() {
    if (!current) return;
    var fields = draftFields();
    if (!Object.keys(fields).some(function (key) { return String(fields[key] || "").trim(); })) {
      draftState("No draft content yet", "muted");
      return;
    }
    try {
      await api(DRAFT_API, { method: "PUT", body: { draft: fields } });
      draftState("Draft saved", "good");
    } catch (error) {
      draftState("Draft not saved", "danger");
    }
  }

  function applyDraft(fields) {
    if (!fields) return;
    Object.keys(fields).forEach(function (key) {
      var input = q('[data-user-field="' + key + '"]');
      if (!input) return;
      if (input.type === "checkbox") input.checked = Boolean(fields[key]);
      else input.value = fields[key] == null ? "" : fields[key];
    });
  }

  function applyDefaults() {
    var role = q('[data-user-field="role"]');
    var status = q('[data-user-field="status"]');
    if (role && !role.value) role.value = "member";
    if (status && !status.value) status.value = "active";
  }

  function markup() {
    return '<div class="modal-scrim" data-add-user-minimize></div>' +
      '<div class="modal-window add-user-workbench" role="dialog" aria-modal="true" aria-labelledby="addUserTitle">' +
      '<header class="modal-head" data-add-user-drag>' +
      '<span class="modal-head-icon">' + icon("users") + '</span>' +
      '<div class="modal-head-copy"><h2 id="addUserTitle">Add a user</h2><p>Create a mailbox. This draft can be minimized and will survive a refresh.</p></div>' +
      '<div class="modal-head-actions"><button class="icon-btn" type="button" data-add-user-minimize aria-label="Minimize add-user window" title="Minimize and keep working">' + icon("minus") + '</button><button class="icon-btn" type="button" data-add-user-minimize aria-label="Close add-user window" title="Close; the draft stays on the server">' + icon("x") + '</button></div>' +
      '</header>' +
      '<div class="modal-progress"><div class="modal-progress-copy"><span id="addUserStep">Draft · Identity</span><span id="addUserPercent">0%</span></div><div class="modal-progress-track"><span></span></div></div>' +
      '<div class="modal-body">' +
      '<div class="modal-tip">' + icon("info", "icon-sm") + '<span>Only verified domains receive a mailbox. The user gets a separate web password and mailbox password; the draft saves everything except the password.</span></div>' +
      '<div class="modal-discard" id="addUserDiscard" hidden><span>' + icon("alert", "icon-sm") + 'Discard this draft?</span><div><button class="btn small secondary" type="button" data-add-user-discard-cancel>Keep</button><button class="btn small danger" type="button" data-add-user-discard-confirm>Discard</button></div></div>' +
      '<form id="newUserForm" autocomplete="off">' +
      '<section class="modal-section"><div class="modal-section-head"><h3>Identity</h3><span>Required</span></div>' + userFormFields({ status: "active" }) + '</section>' +
      '</form>' +
      '<div class="modal-next">' + icon("info", "icon-sm") + '<span>The mailbox is provisioned immediately. Credentials are shown once after creation and are never stored in this draft.</span></div>' +
      '</div>' +
      '<footer class="modal-foot"><span class="modal-foot-note" id="addUserDraftState">Not saved yet</span><div class="modal-foot-actions"><button class="btn secondary" type="button" data-add-user-discard>Discard draft</button><button class="btn secondary" type="button" data-add-user-minimize>Minimize</button><button class="btn primary" id="newUserSubmit" type="button">' + icon("plus") + 'Create user</button></div></footer>' +
      '</div>';
  }

  function render() {
    var root = q("#modalRoot");
    if (!root) return;
    root.innerHTML = markup();
    var form = q("#newUserForm");
    if (form) {
      form.addEventListener("submit", function (event) { event.preventDefault(); submit(); });
      form.addEventListener("input", debounceSave);
      form.addEventListener("change", debounceSave);
    }
    q("#newUserSubmit")?.addEventListener("click", submit);
    qa("[data-add-user-minimize]").forEach(function (button) { button.addEventListener("click", minimize); });
    qa("[data-add-user-discard]").forEach(function (button) {
      button.addEventListener("click", function () {
        var discard = q("#addUserDiscard");
        if (discard) discard.hidden = false;
      });
    });
    q("[data-add-user-discard-cancel]")?.addEventListener("click", function () {
      var discard = q("#addUserDiscard");
      if (discard) discard.hidden = true;
    });
    q("[data-add-user-discard-confirm]")?.addEventListener("click", discard);
    bindDrag();
    bindFocusTrap();
    updateProgress();
    setTimeout(function () { (q('[data-user-field="name"]') || q("#newUserSubmit"))?.focus(); }, 60);
  }

  async function open(options) {
    options = options || {};
    store("open");
    var draft = options.draft !== undefined ? options.draft : await loadDraft();
    current = draft || null;
    q("#dockRoot").innerHTML = "";
    document.body.classList.remove("has-dock");
    render();
    applyDefaults();
    if (typeof loadUserFormDomains === "function") await loadUserFormDomains();
    if (typeof loadOrgUnitOptions === "function") await loadOrgUnitOptions(draft?.fields?.orgUnitId || "");
    if (draft?.fields) {
      applyDraft(draft.fields);
      draftState(draft.updatedAt ? "Draft restored" : "Draft restored", "good");
    }
    updateProgress();
  }

  function minimize() {
    if (!q(".add-user-workbench")) return;
    store("minimized");
    persist();
    var fields = draftFields();
    current = { fields: fields, updatedAt: new Date().toISOString() };
    q("#modalRoot").innerHTML = "";
    renderDock();
  }

  function renderDock() {
    var root = q("#dockRoot");
    if (!root) return;
    var fields = current?.fields || {};
    var label = String(fields.username || "").trim();
    var domain = String(fields.domain || "").trim();
    var email = label && domain ? label + "@" + domain : "New user draft";
    var percent = fieldsProgress(fields);
    root.innerHTML = '<div class="add-user-dock" role="status"><span class="dock-icon">' + icon("users") + '</span><span class="dock-copy"><b>' + escapeHtml(email) + '</b><small>Add user · <span data-dock-percent>' + percent + '% complete</span></small></span><button class="btn small primary" type="button" data-dock-restore>Resume</button><button class="icon-btn" type="button" data-dock-discard aria-label="Discard add-user draft">' + icon("x") + '</button></div>';
    document.body.classList.add("has-dock");
    q("[data-dock-restore]")?.addEventListener("click", function () { open({ draft: current }); });
    q("[data-dock-discard]")?.addEventListener("click", discard);
  }

  async function discard() {
    try { await api(DRAFT_API, { method: "DELETE" }); } catch (error) { /* the local UI still clears */ }
    current = null;
    store(null);
    q("#modalRoot").innerHTML = "";
    q("#dockRoot").innerHTML = "";
    document.body.classList.remove("has-dock");
    clearTimeout(saveTimer);
    if (typeof toast === "function") toast("Add-user draft discarded");
  }

  function emailPreview() {
    var form = q("#newUserForm");
    if (!form) return { username: "", domain: "" };
    return {
      username: String(form.querySelector('[data-user-field="username"]')?.value || "").trim().toLowerCase(),
      domain: String(form.querySelector('[data-user-field="domain"]')?.value || "").trim().toLowerCase()
    };
  }

  async function submit() {
    var form = q("#newUserForm");
    var button = q("#newUserSubmit");
    if (!form || !button) return;
    var parts = emailPreview();
    if (!parts.username || !parts.domain) {
      if (typeof toast === "function") toast("Enter the mailbox name and choose a verified domain", "error");
      (parts.username ? q('[data-user-field="domain"]') : q('[data-user-field="username"]'))?.focus();
      return;
    }
    if (!/^[a-z0-9](?:[a-z0-9._%+-]{0,62}[a-z0-9])?$/.test(parts.username) || parts.username.includes("..") || parts.username.includes("@")) {
      if (typeof toast === "function") toast("Enter only the mailbox name before @", "error");
      q('[data-user-field="username"]')?.focus();
      return;
    }
    var password = String(form.querySelector('[data-user-field="password"]')?.value || "");
    var confirm = String(form.querySelector("[data-password-confirm]")?.value || "");
    if (password) {
      if (password.length < 8) { if (typeof toast === "function") toast("Use a password of at least 8 characters", "error"); return; }
      if (password !== confirm) { if (typeof toast === "function") toast("The passwords do not match", "error"); return; }
    }
    var body = userFormBody(form);
    var quota = body.quotaGb;
    delete body.quotaGb;
    delete body.passwordConfirm;
    body.email = parts.username + "@" + parts.domain;
    delete body.username;
    delete body.domain;
    body.quotaBytes = Number(quota) * 1024 * 1024 * 1024;
    if (typeof body.aliases === "string") body.aliases = body.aliases.split(",").map(function (value) { return value.trim(); }).filter(Boolean);
    if (password) body.password = password;
    else delete body.password;
    button.disabled = true;
    try {
      var data = await api("users", { method: "POST", body: body });
      try { await api(DRAFT_API, { method: "DELETE" }); } catch (error) { /* best effort */ }
      current = null;
      store(null);
      q("#modalRoot").innerHTML = "";
      q("#dockRoot").innerHTML = "";
      document.body.classList.remove("has-dock");
      if (typeof showCredentials === "function") {
        showCredentials("User created", data, data.passwordProvided
          ? "The web password you set is active. The separate mailbox password is shown once."
          : "Share these one-time credentials with the user. The mailbox password is separate from the web password.");
      }
      await loadBootstrap();
      if (state.view === "users" || state.view === "user-detail") {
        await loadUsers();
      } else {
        route();
      }
    } catch (error) {
      if (typeof showError === "function") showError(error);
      button.disabled = false;
    }
  }

  function bindDrag() {
    var handle = q("[data-add-user-drag]");
    var modal = q(".add-user-workbench");
    if (!handle || !modal) return;
    handle.addEventListener("pointerdown", function (event) {
      if (window.matchMedia("(max-width: 720px)").matches) return;
      if (event.target.closest("button, a, input, select, textarea")) return;
      var rect = modal.getBoundingClientRect();
      drag = { x: event.clientX - rect.left, y: event.clientY - rect.top, width: rect.width, height: rect.height };
      modal.style.transform = "none";
      modal.style.left = rect.left + "px";
      modal.style.top = rect.top + "px";
      modal.classList.add("is-dragging");
      handle.setPointerCapture(event.pointerId);
    });
    handle.addEventListener("pointermove", function (event) {
      if (!drag) return;
      var left = Math.max(8, Math.min(event.clientX - drag.x, window.innerWidth - drag.width - 8));
      var top = Math.max(8, Math.min(event.clientY - drag.y, window.innerHeight - drag.height - 8));
      modal.style.left = left + "px";
      modal.style.top = top + "px";
    });
    function end() {
      drag = null;
      modal.classList.remove("is-dragging");
    }
    handle.addEventListener("pointerup", end);
    handle.addEventListener("pointercancel", end);
  }

  function bindFocusTrap() {
    var modal = q(".add-user-workbench");
    if (!modal) return;
    var handler = function (event) {
      if (event.key === "Escape") {
        event.preventDefault();
        minimize();
        return;
      }
      if (event.key !== "Tab") return;
      var focusable = qa('button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), a[href]', modal).filter(function (node) { return node.offsetParent !== null; });
      if (!focusable.length) return;
      var first = focusable[0];
      var last = focusable[focusable.length - 1];
      if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus(); }
      else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
    };
    document.addEventListener("keydown", handler);
    var observer = new MutationObserver(function () {
      if (!q(".add-user-workbench")) {
        document.removeEventListener("keydown", handler);
        observer.disconnect();
      }
    });
    observer.observe(document.body, { childList: true, subtree: true });
  }

  function escapeHtml(value) {
    return String(value == null ? "" : value).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
  }

  async function restore() {
    if (!readState()) return;
    var draft = await loadDraft();
    if (!draft || !draft.fields || !Object.keys(draft.fields).length) {
      store(null);
      return;
    }
    current = draft;
    if (minimizedState()) renderDock();
    else if (openState()) open({ draft: draft });
    else store(null);
  }

  window.A8M_ADD_USER = {
    open: open,
    restore: restore,
    discard: discard,
    minimize: minimize
  };
})();
