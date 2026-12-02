/* Remote domains: policy for mail sent to external recipient domains. */

const REMOTE_CHARSETS = [
  ["", "UTF-8 (default)"], ["utf-8", "UTF-8"], ["us-ascii", "US-ASCII"],
  ["iso-8859-1", "Western European (ISO-8859-1)"], ["iso-8859-2", "Central European (ISO-8859-2)"],
  ["iso-8859-5", "Cyrillic (ISO-8859-5)"], ["iso-8859-7", "Greek (ISO-8859-7)"],
  ["iso-8859-8", "Hebrew (ISO-8859-8)"], ["iso-8859-9", "Turkish (ISO-8859-9)"],
  ["iso-8859-15", "Western European (ISO-8859-15)"], ["windows-1250", "Central European (Windows-1250)"],
  ["windows-1251", "Cyrillic (Windows-1251)"], ["windows-1252", "Western European (Windows-1252)"],
  ["windows-1256", "Arabic (Windows-1256)"], ["koi8-r", "Cyrillic (KOI8-R)"],
  ["shift_jis", "Japanese (Shift-JIS)"], ["euc-jp", "Japanese (EUC)"],
  ["gb18030", "Chinese Simplified (GB18030)"], ["big5", "Chinese Traditional (Big5)"],
  ["euc-kr", "Korean (EUC)"]
];

const remoteDomainState = { rows: [], wizard: null };

function remoteReplyLabel(value) {
  return { none: "No automatic replies", external: "External replies only", internal: "Internal replies only" }[value] || "External replies only";
}

function remoteReportSummary(row) {
  const parts = [];
  if (row.allowDeliveryReports) parts.push("Delivery");
  if (row.allowNonDeliveryReports) parts.push("NDR");
  if (row.allowMeetingForward) parts.push("Meeting forward");
  return parts.length ? parts.join(" · ") : "None";
}

function remoteFormatSummary(row) {
  const rich = { always: "Rich text", never: "Plain text", follow_user: "User format" }[row.richText] || "User format";
  const charset = row.mimeCharset ? ` · ${row.mimeCharset}` : "";
  return rich + charset;
}

function remoteDomainRow(row) {
  const actions = row.isDefault
    ? `<span class="remote-lock" title="The default remote policy is managed automatically">${icon("lock")}Default</span>`
    : (can("mailflow.manage") ? `<div class="row-actions"><button class="icon-button" type="button" data-remote-edit="${esc(row.id)}" title="Edit remote domain" aria-label="Edit ${esc(row.pattern)}">${icon("sliders")}</button><button class="icon-button" type="button" data-remote-delete="${esc(row.id)}" title="Delete remote domain" aria-label="Delete ${esc(row.pattern)}">${icon("trash")}</button></div>` : "");
  return `<tr class="${row.isDefault ? "remote-default-row" : ""}"><td data-i18n-ignore><b>${esc(row.pattern)}</b>${row.isDefault ? `<small class="cell-sub">All external domains</small>` : ""}</td><td data-i18n-ignore>${esc(row.name)}</td><td>${esc(remoteReplyLabel(row.replyType))}</td><td>${esc(remoteReportSummary(row))}</td><td>${esc(remoteFormatSummary(row))}</td><td>${row.allowAutoReplies ? "Allowed" : "Blocked"}</td><td class="row-action">${actions}</td></tr>`;
}

async function renderRemoteDomains() {
  loading("Remote domains");
  try {
    const data = await api("remote-domains");
    remoteDomainState.rows = Array.isArray(data.remoteDomains) ? data.remoteDomains : [];
    const rows = remoteDomainState.rows;
    $("#viewRoot").innerHTML = `<header class="page-head"><div>
        <h1 class="page-title">Remote domains</h1>
        <p class="page-sub"><b>${rows.length.toLocaleString()}</b> <span>policies</span> <span class="sep">·</span> <span>1 default wildcard</span></p>
      </div>${can("mailflow.manage") ? `<div class="head-actions"><button class="btn primary" type="button" data-remote-new>${icon("plus")}Add remote domain</button></div>` : ""}</header>
      <div class="page-purpose">${icon("info", "icon-sm")}<span>Remote domains control how mail sent to external domains is handled: automatic replies, reports and message formatting. They are not send connectors and do not route or authorize outbound mail.</span></div>
      <div class="table-wrap"><table class="table remote-domain-table" aria-label="Remote domains"><thead><tr><th>Remote domain</th><th>Name</th><th>Reply types</th><th>Reports</th><th>Format</th><th>Auto-replies</th><th class="row-action"><span class="visually-hidden">Actions</span></th></tr></thead><tbody>${rows.map(remoteDomainRow).join("")}</tbody></table></div>`;
    $("[data-remote-new]")?.addEventListener("click", () => openRemoteDomainWizard(null));
    $$("[data-remote-edit]").forEach((button) => button.addEventListener("click", () => openRemoteDomainWizard(remoteDomainState.rows.find((row) => row.id === button.dataset.remoteEdit))));
    $$("[data-remote-delete]").forEach((button) => button.addEventListener("click", () => deleteRemoteDomain(button.dataset.remoteDelete)));
  } catch (error) { viewError(error); }
}

