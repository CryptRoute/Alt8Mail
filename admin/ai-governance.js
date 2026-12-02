/* Enterprise AI governance control center. Loaded for every build but only
   rendered when the license includes the AI governance entitlement. */

const aiGovState = {
  gov: null,
  ai: null,
  insights: null,
  analytics: null,
  activity: null,
  settings: null,
  tab: "overview",
  versions: [],
  templates: [],
  capabilities: [],
  hasFallbackKey: false,
  fallbackKey: "",
  clearFallbackKey: false,
  promptDraft: "",
  promptNote: "",
  promptDirty: false,
  dirty: false,
  saving: false,
  testing: false,
  testResult: null,
  activityFilter: { q: "", feature: "", status: "", user: "", from: "", to: "", page: 1, limit: 25 }
};

const AI_GOV_TABS = [
  ["overview", "Overview", "sparkles"],
  ["routing", "Provider & routing", "plugins"],
  ["guardrails", "Guardrails", "shield"],
  ["privacy", "Privacy & boundary", "lock"],
  ["prompts", "Prompt governance", "list"],
  ["analytics", "Cost analytics", "chart"],
  ["audit", "Audit & observability", "search"],
  ["access", "Access", "users"]
];

const AI_GOV_FEATURES = [
  ["compose", "Compose", "Draft and rewrite messages"],
  ["summary", "Summaries", "Summarize the open conversation"],
  ["translation", "Translation", "Translate messages and selected text"],
  ["reply", "Smart reply", "Draft a reply with thread context"]
];

const AI_GOV_ROLES = [
  ["owner", "Owner"], ["admin", "Administrator"], ["member", "Member"], ["readonly", "Read only"]
];

function aiGovClone(value) {
  return JSON.parse(JSON.stringify(value));
}

function aiGovGet(path) {
  return path.split(".").reduce((value, key) => (value == null ? undefined : value[key]), aiGovState.settings);
}

function aiGovSet(path, value) {
  const keys = path.split(".");
  let target = aiGovState.settings;
  for (let index = 0; index < keys.length - 1; index += 1) {
    const key = keys[index];
    if (!target[key] || typeof target[key] !== "object") target[key] = {};
    target = target[key];
  }
  target[keys[keys.length - 1]] = value;
  aiGovState.dirty = true;
  updateAIGovSaveState();
}

function aiGovProvider(code) {
  return (aiGovState.ai?.providers || []).find((provider) => provider.code === code) || null;
}

function aiGovProviderOptions(selected) {
  return (aiGovState.ai?.providers || []).map((provider) =>
    `<option value="${esc(provider.code)}" ${provider.code === selected ? "selected" : ""}>${esc(provider.short || provider.name)}</option>`
  ).join("");
}

function aiGovModelOptions(providerCode, selected, includePrimary = true) {
  const provider = aiGovProvider(providerCode);
  const models = provider?.models || [];
  const rows = [];
  rows.push(`<option value="" ${!selected ? "selected" : ""}>${includePrimary ? "Use primary model" : "Choose a model…"}</option>`);
  for (const model of models) rows.push(`<option value="${esc(model)}" ${model === selected ? "selected" : ""}>${esc(model)}</option>`);
  const custom = selected && !models.includes(selected);
  rows.push(`<option value="__custom" ${custom ? "selected" : ""}>Custom model…</option>`);
  return rows.join("");
}

function aiGovCheck(path, title, copy) {
  const checked = Boolean(aiGovGet(path));
  return `<label class="ai-gov-check"><input type="checkbox" data-gov-path="${esc(path)}" ${checked ? "checked" : ""}><span><b>${esc(title)}</b><small>${esc(copy)}</small></span></label>`;
}

function aiGovText(path, label, placeholder, type = "text", extra = "") {
  const value = aiGovGet(path);
  return `<label class="field"><span>${esc(label)}</span><input type="${esc(type)}" data-gov-path="${esc(path)}" value="${esc(value ?? "")}" placeholder="${esc(placeholder)}" ${extra}></label>`;
}

function aiGovNumber(path, label, min, max, step = "1") {
  const value = aiGovGet(path);
  return `<label class="field"><span>${esc(label)}</span><input type="number" data-gov-path="${esc(path)}" data-gov-number="1" min="${min}" max="${max}" step="${step}" value="${esc(value ?? 0)}"></label>`;
}

function aiGovSelect(path, label, options) {
  const value = aiGovGet(path);
  return `<label class="field"><span>${esc(label)}</span><select data-gov-path="${esc(path)}">${options.map(([optionValue, optionLabel]) => `<option value="${esc(optionValue)}" ${String(value) === String(optionValue) ? "selected" : ""}>${esc(optionLabel)}</option>`).join("")}</select></label>`;
}

function aiGovList(path, label, placeholder) {
  const value = aiGovGet(path);
  return `<label class="field"><span>${esc(label)}</span><textarea data-gov-path="${esc(path)}" data-gov-list="1" rows="3" placeholder="${esc(placeholder)}">${esc((value || []).join("\n"))}</textarea><small class="muted">One value per line.</small></label>`;
}

function aiGovBudgetEntitled() {
  return typeof enterpriseEntitled === "function" && enterpriseEntitled("ai_budget");
}

function aiGovStatusBar() {
  const settings = aiGovState.settings || {};
  const ai = aiGovState.ai || {};
  const budget = aiGovState.analytics?.budget || {};
  const totals = aiGovState.insights?.totals || {};
  const changed = aiGovState.gov?.updatedAt && aiGovState.gov.updatedBy
    ? `${relativeTime(aiGovState.gov.updatedAt)} · ${aiGovState.gov.updatedBy}`
    : "Not changed yet";
  return `<section class="ai-gov-status">
    <div class="ai-gov-status-main">
      <span class="ai-status ${settings.enabled ? "is-on" : "is-off"}"><span class="dot ${settings.enabled ? "good" : "neutral"}"></span>${settings.enabled ? "Enterprise controls on" : "Governance off"}</span>
      <span><small>Primary model</small><b>${esc(ai.model || "Not configured")}</b></span>
      ${aiGovBudgetEntitled() ? `<span><small>Budget used</small><b>${Number(budget.monthlyBudgetCents || 0) > 0 ? Number(budget.percent || 0).toFixed(0) + "%" : "No budget"}</b></span>` : ""}
      <span><small>Active users</small><b>${Number(totals.activeUsers || 0).toLocaleString()}</b></span>
      <span><small>Last change</small><b>${esc(changed)}</b></span>
    </div>
    <div class="ai-gov-status-actions">
      <button class="btn secondary small" type="button" data-gov-test>${icon("play")}${aiGovState.testing ? "Testing…" : "Test connection"}</button>
      <button class="btn primary small" type="button" data-gov-save ${aiGovState.dirty ? "" : "disabled"}>${icon("check")}${aiGovState.saving ? "Saving…" : "Save changes"}</button>
    </div>
  </section>`;
}

