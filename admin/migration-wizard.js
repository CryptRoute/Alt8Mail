/* Migration 2.0 batch wizard. */

function migrationWizardDefaults() {
  return {
    step: 0, error: "", name: "", type: "imap", endpointId: "", rows: [], csvErrors: [], csvUnknown: false,
    configuration: {
      includeFolders: "", excludeFolders: "", dateFrom: "", dateTo: "", maxMessageMB: 50,
      includeJunk: false, includeTrash: false, includeDrafts: true, incremental: true, conflictPolicy: "skip", notificationEmail: ""
    },
    schedule: { mode: "manual", start: "", end: "", timezone: migrationCurrentTimezone(), endMode: "auto", recipients: "" }
  };
}

function migrationWizardSteps() {
  return ["Path & type", "Endpoint", "Mailboxes", "Mapping", "Configuration", "Schedule", "Review"];
}

function migrationBlankRow() {
  return { email: "", password: "", notifyEmail: "", targetMode: "new", targetUserId: "", targetEmail: "", targetName: "", targetRole: "member", targetQuotaGb: 16 };
}

async function openMigrationWizard(resume = null) {
  try {
    const users = await api("users?limit=200");
    migrationState.users = users.users || [];
    const endpoints = await api("migration/endpoints");
    migrationState.endpoints = endpoints.endpoints || [];
    const domains = await api("domains");
    state.domains = domains.domains || [];
  } catch { /* The wizard still validates endpoint selection server-side. */ }
  migrationState.wizard = resume || migrationWizardDefaults();
  showMigrationWizardModal();
}

function showMigrationWizardModal() {
  openModal({
    title: "New migration", subtitle: "Move mailboxes into Alt8Mail with resumable batches.",
    iconName: "refresh", wide: true, body: `<div id="migrationWizardPanel"></div>`,
    footer: `<div id="migrationWizardFoot"></div>`,
    onMinimize: migrationWizardMinimize
  });
  renderMigrationWizard();
}

function renderMigrationWizard() {
  const wizard = migrationState.wizard;
  const panel = $("#migrationWizardPanel");
  const foot = $("#migrationWizardFoot");
  if (!wizard || !panel || !foot) return;
  const steps = migrationWizardSteps();
  panel.innerHTML = `<div class="wizard-layout"><div class="wizard-steps">${steps.map((label, index) => `<div class="wizard-step ${index === wizard.step ? "current" : index < wizard.step ? "done" : ""}"><span class="wizard-dot">${index < wizard.step ? "✓" : index + 1}</span>${label}</div>`).join("")}</div><div>${migrationWizardStepPanel()}${wizard.error ? `<div class="wizard-error">${esc(wizard.error)}</div>` : ""}</div></div>`;
  foot.innerHTML = `<button class="btn secondary" type="button" data-mw-back ${wizard.step === 0 ? "hidden" : ""}>Back</button><span class="spacer"></span><button class="btn ghost" type="button" data-modal-close>Save &amp; close</button><button class="btn primary" type="button" data-mw-next>${wizard.step === steps.length - 1 ? "Create migration" : "Next"}</button>`;
  $("[data-mw-back]")?.addEventListener("click", () => { migrationWizardCapture(); if (migrationState.wizard.step > 0) migrationState.wizard.step -= 1; migrationState.wizard.error = ""; renderMigrationWizard(); });
  $("[data-mw-next]")?.addEventListener("click", async () => {
    migrationWizardCapture();
    const error = migrationWizardValidate();
    if (error) { migrationState.wizard.error = error; renderMigrationWizard(); return; }
    migrationState.wizard.error = "";
    if (migrationState.wizard.step < steps.length - 1) {
      migrationState.wizard.step += 1;
      renderMigrationWizard();
      return;
    }
    await submitMigrationWizard();
  });
  $$("[data-mw-edit]").forEach((button) => button.addEventListener("click", () => {
    migrationState.wizard.step = Number(button.dataset.mwEdit) || 0;
    migrationState.wizard.error = "";
    renderMigrationWizard();
  }));
  bindMigrationWizardStep();
  $("#migrationWizardPanel")?.addEventListener("input", migrationWizardSchedulePersist);
  $("#migrationWizardPanel")?.addEventListener("change", migrationWizardSchedulePersist);
  $("[data-modal-close]", foot)?.addEventListener("click", () => {
    migrationWizardPersist();
    setTimeout(() => { if (!document.querySelector(".modal-window")) renderMigration(); }, 30);
  });
  migrationWizardSchedulePersist();
  const focus = $(".wizard-panel input, .wizard-panel select, .wizard-panel textarea");
  if (focus) setTimeout(() => focus.focus(), 30);
}

