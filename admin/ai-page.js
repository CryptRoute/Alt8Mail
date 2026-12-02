/* AI workspace: onboarding, provider setup and usage insights. */

const aiPageState = { ai: null, insights: null, providers: [], draft: null, saving: false };

const AI_PROVIDER_LOGO = {
  openai: '<svg viewBox="0 0 32 32" aria-hidden="true"><path d="M16 4.5 26 10v12l-10 5.5L6 22V10l10-5.5Z" fill="none" stroke="currentColor" stroke-width="1.7"/><path d="M11 12.2 16 9l5 3.2v6.6L16 22l-5-3.2v-6.6Z" fill="currentColor" opacity=".22"/><path d="m16 9 5 3.2M21 18.8 16 22l-5-3.2M11 12.2 6 10m5 2.2v6.6M21 12.2 26 10" fill="none" stroke="currentColor" stroke-width="1.4"/></svg>',
  anthropic: '<svg viewBox="0 0 32 32" aria-hidden="true"><path d="M6 25 14 7h4l8 18h-4.4l-1.7-4.2h-8L10.2 25H6Zm6.7-7.6h6.4L16 10.1l-3.3 7.3Z" fill="currentColor"/></svg>',
  google: '<svg viewBox="0 0 32 32" aria-hidden="true"><path d="M16 3.5c.7 6 2.7 8.8 8.5 9.5-5.8.7-7.8 3.5-8.5 9.5-.7-6-2.7-8.8-8.5-9.5 5.8-.7 7.8-3.5 8.5-9.5Z" fill="currentColor"/><path d="M25.5 19.5c.35 3 1.35 4.4 4.25 4.75-2.9.35-3.9 1.75-4.25 4.75-.35-3-1.35-4.4-4.25-4.75 2.9-.35 3.9-1.75 4.25-4.75Z" fill="currentColor" opacity=".7"/></svg>',
  azure: '<svg viewBox="0 0 32 32" aria-hidden="true"><path d="M6 7h9.5L25 25H15L6 7Z" fill="currentColor" opacity=".9"/><path d="M15.5 7H26L17 25h-9L15.5 7Z" fill="currentColor" opacity=".45"/></svg>',
  deepseek: '<svg viewBox="0 0 32 32" aria-hidden="true"><path d="M5 17c3.8-6.6 10.2-9.8 16.7-7.4 2.2.8 3.6 2.4 4.3 4.5-2.3 3.8-6.4 6.4-11.2 6.4-4.2 0-7.6-1.3-9.8-3.5Z" fill="currentColor" opacity=".24"/><path d="M8 18.5c3.6.9 7.6.2 10.7-2.2M14.5 12.2v5.4l4.2 2.5" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/><circle cx="16" cy="12" r="1.7" fill="currentColor"/></svg>',
  mistral: '<svg viewBox="0 0 32 32" aria-hidden="true"><path d="M6 8h5v16H6V8Zm7.5 4h5v12h-5V12Zm7.5-4h5v16h-5V8Z" fill="currentColor"/><path d="M6 8h5v4H6V8Zm7.5 4h5v4h-5v-4Zm7.5-4h5v4h-5V8Z" fill="currentColor" opacity=".45"/></svg>',
  groq: '<svg viewBox="0 0 32 32" aria-hidden="true"><path d="M18.5 3 8 18h6.5L13 29l10.5-15H17l1.5-11Z" fill="currentColor"/></svg>',
  together: '<svg viewBox="0 0 32 32" aria-hidden="true"><circle cx="12" cy="16" r="7" fill="currentColor" opacity=".28"/><circle cx="20" cy="16" r="7" fill="currentColor" opacity=".55"/><circle cx="16" cy="16" r="3" fill="currentColor"/></svg>',
  xai: '<svg viewBox="0 0 32 32" aria-hidden="true"><path d="M7 6l18 20M25 6 7 26" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round"/><path d="M7 6h5l13 20h-5L7 6Z" fill="currentColor" opacity=".2"/></svg>',
  openrouter: '<svg viewBox="0 0 32 32" aria-hidden="true"><path d="M5 10h7c3 0 4 2 5 5s2 5 5 5h5M5 22h7c3 0 4-2 5-5s2-5 5-5h5" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/><path d="m24 7 4 3-4 3M24 17l4 3-4 3" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round"/></svg>',
  custom: '<svg viewBox="0 0 32 32" aria-hidden="true"><circle cx="16" cy="16" r="9" fill="none" stroke="currentColor" stroke-width="1.8"/><path d="M16 10v12M10 16h12" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/></svg>'
};