function aiGovTestResult() {
  if (!aiGovState.testResult) return "";
  const result = aiGovState.testResult;
  if (result.error) return `<div class="ai-gov-test-result is-error">${icon("alert")}${esc(result.error)}</div>`;
  return `<div class="ai-gov-test-result is-ok">${icon("check")}Provider replied in <b>${Number(result.latencyMs || 0).toLocaleString()} ms</b> with <code>${esc(result.model || "")}</code>. ${esc(result.reply || "").slice(0, 120)}</div>`;
}

function aiGovCapabilityFor(model) {
  return (aiGovState.capabilities || []).find((item) => item.model === model) || null;
}

function aiGovCapabilityTable(compact = false) {
  const rows = (aiGovState.capabilities || []).map((item) => `<tr>
    <td><b>${esc(item.model)}</b><small class="cell-sub">${esc(item.provider)}</small></td>
    <td>${item.text ? icon("check") : "—"}</td>
    <td>${item.vision ? icon("check") : "—"}</td>
    <td>${item.json ? icon("check") : "—"}</td>
    <td>${item.contextK ? `${Number(item.contextK).toLocaleString()}k` : "Verify"}</td>
    <td>${item.inputUsdPerMillion ? `$${Number(item.inputUsdPerMillion).toFixed(2)} / $${Number(item.outputUsdPerMillion).toFixed(2)}` : "—"}</td>
  </tr>`).join("");
  return `<div class="table-wrap"><div class="table-scroll"><table class="data ai-gov-table ${compact ? "is-compact" : ""}"><thead><tr><th>Model</th><th>Text</th><th>Vision</th><th>JSON</th><th>Context</th><th>USD / 1M in / out</th></tr></thead><tbody>${rows}</tbody></table></div></div>`;
}

function aiGovOverviewPanel() {
  const settings = aiGovState.settings || {};
  const totals = aiGovState.insights?.totals || {};
  const analytics = aiGovState.analytics || {};
  const budget = analytics.budget || {};
  const forecast = analytics.forecast || {};
  const roi = analytics.roi || {};
  const primary = aiGovState.gov?.primary || {};
  const latest = (aiGovState.versions || [])[0];
  const blocked = aiGovState.gov?.governanceEventCount || 0;
  return `<div class="ai-gov-grid">
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Posture</span><h2>Enterprise AI controls</h2><p>One policy surface for routing, guardrails, privacy, prompts, cost and audit across ${settings.enabled ? "every mailbox in this organization" : "this organization when you enable it"}.</p></div><span class="ai-status ${settings.enabled ? "is-on" : "is-off"}"><span class="dot ${settings.enabled ? "good" : "neutral"}"></span>${settings.enabled ? "Enabled" : "Off"}</span></div>
      ${aiGovCheck("enabled", "Enable enterprise AI controls", "When off, the community AI configuration and behaviour stay exactly as they are.")}
      <div class="ai-gov-kpis">
        <div><span>Requests · 30d</span><b>${Number(totals.requests || 0).toLocaleString()}</b></div>
        <div><span>Estimated spend</span><b>$${Number(totals.costUsd || 0).toFixed(2)}</b></div>
        <div><span>Forecast month end</span><b>$${Number(forecast.projectedCostUsd || 0).toFixed(2)}</b></div>
        <div><span>Estimated hours saved</span><b>${Number(roi.estimatedHoursSaved || 0).toFixed(1)}</b></div>
        <div><span>Guardrail blocks · 30d</span><b>${Number(blocked).toLocaleString()}</b></div>
      </div>
    </section>
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Primary route</span><h2>${esc(primary.providerLabel || primary.provider || "Not configured")}</h2><p>${esc(primary.model || "No model")}</p></div></div>
      <div class="ai-gov-facts">
        <div><span>Endpoint</span><code>${esc(primary.endpoint || "Provider default")}</code></div>
        <div><span>Fallback</span><b>${settings.routing?.failoverEnabled ? esc(settings.routing.fallbackModel || "Not set") : "Disabled"}</b></div>
        <div><span>Private endpoint</span><b>${settings.routing?.privateEndpoint ? "Required" : "Provider default"}</b></div>
        <div><span>Zero data retention</span><b>${settings.privacy?.zdrConfirmed ? "Confirmed" : "Not attested"}</b></div>
      </div>
      <div class="ai-gov-inline-actions"><button class="btn secondary small" type="button" data-gov-tab="routing">${icon("plugins")}Routing</button><button class="btn secondary small" type="button" data-gov-preview>${icon("search")}Preview as user</button></div>
    </section>
    <section class="ai-gov-card">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Boundary</span><h2>What can leave the mailbox</h2><p>The webmail AI endpoints enforce these switches before a provider call.</p></div></div>
      <div class="ai-gov-boundary-grid">
        <div class="${settings.privacy?.includeHeaders ? "is-on" : ""}">${icon(settings.privacy?.includeHeaders ? "check" : "x")}<b>Headers</b><small>From, To, Cc, Subject</small></div>
        <div class="${settings.privacy?.includeBody ? "is-on" : ""}">${icon(settings.privacy?.includeBody ? "check" : "x")}<b>Body</b><small>Message text</small></div>
        <div class="${settings.privacy?.includeAttachments ? "is-on" : ""}">${icon(settings.privacy?.includeAttachments ? "check" : "x")}<b>Attachments</b><small>PDF, DOCX, XLSX, images</small></div>
        <div class="${settings.privacy?.includeThreadHistory ? "is-on" : ""}">${icon(settings.privacy?.includeThreadHistory ? "check" : "x")}<b>Thread history</b><small>Prior messages in the conversation</small></div>
      </div>
    </section>
    <section class="ai-gov-card">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Prompt</span><h2>Active instructions</h2><p>${latest ? `Version ${latest.version} · ${esc(latest.status)}` : "No governed prompt version yet"}</p></div></div>
      <p class="ai-gov-prompt-preview">${esc((latest?.prompt || aiGovState.promptDraft || "No organization instructions").slice(0, 420))}</p>
      <button class="btn secondary small" type="button" data-gov-tab="prompts">${icon("list")}Open prompt governance</button>
    </section>
  </div>`;
}

