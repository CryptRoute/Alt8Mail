from pathlib import Path

p = Path('public/src/addons/addons.js')
s = p.read_text(encoding='utf-8')


def rep(old, new):
    global s
    n = s.count(old)
    if n != 1:
        raise SystemExit(f"COUNT {n}: {old[:100]!r}")
    s = s.replace(old, new)


rep('''import { showError, showToast } from "../core/toast.js";''',
    '''import { showError, showToast } from "../core/toast.js";
import { t, tn } from "../../i18n.mjs";''')
rep('''try { await navigator.clipboard.writeText(text); showToast("Copied to clipboard"); }
    catch { showToast("Could not copy the result"); }''',
    '''try { await navigator.clipboard.writeText(text); showToast(t("addons.copied")); }
    catch { showToast(t("addons.copy-failed")); }''')
rep('''    case "installed": return { label: "Installed", tone: "installed" };
    case "ready": return { label: "Ready to install", tone: "ready" };
    case "needs_connection": return { label: "Connect your account", tone: "attention" };
    case "needs_setup": return { label: addon.canManage ? "Workspace setup needed" : "Awaiting workspace setup", tone: "attention" };
    case "approval_required": return { label: "Admin approval required", tone: "attention" };
    case "requested": return { label: addon.requestType === "install" ? "Install approval pending" : "Request sent", tone: "neutral" };
    default: return { label: addon.tenantPolicySet ? "Disabled for workspace" : "Unavailable", tone: "neutral" };''',
    '''    case "installed": return { label: t("addons.status.installed"), tone: "installed" };
    case "ready": return { label: t("addons.status.ready"), tone: "ready" };
    case "needs_connection": return { label: t("addons.status.needs-connection"), tone: "attention" };
    case "needs_setup": return { label: addon.canManage ? t("addons.status.workspace-setup-needed") : t("addons.status.awaiting-workspace-setup"), tone: "attention" };
    case "approval_required": return { label: t("addons.status.admin-approval"), tone: "attention" };
    case "requested": return { label: addon.requestType === "install" ? t("addons.status.install-approval-pending") : t("addons.status.request-sent"), tone: "neutral" };
    default: return { label: addon.tenantPolicySet ? t("addons.status.disabled-workspace") : t("addons.status.unavailable"), tone: "neutral" };''')
rep('''alt="${esc(addon.name || "Add-on")} logo"''', '''alt="${esc(t("addons.logo-alt", { name: addon.name || t("addons.addon") }))}"''')
rep('''if (addon?.id === "slack") return "OAuth 2.0 or webhook";
  if (addon?.id === "salesforce" || addon?.id === "zoho") return "OAuth 2.0 (refresh token)";
  if (addon?.id === "ticktick") return "OAuth access token";
  if (addon?.id === "zoom") return "OAuth 2.0 (server-to-server)";
  if (addon?.authType === "email") return "Email address";
  if (addon?.authType === "webhook") return "Webhook";
  if (addon?.authType === "oauth2") return "OAuth 2.0";
  return "API key";''',
    '''if (addon?.id === "slack") return t("addons.auth.slack");
  if (addon?.id === "salesforce" || addon?.id === "zoho") return t("addons.auth.refresh-token");
  if (addon?.id === "ticktick") return t("addons.auth.access-token");
  if (addon?.id === "zoom") return t("addons.auth.server-to-server");
  if (addon?.authType === "email") return t("addons.auth.email");
  if (addon?.authType === "webhook") return t("addons.auth.webhook");
  if (addon?.authType === "oauth2") return t("addons.auth.oauth2");
  return t("addons.auth.api-key");''')
rep('''if (addon.installed) return `<button class="addon-btn is-installed" type="button" disabled>Installed</button>`;
  if (addon.status === "ready") return `<button class="addon-btn" type="button" data-addon-primary="${esc(addon.id)}">Install</button>`;
  if (addon.status === "needs_connection") return `<button class="addon-btn" type="button" data-addon-primary="${esc(addon.id)}">Connect</button>`;
  if (addon.status === "approval_required") return `<button class="addon-btn" type="button" data-addon-request="${esc(addon.id)}">Request install</button>`;
  if (addon.status === "requested") return `<button class="addon-btn is-installed" type="button" disabled>${addon.requestType === "install" ? "Approval pending" : "Request sent"}</button>`;''',
    '''if (addon.installed) return `<button class="addon-btn is-installed" type="button" disabled>${t("addons.action.installed")}</button>`;
  if (addon.status === "ready") return `<button class="addon-btn" type="button" data-addon-primary="${esc(addon.id)}">${t("addons.action.install")}</button>`;
  if (addon.status === "needs_connection") return `<button class="addon-btn" type="button" data-addon-primary="${esc(addon.id)}">${t("addons.action.connect")}</button>`;
  if (addon.status === "approval_required") return `<button class="addon-btn" type="button" data-addon-request="${esc(addon.id)}">${t("addons.action.request-install")}</button>`;
  if (addon.status === "requested") return `<button class="addon-btn is-installed" type="button" disabled>${addon.requestType === "install" ? t("addons.status.approval-pending") : t("addons.status.request-sent")}</button>`;''')
