/* Organization mail-flow settings: review surface and edit modal. */

const mailFlowState = { settings: null };

function mailFlowSwitch(id, checked, label) {
  return `<button class="switch" type="button" id="${id}" aria-checked="${checked ? "true" : "false"}" aria-label="${esc(label)}"></button>`;
}

function mailFlowAgeParts(seconds) {
  const total = Math.max(0, Number(seconds || 0));
  return { days: Math.floor(total / 86400), hours: Math.floor((total % 86400) / 3600), minutes: Math.floor((total % 3600) / 60) };
}

function mailFlowAgeLabel(seconds) {
  const age = mailFlowAgeParts(seconds);
  if (!age.days && !age.hours && !age.minutes) return "No age limit";
  const parts = [];
  if (age.days) parts.push(`${age.days} day${age.days === 1 ? "" : "s"}`);
  if (age.hours) parts.push(`${age.hours} hour${age.hours === 1 ? "" : "s"}`);
  if (age.minutes) parts.push(`${age.minutes} minute${age.minutes === 1 ? "" : "s"}`);
  return parts.join(" · ");
}

function mailFlowStatus(value, on = "Allowed", off = "Blocked") {
  return `<span class="status ${value ? "good" : "neutral"}"><span class="dot ${value ? "good" : "neutral"}"></span>${esc(value ? on : off)}</span>`;
}

function mailFlowReviewRow(label, value) {
  return `<div class="mailflow-review-row"><span>${esc(label)}</span><b>${value}</b></div>`;
}

async function renderMailFlow() {
  loading("Mail flow");
  try {
    const data = await api("mail-flow/settings");
    mailFlowState.settings = data.settings || {};
    paintMailFlowReview();
  } catch (error) { viewError(error); }
}

function paintMailFlowReview() {
  const settings = mailFlowState.settings || {};
  const replyOn = settings.replyAllProtection !== false;
  const recallOn = settings.messageRecall !== false;
  $("#viewRoot").innerHTML = `<header class="page-head"><div>
      <h1 class="page-title">Mail flow</h1>
      <p class="page-sub"><b>${replyOn ? "Protected" : "Unprotected"}</b> <span>sending controls</span> <span class="sep">·</span> <span>${recallOn ? "Recall available" : "Recall disabled"}</span></p>
    </div>${can("mailflow.manage") ? `<div class="head-actions"><button class="btn primary" type="button" data-mailflow-edit>${icon("sliders")}Edit settings</button></div>` : ""}</header>
    <div class="page-purpose">${icon("info", "icon-sm")}<span>Manage how your organization sends and receives messages. These settings apply to webmail and authenticated SMTP clients.</span></div>
    <div class="mailflow-review-grid">
      <section class="form-section mailflow-review-card">
        <div class="form-section-head"><h2>General</h2><p>Addressing behavior for every mailbox in the organization.</p></div>
        ${mailFlowReviewRow("Plus addressing", mailFlowStatus(settings.plusAddressing !== false, "Allowed", "Blocked"))}
        ${mailFlowReviewRow("Sending from aliases", mailFlowStatus(settings.sendFromAliases !== false, "Allowed", "Primary only"))}
      </section>
      <section class="form-section mailflow-review-card">
        <div class="form-section-head"><h2>Security</h2><p>Submission controls for connected mail clients.</p></div>
        ${mailFlowReviewRow("SMTP AUTH", mailFlowStatus(settings.smtpAuth !== false, "Allowed", "Blocked"))}
        ${mailFlowReviewRow("Webmail delivery", `<span class="status good"><span class="dot good"></span>Always on</span>`)}
      </section>
      <section class="form-section mailflow-review-card">
        <div class="form-section-head"><h2>Reply-all storm protection</h2><p>Block runaway reply-all threads before they overload mailboxes.</p></div>
        ${mailFlowReviewRow("Protection", mailFlowStatus(replyOn, "Enabled", "Disabled"))}
        ${mailFlowReviewRow("Minimum recipients", `<span class="mono">${Number(settings.replyAllMinRecipients || 2500).toLocaleString()}</span>`)}
        ${mailFlowReviewRow("Minimum reply-alls", `<span class="mono">${Number(settings.replyAllMinMessages || 10)} in 10 minutes</span>`)}
        ${mailFlowReviewRow("Block duration", `<span class="mono">${Number(settings.replyAllBlockHours || 6)} hour${Number(settings.replyAllBlockHours || 6) === 1 ? "" : "s"}</span>`)}
      </section>
      <section class="form-section mailflow-review-card">
        <div class="form-section-head"><h2>Message recall</h2><p>Remove messages from internal recipients before they are read, or after when permitted.</p></div>
        ${mailFlowReviewRow("Cloud recall", mailFlowStatus(recallOn, "Enabled", "Disabled"))}
        ${mailFlowReviewRow("Read messages", mailFlowStatus(settings.recallAllowRead !== false, "Recall allowed", "Unread only"))}
        ${mailFlowReviewRow("Recipient alerts", mailFlowStatus(settings.recallAlerts !== false, "Enabled", "Silent"))}
        ${mailFlowReviewRow("Alert scope", esc(settings.recallAlertScope === "read" ? "Read messages only" : "All recalled messages"))}
        ${mailFlowReviewRow("Maximum message age", `<span class="mono">${esc(mailFlowAgeLabel(settings.recallMaxAgeSeconds))}</span>`)}
      </section>
    </div>`;
  $("[data-mailflow-edit]")?.addEventListener("click", openMailFlowEditModal);
}