function aiGovRoutingPanel() {
  const settings = aiGovState.settings || {};
  const routing = settings.routing || {};
  const primary = aiGovState.gov?.primary || {};
  const fallbackProvider = routing.fallbackProvider || aiGovState.ai?.provider || "openai";
  const fallbackModels = aiGovProvider(fallbackProvider)?.models || [];
  const fallbackCustom = routing.fallbackModel === "__custom" || Boolean(routing.fallbackModel && !fallbackModels.includes(routing.fallbackModel));
  const fallbackCustomValue = routing.fallbackModel === "__custom" ? "" : (routing.fallbackModel || "");
  const featureRows = AI_GOV_FEATURES.map(([feature, label]) => {
    const selected = routing.featureModels?.[feature] || "";
    const providerCode = aiGovState.ai?.provider || "openai";
    const models = aiGovProvider(providerCode)?.models || [];
    const custom = selected === "__custom" || (selected && !models.includes(selected));
    const customValue = selected === "__custom" ? "" : selected;
    return `<tr><td><b>${esc(label)}</b><small class="cell-sub">${esc(feature)}</small></td><td><select data-gov-feature-model="${esc(feature)}"><option value="">Use primary model</option>${models.map((model) => `<option value="${esc(model)}" ${model === selected ? "selected" : ""}>${esc(model)}</option>`).join("")}<option value="__custom" ${custom ? "selected" : ""}>Custom model…</option></select></td><td>${custom ? `<input data-gov-feature-custom="${esc(feature)}" value="${esc(customValue)}" placeholder="model-id">` : `<span class="muted">${selected ? esc(selected) : "Primary"}</span>`}</td></tr>`;
  }).join("");
  return `<div class="ai-gov-grid">
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Primary</span><h2>${esc(primary.providerLabel || primary.provider || "Primary provider")}</h2><p>Credential is managed in the provider setup. Governance can override the model per feature and add a fallback route.</p></div><a class="btn secondary small" href="#/ai">${icon("sliders")}Manage provider</a></div>
      <div class="ai-gov-facts is-four"><div><span>Provider</span><b>${esc(primary.provider || "—")}</b></div><div><span>Model</span><b>${esc(primary.model || "—")}</b></div><div><span>Endpoint</span><code>${esc(primary.endpoint || "Provider default")}</code></div><div><span>Credential</span><b>${primary.hasKey ? "Encrypted and saved" : "Missing"}</b></div></div>
    </section>
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Resilience</span><h2>Failover &amp; fallback</h2><p>If the primary route times out or returns an error, Alt8Mail retries the fallback route once before failing the request.</p></div></div>
      ${aiGovCheck("routing.failoverEnabled", "Enable fallback routing", "Retry on timeout, network error or a non-2xx provider response.")}
      <div class="ai-gov-form-grid">
        <label class="field"><span>Fallback provider</span><select id="aiGovFallbackProvider" data-gov-path="routing.fallbackProvider">${aiGovProviderOptions(fallbackProvider)}</select></label>
        <label class="field"><span>Fallback model</span><select id="aiGovFallbackModel" data-gov-path="routing.fallbackModel">${aiGovModelOptions(fallbackProvider, routing.fallbackModel || "", false)}</select></label>
        ${fallbackCustom ? `<label class="field"><span>Custom fallback model ID</span><input id="aiGovFallbackModelCustom" value="${esc(fallbackCustomValue)}" placeholder="model-id" autocomplete="off"></label>` : ""}
        ${aiGovText("routing.fallbackEndpoint", "Fallback API endpoint", "https://api.example.com/v1", "url")}
        ${aiGovNumber("routing.fallbackTimeoutSeconds", "Fallback timeout (seconds)", 5, 120)}
      </div>
      <label class="field"><span>Fallback API key ${aiGovState.hasFallbackKey ? "· saved" : "· not set"}</span><input type="password" id="aiGovFallbackKey" autocomplete="new-password" placeholder="${aiGovState.hasFallbackKey ? "Leave blank to keep the saved key" : "Paste the fallback provider key"}"></label>
      ${aiGovState.hasFallbackKey ? `<label class="ai-gov-check is-compact"><input type="checkbox" id="aiGovClearFallbackKey" ${aiGovState.clearFallbackKey ? "checked" : ""}><span><b>Remove the saved fallback key</b><small>The fallback route will be disabled until a new key is saved.</small></span></label>` : ""}
    </section>
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Per feature</span><h2>Model overrides</h2><p>Use a fast model for compose and translation, and a higher-context model for summaries and replies.</p></div></div>
      <div class="table-wrap"><div class="table-scroll"><table class="data ai-gov-table"><thead><tr><th>Feature</th><th>Model</th><th>Custom ID</th></tr></thead><tbody>${featureRows}</tbody></table></div></div>
    </section>
    <section class="ai-gov-card">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Network</span><h2>Private endpoint</h2><p>Require the provider traffic to use a private route. Peering itself is provisioned in your cloud network.</p></div></div>
      ${aiGovCheck("routing.privateEndpoint", "Require a private endpoint", "Surface a warning if the configured endpoint is public. Alt8Mail does not create VPC peering from this console.")}
      ${aiGovText("routing.privateEndpointNote", "Infrastructure note", "Azure Private Link, AWS PrivateLink, gateway owner…")}
    </section>
    <section class="ai-gov-card">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Verification</span><h2>Connection test</h2><p>Send a tiny prompt with the current primary configuration.</p></div></div>
      <button class="btn secondary small" type="button" data-gov-test>${icon("play")}Test connection</button>
      ${aiGovTestResult()}
    </section>
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Capability matrix</span><h2>What each model can accept</h2><p>Vendor capability and estimated pricing metadata. Custom or self-hosted models require verification with the gateway owner.</p></div></div>
      ${aiGovCapabilityTable()}
    </section>
  </div>`;
}

function aiGovGuardrailsPanel() {
  const settings = aiGovState.settings || {};
  const guardrails = settings.guardrails || {};
  return `<div class="ai-gov-grid">
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Data minimisation</span><h2>PII scrubbing</h2><p>Strip common identifiers before the prompt leaves Alt8Mail. This is deterministic pattern matching, not a trained classifier.</p></div></div>
      ${aiGovCheck("guardrails.piiScrub", "Redact SSNs and payment cards", "Replaces values like 123-45-6789 and Luhn-valid card numbers with [REDACTED:…].")}
      ${aiGovCheck("guardrails.redactPhoneNumbers", "Redact phone numbers", "Adds phone-number redaction. May also match long numeric references.")}
    </section>
    <section class="ai-gov-card">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Prompt injection</span><h2>Defence level</h2><p>Hardens the system prompt and marks email content as untrusted data.</p></div></div>
      ${aiGovSelect("guardrails.injectionLevel", "Injection defence", [["low", "Low"], ["medium", "Medium"], ["high", "High (recommended)"]])}
    </section>
    <section class="ai-gov-card">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Output safety</span><h2>Unsafe-output filter</h2><p>Withhold responses that match the organization's blocked terms or a small deterministic high-risk pattern set.</p></div></div>
      ${aiGovCheck("guardrails.unsafeOutputFilter", "Filter unsafe provider output", "Blocked responses are logged as guardrail events; prompt content is not stored.")}
    </section>
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Wordlists</span><h2>Never send these terms</h2><p>One term per line. A match blocks the request before the provider call.</p></div></div>
      ${aiGovList("guardrails.blockedTerms", "Blocked terms", "Project Titan\nConfidential acquisition")}
    </section>
    <section class="ai-gov-card">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Attachments</span><h2>Attachment ingestion</h2><p>Controls whether users can add file content and how much can leave the mailbox.</p></div></div>
      ${aiGovCheck("guardrails.attachmentAI", "Allow AI to read attachments", "PDF, DOCX, XLSX, CSV, legacy Office files and images.")}
      <label class="field"><span>Maximum attachment context</span><input type="number" data-gov-mb="guardrails.attachmentMaxBytes" min="0" max="100" step="1" value="${Math.round(Number(guardrails.attachmentMaxBytes || 0) / 1024 / 1024)}"><small class="muted">Tenant-wide cap in MB. The webmail hard limit remains 100 MB.</small></label>
    </section>
    <section class="ai-gov-card">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Auto-actions</span><h2>Human in the loop</h2><p>Keep AI obligations and meeting prep from creating tasks or events without confirmation.</p></div></div>
      ${aiGovCheck("guardrails.requireAutoActionConfirmation", "Require confirmation before creating tasks or events", "The assistant still extracts the obligation; the user must confirm the task.")}
    </section>
  </div>`;
}