function remoteWizardSteps() { return ["Name the domain", "Email reply types", "Message reporting", "Text and character set", "Review"]; }

function remoteWizardDefaults(row) {
  return {
    id: row?.id || "", step: 0, error: "",
    name: row?.name || "", pattern: row?.pattern || "",
    replyType: row?.replyType || "external",
    allowAutoReplies: row?.allowAutoReplies !== false,
    allowAutoForwarding: row?.allowAutoForwarding !== false,
    allowDeliveryReports: row?.allowDeliveryReports !== false,
    allowNonDeliveryReports: row?.allowNonDeliveryReports !== false,
    allowMeetingForward: Boolean(row?.allowMeetingForward),
    richText: row?.richText || "follow_user",
    mimeCharset: row?.mimeCharset || "",
    nonMimeCharset: row?.nonMimeCharset || "",
    priority: Number(row?.priority ?? 100),
    notes: row?.notes || ""
  };
}

function openRemoteDomainWizard(row) {
  remoteDomainState.wizard = remoteWizardDefaults(row);
  openModal({
    title: row ? "Edit remote domain" : "New remote domain",
    subtitle: "Control automatic replies, reports and formatting for mail sent to this domain.",
    iconName: "globe", wide: true,
    body: `<div id="remoteWizardPanel"></div>`,
    footer: `<div id="remoteWizardFoot"></div>`
  });
  renderRemoteDomainWizard();
}

function remoteCharsetOptions(selected) {
  return REMOTE_CHARSETS.map(([value, label]) => `<option value="${esc(value)}" ${selected === value ? "selected" : ""}>${esc(label)}</option>`).join("");
}

function remoteChoice(label, name, value, checked) {
  return `<label class="type-choice ${checked ? "selected" : ""}"><input type="radio" name="${name}" value="${value}" ${checked ? "checked" : ""}><span><b>${esc(label)}</b></span></label>`;
}