function aiProviderFor(code) {
  return (aiPageState.providers || []).find((provider) => provider.code === code) || null;
}

function aiProviderLogo(code, size = "") {
  const key = AI_PROVIDER_LOGO[code] ? code : "custom";
  const provider = aiProviderFor(code);
  return `<span class="ai-provider-mark ${size}" style="--provider-color:${esc(provider?.color || "#5b6978")}">${AI_PROVIDER_LOGO[key]}</span>`;
}

function aiStatusBadge(enabled) {
  return `<span class="ai-status ${enabled ? "is-on" : "is-off"}"><span class="dot ${enabled ? "good" : "neutral"}"></span>${enabled ? "Assistant live" : "Configured · off"}</span>`;
}

function aiFilledSeries(series, days) {
  const byDate = new Map((series || []).map((item) => [item.date, item]));
  const result = [];
  const today = new Date();
  for (let offset = days - 1; offset >= 0; offset -= 1) {
    const day = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), today.getUTCDate() - offset));
    const key = day.toISOString().slice(0, 10);
    result.push(byDate.get(key) || { date: key, requests: 0, inputTokens: 0, outputTokens: 0, errors: 0 });
  }
  return result;
}

function aiBarChart(series, key, label, colorClass) {
  const max = Math.max(1, ...series.map((item) => Number(item[key] || 0)));
  const bars = series.map((item) => {
    const value = Number(item[key] || 0);
    const height = Math.max(value ? 4 : 0, Math.round((value / max) * 100));
    return `<span class="ai-chart-bar ${colorClass}" style="height:${height}%" title="${esc(item.date)}: ${value.toLocaleString()} ${esc(label)}"></span>`;
  }).join("");
  const first = series[0]?.date || "";
  const middle = series[Math.floor(series.length / 2)]?.date || "";
  return `<div class="ai-chart"><div class="ai-chart-y"><span>${max.toLocaleString()}</span><span>${Math.round(max / 2).toLocaleString()}</span><span>0</span></div><div class="ai-chart-plot" role="img" aria-label="${esc(label)} per day">${bars}</div></div>
    <div class="ai-chart-x"><span>${esc(first.slice(5))}</span><span>${esc(middle.slice(5))}</span><span>Today</span></div>`;
}

function aiTokenChart(series) {
  const max = Math.max(1, ...series.map((item) => Number(item.inputTokens || 0) + Number(item.outputTokens || 0)));
  const bars = series.map((item) => {
    const input = Number(item.inputTokens || 0);
    const output = Number(item.outputTokens || 0);
    const total = input + output;
    const height = Math.max(total ? 4 : 0, Math.round((total / max) * 100));
    const inPart = total ? Math.round((input / total) * 100) : 0;
    return `<span class="ai-token-bar" style="height:${height}%" title="${esc(item.date)}: ${input.toLocaleString()} input · ${output.toLocaleString()} output"><i style="height:${inPart}%"></i></span>`;
  }).join("");
  const first = series[0]?.date || "";
  const middle = series[Math.floor(series.length / 2)]?.date || "";
  return `<div class="ai-chart"><div class="ai-chart-y"><span>${max.toLocaleString()}</span><span>${Math.round(max / 2).toLocaleString()}</span><span>0</span></div><div class="ai-chart-plot" role="img" aria-label="Estimated tokens per day">${bars}</div></div>
    <div class="ai-chart-x"><span>${esc(first.slice(5))}</span><span>${esc(middle.slice(5))}</span><span>Today</span></div>`;
}

function aiMetric(label, value, meta, iconName, tone = "") {
  return `<div class="ai-metric ${tone}"><span class="ai-metric-icon">${icon(iconName)}</span><span class="ai-metric-label">${esc(label)}</span><b class="ai-metric-value">${esc(value)}</b><span class="ai-metric-meta">${esc(meta)}</span></div>`;
}

function aiConfigSummary(ai) {
  const provider = aiProviderFor(ai.provider);
  return `<div class="ai-config-card">
    <div class="ai-config-head">${aiProviderLogo(ai.provider, "is-large")}<div><b>${esc(ai.providerLabel || provider?.name || ai.provider || "No provider")}</b><small>${esc(ai.model || "No model selected")}</small></div>${aiStatusBadge(ai.enabled)}</div>
    <div class="ai-config-rows"><div><span>Endpoint</span><code>${esc(ai.endpoint || provider?.endpoint || "Not set")}</code></div><div><span>Credential</span><b>${ai.hasKey ? "Encrypted and saved" : "Not configured"}</b></div><div><span>Max tokens</span><b>${Number(ai.maxTokens || 1024).toLocaleString()}</b></div></div>
    <div class="ai-config-actions"><button class="btn secondary" type="button" data-ai-manage>${icon("sliders")}Manage provider</button>${ai.enabled ? `<button class="btn ghost" type="button" data-ai-disable>${icon("pause")}Disable</button>` : ""}</div>
  </div>`;
}