rep('''? `<button class="addon-btn" type="button" data-addon-primary="${esc(addon.id)}">Set up</button>`
      : `<button class="addon-btn" type="button" data-addon-request="${esc(addon.id)}">Request setup</button>`;''',
    '''? `<button class="addon-btn" type="button" data-addon-primary="${esc(addon.id)}">${t("addons.action.set-up")}</button>`
      : `<button class="addon-btn" type="button" data-addon-request="${esc(addon.id)}">${t("addons.action.request-setup")}</button>`;''')
rep('''if (addon.canRequest) return `<button class="addon-btn" type="button" data-addon-request="${esc(addon.id)}">Request access</button>`;
  return `<button class="addon-btn is-installed" type="button" disabled>Unavailable</button>`;''',
    '''if (addon.canRequest) return `<button class="addon-btn" type="button" data-addon-request="${esc(addon.id)}">${t("addons.action.request-access")}</button>`;
  return `<button class="addon-btn is-installed" type="button" disabled>${t("addons.status.unavailable")}</button>`;''')
rep('''const scopeLabel = addon.connectionScope === "tenant" ? "Workspace connection" : "Personal connection";''',
    '''const scopeLabel = addon.connectionScope === "tenant" ? t("addons.scope.workspace") : t("addons.scope.personal");''')
rep('''data-addon-remove="${esc(addon.id)}">Remove</button>''', '''data-addon-remove="${esc(addon.id)}">${t("addons.action.remove")}</button>''')
rep('''${addon.installed ? "Reconnect" : "Update setup"}''', '''${addon.installed ? t("addons.action.reconnect") : t("addons.action.update-setup")}''')
rep('''title="Enable or disable this add-on for the workspace"''', '''title="${esc(t("addons.workspace-toggle-title"))}"''')
rep('''<span>Workspace</span>''', '''<span>${t("addons.workspace")}</span>''')
rep('''title="Who can install this add-on" aria-label="Install policy for ${esc(addon.name)}"''', '''title="${esc(t("addons.install-policy-title"))}" aria-label="${esc(t("addons.install-policy-aria", { name: addon.name }))}"''')
rep('''>Self-service</option><option value="approval_required"''', '''>${t("addons.policy.self-service")}</option><option value="approval_required"''')
rep('''>Approval required</option></select>''', '''>${t("addons.policy.approval-required")}</option></select>''')
rep('''<p class="eyebrow">Admin queue</p><h3>Add-on requests</h3><p>${requests.length} teammate${requests.length === 1 ? "" : "s"} waiting for setup.</p>''',
    '''<p class="eyebrow">${t("addons.admin-queue")}</p><h3>${t("addons.requests-title")}</h3><p>${esc(tn("addons.requests-waiting", requests.length, { count: requests.length }))}</p>''')
rep('''${request.requestType === "install" ? "Install approval" : "Setup request"}''',
    '''${request.requestType === "install" ? t("addons.request.install-approval") : t("addons.request.setup-request")}''')
rep('''data-addon-request-status="approved">Approve</button>''', '''data-addon-request-status="approved">${t("addons.action.approve")}</button>''')
rep('''data-addon-request-status="denied">Deny</button>''', '''data-addon-request-status="denied">${t("addons.action.deny")}</button>''')
rep('''showToast("Add-on installed");''', '''showToast(t("addons.toast.installed"));''')
rep('''title: `Remove ${addon.name}?`,
    message: addon.connectionScope === "user"
      ? "This removes the add-on from your reader and revokes the personal connection. You can connect it again later."
      : "This removes the add-on from your reader. The workspace connection stays available to other users.",
    confirmLabel: "Remove add-on",''',
    '''title: t("addons.remove-title", { name: addon.name }),
    message: addon.connectionScope === "user"
      ? t("addons.remove-personal-message")
      : t("addons.remove-workspace-message"),
    confirmLabel: t("addons.action.remove-addon"),''')
rep('''showToast(addon.status === "approval_required" ? `Install request sent for ${addon.name}` : `Request sent — an administrator will review ${addon.name}`);''',
    '''showToast(addon.status === "approval_required" ? t("addons.toast.install-request-sent", { name: addon.name }) : t("addons.toast.request-sent", { name: addon.name }));''')
rep('''showToast(status === "approved" ? "Request approved" : "Request denied");''',
    '''showToast(status === "approved" ? t("addons.toast.request-approved") : t("addons.toast.request-denied"));''')
rep('''title: `Disable ${addon.name} for the workspace?`,
      message: "Users will no longer be able to install or run this add-on. Existing personal connections stay encrypted until they are removed.",
      confirmLabel: "Disable add-on",''',
    '''title: t("addons.disable-title", { name: addon.name }),
      message: t("addons.disable-message"),
      confirmLabel: t("addons.action.disable-addon"),''')
rep('''showToast(enabled ? `${addon.name} enabled for the workspace` : `${addon.name} disabled for the workspace`);''',
    '''showToast(enabled ? t("addons.toast.enabled-workspace", { name: addon.name }) : t("addons.toast.disabled-workspace", { name: addon.name }));''')
rep('''showToast(`${addon.name} install policy updated`);''', '''showToast(t("addons.toast.policy-updated", { name: addon.name }));''')
p.write_text(s, encoding='utf-8')
print('addons part 1 ok')