function remoteWizardStepPanel() {
  const wizard = remoteDomainState.wizard;
  const steps = remoteWizardSteps();
  const bar = `<div class="rule-steps remote-steps">${steps.map((label, index) => `<div class="rule-step ${index === wizard.step ? "is-current" : index < wizard.step ? "is-done" : ""}"><span class="rule-step-num">${index < wizard.step ? "✓" : String(index + 1).padStart(2, "0")}</span><span class="rule-step-copy"><b>${esc(label)}</b></span></div>`).join("")}</div>`;
  if (wizard.step === 0) return `${bar}<div class="rule-wizard-panel"><div class="modal-tip">${icon("info", "icon-sm")}<span>Specify an external domain that will be considered remote when mail is sent to it.</span></div><section class="modal-section"><div class="modal-section-head"><h3>Domain identity</h3><span>Required</span></div><div class="modal-grid"><label class="modal-field"><span>Name</span><input class="input" id="remoteName" maxlength="120" value="${esc(wizard.name)}" placeholder="Partner domains"></label><label class="modal-field"><span>Remote domain</span><input class="input" id="remotePattern" maxlength="253" value="${esc(wizard.pattern)}" placeholder="partner.com or *.partner.com"></label></div><p class="muted" style="font-size:10.5px;margin:6px 0 0">Use an exact domain or a wildcard such as <code>*.partner.com</code>. The <code>*</code> policy is the tenant-wide default and is managed automatically.</p><div class="modal-grid" style="margin-top:10px"><label class="modal-field"><span>Priority</span><input class="input" id="remotePriority" type="number" min="0" max="100000" value="${Number(wizard.priority || 100)}"></label><label class="modal-field"><span>Notes</span><input class="input" id="remoteNotes" maxlength="2000" value="${esc(wizard.notes || "")}" placeholder="Why this policy exists"></label></div></section></div>`;
  if (wizard.step === 1) return `${bar}<div class="rule-wizard-panel"><div class="modal-tip">${icon("info", "icon-sm")}<span>These options limit out-of-office replies sent to this remote domain. None stops all automatic replies to it.</span></div><section class="modal-section"><div class="modal-section-head"><h3>Out of office automatic reply types</h3></div><div class="type-choice-grid">${remoteChoice("None", "remoteReplyType", "none", wizard.replyType === "none")}${remoteChoice("Allow only external out of office replies", "remoteReplyType", "external", wizard.replyType === "external")}${remoteChoice("Allow internal out of office replies", "remoteReplyType", "internal", wizard.replyType === "internal")}</div></section><section class="modal-section"><div class="modal-section-head"><h3>Automatic replies</h3></div><label class="rule-check"><input id="remoteAllowAutoReplies" type="checkbox" ${wizard.allowAutoReplies ? "checked" : ""}><span><b>Allow automatic replies</b><small>Allow vacation and out-of-office responders to send to this remote domain.</small></span></label><label class="rule-check"><input id="remoteAllowAutoForwarding" type="checkbox" ${wizard.allowAutoForwarding ? "checked" : ""}><span><b>Allow automatic forwarding</b><small>Allow Sieve forwarding rules to deliver mail to this remote domain.</small></span></label></section></div>`;
  if (wizard.step === 2) return `${bar}<div class="rule-wizard-panel"><div class="modal-tip">${icon("info", "icon-sm")}<span>Select which reports and notifications may be sent to this remote domain.</span></div><section class="modal-section"><div class="modal-section-head"><h3>Message reporting</h3></div><label class="rule-check"><input id="remoteDeliveryReports" type="checkbox" ${wizard.allowDeliveryReports ? "checked" : ""}><span><b>Allow delivery reports</b><small>Request read and delivery receipts from recipients at this domain.</small></span></label><label class="rule-check"><input id="remoteNonDeliveryReports" type="checkbox" ${wizard.allowNonDeliveryReports ? "checked" : ""}><span><b>Allow non-delivery reports</b><small>Send delivery-status notifications for failed mail to this domain.</small></span></label><label class="rule-check"><input id="remoteMeetingForward" type="checkbox" ${wizard.allowMeetingForward ? "checked" : ""}><span><b>Allow meeting forward notifications</b><small>Send notifications when a meeting invitation is forwarded to this domain.</small></span></label></section></div>`;
  if (wizard.step === 3) return `${bar}<div class="rule-wizard-panel"><div class="modal-tip">${icon("info", "icon-sm")}<span>Control the format of email messages sent to people on this remote domain.</span></div><section class="modal-section"><div class="modal-section-head"><h3>Use rich-text format</h3></div><div class="type-choice-grid">${remoteChoice("Always", "remoteRichText", "always", wizard.richText === "always")}${remoteChoice("Never", "remoteRichText", "never", wizard.richText === "never")}${remoteChoice("Follow user settings", "remoteRichText", "follow_user", wizard.richText === "follow_user")}</div></section><section class="modal-section"><div class="modal-section-head"><h3>Supported character set</h3></div><div class="modal-grid"><label class="modal-field"><span>MIME character set</span><select class="select" id="remoteMimeCharset">${remoteCharsetOptions(wizard.mimeCharset)}</select></label><label class="modal-field"><span>Non-MIME character set</span><select class="select" id="remoteNonMimeCharset">${remoteCharsetOptions(wizard.nonMimeCharset)}</select></label></div><p class="muted" style="font-size:10.5px;margin:6px 0 0">UTF-8 is the safe default. A legacy charset is used only when the recipient domain explicitly needs it.</p></section></div>`;
  const report = wizard.allowDeliveryReports || wizard.allowNonDeliveryReports || wizard.allowMeetingForward ? [wizard.allowDeliveryReports ? "Delivery reports" : "", wizard.allowNonDeliveryReports ? "Non-delivery reports" : "", wizard.allowMeetingForward ? "Meeting forward notifications" : ""].filter(Boolean).join(" · ") : "None";
  return `${bar}<div class="rule-wizard-panel"><section class="modal-section"><div class="modal-section-head"><h3>Review</h3></div><div class="remote-review"><div><span>Name</span><b>${esc(wizard.name)}</b></div><div><span>Remote domain</span><b>${esc(wizard.pattern)}</b></div><div><span>Automatic replies</span><b>${esc(remoteReplyLabel(wizard.replyType))}</b></div><div><span>Automatic forwarding</span><b>${wizard.allowAutoForwarding ? "Allowed" : "Blocked"}</b></div><div><span>Message reporting</span><b>${esc(report)}</b></div><div><span>Format</span><b>${wizard.richText === "never" ? "Plain text" : wizard.richText === "always" ? "Rich text" : "Follow user settings"}</b></div><div><span>MIME charset</span><b>${esc(wizard.mimeCharset || "UTF-8")}</b></div><div><span>Non-MIME charset</span><b>${esc(wizard.nonMimeCharset || "UTF-8")}</b></div></div></section></div>`;
}

