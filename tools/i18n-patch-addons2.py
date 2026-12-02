from pathlib import Path

p = Path('public/src/addons/addons.js')
s = p.read_text(encoding='utf-8')


def rep(old, new):
    global s
    n = s.count(old)
    if n != 1:
        raise SystemExit(f"COUNT {n}: {old[:100]!r}")
    s = s.replace(old, new)


rep('''<label class="form-field addon-field"><span>Slack app client ID</span><input data-addon-oauth-field="clientId" type="text" autocomplete="off" spellcheck="false" placeholder="1234567890.1234567890"></label>
      <label class="form-field addon-field"><span>Client secret</span><input data-addon-oauth-field="clientSecret" type="password" autocomplete="off" placeholder="Leave blank to reuse the saved app"></label>
      <label class="form-field addon-field"><span>Signing secret</span><input data-addon-oauth-field="signingSecret" type="password" autocomplete="off" placeholder="Leave blank to keep the saved signing secret"><small>Find these on your Slack app's Basic Information page. Alt8Mail encrypts them before storing. A signing secret enables provider webhooks for this workspace.</small></label>''',
    '''<label class="form-field addon-field"><span>${t("addons.oauth.client-id")}</span><input data-addon-oauth-field="clientId" type="text" autocomplete="off" spellcheck="false" placeholder="1234567890.1234567890"></label>
      <label class="form-field addon-field"><span>${t("addons.oauth.client-secret")}</span><input data-addon-oauth-field="clientSecret" type="password" autocomplete="off" placeholder="${esc(t("addons.oauth.client-secret-placeholder"))}"></label>
      <label class="form-field addon-field"><span>${t("addons.oauth.signing-secret")}</span><input data-addon-oauth-field="signingSecret" type="password" autocomplete="off" placeholder="${esc(t("addons.oauth.signing-secret-placeholder"))}"><small>${t("addons.oauth.signing-secret-help")}</small></label>''')
rep('''<summary>Use your own Slack app instead</summary>''', '''<summary>${t("addons.oauth.use-own-app")}</summary>''')
rep('''>Connect with your own app</button>''', '''>${t("addons.oauth.connect-own-app")}</button>''')
rep('''<strong>Connect with Slack OAuth</strong><small>${managed ? "Alt8Mail's managed relay handles the Slack app. You only approve the workspace and channel." : "Use your own Slack app. The app secret is encrypted and the authorization code is exchanged by this server."}</small>''',
    '''<strong>${t("addons.oauth.connect-title")}</strong><small>${managed ? t("addons.oauth.managed-description") : t("addons.oauth.byo-description")}</small>''')
rep('''>Connect with Slack</button>''', '''>${t("addons.oauth.connect-button")}</button>''')
rep('''<span>Or connect with an incoming webhook</span>''', '''<span>${t("addons.oauth.webhook-divider")}</span>''')
rep('''textContent = addon.installed ? `Reconnect ${addon.name}` : `Set up ${addon.name}`;''',
    '''textContent = addon.installed ? t("addons.setup.reconnect-title", { name: addon.name }) : t("addons.setup.setup-title", { name: addon.name });''')
rep('''textContent = addon.connectionScope === "tenant" ? "Workspace add-on" : "Personal add-on";''',
    '''textContent = addon.connectionScope === "tenant" ? t("addons.setup.workspace-addon") : t("addons.setup.personal-addon");''')
s = s.replace('''save.textContent = addon.connectionScope === "user" ? "Save & install" : "Save workspace setup";''',
    '''save.textContent = addon.connectionScope === "user" ? t("addons.setup.save-install") : t("addons.setup.save-workspace");''')
rep('''disable.textContent = `Disable ${addon.name} for workspace`;''',
    '''disable.textContent = t("addons.setup.disable-workspace", { name: addon.name });''')
rep('''button.textContent = "Opening Slack…";''', '''button.textContent = t("addons.oauth.opening-slack");''')
rep('''throw new Error("Slack authorization could not be started");''', '''throw new Error(t("addons.oauth.could-not-start"));''')
rep('''errorBox.textContent = error.message || "Could not start Slack authorization.";''',
    '''errorBox.textContent = error.message || t("addons.oauth.start-failed");''')
rep('''button.innerHTML = label || "Connect with Slack";''', '''button.innerHTML = label || t("addons.oauth.connect-button");''')
rep('''errorBox.textContent = `Enter ${field.label}.`;''', '''errorBox.textContent = t("addons.setup.enter-field", { field: field.label });''')
rep('''save.textContent = "Saving…";''', '''save.textContent = t("addons.setup.saving");''')
rep('''showToast(addon.connectionScope === "tenant" ? `${addon.name} is ready. Users can install it from Add-ons.` : `${addon.name} connected and installed`);''',
    '''showToast(addon.connectionScope === "tenant" ? t("addons.toast.workspace-ready", { name: addon.name }) : t("addons.toast.connected-installed", { name: addon.name }));''')