function migrationWizardStepPanel() {
  const step = migrationState.wizard.step;
  if (step === 0) return migrationWizardPathStep();
  if (step === 1) return migrationWizardEndpointStep();
  if (step === 2) return migrationWizardMailboxStep();
  if (step === 3) return migrationWizardMappingStep();
  if (step === 4) return migrationWizardConfigStep();
  if (step === 5) return migrationWizardScheduleStep();
  return migrationWizardReviewStep();
}

function migrationWizardPathStep() {
  const wizard = migrationState.wizard;
  const types = [
    ["imap", "IMAP", "Any standard IMAP server, including another Alt8Mail deployment."],
    ["pop3", "POP3", "Older POP3 servers. Only the inbox is available."],
    ["gmail", "Gmail API", "Google Workspace or Gmail with an OAuth refresh token."],
    ["graph", "Microsoft 365", "Microsoft Graph with an OAuth refresh token."],
    ["alt8mail", "Alt8Mail", "Another Alt8Mail server over IMAP."]
  ];
  return `<div class="wizard-panel"><h3>Choose the source</h3><p>Migration to Alt8Mail is available now. Migration away from Alt8Mail is reserved for a later release.</p>
    <label class="field"><span>Batch name</span><input class="input" id="mwBatchName" value="${esc(wizard.name)}" placeholder="Sales migration" maxlength="100"></label>
    <div class="type-choice-grid">${types.map(([value, label, description]) => `<label class="type-choice ${wizard.type === value ? "selected" : ""}"><input type="radio" name="migrationType" value="${value}" ${wizard.type === value ? "checked" : ""}><span><b>${label}</b><small>${description}</small></span></label>`).join("")}</div>
    <div class="wizard-note" style="margin-top:14px">Exchange remote move/cutover, cross-tenant moves and migration away from Alt8Mail are not available in this release. IMAP, POP3, Gmail, Microsoft 365 and Alt8Mail sources are supported.</div>
    <div class="wizard-section"><h4>Before you start</h4>
      <div class="detail-list"><div class="detail-row"><span>Destination users</span><b>${migrationState.users.length ? `${migrationState.users.length} available` : "New users can be provisioned"}</b></div>
      <div class="detail-row"><span>Destination domain</span><b class="${migrationVerifiedDomains().length ? "migration-ready" : "migration-attention"}">${migrationVerifiedDomains().length ? `✓ ${esc(migrationVerifiedDomains()[0].domain)}` : "! Verify a domain in Domains"}</b></div>
      <div class="detail-row"><span>Source credentials</span><b>${wizard.type === "gmail" || wizard.type === "graph" ? "Per-mailbox OAuth refresh token" : "Per-mailbox password"}</b></div>
      <div class="detail-row"><span>Endpoint</span><b>${migrationState.endpoints.length ? `${migrationState.endpoints.length} saved` : "Create one in the next step"}</b></div></div>
    </div></div>`;
}

function migrationWizardEndpointStep() {
  const wizard = migrationState.wizard;
  const endpoint = migrationState.endpoints.find((item) => item.id === wizard.endpointId);
  return `<div class="wizard-panel"><h3>Choose an endpoint</h3><p>Endpoints reuse connection settings for future batches. Each mailbox still provides its own password or token.</p>
    <label class="field"><span>Source endpoint</span><select class="input" id="mwEndpoint"><option value="">Choose an endpoint</option>${migrationState.endpoints.map((item) => `<option value="${esc(item.id)}" ${item.id === wizard.endpointId ? "selected" : ""}>${esc(item.name)} · ${esc(migrationTypeLabel(item.type))} · ${esc(item.host)}</option>`).join("")}</select></label>
    <div class="wizard-actions-line"><button class="btn secondary" type="button" data-mw-new-endpoint>${icon("plus")}Create endpoint</button></div>
    ${endpoint ? `<div class="wizard-note"><b>${esc(endpoint.name)}</b><br>${esc(migrationTypeLabel(endpoint.type))} · ${esc(endpoint.host || "provider default")}:${Number(endpoint.port || 0)} · ${esc(endpoint.security)}<br>${endpoint.hasSecret ? "Credential sealed" : "No credential saved"} · ${esc(endpoint.validationState)}</div>` : `<div class="wizard-note">No endpoint selected. You can create one here or from the Endpoints tab.</div>`}</div>`;
}