function captureRemoteWizard() {
  const wizard = remoteDomainState.wizard;
  if (!wizard) return;
  if ($("#remoteName")) wizard.name = $("#remoteName").value.trim();
  if ($("#remotePattern")) wizard.pattern = $("#remotePattern").value.trim().toLowerCase();
  if ($("#remotePriority")) wizard.priority = Number($("#remotePriority").value || 100);
  if ($("#remoteNotes")) wizard.notes = $("#remoteNotes").value.trim();
  const reply = $("input[name=remoteReplyType]:checked");
  if (reply) wizard.replyType = reply.value;
  const rich = $("input[name=remoteRichText]:checked");
  if (rich) wizard.richText = rich.value;
  if ($("#remoteAllowAutoReplies")) wizard.allowAutoReplies = $("#remoteAllowAutoReplies").checked;
  if ($("#remoteAllowAutoForwarding")) wizard.allowAutoForwarding = $("#remoteAllowAutoForwarding").checked;
  if ($("#remoteDeliveryReports")) wizard.allowDeliveryReports = $("#remoteDeliveryReports").checked;
  if ($("#remoteNonDeliveryReports")) wizard.allowNonDeliveryReports = $("#remoteNonDeliveryReports").checked;
  if ($("#remoteMeetingForward")) wizard.allowMeetingForward = $("#remoteMeetingForward").checked;
  if ($("#remoteMimeCharset")) wizard.mimeCharset = $("#remoteMimeCharset").value;
  if ($("#remoteNonMimeCharset")) wizard.nonMimeCharset = $("#remoteNonMimeCharset").value;
}

function renderRemoteDomainWizard() {
  const wizard = remoteDomainState.wizard;
  const panel = $("#remoteWizardPanel");
  const foot = $("#remoteWizardFoot");
  if (!wizard || !panel || !foot) return;
  const steps = remoteWizardSteps();
  panel.innerHTML = `${remoteWizardStepPanel()}${wizard.error ? `<div class="modal-error">${esc(wizard.error)}</div>` : ""}`;
  foot.innerHTML = `<span class="modal-foot-note">Step ${wizard.step + 1} of ${steps.length} · ${esc(steps[wizard.step])}</span><div class="modal-foot-actions"><button class="btn ghost" type="button" data-modal-close>Cancel</button><button class="btn secondary" type="button" data-remote-back ${wizard.step === 0 ? "hidden" : ""}>Back</button><button class="btn primary" type="button" data-remote-next>${wizard.step === steps.length - 1 ? "Save" : "Next"}</button></div>`;
  $("[data-modal-close]", foot)?.addEventListener("click", () => closeModal());
  $("[data-remote-back]")?.addEventListener("click", () => { captureRemoteWizard(); remoteDomainState.wizard.step -= 1; renderRemoteDomainWizard(); });
  $("[data-remote-next]")?.addEventListener("click", async () => {
    captureRemoteWizard();
    const current = remoteDomainState.wizard;
    if (current.step === 0 && (!current.name || !current.pattern)) { current.error = "A name and remote domain are required."; renderRemoteDomainWizard(); return; }
    if (current.pattern === "*") { current.error = "The wildcard remote domain is managed automatically."; renderRemoteDomainWizard(); return; }
    if (current.step < steps.length - 1) { current.step += 1; current.error = ""; renderRemoteDomainWizard(); return; }
    const button = $("[data-remote-next]");
    setBusy(button, true, "Saving…");
    try {
      const body = { ...current };
      delete body.step; delete body.error; delete body.id;
      if (current.id) await api("remote-domains/" + encodeURIComponent(current.id), { method: "PATCH", body });
      else await api("remote-domains", { method: "POST", body });
      closeModal();
      toast(current.id ? "Remote domain updated" : "Remote domain added");
      await renderRemoteDomains();
    } catch (error) { current.error = error.message || "Could not save remote domain"; renderRemoteDomainWizard(); setBusy(button, false); }
  });
  $$("input[name=remoteReplyType], input[name=remoteRichText]").forEach((input) => input.addEventListener("change", () => {
    $$(".type-choice").forEach((card) => {
      const radio = card.querySelector(`input[name="${input.name}"]`);
      if (radio) card.classList.toggle("selected", radio.checked);
    });
  }));
}

async function deleteRemoteDomain(id) {
  const row = remoteDomainState.rows.find((entry) => entry.id === id);
  if (!row || !(await confirmDialog("Delete remote domain", `${row.pattern} will lose its custom reply, report and formatting policy and fall back to the default wildcard.`, "Delete remote domain", true))) return;
  try { await api("remote-domains/" + encodeURIComponent(id), { method: "DELETE" }); toast("Remote domain deleted"); await renderRemoteDomains(); }
  catch (error) { showError(error); }
}