async function renderAI() {
  loading("AI workspace");
  try {
    const [data, insights] = await Promise.all([
      api("ai"),
      api("ai/insights?days=30").catch(() => null)
    ]);
    aiPageState.ai = data.ai;
    aiPageState.providers = data.providers || [];
    aiPageState.insights = insights;
    state.ai = Object.assign({}, state.ai, { enabled: data.ai.enabled });
    paintAIPage();
  } catch (error) { viewError(error); }
}

function paintAIPage() {
  const ai = aiPageState.ai || {};
  const insights = aiPageState.insights;
  const configured = Boolean(ai.hasKey && ai.model);
  const provider = aiProviderFor(ai.provider);
  if (!configured) {
    paintAIOnboarding();
    return;
  }
  const totals = insights?.totals || {};
  const series = aiFilledSeries(insights?.series || [], 30);
  const providerRows = (insights?.providers || []).map((item) => {
    const share = totals.requests ? Math.round((Number(item.requests || 0) / Number(totals.requests)) * 100) : 0;
    return `<div class="ai-mix-row"><div><b>${esc(item.providerLabel || item.provider)}</b><small>${esc(item.model || "—")}</small></div><span>${Number(item.requests || 0).toLocaleString()} req</span><i><em style="width:${share}%"></em></i></div>`;
  }).join("");
  const userRows = (insights?.users || []).map((item) => `<tr><td><b>${esc(item.email || "—")}</b><small class="cell-sub">${esc(item.domain || "")}</small></td><td>${Number(item.requests || 0).toLocaleString()}</td><td>${(Number(item.inputTokens || 0) + Number(item.outputTokens || 0)).toLocaleString()}</td></tr>`).join("");
  const domainRows = (insights?.domains || []).map((item) => `<tr><td><b>${esc(item.domain || "—")}</b></td><td>${Number(item.users || 0).toLocaleString()}</td><td>${Number(item.requests || 0).toLocaleString()}</td><td>${Number(item.tokens || 0).toLocaleString()}</td></tr>`).join("");
  const recentRows = (insights?.recent || []).map((item) => `<tr><td class="cell-sub">${formatDate(item.createdAt, { time: true })}</td><td><b>${esc(item.userEmail || "System")}</b></td><td>${esc(item.providerLabel || item.provider)}<small class="cell-sub">${esc(item.model || "")}</small></td><td><span class="badge neutral">${esc(item.feature || "assistant")}</span></td><td>${(Number(item.inputTokens || 0) + Number(item.outputTokens || 0)).toLocaleString()}</td><td><span class="status ${item.status === "ok" ? "good" : "warn"}"><span class="dot ${item.status === "ok" ? "good" : "warn"}"></span>${esc(item.status === "ok" ? "OK" : "Error")}</span></td></tr>`).join("");
  const emptyInsights = !Number(totals.requests || 0);
  $("#viewRoot").innerHTML = `<section class="ai-hub-hero">
      <div class="ai-hub-hero-copy">
        <span class="ai-hub-eyebrow">${icon("sparkles")}AI workspace · ${esc(ai.providerLabel || provider?.short || "Provider connected")}</span>
        <h1>AI that moves work forward, inside your mail.</h1>
        <p>Your team writes, summarizes and translates with ${esc(ai.providerLabel || provider?.name || "your provider")}. Every request stays inside your organization's provider account.</p>
        <div class="ai-hub-hero-actions"><button class="btn primary" type="button" data-ai-manage>${icon("sliders")}Manage provider</button>${state.enterprise && !(state.license?.seatsEnabled === true && state.license?.seatActive === false) && typeof enterpriseEntitled === "function" && enterpriseEntitled("ai_governance") ? `<a class="btn secondary" href="#/ai-governance">${icon("shield")}AI governance</a>` : ""}</div>
      </div>
      <div class="ai-hub-hero-side">
        ${aiConfigSummary(ai)}
      </div>
    </section>
    ${ai.enabled ? "" : `<div class="ai-hub-notice">${icon("alert")}<div><b>The provider is connected, but the assistant is off.</b><p>Enable it to turn on compose generation, summaries and translation for every mailbox.</p></div><button class="btn primary small" type="button" data-ai-manage>Review &amp; enable</button></div>`}
    <div class="ai-metric-grid">
      ${aiMetric("Requests · 30 days", Number(totals.requests || 0).toLocaleString(), "Successful and failed provider calls", "sparkles")}
      ${aiMetric("Tokens used", (Number(totals.inputTokens || 0) + Number(totals.outputTokens || 0)).toLocaleString(), `${Number(totals.inputTokens || 0).toLocaleString()} in · ${Number(totals.outputTokens || 0).toLocaleString()} out`, "layers")}
      ${aiMetric("Active users", Number(totals.activeUsers || 0).toLocaleString(), "People who used AI in this window", "users")}
      ${aiMetric("Average latency", `${Number(totals.averageLatencyMs || 0).toLocaleString()} ms`, "Provider response time", "clock")}
      ${aiMetric("Success rate", `${Number(totals.successRate || 0).toFixed(1)}%`, "Calls that completed", "check", Number(totals.successRate || 0) >= 98 ? "is-good" : "")}
    </div>
    <div class="ai-insight-grid">
      <section class="ai-insight-card ai-chart-card">
        <div class="ai-card-head"><div><span class="ai-card-kicker">Volume</span><h2>AI requests by day</h2><p>How often your organization reaches for the assistant.</p></div><span class="badge neutral">Last 30 days</span></div>
        <div class="ai-chart-legend"><span><i class="ai-legend-swatch requests"></i>Requests</span></div>
        ${aiBarChart(series, "requests", "requests", "requests")}
      </section>
      <section class="ai-insight-card ai-chart-card">
        <div class="ai-card-head"><div><span class="ai-card-kicker">Tokens</span><h2>Estimated token flow</h2><p>Input context and generated output across the month.</p></div><span class="badge neutral">Estimated</span></div>
        <div class="ai-chart-legend"><span><i class="ai-legend-swatch input"></i>Input tokens</span><span><i class="ai-legend-swatch output"></i>Output tokens</span></div>
        ${aiTokenChart(series)}
      </section>
      <section class="ai-insight-card">
        <div class="ai-card-head"><div><span class="ai-card-kicker">Models</span><h2>Provider mix</h2><p>Which model your team leans on.</p></div></div>
        <div class="ai-mix-list">${providerRows || `<div class="empty-mini">No provider usage yet.</div>`}</div>
      </section>
      <section class="ai-insight-card">
        <div class="ai-card-head"><div><span class="ai-card-kicker">Adoption</span><h2>Top users</h2><p>The people getting the most from AI.</p></div><span class="badge neutral">${(insights?.users || []).length}</span></div>
        <div class="table-wrap"><div class="table-scroll"><table class="data ai-mini-table"><thead><tr><th>User</th><th>Requests</th><th>Tokens</th></tr></thead><tbody>${userRows || `<tr><td colspan="3"><div class="empty-mini">No user activity yet.</div></td></tr>`}</tbody></table></div></div>
      </section>
      <section class="ai-insight-card">
        <div class="ai-card-head"><div><span class="ai-card-kicker">Domains</span><h2>Usage by domain</h2><p>Where AI adoption is concentrated.</p></div></div>
        <div class="table-wrap"><div class="table-scroll"><table class="data ai-mini-table"><thead><tr><th>Domain</th><th>Users</th><th>Requests</th><th>Tokens</th></tr></thead><tbody>${domainRows || `<tr><td colspan="4"><div class="empty-mini">No domain activity yet.</div></td></tr>`}</tbody></table></div></div>
      </section>
      <section class="ai-insight-card ai-recent-card">
        <div class="ai-card-head"><div><span class="ai-card-kicker">Live trail</span><h2>Recent AI activity</h2><p>The latest requests, who made them and how the provider responded.</p></div></div>
        <div class="table-wrap"><div class="table-scroll"><table class="data ai-mini-table"><thead><tr><th>Time</th><th>User</th><th>Provider</th><th>Feature</th><th>Tokens</th><th>Status</th></tr></thead><tbody>${recentRows || `<tr><td colspan="6"><div class="empty-mini">No AI requests have been recorded yet.</div></td></tr>`}</tbody></table></div></div>
      </section>
    </div>
    ${emptyInsights ? `<div class="ai-empty-insight">${icon("sparkles")}<div><b>Your analytics will appear here.</b><p>Open webmail and use the AI compose or summary action once. Requests, tokens, users and domains will populate this page automatically.</p></div><a class="btn secondary small" href="../" target="_blank" rel="noopener">${icon("external")}Open webmail</a></div>` : ""}`;
  bindAIPage();
}