function migrationWizardMailboxStep() {
  const wizard = migrationState.wizard;
  return `<div class="wizard-panel"><h3>Add mailboxes</h3><p>Enter mailboxes manually or upload CSV. The same validation is used for both.</p>
    <div class="import-toolbar"><button class="btn secondary" type="button" data-mw-template>${icon("download")}CSV template</button><label class="btn secondary" style="cursor:pointer">${icon("arrow-up")}Upload CSV<input type="file" id="mwCSVFile" accept=".csv,text/csv" hidden></label><label class="check-field"><input type="checkbox" id="mwCSVUnknown" ${wizard.csvUnknown ? "checked" : ""}> Ignore unknown CSV columns</label></div>
    ${wizard.csvErrors.length ? `<div class="wizard-error">${wizard.csvErrors.map(esc).join("<br>")}</div>` : ""}
    <div class="migration-mapping-table"><table class="data"><thead><tr><th>Source email</th><th>Password / token</th><th>Notify email</th><th></th></tr></thead><tbody>${wizard.rows.map((row, index) => `<tr data-mw-row="${index}"><td><input class="input" data-mw-email value="${esc(row.email)}" placeholder="user@old-provider.com"></td><td><input class="input" data-mw-password type="password" value="${esc(row.password)}" autocomplete="new-password"></td><td><input class="input" data-mw-notify type="email" value="${esc(row.notifyEmail)}" placeholder="Notify email (optional)"></td><td><button class="icon-button" type="button" data-mw-remove="${index}" aria-label="Remove row">${icon("x")}</button></td></tr>`).join("") || `<tr><td colspan="4"><div class="empty-mini">No mailboxes yet.</div></td></tr>`}</tbody></table></div>
    <button class="btn secondary" type="button" data-mw-add-row>${icon("plus")}Add mailbox</button>
    <div class="wizard-note" style="margin-top:12px">${wizard.rows.length} mailbox${wizard.rows.length === 1 ? "" : "es"} queued. Credentials are sealed before storage.</div></div>`;
}

function migrationVerifiedDomains() {
  return (state.domains || []).filter((domain) => ["verified", "manual"].includes(domain.status));
}

function migrationDefaultTargetEmail(sourceEmail) {
  const local = String(sourceEmail || "").split("@")[0] || "migrated";
  const verified = migrationVerifiedDomains()[0];
  const domain = verified?.domain || String(sourceEmail || "").split("@")[1] || "";
  return domain ? `${local}@${domain}` : "";
}

function migrationWizardMappingStep() {
  const wizard = migrationState.wizard;
  return `<div class="wizard-panel"><h3>Map destinations</h3><p>Create a new Alt8Mail user or attach each source mailbox to an existing active user.</p>
    <datalist id="mwUserOptions">${migrationState.users.map((user) => `<option value="${esc(user.email)}">${esc(user.name)}</option>`).join("")}</datalist>
    <div class="migration-mapping-table"><table class="data"><thead><tr><th>Source</th><th>Target</th><th>Destination</th><th>Role</th><th>Quota GB</th></tr></thead><tbody>${wizard.rows.map((row, index) => `<tr data-mw-map="${index}"><td><b>${esc(row.email || `Row ${index + 1}`)}</b></td><td><select class="input" data-mw-mode><option value="new" ${row.targetMode !== "existing" ? "selected" : ""}>New user</option><option value="existing" ${row.targetMode === "existing" ? "selected" : ""}>Existing user</option></select></td><td>${row.targetMode === "existing" ? `<input class="input" data-mw-user-email type="email" list="mwUserOptions" value="${esc(row.targetEmail || migrationState.users.find((user) => user.id === row.targetUserId)?.email || "")}" placeholder="user@company.com">` : `<input class="input" data-mw-target-email type="email" value="${esc(row.targetEmail || migrationDefaultTargetEmail(row.email))}" placeholder="user@company.com"><input class="input" data-mw-target-name value="${esc(row.targetName)}" placeholder="Display name" style="margin-top:5px">`}</td><td><select class="input" data-mw-role>${["member", "admin", "owner", "readonly"].map((role) => `<option value="${role}" ${row.targetRole === role ? "selected" : ""}>${role[0].toUpperCase() + role.slice(1)}</option>`).join("")}</select></td><td><input class="input" data-mw-quota type="number" min="1" max="100000" value="${Number(row.targetQuotaGb || 16)}"></td></tr>`).join("")}</tbody></table></div></div>`;
}