function mailFlowEditMarkup() {
  const settings = mailFlowState.settings || {};
  const age = mailFlowAgeParts(settings.recallMaxAgeSeconds);
  const disabled = !can("mailflow.manage") ? "disabled" : "";
  return `<div class="modal-tip">${icon("info", "icon-sm")}<span>Changes apply to new submissions and recall requests. Existing queued mail is not rewritten.</span></div>
    <section class="modal-section"><div class="modal-section-head"><h3>General</h3><span>Addressing</span></div>
      <div class="setting"><div class="setting-copy"><b>Allow plus addressing</b><small>Users can receive mail at <code>name+label@domain</code>. When off, those recipients are rejected.</small></div><div class="setting-control">${mailFlowSwitch("flowPlusAddressing", settings.plusAddressing !== false, "Allow plus addressing")}</div></div>
      <div class="setting"><div class="setting-copy"><b>Allow sending from aliases</b><small>When off, only the primary mailbox address can send.</small></div><div class="setting-control">${mailFlowSwitch("flowSendAliases", settings.sendFromAliases !== false, "Allow sending from aliases")}</div></div>
    </section>
    <section class="modal-section"><div class="modal-section-head"><h3>Security</h3><span>Submission</span></div>
      <div class="setting"><div class="setting-copy"><b>Allow SMTP AUTH</b><small>Authenticated external mail clients may submit mail. Webmail continues to work when this is off.</small></div><div class="setting-control">${mailFlowSwitch("flowSmtpAuth", settings.smtpAuth !== false, "Allow SMTP AUTH")}</div></div>
    </section>
    <section class="modal-section"><div class="modal-section-head"><h3>Reply-all storm protection</h3></div>
      <div class="setting"><div class="setting-copy"><b>Enable reply-all storm protection</b><small>Detect repeated high-recipient messages and temporarily stop the sender domain.</small></div><div class="setting-control">${mailFlowSwitch("flowReplyAll", settings.replyAllProtection !== false, "Enable reply-all storm protection")}</div></div>
      <div class="mailflow-fields" id="replyAllFields">
        <label class="field"><span>Minimum recipients (1000–5000)</span><input class="input" id="flowMinRecipients" type="number" min="1000" max="5000" value="${Number(settings.replyAllMinRecipients || 2500)}" ${disabled}></label>
        <label class="field"><span>Minimum reply-alls (2–20)</span><input class="input" id="flowMinMessages" type="number" min="2" max="20" value="${Number(settings.replyAllMinMessages || 10)}" ${disabled}></label>
        <label class="field"><span>Block duration (1–24 hours)</span><input class="input" id="flowBlockHours" type="number" min="1" max="24" value="${Number(settings.replyAllBlockHours || 6)}" ${disabled}></label>
      </div>
    </section>
    <section class="modal-section"><div class="modal-section-head"><h3>Message recall</h3></div>
      <div class="setting"><div class="setting-copy"><b>Enable cloud-based message recall</b><small>The sender can remove a message from internal recipients' mailboxes from the Sent folder.</small></div><div class="setting-control">${mailFlowSwitch("flowRecall", settings.messageRecall !== false, "Enable message recall")}</div></div>
      <div id="recallFields">
        <div class="setting"><div class="setting-copy"><b>Allow recall of messages read by the recipient</b><small>When off, only unread messages can be recalled.</small></div><div class="setting-control">${mailFlowSwitch("flowRecallRead", settings.recallAllowRead !== false, "Allow recall of read messages")}</div></div>
        <div class="setting"><div class="setting-copy"><b>Enable recall alerts for recipients</b><small>Notify recipients when a message is recalled.</small></div><div class="setting-control">${mailFlowSwitch("flowRecallAlerts", settings.recallAlerts !== false, "Enable recall alerts")}</div></div>
        <div class="mailflow-radio-group"><span class="mailflow-radio-label">Recall alert scope</span><label><input type="radio" name="recallScope" value="all" ${settings.recallAlertScope !== "read" ? "checked" : ""}> For all recalled messages</label><label><input type="radio" name="recallScope" value="read" ${settings.recallAlertScope === "read" ? "checked" : ""}> Only for recalled messages that were read by the recipient</label></div>
        <div class="mailflow-age"><span>Do not allow senders to recall messages older than this</span><div class="mailflow-age-inputs"><label>Day(s) <input class="input" id="flowRecallDays" type="number" min="0" max="365" value="${age.days}" ${disabled}></label><label>Hour(s) <input class="input" id="flowRecallHours" type="number" min="0" max="23" value="${age.hours}" ${disabled}></label><label>Minute(s) <input class="input" id="flowRecallMinutes" type="number" min="0" max="59" value="${age.minutes}" ${disabled}></label></div></div>
      </div>
    </section>`;
}