function paintAIOnboarding() {
  const ai = aiPageState.ai || {};
  const providers = (aiPageState.providers || []).filter((provider) => provider.code !== "custom").slice(0, 10);
  $("#viewRoot").innerHTML = `<section class="ai-onboard-hero">
      <div class="ai-onboard-copy">
        <span class="ai-hub-eyebrow">${icon("sparkles")}AI workspace · Bring your own model</span>
        <h1>Put AI to work in every mailbox.</h1>
        <p>Connect your organization's AI provider once. Your team gets writing help, instant summaries, translation and meeting prep inside webmail — with your own key, budget and data boundary.</p>
        <div class="ai-onboard-actions"><button class="btn primary" type="button" data-ai-manage>${icon("sparkles")}Set up AI provider</button><a class="btn secondary" href="#/enterprise-features">${icon("lock")}Explore AI features</a></div>
        <div class="ai-onboard-note">${icon("shield")}No shared vendor key. Requests go only to the provider you connect.</div>
      </div>
      <div class="ai-onboard-visual" aria-hidden="true">
        <div class="ai-mock-window">
          <div class="ai-mock-head"><span>${icon("sparkles")}Compose with AI</span><i></i><i></i></div>
          <div class="ai-mock-body"><div class="ai-mock-line wide"></div><div class="ai-mock-line"></div><div class="ai-mock-line short"></div><div class="ai-mock-suggest"><span>${icon("sparkles")}</span><div><b>Make this warmer</b><small>Adjust tone without losing the facts.</small></div></div><div class="ai-mock-line"></div><div class="ai-mock-line short"></div></div>
        </div>
      </div>
    </section>
    <div class="ai-provider-strip"><span>Works with the providers your team already trusts</span><div>${providers.map((provider) => `<span class="ai-provider-pill">${aiProviderLogo(provider.code)}${esc(provider.short || provider.name)}</span>`).join("")}</div></div>
    <div class="ai-benefit-grid">
      <article class="ai-benefit-card"><span>${icon("mail")}</span><h2>Write faster, in your voice</h2><p>Draft replies, adjust tone and shorten messages without leaving the compose window. Your organization instructions travel with every request.</p></article>
      <article class="ai-benefit-card"><span>${icon("list")}</span><h2>Understand a thread in seconds</h2><p>Summaries focus on the newest messages and the state of the conversation, so people can catch up before they reply.</p></article>
      <article class="ai-benefit-card"><span>${icon("globe")}</span><h2>Talk to anyone, anywhere</h2><p>Translate incoming mail and selections into 36 languages while preserving names, links, dates and numbers.</p></article>
      <article class="ai-benefit-card"><span>${icon("shield")}</span><h2>Keep the data boundary</h2><p>The API key is AES-GCM encrypted, never returned to the browser, and every request is tied to a named user in your organization.</p></article>
    </div>
    <div class="ai-onboard-setup"><div><span class="ai-card-kicker">Ready in a few minutes</span><h2>Bring your key. We handle the workspace.</h2><p>Choose from 10 providers or connect any OpenAI-compatible endpoint. Test the connection before saving, then turn on the assistant for everyone.</p></div><button class="btn primary" type="button" data-ai-manage>${icon("plus")}Connect a provider</button></div>`;
  bindAIPage();
}