function migrationWizardConfigStep() {
  const config = migrationState.wizard.configuration;
  return `<div class="wizard-panel"><h3>Configuration</h3><p>Folders and dates are applied during import. Incremental sync resumes from saved cursors.</p>
    <div class="field-row"><label class="field"><span>Include folders</span><input class="input" id="mwIncludeFolders" value="${esc(config.includeFolders)}" placeholder="INBOX, Sent (blank = all)"><small class="muted">Comma-separated source or destination folder names.</small></label><label class="field"><span>Exclude folders</span><input class="input" id="mwExcludeFolders" value="${esc(config.excludeFolders)}" placeholder="Junk, Trash"></label></div>
    <div class="field-row"><label class="field"><span>From date</span><input class="input" id="mwDateFrom" type="date" value="${esc(config.dateFrom)}"></label><label class="field"><span>To date</span><input class="input" id="mwDateTo" type="date" value="${esc(config.dateTo)}"></label><label class="field"><span>Max message size (MB)</span><input class="input" id="mwMaxMessageMB" type="number" min="1" max="64" value="${Number(config.maxMessageMB || 50)}"></label></div>
    <div class="setting-row"><div class="setting-copy"><b>Include Junk / Spam</b><small>Copy the source junk folder into Alt8Mail Junk.</small></div><div class="setting-control"><input type="checkbox" id="mwIncludeJunk" ${config.includeJunk ? "checked" : ""}></div></div>
    <div class="setting-row"><div class="setting-copy"><b>Include Trash / Deleted</b><small>Copy deleted messages.</small></div><div class="setting-control"><input type="checkbox" id="mwIncludeTrash" ${config.includeTrash ? "checked" : ""}></div></div>
    <div class="setting-row"><div class="setting-copy"><b>Include Drafts</b><small>Copy draft messages.</small></div><div class="setting-control"><input type="checkbox" id="mwIncludeDrafts" ${config.includeDrafts ? "checked" : ""}></div></div>
    <div class="setting-row"><div class="setting-copy"><b>Incremental sync</b><small>Resume from the saved cursor and skip already-copied messages.</small></div><div class="setting-control"><input type="checkbox" id="mwIncremental" ${config.incremental ? "checked" : ""}></div></div>
    <div class="setting-row"><div class="setting-copy"><b>Conflict policy</b><small>Duplicate Message-IDs in the same folder are skipped. Existing messages are never overwritten.</small></div><div class="setting-control"><b class="muted">Skip duplicates</b></div></div>
    <label class="field"><span>Default notification email</span><input class="input" id="mwNotifyDefault" type="email" value="${esc(config.notificationEmail)}" placeholder="owner@company.com"><small class="muted">Used when a mailbox has no notification email of its own.</small></label></div>`;
}

function migrationWizardScheduleStep() {
  const schedule = migrationState.wizard.schedule;
  return `<div class="wizard-panel"><h3>Schedule</h3><p>Manual batches start only after user mapping and validation. Automatic batches start as soon as validation completes.</p>
    <div class="field-row"><label class="field"><span>Start mode</span><select class="input" id="mwScheduleMode">${[["manual", "Start manually"], ["auto", "Start automatically"], ["after_time", "Start after date and time"]].map(([value, label]) => `<option value="${value}" ${schedule.mode === value ? "selected" : ""}>${label}</option>`).join("")}</select></label><label class="field"><span>Timezone</span><select class="input" id="mwTimezone">${migrationTimezoneOptions(schedule.timezone)}</select></label></div>
    <label class="field"><span>Start at</span><input class="input" id="mwScheduledStart" type="datetime-local" value="${esc(schedule.start)}"><small class="muted">Used when the start mode is “after date and time”.</small></label>
    <div class="field-row"><label class="field"><span>End mode</span><select class="input" id="mwEndMode">${[["auto", "Complete automatically"], ["manual", "Complete manually"], ["after_time", "Stop after date and time"]].map(([value, label]) => `<option value="${value}" ${schedule.endMode === value ? "selected" : ""}>${label}</option>`).join("")}</select></label><label class="field"><span>End at</span><input class="input" id="mwScheduledEnd" type="datetime-local" value="${esc(schedule.end)}"></label></div>
    <label class="field"><span>Report recipients</span><input class="input" id="mwReportRecipients" value="${esc(schedule.recipients)}" placeholder="admin@company.com, ops@company.com"><small class="muted">A fidelity report is emailed when the batch reaches a terminal state.</small></label></div>`;
}

