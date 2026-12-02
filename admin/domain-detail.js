/* Dedicated domain management page: analytics, accepted-domain routing and DNS. */

const domainDetailState = { data: null, connectors: [], days: 30 };

function domainDetailMetric(label, value, note) {
  return `<div class="domain-metric"><span class="domain-metric-label">${esc(label)}</span><span class="domain-metric-value">${esc(value)}</span>${note ? `<small>${esc(note)}</small>` : ""}</div>`;
}

function domainDetailChart(series) {
  if (!series || !series.length) return `<div class="empty-mini">No mail events have been recorded for this domain in the selected window.</div>`;
  const max = Math.max(1, ...series.map((day) => Number(day.delivered || 0)));
  const bars = series.map((day) => {
    const delivered = Math.max(0, Math.min(100, (Number(day.delivered || 0) / max) * 100));
    const deferred = Math.max(0, Math.min(100, (Number(day.deferred || 0) / max) * 100));
    const failed = Math.max(0, Math.min(100, (Number(day.failed || 0) / max) * 100));
    const title = `${day.date} — ${Number(day.delivered || 0)} delivered, ${Number(day.deferred || 0)} deferred, ${Number(day.failed || 0)} failed`;
    return `<div class="bar" title="${esc(title)}"><div class="bar-bounced" style="height:${Math.max(failed, failed ? 0.4 : 0)}%"></div><div class="bar-deferred" style="height:${Math.max(deferred, deferred ? 0.4 : 0)}%"></div><div class="bar-delivered" style="height:${delivered}%"></div></div>`;
  }).join("");
  const short = new Intl.DateTimeFormat(undefined, { month: "short", day: "numeric" });
  const first = short.format(new Date(series[0].date + "T00:00:00Z"));
  const middle = short.format(new Date(series[Math.floor(series.length / 2)].date + "T00:00:00Z"));
  return `<div class="chart-legend"><span class="legend-item"><span class="legend-swatch"></span>Delivered</span><span class="legend-item"><span class="legend-swatch deferred"></span>Deferred</span><span class="legend-item"><span class="legend-swatch bounced"></span>Failed</span></div>
    <div class="chart-frame"><div class="chart-y" aria-hidden="true"><span>${Math.round(max / 1000) >= 1 ? Math.round(max / 1000) + "k" : max}</span><span>${max > 1 ? Math.round(max / 2) : "1"}</span><span>0</span></div><div class="chart-plot" role="img" aria-label="Daily mail volume for this domain"><div class="chart-bars" aria-hidden="true">${bars}</div></div></div>
    <div class="chart-frame"><span></span><div class="chart-x"><span>${esc(first)}</span><span>${esc(middle)}</span><span>Today</span></div></div>`;
}

function domainDetailTopList(title, empty, rows, label) {
  return `<section class="domain-top-card"><div class="modal-section-head"><h3>${esc(title)}</h3><span>${esc(label)}</span></div>${rows && rows.length ? `<div class="domain-top-list">${rows.map((row) => `<div class="domain-top-row"><span data-i18n-ignore>${esc(row.email)}</span><b>${Number(row.count || 0).toLocaleString()}</b></div>`).join("")}</div>` : `<div class="empty-mini">${esc(empty)}</div>`}</section>`;
}

function domainDnsRow(record) {
  const value = record.status === "provisioning" ? (record.note || "Provisioning DKIM key…") : (record.value || "");
  return `<tr>
    <td><button class="dns-copy-type" type="button" data-copy-dns-type="${esc(record.type)}" title="Copy record type" aria-label="Copy record type">${esc(record.type)}${icon("copy", "icon-sm")}</button></td>
    <td><code class="dns-name" data-i18n-ignore>${esc(record.name)}</code>${record.purpose ? `<small class="cell-sub">${esc(record.purpose)}</small>` : ""}</td>
    <td><div class="dns-value-row"><code class="dns-value" data-i18n-ignore>${esc(value)}</code>${record.status === "provisioning" ? "" : `<button class="icon-btn" type="button" data-copy-dns-value="${esc(value)}" title="Copy DNS value" aria-label="Copy DNS value">${icon("copy")}</button>`}</div></td>
  </tr>`;
}