function aiGovPrivacyPanel() {
  const settings = aiGovState.settings || {};
  return `<div class="ai-gov-grid">
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Content boundary</span><h2>What AI can read</h2><p>These switches are enforced by the webmail summary, reply, translation and compose endpoints.</p></div></div>
      <div class="ai-gov-check-grid">
        ${aiGovCheck("privacy.includeHeaders", "Include email headers", "From, To, Cc, Date and Subject.")}
        ${aiGovCheck("privacy.includeBody", "Include body text", "Required for summaries, replies and message translation.")}
        ${aiGovCheck("privacy.includeAttachments", "Include attachment content", "Requires the attachment-safety switch above.")}
        ${aiGovCheck("privacy.includeThreadHistory", "Include prior thread history", "Use only the current message when disabled.")}
      </div>
    </section>
    <section class="ai-gov-card">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Exclusions</span><h2>Folders</h2><p>Never send content from these mailbox folders.</p></div></div>
      ${aiGovList("privacy.excludedFolders", "Excluded folders", "legal-hold\narchive")}
    </section>
    <section class="ai-gov-card">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Exclusions</span><h2>Users</h2><p>Bypass AI for these accounts.</p></div></div>
      ${aiGovList("privacy.excludedUsers", "Excluded users", "ceo@company.com\nhr@company.com")}
    </section>
    <section class="ai-gov-card">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Exclusions</span><h2>Groups</h2><p>Group IDs or group names. Members bypass AI.</p></div></div>
      ${aiGovList("privacy.excludedGroups", "Excluded groups", "Executives\nHR")}
    </section>
    <section class="ai-gov-card">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Residency</span><h2>Provider commitment</h2><p>Attest what your provider contract and DPA state. Alt8Mail displays the attestation; it does not infer provider policy.</p></div></div>
      ${aiGovCheck("privacy.zdrConfirmed", "Provider zero data retention is confirmed", "The provider does not retain prompt or response content under the tenant's agreement.")}
      <div class="ai-gov-badge-row"><span class="badge ${settings.privacy?.zdrConfirmed ? "active" : "neutral"}">${icon("shield")}${settings.privacy?.zdrConfirmed ? "ZDR confirmed" : "ZDR not attested"}</span><span class="badge neutral">${icon("globe")}Provider training disabled per DPA</span></div>
    </section>
  </div>`;
}

function aiGovPromptsPanel() {
  const settings = aiGovState.settings || {};
  const templates = (aiGovState.templates || []).map((template) => `<button class="ai-gov-template" type="button" data-gov-template="${esc(template.key)}"><b>${esc(template.label)}</b><small>${esc(template.prompt.slice(0, 110))}…</small></button>`).join("");
  const versions = (aiGovState.versions || []).map((version) => `<tr>
    <td><b>v${version.version}</b><small class="cell-sub">${formatDate(version.createdAt, { time: true })}</small></td>
    <td><span class="badge ${version.status === "active" ? "active" : version.status === "pending" ? "pending" : "neutral"}">${esc(version.status)}</span></td>
    <td class="cell-sub">${esc(version.createdBy || "—")}</td>
    <td class="cell-sub">${esc(version.note || "—")}</td>
    <td>${version.status === "pending" ? `<button class="btn small primary" type="button" data-gov-approve="${version.id}">Approve</button>` : version.status === "active" ? `<span class="muted">Live</span>` : ""}</td>
  </tr>`).join("");
  return `<div class="ai-gov-grid">
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Organization instructions</span><h2>Prompt governance</h2><p>Prompts are versioned. With approval enabled, a new prompt stays pending until a second administrator approves it.</p></div></div>
      ${aiGovCheck("prompts.approvalRequired", "Require approval for prompt changes", "New instructions are saved as pending and are not used until approved.")}
      ${aiGovNumber("prompts.canaryPercent", "Canary rollout (%)", 0, 100)}
      <label class="field"><span>Organization instructions</span><textarea id="aiGovPrompt" rows="8" placeholder="Tone, writing rules and compliance guidance.">${esc(aiGovState.promptDraft)}</textarea><small class="muted">Used as the system prompt for every AI request when governance is enabled.</small></label>
      <label class="field"><span>Version note</span><input id="aiGovPromptNote" value="${esc(aiGovState.promptNote)}" placeholder="Why this version exists"></label>
      <div class="ai-gov-inline-actions"><button class="btn secondary small" type="button" data-gov-prompt-save>${icon("check")}${settings.prompts?.approvalRequired ? "Submit prompt for approval" : "Save prompt version"}</button></div>
    </section>
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Templates</span><h2>Start from a reviewed baseline</h2><p>Template text is editable before you save the version.</p></div></div>
      <div class="ai-gov-template-grid">${templates}</div>
    </section>
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">History</span><h2>Prompt versions</h2><p>Immutable author and approval trail.</p></div></div>
      <div class="table-wrap"><div class="table-scroll"><table class="data ai-gov-table"><thead><tr><th>Version</th><th>Status</th><th>Author</th><th>Note</th><th></th></tr></thead><tbody>${versions || `<tr><td colspan="5"><div class="empty-mini">No prompt versions yet.</div></td></tr>`}</tbody></table></div></div>
    </section>
  </div>`;
}