function migrationWizardReviewStep() {
  const wizard = migrationState.wizard;
  const endpoint = migrationState.endpoints.find((item) => item.id === wizard.endpointId);
  const section = (title, step, rows) => `<div class="wizard-review-section"><div class="wizard-review-head"><b>${title}</b><button type="button" data-mw-edit="${step}">Edit</button></div><dl>${rows.map(([label, value]) => `<dt>${label}</dt><dd>${esc(value || "—")}</dd>`).join("")}</dl></div>`;
  const mapping = wizard.rows.map((row) => `${row.email} → ${row.targetMode === "existing" ? (migrationState.users.find((user) => user.id === row.targetUserId)?.email || "existing user") : (row.targetEmail || row.email)}`).join(", ");
  return `<div class="wizard-panel"><h3>Review and create</h3><p>The batch can be cancelled and resumed without deleting copied mail.</p><div class="wizard-review">
    ${section("Path & type", 0, [["Name", wizard.name || "Automatic"], ["Type", migrationTypeLabel(wizard.type)]])}
    ${section("Endpoint", 1, [["Endpoint", endpoint ? `${endpoint.name} · ${endpoint.host}` : "None"]])}
    ${section("Mailboxes", 2, [["Mailboxes", String(wizard.rows.length)]])}
    ${section("Mapping", 3, [["Destinations", mapping]])}
    ${section("Configuration", 4, [["Folders", wizard.configuration.includeFolders || "All"], ["Excluded", wizard.configuration.excludeFolders || "None"], ["Date range", [wizard.configuration.dateFrom, wizard.configuration.dateTo].filter(Boolean).join(" → ") || "All time"], ["Incremental", wizard.configuration.incremental ? "Enabled" : "Disabled"], ["Conflicts", "Skip duplicates"], ["Notifications", wizard.configuration.notificationEmail || "Per-mailbox only"]])}
    ${section("Schedule", 5, [["Start", wizard.schedule.mode === "after_time" ? `${wizard.schedule.start} ${wizard.schedule.timezone}` : wizard.schedule.mode], ["End", wizard.schedule.endMode === "after_time" ? `${wizard.schedule.end} ${wizard.schedule.timezone}` : wizard.schedule.endMode], ["Reports", wizard.schedule.recipients]])}
  </div></div>`;
}

function migrationWizardCapture() {
  const wizard = migrationState.wizard;
  if (!wizard) return;
  if (wizard.step === 0) {
    wizard.name = $("#mwBatchName")?.value.trim() || "";
    const selected = $('input[name="migrationType"]:checked');
    if (selected) wizard.type = selected.value;
  } else if (wizard.step === 1) {
    wizard.endpointId = $("#mwEndpoint")?.value || "";
  } else if (wizard.step === 2) {
    const rows = [];
    $$("[data-mw-row]").forEach((row) => {
      const index = Number(row.dataset.mwRow);
      const existing = wizard.rows[index] || migrationBlankRow();
      rows.push({ ...existing, email: $("[data-mw-email]", row)?.value.trim() || "", password: $("[data-mw-password]", row)?.value || "", notifyEmail: $("[data-mw-notify]", row)?.value.trim() || "" });
    });
    if (rows.length) wizard.rows = rows;
  } else if (wizard.step === 3) {
    $$("[data-mw-map]").forEach((row) => {
      const index = Number(row.dataset.mwMap);
      const entry = wizard.rows[index];
      if (!entry) return;
      entry.targetMode = $("[data-mw-mode]", row)?.value || "new";
      if (entry.targetMode === "existing") {
        entry.targetEmail = $("[data-mw-user-email]", row)?.value.trim() || "";
        const user = migrationState.users.find((item) => item.email.toLowerCase() === entry.targetEmail.toLowerCase());
        entry.targetUserId = user?.id || "";
        if (user) entry.targetName = user.name;
      } else {
        entry.targetEmail = $("[data-mw-target-email]", row)?.value.trim() || migrationDefaultTargetEmail(entry.email);
        entry.targetName = $("[data-mw-target-name]", row)?.value.trim() || "";
        entry.targetUserId = "";
      }
      entry.targetRole = $("[data-mw-role]", row)?.value || "member";
      entry.targetQuotaGb = Number($("[data-mw-quota]", row)?.value || 16);
    });
  } else if (wizard.step === 4) {
    wizard.configuration.includeFolders = $("#mwIncludeFolders")?.value.trim() || "";
    wizard.configuration.excludeFolders = $("#mwExcludeFolders")?.value.trim() || "";
    wizard.configuration.dateFrom = $("#mwDateFrom")?.value || "";
    wizard.configuration.dateTo = $("#mwDateTo")?.value || "";
    wizard.configuration.maxMessageMB = Number($("#mwMaxMessageMB")?.value || 50);
    wizard.configuration.includeJunk = Boolean($("#mwIncludeJunk")?.checked);
    wizard.configuration.includeTrash = Boolean($("#mwIncludeTrash")?.checked);
    wizard.configuration.includeDrafts = Boolean($("#mwIncludeDrafts")?.checked);
    wizard.configuration.incremental = Boolean($("#mwIncremental")?.checked);
    wizard.configuration.notificationEmail = $("#mwNotifyDefault")?.value.trim() || "";
  } else if (wizard.step === 5) {
    wizard.schedule.mode = $("#mwScheduleMode")?.value || "manual";
    wizard.schedule.start = $("#mwScheduledStart")?.value || "";
    wizard.schedule.endMode = $("#mwEndMode")?.value || "auto";
    wizard.schedule.end = $("#mwScheduledEnd")?.value || "";
    wizard.schedule.timezone = $("#mwTimezone")?.value || "UTC";
    wizard.schedule.recipients = $("#mwReportRecipients")?.value.trim() || "";
  }
}