rep('''errorBox.textContent = error.message || "Could not save this add-on.";''',
    '''errorBox.textContent = error.message || t("addons.setup.save-failed");''')

rep('''showAddonResult(`${addon.name} translation`, data.result.translation.text, `${data.result.translation.sourceLanguage || "Source"} → ${data.result.translation.targetLanguage || "target"}`);''',
    '''showAddonResult(t("addons.result.translation-title", { name: addon.name }), data.result.translation.text, `${data.result.translation.sourceLanguage || t("addons.result.source")} → ${data.result.translation.targetLanguage || t("addons.result.target")}`);''')
rep('''showAddonResult(`${addon.name} meeting created`, data.result.meetingUrl, `${data.result.startTime || "Starts in 5 minutes"} · ${data.result.duration || 30} minutes`);''',
    '''showAddonResult(t("addons.result.meeting-created", { name: addon.name }), data.result.meetingUrl, `${data.result.startTime || t("addons.result.starts-5-min")} · ${data.result.duration || 30} ${t("addons.result.minutes")}`);''')
rep('''showAddonResult(`${addon.name} task created`, data.result.taskUrl, "Open or copy the task link below.");''',
    '''showAddonResult(t("addons.result.task-created", { name: addon.name }), data.result.taskUrl, t("addons.result.task-link-note"));''')
rep('''showToast(`Email logged to ${addon.name} for ${data.result.contactName}`);''',
    '''showToast(t("addons.toast.email-logged", { name: addon.name, contact: data.result.contactName }));''')
rep('''showToast(`${addon.name} incident triggered`);''', '''showToast(t("addons.toast.incident", { name: addon.name }));''')
rep('''showToast(`Task created in ${addon.name}`);''', '''showToast(t("addons.toast.task-created", { name: addon.name }));''')
rep('''showToast(`Sent to ${addon.name}`);''', '''showToast(t("addons.toast.sent-to", { name: addon.name }));''')
rep('''showToast(`Saved to ${addon.name}`);''', '''showToast(t("addons.toast.saved-to", { name: addon.name }));''')
rep('''showToast(`Added to ${addon.name}`);''', '''showToast(t("addons.toast.added-to", { name: addon.name }));''')
rep('''showToast(`${addon.name} action completed`);''', '''showToast(t("addons.toast.action-completed", { name: addon.name }));''')
rep('''textContent = `${addon.vendor || "Alt8Mail"} · ${addon.category || "Add-on"}`;''',
    '''textContent = `${addon.vendor || "Alt8Mail"} · ${addon.category || t("addons.addon")}`;''')
rep('''<div><dt>Vendor</dt><dd>${esc(addon.vendor || "Alt8Mail")}</dd></div>
      <div><dt>Category</dt><dd>${esc(addon.category || "Add-on")}</dd></div>
      <div><dt>Connection</dt><dd>${esc(addon.connectionScope === "tenant" ? "Workspace" : "Personal")}</dd></div>
      <div><dt>Authentication</dt><dd>${esc(addonAuthLabel(addon))}</dd></div>
      <div><dt>Connector version</dt><dd>${esc(addon.connectorVersion || "1.0")}</dd></div>
      <div><dt>Status</dt><dd>${esc(status.label)}</dd></div>''',
    '''<div><dt>${t("addons.details.vendor")}</dt><dd>${esc(addon.vendor || "Alt8Mail")}</dd></div>
      <div><dt>${t("addons.details.category")}</dt><dd>${esc(addon.category || t("addons.addon"))}</dd></div>
      <div><dt>${t("addons.details.connection")}</dt><dd>${esc(addon.connectionScope === "tenant" ? t("addons.scope.workspace") : t("addons.scope.personal"))}</dd></div>
      <div><dt>${t("addons.details.authentication")}</dt><dd>${esc(addonAuthLabel(addon))}</dd></div>
      <div><dt>${t("addons.details.connector-version")}</dt><dd>${esc(addon.connectorVersion || "1.0")}</dd></div>
      <div><dt>${t("addons.details.status")}</dt><dd>${esc(status.label)}</dd></div>''')
rep('''<h3>Reader actions</h3>''', '''<h3>${t("addons.details.reader-actions")}</h3>''')
rep('''<h3>Permissions requested</h3>''', '''<h3>${t("addons.details.permissions-requested")}</h3>''')
rep('''<p class="addon-details-note">${esc(addon.name)} and its logo are trademarks of ${esc(addon.vendor || "the provider")}. Alt8Mail uses them only to identify this integration.</p>''',
    '''<p class="addon-details-note">${esc(t("addons.details.trademark", { name: addon.name, vendor: addon.vendor || t("addons.details.the-provider") }))}</p>''')
p.write_text(s, encoding='utf-8')
print('addons part 2 ok')