function openMailFlowEditModal() {
  openModal({
    title: "Edit mail flow",
    subtitle: "Review the impact before saving; changes apply to new submissions and recall requests.",
    iconName: "sliders", wide: true,
    body: `<div id="mailFlowEditForm">${mailFlowEditMarkup()}</div>`,
    footer: `<button class="btn secondary" type="button" data-modal-close>Cancel</button><button class="btn primary" type="button" data-mailflow-save>${icon("check")}Save mail flow</button>`
  });
  const layer = $(`[data-modal-layer="${modalStack[modalStack.length - 1].id}"]`);
  const bindSwitch = (id) => { const button = layer?.querySelector("#" + id); button?.addEventListener("click", () => button.setAttribute("aria-checked", button.getAttribute("aria-checked") === "true" ? "false" : "true")); };
  ["flowPlusAddressing", "flowSendAliases", "flowSmtpAuth", "flowReplyAll", "flowRecall", "flowRecallRead", "flowRecallAlerts"].forEach(bindSwitch);
  const syncDisabled = () => {
    const replyOn = layer?.querySelector("#flowReplyAll")?.getAttribute("aria-checked") === "true";
    ["flowMinRecipients", "flowMinMessages", "flowBlockHours"].forEach((id) => { const input = layer?.querySelector("#" + id); if (input) input.disabled = !replyOn; });
    const recallOn = layer?.querySelector("#flowRecall")?.getAttribute("aria-checked") === "true";
    ["flowRecallDays", "flowRecallHours", "flowRecallMinutes"].forEach((id) => { const input = layer?.querySelector("#" + id); if (input) input.disabled = !recallOn; });
    layer?.querySelectorAll("input[name=recallScope]").forEach((input) => { input.disabled = !recallOn; });
  };
  layer?.querySelector("#flowReplyAll")?.addEventListener("click", syncDisabled);
  layer?.querySelector("#flowRecall")?.addEventListener("click", syncDisabled);
  syncDisabled();
  layer?.querySelector("[data-mailflow-save]")?.addEventListener("click", async (event) => {
    const minRecipients = Number(layer.querySelector("#flowMinRecipients")?.value || 2500);
    const minMessages = Number(layer.querySelector("#flowMinMessages")?.value || 10);
    const blockHours = Number(layer.querySelector("#flowBlockHours")?.value || 6);
    const days = Number(layer.querySelector("#flowRecallDays")?.value || 0);
    const hours = Number(layer.querySelector("#flowRecallHours")?.value || 0);
    const minutes = Number(layer.querySelector("#flowRecallMinutes")?.value || 0);
    if (minRecipients < 1000 || minRecipients > 5000) { toast("Recipients must be between 1000 and 5000", "error"); return; }
    if (minMessages < 2 || minMessages > 20) { toast("Reply-alls must be between 2 and 20", "error"); return; }
    if (blockHours < 1 || blockHours > 24) { toast("Block duration must be between 1 and 24 hours", "error"); return; }
    const body = {
      plusAddressing: layer.querySelector("#flowPlusAddressing")?.getAttribute("aria-checked") === "true",
      sendFromAliases: layer.querySelector("#flowSendAliases")?.getAttribute("aria-checked") === "true",
      smtpAuth: layer.querySelector("#flowSmtpAuth")?.getAttribute("aria-checked") === "true",
      replyAllProtection: layer.querySelector("#flowReplyAll")?.getAttribute("aria-checked") === "true",
      replyAllMinRecipients: minRecipients, replyAllMinMessages: minMessages, replyAllBlockHours: blockHours,
      messageRecall: layer.querySelector("#flowRecall")?.getAttribute("aria-checked") === "true",
      recallAllowRead: layer.querySelector("#flowRecallRead")?.getAttribute("aria-checked") === "true",
      recallAlerts: layer.querySelector("#flowRecallAlerts")?.getAttribute("aria-checked") === "true",
      recallAlertScope: layer.querySelector("input[name=recallScope]:checked")?.value || "all",
      recallMaxAgeSeconds: days * 86400 + hours * 3600 + minutes * 60
    };
    setBusy(event.currentTarget, true, "Saving…");
    try { const data = await api("mail-flow/settings", { method: "PUT", body }); mailFlowState.settings = data.settings || body; closeModal(); toast("Mail flow settings saved"); paintMailFlowReview(); }
    catch (error) { showError(error); setBusy(event.currentTarget, false); }
  });
}