function migrationWizardValidate() {
  const wizard = migrationState.wizard;
  if (wizard.step === 1 && !wizard.endpointId) return "Choose or create a source endpoint.";
  if (wizard.step === 2) {
    if (!wizard.rows.length) return "Add at least one mailbox.";
    const invalid = wizard.rows.find((row) => !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(row.email));
    if (invalid) return "Enter a valid source email for every mailbox.";
    const missing = wizard.rows.find((row) => !row.password);
    if (missing) return `Add a password or token for ${missing.email}.`;
    const normalized = wizard.rows.map((row) => row.email.toLowerCase());
    if (new Set(normalized).size !== normalized.length) return "Remove duplicate source mailboxes.";
  }
  if (wizard.step === 3) {
    const existing = wizard.rows.find((row) => row.targetMode === "existing" && !row.targetUserId && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(row.targetEmail || ""));
    if (existing) return `Choose an existing destination user for ${existing.email}.`;
    const invalid = wizard.rows.find((row) => row.targetMode !== "existing" && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(row.targetEmail || migrationDefaultTargetEmail(row.email)));
    if (invalid) return `Enter a valid destination email for ${invalid.email}.`;
  }
  if (wizard.step === 4 && wizard.configuration.dateFrom && wizard.configuration.dateTo && wizard.configuration.dateFrom > wizard.configuration.dateTo) {
    return "The end date must be after the start date.";
  }
  if (wizard.step === 5) {
    if (wizard.schedule.mode === "after_time" && !wizard.schedule.start) return "Choose a scheduled start time.";
    if (wizard.schedule.endMode === "after_time" && !wizard.schedule.end) return "Choose a scheduled end time.";
    const invalid = migrationSplitRecipients(wizard.schedule.recipients).find((email) => !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email));
    if (invalid) return `Enter a valid report recipient: ${invalid}.`;
  }
  return "";
}

function bindMigrationWizardStep() {
  $$('input[name="migrationType"]').forEach((radio) => radio.addEventListener("change", () => {
    migrationState.wizard.type = radio.value;
    renderMigrationWizard();
  }));
  $("#mwEndpoint")?.addEventListener("change", (event) => {
    migrationState.wizard.endpointId = event.target.value;
    renderMigrationWizard();
  });
  $("[data-mw-new-endpoint]")?.addEventListener("click", () => {
    migrationWizardCapture();
    const wizard = migrationState.wizard;
    openMigrationEndpointModal(null, async (saved) => {
      migrationState.wizard = wizard;
      wizard.endpointId = saved.id;
      try { const data = await api("migration/endpoints"); migrationState.endpoints = data.endpoints || []; } catch { /* keep existing */ }
      renderMigrationWizard();
      migrationWizardSchedulePersist();
    }, { stack: true });
  });
  $("[data-mw-add-row]")?.addEventListener("click", () => {
    migrationWizardCapture();
    migrationState.wizard.rows.push(migrationBlankRow());
    renderMigrationWizard();
  });
  $$("[data-mw-remove]").forEach((button) => button.addEventListener("click", () => {
    migrationWizardCapture();
    migrationState.wizard.rows.splice(Number(button.dataset.mwRemove), 1);
    renderMigrationWizard();
  }));
  $("#mwCSVUnknown")?.addEventListener("change", (event) => { migrationState.wizard.csvUnknown = event.target.checked; });
  $("#mwCSVFile")?.addEventListener("change", async (event) => {
    const file = event.target.files?.[0];
    if (!file) return;
    try {
      const text = await file.text();
      const parsed = parseMigrationCSVClient(text);
      if (parsed.error) throw new Error(parsed.error);
      const validation = await api("migration/batches/validate-csv", { method: "POST", body: { csv: text, allowUnknownColumns: migrationState.wizard.csvUnknown } });
      migrationState.wizard.rows = parsed.rows;
      migrationState.wizard.csvErrors = validation.errors || [];
      if (!validation.ok) showError(new Error((validation.errors || []).join("; ")));
      else toast(`${parsed.rows.length} mailbox${parsed.rows.length === 1 ? "" : "es"} loaded from CSV`);
      renderMigrationWizard();
    } catch (error) { showError(error); }
  });
  $("[data-mw-template]")?.addEventListener("click", downloadMigrationCSVTemplate);
  $$("[data-mw-mode]").forEach((select) => select.addEventListener("change", () => {
    migrationWizardCapture();
    const row = select.closest("[data-mw-map]");
    if (row) {
      const index = Number(row.dataset.mwMap);
      if (migrationState.wizard.rows[index]) migrationState.wizard.rows[index].targetMode = select.value;
    }
    renderMigrationWizard();
  }));
}