function aiGovAnalyticsPanel() {
  const analytics = aiGovState.analytics || {};
  const totals = analytics.totals || {};
  const budget = analytics.budget || {};
  const forecast = analytics.forecast || {};
  const roi = analytics.roi || {};
  const features = (analytics.features || []).map((item) => `<tr><td><b>${esc(item.feature || "assistant")}</b></td><td>${Number(item.requests || 0).toLocaleString()}</td><td>${Number(item.tokens || 0).toLocaleString()}</td><td>$${Number(item.costUsd || 0).toFixed(2)}</td></tr>`).join("");
  const models = (analytics.models || []).map((item) => `<tr><td><b>${esc(item.model || "—")}</b><small class="cell-sub">${esc(item.provider || "")}</small></td><td>${Number(item.requests || 0).toLocaleString()}</td><td>${Number(item.tokens || 0).toLocaleString()}</td><td>$${Number(item.costUsd || 0).toFixed(2)}</td></tr>`).join("");
  const users = (analytics.users || []).map((item) => `<tr><td><b>${esc(item.email || "—")}</b></td><td>${Number(item.requests || 0).toLocaleString()}</td><td>${Number(item.tokens || 0).toLocaleString()}</td><td>$${Number(item.costUsd || 0).toFixed(2)}</td></tr>`).join("");
  const orgs = (analytics.orgUnits || []).map((item) => `<tr><td><b>${esc(item.name || "—")}</b></td><td>${Number(item.requests || 0).toLocaleString()}</td><td>${Number(item.tokens || 0).toLocaleString()}</td><td>$${Number(item.costUsd || 0).toFixed(2)}</td></tr>`).join("");
  const groups = (analytics.groups || []).map((item) => `<tr><td><b>${esc(item.name || "—")}</b></td><td>${Number(item.requests || 0).toLocaleString()}</td><td>${Number(item.tokens || 0).toLocaleString()}</td><td>$${Number(item.costUsd || 0).toFixed(2)}</td></tr>`).join("");
  const rawSeries = analytics.series || [];
  const series = typeof aiFilledSeries === "function" ? aiFilledSeries(rawSeries, 30) : rawSeries;
  const max = Math.max(1, ...series.map((item) => Number(item.requests || 0)));
  const bars = series.map((item) => `<span class="ai-gov-bar" style="height:${Math.max(2, Math.round((Number(item.requests || 0) / max) * 100))}%" title="${esc(item.date)} · ${Number(item.requests || 0)} requests"></span>`).join("");
  return `<div class="ai-gov-grid">
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Attribution</span><h2>AI cost and value</h2><p>Estimated from token volume and the model rate card. Use it for chargeback and trend, not as an invoice.</p></div></div>
      <div class="ai-gov-kpis">
        <div><span>Requests</span><b>${Number(totals.requests || 0).toLocaleString()}</b></div>
        <div><span>Tokens</span><b>${Number((totals.inputTokens || 0) + (totals.outputTokens || 0)).toLocaleString()}</b></div>
        <div><span>Estimated spend</span><b>$${Number(totals.costUsd || 0).toFixed(2)}</b></div>
        <div><span>Month-end forecast</span><b>$${Number(forecast.projectedCostUsd || 0).toFixed(2)}</b></div>
        <div><span>Hours saved</span><b>${Number(roi.estimatedHoursSaved || 0).toFixed(1)}</b></div>
      </div>
      <div class="ai-gov-chart">${bars || `<span class="muted">No requests yet.</span>`}</div>
    </section>
    ${aiGovBudgetEntitled() ? `<section class="ai-gov-card">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Budget</span><h2>Alerts</h2><p>Thresholds emit an <code>ai.budget_threshold</code> webhook through the existing signed delivery system.</p></div></div>
      ${aiGovCheck("budgetAlerts.enabled", "Send budget alerts", "One alert per threshold per month.")}
      ${aiGovList("budgetAlerts.thresholds", "Thresholds (%)", "50\n75\n90\n100")}
    </section>` : ""}
    <section class="ai-gov-card">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Forecast</span><h2>Trailing seven days</h2><p>Straight-line projection from the last seven days of token cost.</p></div></div>
      <div class="ai-gov-facts"><div><span>Trailing requests</span><b>${Number(forecast.trailing7Requests || 0).toLocaleString()}</b></div><div><span>Trailing cost</span><b>$${Number(forecast.trailing7CostUsd || 0).toFixed(2)}</b></div><div><span>Projected requests</span><b>${Number(forecast.projectedRequests || 0).toLocaleString()}</b></div></div>
    </section>
    <section class="ai-gov-card ai-gov-span-2"><div class="ai-card-head"><div><span class="ai-card-kicker">Features</span><h2>Cost by feature</h2></div></div><div class="table-wrap"><div class="table-scroll"><table class="data ai-gov-table"><thead><tr><th>Feature</th><th>Requests</th><th>Tokens</th><th>Estimated cost</th></tr></thead><tbody>${features || `<tr><td colspan="4"><div class="empty-mini">No AI requests yet.</div></td></tr>`}</tbody></table></div></div></section>
    <section class="ai-gov-card ai-gov-span-2"><div class="ai-card-head"><div><span class="ai-card-kicker">Models</span><h2>Cost by model</h2></div></div><div class="table-wrap"><div class="table-scroll"><table class="data ai-gov-table"><thead><tr><th>Model</th><th>Requests</th><th>Tokens</th><th>Estimated cost</th></tr></thead><tbody>${models || `<tr><td colspan="4"><div class="empty-mini">No model usage yet.</div></td></tr>`}</tbody></table></div></div></section>
    <section class="ai-gov-card"><div class="ai-card-head"><div><span class="ai-card-kicker">People</span><h2>Top users</h2></div></div><div class="table-wrap"><div class="table-scroll"><table class="data ai-gov-table"><thead><tr><th>User</th><th>Requests</th><th>Tokens</th><th>Estimated cost</th></tr></thead><tbody>${users || `<tr><td colspan="4"><div class="empty-mini">No user activity.</div></td></tr>`}</tbody></table></div></div></section>
    <section class="ai-gov-card"><div class="ai-card-head"><div><span class="ai-card-kicker">Structure</span><h2>Org units</h2></div></div><div class="table-wrap"><div class="table-scroll"><table class="data ai-gov-table"><thead><tr><th>Org unit</th><th>Requests</th><th>Tokens</th><th>Estimated cost</th></tr></thead><tbody>${orgs || `<tr><td colspan="4"><div class="empty-mini">No org-unit activity.</div></td></tr>`}</tbody></table></div></div></section>
    <section class="ai-gov-card ai-gov-span-2"><div class="ai-card-head"><div><span class="ai-card-kicker">Groups</span><h2>Cost by group</h2><p>A user can belong to more than one group, so group totals can exceed the organization total.</p></div></div><div class="table-wrap"><div class="table-scroll"><table class="data ai-gov-table"><thead><tr><th>Group</th><th>Requests</th><th>Tokens</th><th>Estimated cost</th></tr></thead><tbody>${groups || `<tr><td colspan="4"><div class="empty-mini">No group activity.</div></td></tr>`}</tbody></table></div></div></section>
  </div>`;
}