function domainManageMarkup() {
  const { data, connectors } = domainDetailState;
  const domain = data?.domain;
  const analytics = data?.analytics || {};
  const totals = analytics.totals || {};
  const dmarc = analytics.dmarc || {};
  if (!domain) return `<div class="empty">${icon("globe")}<h3>Domain not found</h3><p>Return to Domains and choose an available domain.</p><a class="btn secondary" href="#/domains">Back to domains</a></div>`;
  const status = domain.mailReady ? `<span class="status good"><span class="dot good"></span>Mail ready</span>` : `<span class="status warn"><span class="dot warn"></span>${domain.status === "verified" || domain.status === "manual" ? "Needs attention" : "Pending verification"}</span>`;
  const connectorOptions = [`<option value="" ${domain.relayConnectorId ? "" : "selected"}>Default · Postfix delivers internally</option>`].concat((connectors || []).map((connector) => `<option value="${esc(connector.id)}" ${domain.relayConnectorId === connector.id ? "selected" : ""}>${esc(connector.name)} · ${esc(connector.smartHost)}:${Number(connector.port || 0)}</option>`)).join("");
  const selectedRelay = domain.domainType === "internal_relay";
  return `<header class="page-head"><div>
      <a class="back-link" href="#/domains">${icon("chevron-left")}Domains</a>
      <h1 class="page-title">${esc(domain.domain)} ${domain.isPrimary ? `<span class="badge active">Default</span>` : ""} ${status}</h1>
      <p class="page-sub"><b>${Number(domain.mailboxCount || 0).toLocaleString()}</b> <span>mailboxes</span> <span class="sep">·</span> <span>${domain.isPrimary ? "Primary mail domain" : "Mail domain"}</span> <span class="sep">·</span> <span>${domain.lastCheckedAt ? "Checked " + relativeTime(domain.lastCheckedAt) : "Not checked yet"}</span></p>
    </div><div class="head-actions">${can("domains.manage") ? `<button class="btn secondary" type="button" data-domain-detail-check="${esc(domain.id)}">${icon("refresh")}Check DNS</button>${!domain.isPrimary ? `<button class="btn danger" type="button" data-domain-detail-delete="${esc(domain.id)}">${icon("trash")}Delete domain</button>` : `<button class="btn danger" type="button" disabled title="Make another domain primary before deleting this one">${icon("trash")}Delete domain</button>`}` : ""}</div></header>
    <div class="page-purpose">${icon("info", "icon-sm")}<span>How this domain accepts, routes and authenticates mail. Use these values at your DNS registrar.</span></div>
    <section class="domain-analytics">
      <div class="domain-metric-grid">
        ${domainDetailMetric("Inbound", Number(totals.inbound || 0).toLocaleString(), `Last ${analytics.days || 30} days`)}
        ${domainDetailMetric("Outbound", Number(totals.outbound || 0).toLocaleString(), "Messages sent")}
        ${domainDetailMetric("Delivery rate", `${Number(totals.deliveryRate || 0).toFixed(1)}%`, `${Number(totals.deferred || 0).toLocaleString()} deferred`)}
        ${domainDetailMetric("DMARC pass", dmarc.available ? `${Number(dmarc.passRate || 0).toFixed(1)}%` : "No reports", dmarc.available ? `${Number(dmarc.messages || 0).toLocaleString()} messages` : "Waiting for aggregate reports")}
      </div>
      <div class="domain-chart-card"><div class="domain-chart-head"><div><h2>Mail volume</h2><p>Delivery outcomes by day for this domain.</p></div><span class="domain-chart-window">${Number(analytics.days || 30)} days</span></div>${domainDetailChart(analytics.series || [])}</div>
    </section>
    <div class="domain-detail-grid">
      <section class="form-section domain-routing-card">
        <div class="form-section-head"><h2>Mail routing</h2><p>When a message arrives for an accepted domain, Alt8Mail checks the domain type to decide whether to deliver locally, reject unknown recipients, or relay elsewhere.</p></div>
        <div class="type-choice-grid domain-type-grid">
          <label class="type-choice ${!selectedRelay ? "selected" : ""}"><input type="radio" name="domainType" value="authoritative" ${!selectedRelay ? "checked" : ""}><span><b>Authoritative</b><small>Deliver to known recipients, reject unknown recipients and generate non-delivery reports.</small></span></label>
          <label class="type-choice ${selectedRelay ? "selected" : ""}"><input type="radio" name="domainType" value="internal_relay" ${selectedRelay ? "checked" : ""}><span><b>Internal relay</b><small>Deliver to known recipients and forward unknown recipients through an outbound connector.</small></span></label>
        </div>
        <label class="field domain-relay-field" ${selectedRelay ? "" : "hidden"}><span>Relay connector</span><select id="domainRelayConnector" class="select">${connectorOptions}</select><small class="muted">Default lets Postfix deliver unknown recipients through normal MX routing. A connector sends them through that smart host instead.</small></label>
        <div class="setting"><div class="setting-copy"><b>Accept mail for all subdomains</b><small>Apply this domain type to addresses on subdomains of this domain.</small></div><div class="setting-control"><button class="switch" type="button" id="domainAcceptSubdomains" aria-checked="${domain.acceptSubdomains ? "true" : "false"}" aria-label="Accept mail for all subdomains"></button></div></div>
        <div class="setting"><div class="setting-copy"><b>Allow mail to be sent from this domain</b><small>When off, webmail and authenticated SMTP cannot use an address at this domain as the sender.</small></div><div class="setting-control"><button class="switch" type="button" id="domainAllowOutbound" aria-checked="${domain.allowOutbound !== false ? "true" : "false"}" aria-label="Allow mail to be sent from this domain"></button></div></div>
        <div class="mini-section domain-advanced">
          <h3>Authentication and policy</h3>
          <div class="field-row"><label class="field"><span>DKIM selector</span><input id="domainDkimSelector" value="${esc(domain.dkimSelector || "a8m")}"></label><label class="field"><span>DMARC policy</span><select id="domainDmarcPolicy" class="select">${["none", "quarantine", "reject"].map((value) => `<option value="${value}" ${domain.dmarcPolicy === value ? "selected" : ""}>${value}</option>`).join("")}</select></label></div>
          <div class="field-row"><label class="field"><span>Catch-all address</span><input id="domainCatchAll" type="email" value="${esc(domain.catchAll || "")}" placeholder="Optional"></label><label class="field"><span>MTA-STS mode</span><select id="domainMtaMode" class="select">${["none", "testing", "enforce"].map((value) => `<option value="${value}" ${(domain.mtaStsMode || "none") === value ? "selected" : ""}>${value}</option>`).join("")}</select></label></div>
          <label class="field"><span>MTA-STS max age (seconds)</span><input id="domainMtaMaxAge" type="number" min="86400" max="31557600" value="${esc(domain.mtaStsMaxAge || 604800)}"></label>
        </div>
        ${can("domains.manage") ? `<div class="savebar domain-savebar"><span class="save-state"><span class="dot"></span>Changes apply to routing and DNS verification.</span><div class="save-actions"><button class="btn primary" type="button" data-domain-detail-save="${esc(domain.id)}">${icon("check")}Save settings</button></div></div>` : ""}
      </section>
      <section class="form-section domain-dns-card">
        <div class="form-section-head"><h2>DNS records</h2><p>Publish these exact values at your registrar. The copy buttons copy the record type or full value.</p></div>
        <div class="table-wrap"><table class="table domain-dns-table" aria-label="DNS records"><thead><tr><th>Type</th><th>Name</th><th>Value</th></tr></thead><tbody>${(domain.records || []).map(domainDnsRow).join("")}</tbody></table></div>
        <div class="domain-top-grid">${domainDetailTopList("Top inbound senders", "No inbound mail recorded.", analytics.topSenders, "Senders")}${domainDetailTopList("Top outbound recipients", "No outbound mail recorded.", analytics.topRecipients, "Recipients")}</div>
      </section>
    </div>`;
}