function bindAIPage() {
  $$("[data-ai-manage]").forEach((button) => button.addEventListener("click", () => openAISetupModal()));
  $("[data-ai-disable]")?.addEventListener("click", async () => {
    if (!(await confirmDialog("Disable AI assistant", "Compose generation, summaries and translation will stop for every mailbox. The provider configuration is kept.", "Disable assistant", true))) return;
    try {
      await api("ai", { method: "PATCH", body: { enabled: false } });
      toast("AI assistant disabled");
      await renderAI();
    } catch (error) { showError(error); }
  });
}

function aiDraftDefaults() {
  const ai = aiPageState.ai || {};
  const provider = aiProviderFor(ai.provider) || aiPageState.providers[0] || { code: "openai", endpoint: "", models: [] };
  return {
    provider: ai.provider || provider.code,
    providerLabel: ai.providerLabel && ai.provider === "custom" ? ai.providerLabel : "",
    model: ai.model || (provider.models || [])[0] || "",
    customModel: false,
    endpoint: ai.endpoint || provider.endpoint || "",
    apiKey: "",
    maxTokens: Number(ai.maxTokens || 1024),
    temperature: Number(ai.temperature ?? 0.7),
    timeoutSeconds: Number(ai.timeoutSeconds || 30),
    systemPrompt: ai.systemPrompt || "",
    monthlyBudgetCents: Number(ai.monthlyBudgetCents || 0),
    tested: false,
    testResult: null
  };
}