function aiGovAuditPanel() {
  const settings = aiGovState.settings || {};
  const activity = aiGovState.activity || {};
  const entries = activity.entries || [];
  const rows = entries.map((item) => `<tr>
    <td class="cell-sub">${formatDate(item.createdAt, { time: true })}</td>
    <td><b>${esc(item.userEmail || "System")}</b></td>
    <td><span class="badge neutral">${esc(item.feature || "assistant")}</span></td>
    <td>${esc(item.model || "—")}</td>
    <td>${(Number(item.inputTokens || 0) + Number(item.outputTokens || 0)).toLocaleString()}</td>
    <td><span class="status ${item.status === "ok" ? "good" : "warn"}"><span class="dot ${item.status === "ok" ? "good" : "warn"}"></span>${esc(item.status || "ok")}</span></td>
    <td class="cell-sub" title="${esc(item.error || "")}">${esc(item.error || "—")}</td>
  </tr>`).join("");
  const filter = aiGovState.activityFilter;
  const exportParams = new URLSearchParams();
  ["q", "feature", "status", "user", "from", "to"].forEach((key) => { if (filter[key]) exportParams.set(key, filter[key]); });
  return `<div class="ai-gov-grid">
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Retention</span><h2>AI audit and observability</h2><p>Metadata only: who used which feature, when, with which model and token count. Prompt and response content is not stored in this feed.</p></div><a class="btn secondary small" href="./api/ai/governance/activity.csv?${exportParams.toString()}" download>${icon("download")}Export CSV</a></div>
      <div class="ai-gov-filter-grid">
        <label class="field"><span>Search</span><input id="aiGovActivitySearch" value="${esc(filter.q)}" placeholder="user, feature, model, error"></label>
        <label class="field"><span>Feature</span><select id="aiGovActivityFeature"><option value="">All features</option>${AI_GOV_FEATURES.map(([key, label]) => `<option value="${esc(key)}" ${filter.feature === key ? "selected" : ""}>${esc(label)}</option>`).join("")}<option value="assistant" ${filter.feature === "assistant" ? "selected" : ""}>Other</option></select></label>
        <label class="field"><span>Status</span><select id="aiGovActivityStatus"><option value="">All statuses</option><option value="ok" ${filter.status === "ok" ? "selected" : ""}>OK</option><option value="error" ${filter.status === "error" ? "selected" : ""}>Error</option></select></label>
        <label class="field"><span>User</span><input id="aiGovActivityUser" value="${esc(filter.user)}" placeholder="alice@company.com"></label>
        <label class="field"><span>From</span><input type="date" id="aiGovActivityFrom" value="${esc(filter.from)}"></label>
        <label class="field"><span>To</span><input type="date" id="aiGovActivityTo" value="${esc(filter.to)}"></label>
      </div>
      <div class="ai-gov-inline-actions"><button class="btn secondary small" type="button" data-gov-activity-clear>Clear</button><button class="btn primary small" type="button" data-gov-activity-apply>${icon("search")}Apply</button></div>
      <div class="table-wrap"><div class="table-scroll"><table class="data ai-gov-table"><thead><tr><th>Time</th><th>User</th><th>Feature</th><th>Model</th><th>Tokens</th><th>Status</th><th>Error</th></tr></thead><tbody>${rows || `<tr><td colspan="7"><div class="empty-mini">No AI activity matches these filters.</div></td></tr>`}</tbody></table></div></div>
      <div class="ai-gov-pager"><span>${Number(activity.total || 0).toLocaleString()} events · page ${Number(activity.page || 1)} of ${Number(activity.pages || 1)}</span><span><button class="btn secondary small" type="button" data-gov-activity-page="prev" ${Number(activity.page || 1) <= 1 ? "disabled" : ""}>${icon("chevron-left")}Previous</button><button class="btn secondary small" type="button" data-gov-activity-page="next" ${Number(activity.page || 1) >= Number(activity.pages || 1) ? "disabled" : ""}>Next${icon("chevron-right")}</button></span></div>
    </section>
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Policy</span><h2>Retention and SIEM</h2><p>The webmail worker deletes AI activity and guardrail events older than the retention window.</p></div></div>
      <div class="ai-gov-form-grid">
        ${aiGovNumber("audit.retentionDays", "Retention (days)", 0, 3650)}
        ${aiGovCheck("audit.siemEnabled", "Stream ai.* events to SIEM", "Blocked and redacted AI events enter the existing HMAC-signed delivery queue.")}
      </div>
    </section>
  </div>`;
}

function aiGovAccessPanel() {
  const access = aiGovState.settings?.access || {};
  const roleRows = AI_GOV_ROLES.map(([role, label]) => `<tr><td><b>${esc(label)}</b></td>${AI_GOV_FEATURES.map(([feature]) => {
    const allowed = (access.roleFeatures?.[role] || []).includes(feature);
    return `<td><label class="ai-gov-matrix-cell"><input type="checkbox" data-gov-role="${esc(role)}" data-gov-feature="${esc(feature)}" ${allowed ? "checked" : ""}><span>${icon("check")}</span></label></td>`;
  }).join("")}</tr>`).join("");
  return `<div class="ai-gov-grid">
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Webmail</span><h2>Feature flags</h2><p>Turn a feature off for everyone. Per-role access is applied after this switch.</p></div></div>
      <div class="ai-gov-check-grid">${AI_GOV_FEATURES.map(([feature, label, copy]) => aiGovCheck(`access.webmailFeatures.${feature}`, label, copy)).join("")}</div>
    </section>
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">RBAC</span><h2>Role access matrix</h2><p>Owners and administrators are always allowed to configure AI governance. Read-only users have no AI by default.</p></div></div>
      <div class="table-wrap"><div class="table-scroll"><table class="data ai-gov-table ai-gov-matrix"><thead><tr><th>Role</th>${AI_GOV_FEATURES.map(([, label]) => `<th>${esc(label)}</th>`).join("")}</tr></thead><tbody>${roleRows}</tbody></table></div></div>
    </section>
    <section class="ai-gov-card ai-gov-span-2">
      <div class="ai-card-head"><div><span class="ai-card-kicker">Admin surface</span><h2>Admin AI assistants</h2><p>These flags reserve the admin-surface capabilities. They are gated separately from webmail access and are staged for a later enterprise surface.</p></div></div>
      <div class="ai-gov-check-grid">
        ${aiGovCheck("access.adminFeatures.policyDrafting", "AI policy drafting", "Draft policy language and DLP explanations.")}
        ${aiGovCheck("access.adminFeatures.threatTriage", "Threat triage", "Summarize quarantined threats and suggest dispositions.")}
        ${aiGovCheck("access.adminFeatures.auditQA", "Audit Q&A", "Answer questions over the tenant audit trail.")}
        ${aiGovCheck("access.adminFeatures.deliverabilityAssistant", "Deliverability assistant", "Explain delivery failures and DNS posture.")}
      </div>
    </section>
  </div>`;
}

function aiGovPanel(tab) {
  switch (tab) {
    case "routing": return aiGovRoutingPanel();
    case "guardrails": return aiGovGuardrailsPanel();
    case "privacy": return aiGovPrivacyPanel();
    case "prompts": return aiGovPromptsPanel();
    case "analytics": return aiGovAnalyticsPanel();
    case "audit": return aiGovAuditPanel();
    case "access": return aiGovAccessPanel();
    default: return aiGovOverviewPanel();
  }
}

function paintAIGovernance() {
  const settings = aiGovState.settings || {};
  const tabs = AI_GOV_TABS.map(([key, label, iconName]) => `<button class="ai-gov-tab ${aiGovState.tab === key ? "is-active" : ""}" type="button" data-gov-tab="${key}">${icon(iconName)}${esc(label)}</button>`).join("");
  $("#viewRoot").innerHTML = `<section class="ai-gov-hero">
    <div><span class="audit-eyebrow">${icon("shield")}Enterprise Edition · AI control plane</span><h1 class="page-title">AI governance</h1><p class="page-sub">Routing, guardrails, data boundaries, prompts, cost and observability for ${esc(state.activeTenant?.name || "this organization")}.</p></div>
    <div class="head-actions"><a class="btn secondary" href="#/ai">${icon("sparkles")}Assistant overview</a></div>
  </section>
  ${aiGovStatusBar()}
  <div class="ai-gov-tabs" role="tablist">${tabs}</div>
  <div class="ai-gov-panel">${aiGovPanel(aiGovState.tab)}</div>`;
  bindAIGovernance();
}