function migrationCSVParse(text) {
  const rows = [];
  let row = [], field = "", quoted = false;
  const source = String(text || "").replace(/\r\n/g, "\n").replace(/\r/g, "\n");
  for (let index = 0; index < source.length; index += 1) {
    const char = source[index];
    if (quoted) {
      if (char === '"' && source[index + 1] === '"') { field += '"'; index += 1; }
      else if (char === '"') quoted = false;
      else field += char;
    } else if (char === '"') quoted = true;
    else if (char === ",") { row.push(field); field = ""; }
    else if (char === "\n") { row.push(field); rows.push(row); row = []; field = ""; }
    else field += char;
  }
  if (field !== "" || row.length) { row.push(field); rows.push(row); }
  return rows;
}

function parseMigrationCSVClient(text) {
  const records = migrationCSVParse(text.replace(/^﻿/, ""));
  if (!records.length || !records[0]) return { error: "The CSV file has no header row." };
  const normalizedHeader = (value) => String(value || "").trim().toLowerCase().replace(/-/g, "_").replace(/ /g, "_");
  const headers = records[0].map(normalizedHeader);
  const emailIndex = headers.findIndex((header) => header === "email" || header === "source_email");
  const passwordIndex = headers.findIndex((header) => header === "password");
  const notifyIndex = headers.findIndex((header) => header === "notify_email");
  const modeIndex = headers.findIndex((header) => header === "target_mode");
  const userIndex = headers.findIndex((header) => header === "target_user_id");
  const targetEmailIndex = headers.findIndex((header) => header === "target_email");
  const nameIndex = headers.findIndex((header) => header === "target_name");
  const roleIndex = headers.findIndex((header) => header === "target_role");
  const quotaIndex = headers.findIndex((header) => header === "target_quota_gb");
  if (emailIndex < 0 || passwordIndex < 0) return { error: "The CSV file needs email and password columns." };
  const rows = [];
  for (let index = 1; index < records.length; index += 1) {
    if (!records[index] || records[index].every((value) => !String(value).trim())) continue;
    rows.push({
      email: String(records[index][emailIndex] || "").trim().toLowerCase(),
      password: String(records[index][passwordIndex] || ""),
      notifyEmail: notifyIndex >= 0 ? String(records[index][notifyIndex] || "").trim() : "",
      targetMode: modeIndex >= 0 && String(records[index][modeIndex] || "").trim().toLowerCase() === "existing" ? "existing" : "new",
      targetUserId: userIndex >= 0 ? String(records[index][userIndex] || "").trim() : "",
      targetEmail: targetEmailIndex >= 0 ? String(records[index][targetEmailIndex] || "").trim() : "",
      targetName: nameIndex >= 0 ? String(records[index][nameIndex] || "").trim() : "",
      targetRole: roleIndex >= 0 ? String(records[index][roleIndex] || "member").trim().toLowerCase() : "member",
      targetQuotaGb: quotaIndex >= 0 ? Number(records[index][quotaIndex] || 16) : 16
    });
  }
  return { rows, headers };
}