function openAISetupModal() {
  aiPageState.draft = aiDraftDefaults();
  openModal({
    title: "Connect your AI provider",
    subtitle: "Choose a provider, test the connection, then save and enable the assistant.",
    iconName: "sparkles", wide: true,
    body: `<div id="aiSetupBody"></div>`,
    footer: `<div class="ai-setup-foot"><span class="ai-setup-foot-note" id="aiSetupFootNote">${icon("info", "icon-sm")}A successful test is required before saving.</span><div class="ai-setup-foot-actions"><button class="btn secondary" type="button" data-modal-close>Cancel</button><button class="btn secondary" type="button" data-ai-test>${icon("play")}Test connection</button><button class="btn primary" type="button" data-ai-save disabled>${icon("check")}Save &amp; enable</button></div></div>`
  });
  paintAISetupModal();
}

function aiSelectedProvider() {
  return aiProviderFor(aiPageState.draft.provider) || aiPageState.providers[0] || { code: "openai", models: [], endpoint: "", keyPrefix: "" };
}

function aiKeyLabel(provider) {
  const prefix = provider.code === "custom" ? ($("#aiCustomPrefix")?.value.trim() || "") : (provider.keyPrefix || "");
  return `API key${prefix ? ` · starts with ${prefix}` : ""}`;
}

function aiEndpointHint(provider) {
  switch (provider.code) {
    case "azure": return "Use your Azure resource and deployment URL. /chat/completions and the API version are added automatically.";
    case "google": return "Use the Gemini API base. The model path is added automatically.";
    case "anthropic": return "Use the Anthropic API base. /v1/messages is added automatically.";
    case "custom": return "Enter the full base URL for your OpenAI-compatible gateway.";
    default: return "The endpoint is filled automatically. Change it only for a gateway or self-hosted model.";
  }
}

function aiKeyPlaceholder(provider) {
  const prefix = provider.code === "custom" ? ($("#aiCustomPrefix")?.value.trim() || "") : (provider.keyPrefix || "");
  return prefix ? `${prefix}…` : "Paste the API key";
}