function bindAIGovernance() {
  $$("[data-gov-tab]").forEach((button) => button.addEventListener("click", () => {
    aiGovState.tab = button.dataset.govTab;
    paintAIGovernance();
    if (aiGovState.tab === "analytics" && !aiGovState.analytics) loadAIGovAnalytics();
    if (aiGovState.tab === "audit" && !aiGovState.activity) loadAIGovActivity();
  }));
  $$("[data-gov-path]").forEach((input) => {
    const eventName = input.type === "checkbox" || input.tagName === "SELECT" ? "change" : "input";
    input.addEventListener(eventName, () => {
      let value = input.type === "checkbox" ? input.checked : input.value;
      if (input.dataset.govNumber) value = Number(value || 0);
      if (input.dataset.govList) {
        value = String(value || "").split(/\n|,/).map((part) => part.trim()).filter(Boolean);
        if (input.dataset.govPath === "budgetAlerts.thresholds") value = value.map((part) => Number(part)).filter((part) => Number.isFinite(part));
      }
      if (input.dataset.govMb) {
        const mb = Math.max(0, Math.min(100, Number(value || 0)));
        aiGovSet(input.dataset.govMb, Math.round(mb * 1024 * 1024));
        return;
      }
      aiGovSet(input.dataset.govPath, value);
    });
  });
  $$("[data-gov-feature-model]").forEach((select) => select.addEventListener("change", () => {
    const feature = select.dataset.govFeatureModel;
    if (!aiGovState.settings.routing.featureModels) aiGovState.settings.routing.featureModels = {};
    aiGovState.settings.routing.featureModels[feature] = select.value;
    aiGovState.dirty = true;
    paintAIGovernance();
  }));
  $$("[data-gov-feature-custom]").forEach((input) => input.addEventListener("input", () => {
    if (!aiGovState.settings.routing.featureModels) aiGovState.settings.routing.featureModels = {};
    aiGovState.settings.routing.featureModels[input.dataset.govFeatureCustom] = input.value.trim();
    aiGovState.dirty = true;
    updateAIGovSaveState();
  }));
  $("#aiGovFallbackProvider")?.addEventListener("change", () => {
    aiGovState.settings.routing.fallbackProvider = $("#aiGovFallbackProvider")?.value || "";
    aiGovState.settings.routing.fallbackModel = "";
    aiGovState.dirty = true;
    paintAIGovernance();
  });
  $("#aiGovFallbackModel")?.addEventListener("change", (event) => {
    aiGovState.settings.routing.fallbackModel = event.target.value;
    aiGovState.dirty = true;
    paintAIGovernance();
    if (event.target.value === "__custom") setTimeout(() => $("#aiGovFallbackModelCustom")?.focus(), 30);
  });
  $("#aiGovFallbackModelCustom")?.addEventListener("input", (event) => {
    aiGovState.settings.routing.fallbackModel = event.target.value.trim();
    aiGovState.dirty = true;
    updateAIGovSaveState();
  });
  $("#aiGovFallbackKey")?.addEventListener("input", (event) => { aiGovState.fallbackKey = event.target.value.trim(); });
  $("#aiGovClearFallbackKey")?.addEventListener("change", (event) => { aiGovState.clearFallbackKey = event.target.checked; });
  $("#aiGovPrompt")?.addEventListener("input", (event) => { aiGovState.promptDraft = event.target.value; aiGovState.promptDirty = true; updateAIGovSaveState(); });
  $("#aiGovPromptNote")?.addEventListener("input", (event) => { aiGovState.promptNote = event.target.value; });
  $$("[data-gov-template]").forEach((button) => button.addEventListener("click", () => {
    const template = (aiGovState.templates || []).find((item) => item.key === button.dataset.govTemplate);
    if (!template) return;
    aiGovState.promptDraft = template.prompt;
    aiGovState.promptDirty = true;
    const field = $("#aiGovPrompt");
    if (field) field.value = template.prompt;
    updateAIGovSaveState();
  }));
  $$("[data-gov-role]").forEach((input) => input.addEventListener("change", () => {
    const role = input.dataset.govRole;
    const feature = input.dataset.govFeature;
    if (!aiGovState.settings.access.roleFeatures) aiGovState.settings.access.roleFeatures = {};
    const current = new Set(aiGovState.settings.access.roleFeatures[role] || []);
    if (input.checked) current.add(feature); else current.delete(feature);
    aiGovState.settings.access.roleFeatures[role] = Array.from(current);
    aiGovState.dirty = true;
    updateAIGovSaveState();
  }));
  $$("[data-gov-approve]").forEach((button) => button.addEventListener("click", () => approveAIGovPrompt(button.dataset.govApprove)));
  $$("[data-gov-prompt-save]").forEach((button) => button.addEventListener("click", () => saveAIGovPrompt(button)));
  $$("[data-gov-save]").forEach((button) => button.addEventListener("click", () => saveAIGovernance(button)));
  $$("[data-gov-test]").forEach((button) => button.addEventListener("click", () => testAIGovConnection(button)));
  $$("[data-gov-preview]").forEach((button) => button.addEventListener("click", openAIGovPreview));
  $$("[data-gov-activity-apply]").forEach((button) => button.addEventListener("click", () => {
    aiGovState.activityFilter = {
      q: $("#aiGovActivitySearch")?.value.trim() || "",
      feature: $("#aiGovActivityFeature")?.value || "",
      status: $("#aiGovActivityStatus")?.value || "",
      user: $("#aiGovActivityUser")?.value.trim() || "",
      from: $("#aiGovActivityFrom")?.value || "",
      to: $("#aiGovActivityTo")?.value || "",
      page: 1, limit: 25
    };
    loadAIGovActivity();
  }));
  $$("[data-gov-activity-clear]").forEach((button) => button.addEventListener("click", () => {
    aiGovState.activityFilter = { q: "", feature: "", status: "", user: "", from: "", to: "", page: 1, limit: 25 };
    loadAIGovActivity();
  }));
  $$("[data-gov-activity-page]").forEach((button) => button.addEventListener("click", () => {
    aiGovState.activityFilter.page = Math.max(1, Number(aiGovState.activityFilter.page || 1) + (button.dataset.govActivityPage === "next" ? 1 : -1));
    loadAIGovActivity();
  }));
  updateAIGovSaveState();
}

function updateAIGovSaveState() {
  const button = $("[data-gov-save]");
  if (!button) return;
  button.disabled = aiGovState.saving || (!aiGovState.dirty && !aiGovState.promptDirty && !aiGovState.fallbackKey && !aiGovState.clearFallbackKey);
}

async function loadAIGovAnalytics() {
  try {
    aiGovState.analytics = await api("ai/governance/analytics?days=30");
    if (aiGovState.tab === "analytics") paintAIGovernance();
  } catch (error) { showError(error); }
}