function bindDomainDetail() {
  const domain = domainDetailState.data?.domain;
  if (!domain) return;
  const relayField = $(".domain-relay-field");
  $$("input[name=domainType]").forEach((input) => input.addEventListener("change", () => {
    $$(".domain-type-grid .type-choice").forEach((card) => card.classList.toggle("selected", card.contains(input) && input.checked));
    if (relayField) relayField.hidden = input.value !== "internal_relay";
  }));
  $$("#domainAcceptSubdomains, #domainAllowOutbound").forEach((button) => button.addEventListener("click", () => {
    button.setAttribute("aria-checked", button.getAttribute("aria-checked") === "true" ? "false" : "true");
  }));
  $$("[data-copy-dns-type], [data-copy-dns-value]").forEach((button) => button.addEventListener("click", async () => {
    const value = button.dataset.copyDnsType || button.dataset.copyDnsValue || "";
    try { await navigator.clipboard.writeText(value); toast(value.length > 32 ? "DNS value copied" : "Record type copied"); }
    catch { showError(new Error("Could not copy to the clipboard")); }
  }));
  $("[data-domain-detail-check]")?.addEventListener("click", async (event) => {
    setBusy(event.currentTarget, true, "Checking DNS…");
    try {
      const result = await api(`domains/${encodeURIComponent(domain.id)}/verify`, { method: "POST", body: {} });
      toast(result.ready ? "Domain verified · mail authentication is complete" : (result.error || "DNS records are incomplete"), result.ready ? "success" : "error");
      await refreshDomainDetail(domain.id);
    } catch (error) { showError(error); setBusy(event.currentTarget, false); }
  });
  $("[data-domain-detail-delete]")?.addEventListener("click", async (event) => {
    if (!(await confirmDialog("Delete this domain", `${domain.domain} will stop accepting mail. This cannot be undone. Users and aliases must already be moved off this domain.`, "Delete domain", true))) return;
    setBusy(event.currentTarget, true, "Deleting…");
    try {
      await api(`domains/${encodeURIComponent(domain.id)}`, { method: "DELETE" });
      toast("Domain deleted");
      location.hash = "#/domains";
    } catch (error) { showError(error); setBusy(event.currentTarget, false); }
  });
  $("[data-domain-detail-save]")?.addEventListener("click", async (event) => {
    const type = $("input[name=domainType]:checked")?.value || "authoritative";
    const connector = $("#domainRelayConnector")?.value || "";
    const body = {
      domainType: type,
      relayConnectorId: connector,
      acceptSubdomains: $("#domainAcceptSubdomains")?.getAttribute("aria-checked") === "true",
      allowOutbound: $("#domainAllowOutbound")?.getAttribute("aria-checked") === "true",
      dkimSelector: $("#domainDkimSelector")?.value.trim() || "a8m",
      dmarcPolicy: $("#domainDmarcPolicy")?.value || "none",
      catchAll: $("#domainCatchAll")?.value.trim() || "",
      mtaStsMode: $("#domainMtaMode")?.value || "none",
      mtaStsMaxAge: Number($("#domainMtaMaxAge")?.value || 604800)
    };
    setBusy(event.currentTarget, true, "Saving…");
    try { await api(`domains/${encodeURIComponent(domain.id)}`, { method: "PATCH", body }); toast("Domain settings saved"); await refreshDomainDetail(domain.id); }
    catch (error) { showError(error); setBusy(event.currentTarget, false); }
  });
}

async function refreshDomainDetail(id) {
  const [detail, connectorData] = await Promise.all([
    api(`domains/${encodeURIComponent(id)}?days=${domainDetailState.days}`),
    api("domains/relay-connectors").catch(() => ({ connectors: [] }))
  ]);
  domainDetailState.data = detail;
  domainDetailState.connectors = connectorData.connectors || [];
  $("#viewRoot").innerHTML = domainManageMarkup();
  bindDomainDetail();
}

async function renderDomainDetail(id) {
  loading("Domain");
  try {
    if (!id) { location.hash = "#/domains"; return; }
    await refreshDomainDetail(id);
  } catch (error) { viewError(error); }
}