function paintAISetupModal() {
  const body = $("#aiSetupBody");
  if (!body) return;
  const draft = aiPageState.draft;
  const provider = aiSelectedProvider();
  const ai = aiPageState.ai || {};
  const hasExistingKey = Boolean(ai.hasKey && ai.provider === draft.provider);
  const models = provider.models || [];
  const customModelMode = provider.code !== "custom" && models.length > 0 &&
    Boolean(draft.customModel || (draft.model && !models.includes(draft.model)));
  const selectedModel = customModelMode ? "__custom" : (models.includes(draft.model) ? draft.model : (models[0] || ""));
  const customModel = customModelMode ? draft.model : "";
  const providerCards = (aiPageState.providers || []).map((item) => `<button type="button" class="ai-provider-choice ${draft.provider === item.code ? "is-selected" : ""}" data-ai-provider="${esc(item.code)}">${aiProviderLogo(item.code)}<span><b>${esc(item.short || item.name)}</b><small>${esc(item.code === "custom" ? "Any OpenAI-compatible endpoint" : item.name)}</small></span>${draft.provider === item.code ? `<i class="ai-choice-check">${icon("check")}</i>` : ""}</button>`).join("");
  const modelField = provider.code === "custom" || !models.length
    ? `<label class="field"><span>Model</span><input id="aiSetupModel" value="${esc(draft.model)}" placeholder="model-name" autocomplete="off"></label>`
    : `<label class="field"><span>Model</span><select id="aiSetupModel">${models.map((model) => `<option value="${esc(model)}" ${selectedModel === model ? "selected" : ""}>${esc(model)}</option>`).join("")}<option value="__custom" ${selectedModel === "__custom" ? "selected" : ""}>Custom model…</option></select></label>`;
  const customModelField = customModelMode
    ? `<label class="field ai-custom-model-field"><span>Custom model ID</span><input id="aiSetupModelCustom" value="${esc(customModel)}" placeholder="your-model-id" autocomplete="off"><small class="muted">Enter the exact model ID your provider or gateway exposes.</small></label>`
    : "";
  const customFields = provider.code === "custom"
    ? `<div class="field-row"><label class="field"><span>Provider name</span><input id="aiSetupProviderLabel" value="${esc(draft.providerLabel)}" placeholder="Acme AI gateway"></label><label class="field"><span>Expected key prefix <small class="muted">optional</small></span><input id="aiCustomPrefix" value="${esc(draft.customPrefix || "")}" placeholder="sk-acme-"></label></div>`
    : "";
  body.innerHTML = `<div class="ai-setup-intro">${aiProviderLogo(provider.code, "is-large")}<div><b>${esc(provider.name)}</b><p>${esc(provider.keyHint || "Choose how Alt8Mail reaches your provider.")}</p></div><span class="ai-setup-step">Step 1 · Provider</span></div>
    <div class="ai-provider-grid">${providerCards}</div>
    <div class="ai-setup-form">
      <div class="ai-setup-form-head"><span class="ai-card-kicker">Connection</span><h3>${esc(provider.name)} settings</h3><p>The endpoint is filled automatically. Edit it only if you use a gateway or a self-hosted endpoint.</p></div>
      <div class="field-row">${modelField}<label class="field"><span>API endpoint</span><input id="aiSetupEndpoint" value="${esc(draft.endpoint)}" placeholder="${esc(provider.endpoint || "https://api.example.com/v1")}"><small class="muted">${esc(aiEndpointHint(provider))}</small></label></div>
      ${customModelField}
      ${customFields}
      <label class="field ai-key-field"><span>${esc(aiKeyLabel(provider))}</span><input id="aiSetupKey" type="password" autocomplete="new-password" value="${esc(draft.apiKey || "")}" placeholder="${esc(hasExistingKey ? "••••••••••••••••" : aiKeyPlaceholder(provider))}"><small class="muted">${hasExistingKey ? "A key is already configured. Leave blank to keep it." : "Keys are encrypted with AES-GCM and are never returned to the browser."}</small></label>
      <details class="ai-advanced"><summary>${icon("sliders")}Advanced model behavior</summary><div class="ai-advanced-grid"><label class="field"><span>Max tokens</span><input id="aiSetupMaxTokens" type="number" min="64" max="8192" value="${Number(draft.maxTokens || 1024)}"></label><label class="field"><span>Temperature</span><input id="aiSetupTemperature" type="number" min="0" max="2" step="0.05" value="${Number(draft.temperature ?? 0.7)}"></label><label class="field"><span>Timeout (seconds)</span><input id="aiSetupTimeout" type="number" min="5" max="120" value="${Number(draft.timeoutSeconds || 30)}"></label><label class="field"><span>Monthly budget (USD) <small class="muted">0 = uncapped</small></span><input id="aiSetupBudget" type="number" min="0" step="1" value="${(Number(draft.monthlyBudgetCents || 0) / 100).toFixed(2)}"></label></div><label class="field"><span>Organization instructions <small class="muted">optional</small></span><textarea id="aiSetupSystemPrompt" rows="3" placeholder="Tone, writing rules and compliance guidance.">${esc(draft.systemPrompt)}</textarea></label></details>
      <div class="ai-test-result" id="aiSetupResult">${draft.testResult ? `<span class="ai-test-ok">${icon("check")}${esc(draft.testResult)}</span>` : `<span>${icon("info", "icon-sm")}Test the connection before saving. Save &amp; enable stays locked until the provider replies.</span>`}</div>
    </div>`;
  bindAISetupModal();
}

function bindAISetupModal() {
  $$("[data-ai-provider]").forEach((button) => button.addEventListener("click", () => {
    const provider = aiProviderFor(button.dataset.aiProvider);
    if (!provider) return;
    aiPageState.draft.provider = provider.code;
    aiPageState.draft.providerLabel = provider.code === "custom" ? aiPageState.draft.providerLabel : "";
    aiPageState.draft.model = (provider.models || [])[0] || "";
    aiPageState.draft.customModel = false;
    aiPageState.draft.endpoint = provider.endpoint || "";
    aiPageState.draft.tested = false;
    aiPageState.draft.testResult = null;
    paintAISetupModal();
  }));
  $("#aiSetupModel")?.addEventListener("change", (event) => {
    const useCustom = event.target.value === "__custom";
    aiDraftFromForm();
    aiPageState.draft.customModel = useCustom;
    aiPageState.draft.model = useCustom ? "" : event.target.value;
    aiPageState.draft.tested = false;
    paintAISetupModal();
    if (useCustom) setTimeout(() => $("#aiSetupModelCustom")?.focus(), 30);
  });
  ["aiSetupModel", "aiSetupEndpoint", "aiSetupKey", "aiSetupModelCustom", "aiSetupProviderLabel", "aiCustomPrefix"].forEach((id) => {
    $(`#${id}`)?.addEventListener("input", (event) => {
      aiPageState.draft.tested = false;
      if ((id === "aiSetupModel" && event.target.tagName !== "SELECT") || id === "aiSetupModelCustom") {
        aiPageState.draft.model = event.target.value.trim();
      }
      if (id === "aiCustomPrefix") {
        const label = $(".ai-key-field > span");
        if (label) label.textContent = aiKeyLabel(aiSelectedProvider());
      }
      updateAISetupFooter();
    });
  });
  $("[data-ai-test]")?.addEventListener("click", () => testAISetupConnection());
  $("[data-ai-save]")?.addEventListener("click", () => saveAISetup());
  updateAISetupFooter();
}