async function loadAIGovActivity() {
  try {
    const filter = aiGovState.activityFilter;
    const params = new URLSearchParams({ page: String(filter.page || 1), limit: String(filter.limit || 25) });
    ["q", "feature", "status", "user", "from", "to"].forEach((key) => { if (filter[key]) params.set(key, filter[key]); });
    aiGovState.activity = await api("ai/governance/activity?" + params.toString());
    if (aiGovState.tab === "audit") paintAIGovernance();
  } catch (error) { showError(error); }
}

async function saveAIGovernance(button) {
  if (aiGovState.saving) return;
  aiGovState.saving = true;
  setBusy(button, true, "Saving…");
  try {
    const settings = aiGovClone(aiGovState.settings);
    if (settings.routing?.featureModels) {
      Object.keys(settings.routing.featureModels).forEach((feature) => {
        if (settings.routing.featureModels[feature] === "__custom") settings.routing.featureModels[feature] = "";
      });
    }
    if (settings.routing?.fallbackModel === "__custom") settings.routing.fallbackModel = "";
    const body = { settings, fallbackApiKey: aiGovState.fallbackKey || undefined, clearFallbackKey: aiGovState.clearFallbackKey };
    if (aiGovState.promptDirty) {
      body.systemPrompt = aiGovState.promptDraft;
      body.promptNote = aiGovState.promptNote;
    }
    const data = await api("ai/governance", { method: "PATCH", body });
    aiGovState.settings = data.settings;
    aiGovState.versions = data.promptVersions || [];
    aiGovState.hasFallbackKey = Boolean(data.hasFallbackKey);
    aiGovState.fallbackKey = "";
    aiGovState.clearFallbackKey = false;
    aiGovState.promptDirty = false;
    aiGovState.dirty = false;
    const pending = aiGovState.versions.some((version) => version.status === "pending");
    toast(pending && aiGovState.settings.prompts?.approvalRequired ? "Saved. The new prompt is pending approval." : "AI governance settings saved");
    paintAIGovernance();
  } catch (error) { showError(error); setBusy(button, false); }
  finally { aiGovState.saving = false; updateAIGovSaveState(); }
}

async function saveAIGovPrompt(button) {
  setBusy(button, true, "Saving…");
  try {
    const data = await api("ai/governance/prompts", { method: "POST", body: { systemPrompt: aiGovState.promptDraft, note: aiGovState.promptNote } });
    aiGovState.versions = data.promptVersions || [];
    aiGovState.promptDirty = false;
    if (data.status === "active") aiGovState.settings.prompts.activeVersion = data.version;
    toast(data.status === "pending" ? "Prompt submitted for approval" : "Prompt version saved");
    paintAIGovernance();
  } catch (error) { showError(error); setBusy(button, false); }
}

async function approveAIGovPrompt(id) {
  try {
    const data = await api(`ai/governance/prompts/${encodeURIComponent(id)}/approve`, { method: "POST", body: {} });
    aiGovState.versions = data.promptVersions || [];
    const active = aiGovState.versions.find((version) => version.status === "active");
    aiGovState.promptDraft = active?.prompt || aiGovState.promptDraft;
    toast("Prompt version approved");
    paintAIGovernance();
  } catch (error) { showError(error); }
}

async function testAIGovConnection(button) {
  if (aiGovState.testing) return;
  aiGovState.testing = true;
  setBusy(button, true, "Testing…");
  try {
    const ai = aiGovState.ai || {};
    const result = await api("ai/test-connection", { method: "POST", body: {
      provider: ai.provider, providerLabel: ai.providerLabel, endpoint: ai.endpoint, model: ai.model,
      apiKey: "", maxTokens: ai.maxTokens || 1024, temperature: ai.temperature ?? 0.7, timeoutSeconds: ai.timeoutSeconds || 30
    } });
    aiGovState.testResult = result;
    toast(`Provider replied in ${Number(result.latencyMs || 0).toLocaleString()} ms`);
  } catch (error) {
    aiGovState.testResult = { error: error.message || "Connection failed" };
  } finally {
    aiGovState.testing = false;
    setBusy(button, false);
    paintAIGovernance();
  }
}

function openAIGovPreview() {
  const settings = aiGovState.settings || {};
  const primary = aiGovState.gov?.primary || {};
  openModal({
    title: "Preview as user",
    subtitle: "What a mailbox user sees with the current enterprise AI policy.",
    iconName: "sparkles",
    body: `<div class="ai-gov-preview">
      <div class="ai-gov-preview-compose"><span class="ai-card-kicker">Compose · AI assistant</span><h3>Draft with AI</h3><div class="ai-gov-preview-field">Write a follow-up to the customer confirming Friday delivery.</div><div class="ai-gov-preview-actions"><span>Professional</span><span>Medium</span><button type="button" disabled>${icon("sparkles")}Generate</button></div></div>
      <div class="ai-gov-preview-note">${icon("shield")}Using <b>${esc(primary.providerLabel || primary.provider || "primary provider")}</b> · <code>${esc(primary.model || "no model")}</code>. ${settings.privacy?.includeBody ? "Message body and selected context are allowed." : "Mail body access is off, so only typed notes are sent."} ${settings.privacy?.includeAttachments ? "Attachments are allowed." : "Attachments are excluded."}</div>
      <div class="ai-gov-preview-summary"><span class="ai-card-kicker">Summary guardrail</span><p>${settings.guardrails?.piiScrub ? "PII identifiers are redacted before the provider call." : "PII scrubbing is off."} ${settings.guardrails?.injectionLevel === "high" ? "Email content is wrapped as untrusted data with strong injection instructions." : "Injection defence: " + esc(settings.guardrails?.injectionLevel || "off") + "."}</p></div>
    </div>`,
    footer: `<button class="btn secondary" data-modal-close>Close</button><a class="btn primary" href="#/ai-governance" data-modal-close>Back to governance</a>`
  });
}

async function renderAIGovernance() {
  loading("AI governance");
  try {
    const [gov, ai, insights] = await Promise.all([
      api("ai/governance"),
      api("ai"),
      api("ai/insights?days=30").catch(() => null)
    ]);
    aiGovState.gov = gov;
    aiGovState.ai = Object.assign({}, ai.ai || {}, { providers: ai.providers || [] });
    aiGovState.insights = insights;
    aiGovState.settings = aiGovClone(gov.settings || {});
    aiGovState.versions = gov.promptVersions || [];
    aiGovState.templates = gov.templates || [];
    aiGovState.capabilities = gov.capabilities || [];
    aiGovState.hasFallbackKey = Boolean(gov.hasFallbackKey);
    const active = aiGovState.versions.find((version) => version.status === "active");
    aiGovState.promptDraft = active?.prompt || aiGovState.ai.systemPrompt || "";
    aiGovState.promptNote = "";
    aiGovState.promptDirty = false;
    aiGovState.dirty = false;
    aiGovState.activityFilter.page = 1;
    paintAIGovernance();
    loadAIGovAnalytics();
    loadAIGovActivity();
  } catch (error) { viewError(error); }
}