function downloadMigrationCSVTemplate() {
  const content = "email,password,notify_email,target_mode,target_email,target_name,target_role,target_quota_gb\n";
  const url = URL.createObjectURL(new Blob([content], { type: "text/csv;charset=utf-8" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = "migration-template.csv";
  document.body.appendChild(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

async function submitMigrationWizard() {
  const wizard = migrationState.wizard;
  const endpoint = migrationState.endpoints.find((item) => item.id === wizard.endpointId);
  const button = $("[data-mw-next]");
  if (button) { button.disabled = true; button.textContent = "Creating…"; }
  const configuration = {
    ...wizard.configuration,
    includeFolders: migrationFolderValues(wizard.configuration.includeFolders),
    excludeFolders: migrationFolderValues(wizard.configuration.excludeFolders)
  };
  const body = {
    name: wizard.name || (endpoint ? `${endpoint.name} migration` : "Mailbox migration"),
    endpointId: wizard.endpointId,
    migrationPath: "to_alt8mail",
    migrationType: wizard.type,
    configuration,
    folderFilter: { include: configuration.includeFolders, exclude: configuration.excludeFolders },
    dateFrom: wizard.configuration.dateFrom,
    dateTo: wizard.configuration.dateTo,
    options: {
      includeJunk: wizard.configuration.includeJunk,
      includeTrash: wizard.configuration.includeTrash,
      includeDrafts: wizard.configuration.includeDrafts,
      maxMessageMB: Number(wizard.configuration.maxMessageMB || 50)
    },
    scheduleMode: wizard.schedule.mode,
    scheduledStartAt: wizard.schedule.mode === "after_time" ? migrationZonedToISO(wizard.schedule.start, wizard.schedule.timezone) : "",
    scheduledEndAt: wizard.schedule.endMode === "after_time" ? migrationZonedToISO(wizard.schedule.end, wizard.schedule.timezone) : "",
    timezone: wizard.schedule.timezone,
    endMode: wizard.schedule.endMode,
    reportRecipients: migrationSplitRecipients(wizard.schedule.recipients),
    items: wizard.rows.map((row) => ({
      email: row.email, password: row.password, notifyEmail: row.notifyEmail || wizard.configuration.notificationEmail,
      targetMode: row.targetMode, targetUserId: row.targetUserId,
      targetEmail: row.targetMode === "existing" ? "" : (row.targetEmail || migrationDefaultTargetEmail(row.email)),
      targetName: row.targetName, targetRole: row.targetRole, targetQuotaGb: Number(row.targetQuotaGb || 16)
    }))
  };
  try {
    const result = await api("migration/batches", { method: "POST", body });
    migrationWizardClearDraft();
    closeModal();
    toast("Migration batch created");
    migrationState.tab = "batches";
    migrationState.status = "all";
    await renderMigration();
    if (result?.batch?.id) await openMigrationDetail(result.batch.id);
  } catch (error) {
    if (button) { button.disabled = false; button.textContent = "Create migration"; }
    migrationState.wizard.error = error.message || "Could not create the migration batch.";
    renderMigrationWizard();
  }
}


/* ---------- resumable migration draft ---------- */

const MIGRATION_DRAFT_KEY = "a8m_migration_wizard_draft";
let migrationPersistTimer = null;

function migrationWizardDraftSafe() {
  try { return localStorage.getItem(MIGRATION_DRAFT_KEY); } catch { return null; }
}

function migrationWizardLoadDraft() {
  try {
    const raw = migrationWizardDraftSafe();
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object" || !parsed.wizard) return null;
    const activeTenantId = state.activeTenant?.id || "";
    if (parsed.tenantId && activeTenantId && parsed.tenantId !== activeTenantId) return null;
    return parsed;
  } catch { return null; }
}

function migrationWizardClearDraft() {
  try { localStorage.removeItem(MIGRATION_DRAFT_KEY); } catch { /* private mode */ }
  document.getElementById("migrationDraftDock")?.remove();
}

function migrationWizardSchedulePersist() {
  clearTimeout(migrationPersistTimer);
  migrationPersistTimer = setTimeout(migrationWizardPersist, 220);
}

function migrationWizardPersist() {
  const wizard = migrationState.wizard;
  if (!wizard || !$("#migrationWizardPanel")) return;
  migrationWizardCapture();
  if (!wizard.name && !wizard.endpointId && !(wizard.rows || []).length && Number(wizard.step) === 0) return;
  const clean = JSON.parse(JSON.stringify(wizard));
  clean.rows = (clean.rows || []).map((row) => ({ ...row, password: "" }));
  try {
    localStorage.setItem(MIGRATION_DRAFT_KEY, JSON.stringify({ wizard: clean, tenantId: state.activeTenant?.id || "", savedAt: new Date().toISOString() }));
  } catch { /* storage unavailable; the in-memory wizard still works */ }
}

function migrationWizardMinimize() {
  migrationWizardPersist();
  closeModal();
  renderMigrationDraftDock();
  if (typeof toast === "function") toast("Migration draft saved · resume it from the dock or page");
}

function renderMigrationDraftDock() {
  document.getElementById("migrationDraftDock")?.remove();
  const draft = migrationWizardLoadDraft();
  if (!draft) return;
  const wizard = draft.wizard;
  const step = Number(wizard.step) || 0;
  const stepName = migrationWizardSteps()[step] || "Draft";
  const dock = document.createElement("div");
  dock.id = "migrationDraftDock";
  dock.className = "add-user-dock migration-dock";
  dock.setAttribute("role", "status");
  dock.innerHTML = `<span class="dock-icon">${icon("refresh")}</span><span class="dock-copy"><b>${esc(wizard.name || "Migration draft")}</b><small>New migration · ${esc(stepName)} · saved</small></span><button class="btn small primary" type="button" data-migration-draft-dock-resume>Resume</button><button class="icon-btn" type="button" data-migration-draft-dock-discard aria-label="Discard migration draft">${icon("x")}</button>`;
  document.body.appendChild(dock);
  dock.querySelector("[data-migration-draft-dock-resume]")?.addEventListener("click", () => {
    dock.remove();
    openMigrationWizard(draft.wizard);
  });
  dock.querySelector("[data-migration-draft-dock-discard]")?.addEventListener("click", () => {
    migrationWizardClearDraft();
    dock.remove();
  });
}