function aiDraftFromForm() {
  const draft = aiPageState.draft;
  draft.provider = draft.provider || "openai";
  const modelField = $("#aiSetupModel");
  if (modelField?.tagName === "SELECT") {
    if (modelField.value === "__custom") {
      draft.customModel = true;
      const typed = $("#aiSetupModelCustom")?.value.trim();
      if (typed) draft.model = typed;
    } else {
      draft.customModel = false;
      draft.model = modelField.value.trim();
    }
  } else if (modelField) {
    draft.customModel = false;
    draft.model = modelField.value.trim();
  }
  draft.endpoint = $("#aiSetupEndpoint")?.value.trim() || "";
  const typedKey = $("#aiSetupKey")?.value.trim() || "";
  if (typedKey) draft.apiKey = typedKey;
  draft.providerLabel = $("#aiSetupProviderLabel")?.value.trim() || draft.providerLabel || "";
  draft.customPrefix = $("#aiCustomPrefix")?.value.trim() || "";
  draft.maxTokens = Number($("#aiSetupMaxTokens")?.value || 1024);
  draft.temperature = Number($("#aiSetupTemperature")?.value ?? 0.7);
  draft.timeoutSeconds = Number($("#aiSetupTimeout")?.value || 30);
  draft.monthlyBudgetCents = Math.round(Number($("#aiSetupBudget")?.value || 0) * 100);
  draft.systemPrompt = $("#aiSetupSystemPrompt")?.value || "";
  return draft;
}

function updateAISetupFooter() {
  const button = $("[data-ai-save]");
  if (button) button.disabled = !(aiPageState.draft?.tested);
  const note = $("#aiSetupFootNote");
  if (note) note.innerHTML = aiPageState.draft?.tested ? `${icon("check", "icon-sm")}Connection verified. Ready to save.` : `${icon("info", "icon-sm")}A successful test is required before saving.`;
}

async function testAISetupConnection() {
  const draft = aiDraftFromForm();
  const button = $("[data-ai-test]");
  const result = $("#aiSetupResult");
  if (!draft.model) { toast("Choose or enter a model first", "error"); return; }
  if (!draft.apiKey && !(aiPageState.ai?.hasKey && aiPageState.ai.provider === draft.provider)) { toast("Enter the provider API key", "error"); return; }
  setBusy(button, true, "Testing…");
  if (result) result.innerHTML = `<span>${icon("refresh")}Calling ${esc(aiProviderFor(draft.provider)?.name || draft.provider)}…</span>`;
  try {
    const data = await api("ai/test-connection", { method: "POST", body: {
      provider: draft.provider, providerLabel: draft.providerLabel, endpoint: draft.endpoint,
      model: draft.model, apiKey: draft.apiKey, maxTokens: draft.maxTokens,
      temperature: draft.temperature, timeoutSeconds: draft.timeoutSeconds
    } });
    draft.tested = true;
    draft.testResult = `Connection OK · ${Number(data.latencyMs || 0).toLocaleString()} ms · ${data.model} replied`;
    if (result) result.innerHTML = `<span class="ai-test-ok">${icon("check")}${esc(draft.testResult)}</span>`;
    updateAISetupFooter();
  } catch (error) {
    draft.tested = false;
    if (result) result.innerHTML = `<span class="ai-test-error">${icon("alert")}${esc(error.message || "Connection failed")}</span>`;
    updateAISetupFooter();
  } finally { setBusy(button, false); }
}

async function saveAISetup() {
  const draft = aiDraftFromForm();
  if (!draft.tested) { toast("Test the connection successfully before saving", "error"); return; }
  const button = $("[data-ai-save]");
  setBusy(button, true, "Saving…");
  try {
    await api("ai", { method: "PATCH", body: {
      enabled: true, provider: draft.provider, providerLabel: draft.providerLabel,
      endpoint: draft.endpoint, model: draft.model, apiKey: draft.apiKey || undefined,
      maxTokens: draft.maxTokens, temperature: draft.temperature,
      timeoutSeconds: draft.timeoutSeconds, systemPrompt: draft.systemPrompt,
      monthlyBudgetCents: draft.monthlyBudgetCents
    } });
    closeModal();
    toast("AI provider connected and assistant enabled");
    await renderAI();
  } catch (error) { showError(error); setBusy(button, false); }
}
