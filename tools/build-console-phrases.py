import re, glob, html, json

files = (
    ["admin/index.html"]
    + glob.glob("admin/*.js")
    + glob.glob("backend/internal/control/web/*.js")
    + ["backend/internal/control/web/index.html"]
    + glob.glob("public/src/**/*.js", recursive=True)
)
phrases = set()

# Single lowercase words that are still UI labels rather than code
# identifiers. Without this allowlist the identifier filter below would drop
# every one of them, leaving count chips ("connectors", "rules", "reports")
# and common actions untranslated.
LOWERCASE_LABELS = {
    "save", "cancel", "close", "delete", "remove", "edit", "add", "create", "refresh",
    "retry", "apply", "install", "connect", "configure", "details", "search", "filter",
    "status", "enabled", "disabled", "active", "pending", "failed", "success", "error",
    "warning", "all", "none", "yes", "no", "back", "next", "previous", "done", "copy",
    "export", "import", "upload", "download", "preview", "open", "send", "reply",
    "forward", "archive", "trash", "spam", "inbox", "today", "yesterday", "tomorrow",
    "loading", "working", "overview", "settings", "account", "security",
    "connector", "connectors", "total", "reports", "runs", "rules", "invalid", "unsupported",
    "group", "groups", "member", "members", "resource", "resources", "computed",
}


def add(t):
    t = html.unescape(t).replace("’", "'")
    t = re.sub(r"\s+", " ", t).strip()
    if not (2 <= len(t) <= 300):
        return
    if not re.search(r"[A-Za-z]{2,}", t):
        return
    if any(c in t for c in ['"', "`", chr(92), "\n", "\r", "\t"]):
        return
    if any(c in t for c in ["<", ">", "=", ";", "{", "}", "[", "]"]):
        return
    # Parentheses are valid UI punctuation ("Utilization (30 days)"), but only
    # when balanced and not part of a code call or CSS expression.
    if t.count("(") != t.count(")"):
        return
    if re.search(r"(?:::|=>|==|\|\||&&|\$[0-9]|:not\(|var\(--)", t):
        return
    if re.search(r"\b(?:SELECT|INSERT|FROM|WHERE|JOIN|LIKE|LIMIT|lower|upper|count|coalesce|Boolean|parseInt)\s*\(", t, re.I):
        return
    if re.search(r"\b(?:function\s*\(|const\s+[A-Za-z_$]|classList\.|dataset\.)", t):
        return
    if re.search(r"(?:border-|background-|font-|margin-|padding-|grid-template)", t):
        return
    # Class attribute lists are picked up by the quoted-string pass; they are
    # never rendered copy.
    if t.islower() and re.match(r"^(?:input|select|table|rule-row)(?:$| )", t):
        return
    if re.search(r"\bui\.| \? .* : ", t):
        return
    if re.search(r"\b[a-zA-Z_][\w.]*:\s*['\"]", t):
        return
    if t.endswith(","):
        return
    if re.match(r"^(?:https?|www|i-|icon-|data-|aria-)", t, re.I):
        return
    if "%w" in t or "ILIKE $" in t:
        return
    if re.search(r"\.(js|mjs|css|html|json|png|svg|webp|woff2?)\b", t):
        return
    if re.search(
        r"\b(?:document|window)\.[A-Za-z_$]|\b(?:querySelector|addEventListener|setAttribute|getAttribute|localStorage|sessionStorage|fetch)\s*\(",
        t,
    ):
        return
    if re.search(r"[a-z][A-Z]", t) and " " not in t:
        return
    if " " not in t and t.lower() not in LOWERCASE_LABELS:
        if re.match(r"^[a-z0-9_.-]+$", t):
            return
        if not t[0].isupper():
            return
    phrases.add(t)


for file in files:
    source = open(file, encoding="utf-8").read()
    for match in re.finditer(r">([^<>]{2,300})<", source):
        # Text between tags often continues after an interpolation:
        # "<button>${icon("plus")}Add a rule</button>". Drop the expression and
        # keep complete-looking prose. Fragments that still contain the gap
        # left by a removed value (double spaces, " · ", a dangling
        # preposition) are covered by explicit {placeholder} patterns instead.
        raw = match.group(1)
        if "$" not in raw:
            add(raw)
            continue
        if "  " in raw:
            continue
        cleaned = re.sub(r"\$\{[^}]*\}", " ", raw)
        cleaned = re.sub(r"\s+", " ", cleaned).strip()
        if not cleaned or " · " in cleaned:
            continue
        if not (cleaned[0].isupper() or cleaned.lower() in LOWERCASE_LABELS):
            continue
        if re.search(r"\b(?:for|to|from|into|of|with|by|at|in|on|and|or)\s*[.,·]?$", cleaned, re.I):
            continue
        add(cleaned)
    for match in re.finditer(r"\b(?:placeholder|aria-label|title|alt)\s*=\s*[\"']([^\"']{2,240})[\"']", source):
        add(match.group(1))
    for match in re.finditer(r'(?<!class=)"([^"\n]{2,240})"', source):
        add(match.group(1))
    for match in re.finditer(r"(?<!class=')'([^'\n]{2,240})'", source):
        add(match.group(1))
    # Control and administration views build most of their markup with
    # template literals. Extract the human text between tags and around
    # interpolations so those labels reach the phrase catalogs too.
    for match in re.finditer(r"`((?:[^`\\]|\\.)*)`", source):
        body = re.sub(r"\$\{[^}]*\}", "\n", match.group(1))
        body = re.sub(r"<[^>]*>", "\n", body)
        for part in body.split("\n"):
            add(part.strip())

for file in ["backend/internal/httpapi/addons.go", "backend/internal/control/addons.go"]:
    try:
        source = open(file, encoding="utf-8").read()
    except FileNotFoundError:
        continue
    for match in re.finditer(r'"([^"\n]{2,300})"', source):
        add(match.group(1))

for file in glob.glob("backend/internal/httpapi/*.go") + glob.glob("backend/internal/control/*.go"):
    for line in open(file, encoding="utf-8"):
        if re.search(r"writeError(?:Params)?\(|s\.audit\(|appendStateAudit\(|recordAdminAudit\(|insertAudit\(", line):
            for match in re.finditer(r'"([^"\n]{2,300})"', line):
                add(match.group(1))

# New enterprise-admin handlers also return user-facing errors through fail()
# and writeJSON(). Extract their sentence-like literals so those errors reach
# the console catalog too.
for file in (
    "backend/internal/httpapi/admin_connectors.go",
    "backend/internal/httpapi/admin_rules.go",
    "backend/internal/httpapi/admin_reports.go",
    "backend/internal/httpapi/admin_reports_queries.go",
    "backend/internal/httpapi/admin_reports_worker.go",
    "backend/internal/httpapi/admin_trace.go",
    "backend/internal/httpapi/admin_resources.go",
):
    try:
        source = open(file, encoding="utf-8").read()
    except FileNotFoundError:
        continue
    for match in re.finditer(r'"([^"\n]{2,300})"', source):
        add(match.group(1))

# New mailflow and connector validators surface their messages directly in the
# admin UI. Extract sentence-like literals from those packages too so the
# console phrase catalog can translate validation errors, not just labels.
for pattern in (
    "backend/internal/mailconnector/*.go",
    "backend/internal/mailflow/*.go",
    "backend/internal/flowd/*.go",
):
    for file in glob.glob(pattern):
        if file.endswith("_test.go"):
            continue
        source = open(file, encoding="utf-8").read()
        for match in re.finditer(r'"([^"\n]{2,300})"', source):
            add(match.group(1))

manual = [
    "All address books", "New message", "No recent messages.", "Recent conversations", "Choose a person",
    "Select someone from the directory or your saved contacts to see their details.",
    "Copy email", "Save contact", "Create contact", "Notes",
    "Do more from your inbox",
    "Install first-party-reviewed add-ons for your workspace. Nothing runs inside the mail page, and every permission is shown before you connect.",
    "Curated by Alt8Mail", "First-party reviewed", "Refresh", "All", "Installed", "Available", "Needs setup",
    "Add-on actions", "First-party add-on", "No add-ons match this view", "Try another search or filter.",
    "What this add-on can do", "Alt8Mail only sends data for actions you explicitly run. You can remove access at any time.",
    "Disable for workspace", "Automatic", "Workspace", "Translation", "Tasks", "Communication", "CRM",
    "Operations", "Productivity", "Storage", "Calendar", "Security",
    "Draft started in compose", "Updated language", "New sign-in detected on your email account",
    "Failed password sign-in", "Task updated", "Opened in Office with edit access", "Updated theme",
    "Workspace preferences", "That email and password do not match a Alt8Mail account",
    "That email and password do not match a System Control account", "Email and password are required",
    "Invalid admin second factor", "{count} add-ons · {ready} ready · {installed} installed",
    "{count} add-on · {ready} ready · {installed} installed",
    "{shown} shown · {directory} directory · {contacts} saved", "{name} removed", "{name} connected",
    "{name} could not be connected", "Added {value}", "Installed {value}", "Created {value}",
    "Updated {value}", "Deleted {value}", "Removed {value}", "Added {name}", "Installed {name}",
    "Created {name}", "Updated {name}", "Deleted {name}", "Removed {name}", "Connected {name}",
    "Requested workspace setup for {name}", "Cancelled booking on page {name}",
    "Updated signature for {name}", "Created signature {name}", "Removed signature {name}",
    "Created automation rule {name}", "Deleted automation rule {name}", "Updated automation rule {name}",
    "Created reaction rule {name}", "Deleted reaction rule {name}", "Updated reaction rule {name}",
    "Created booking page {name}", "Disabled booking page {name}", "Updated booking page {name}",
    "Created group {name}", "Deleted group {name}", "Updated group {name}", "Created team template {name}",
    "Updated team template {name}", "Archived team template {name}", "Created shared inbox {name}",
    "Updated shared inbox {name}", "Added alias {name}", "Updated alias {name}", "Removed an alias",
    "Published {name}", "Queued a DLP false-positive review",
    "Language", "System default", "Language updated.", "Could not update the language.",
    "Choose an enabled language", "Could not save the language preference",
    "Updated the Control Plane language", "Updated the administration console language",
    "The control service could not be reached. Check the network and service status.",
    "Your panel session has expired. Sign in again.",
    "Request failed with HTTP {status}", "Sign-in could not complete",
    "Enter both your panel email and password.", "Sign in to System Control",
    "Control plane unavailable", "The browser could not reach the System Control service.",
    "Connection failed", "Try again", "Default system language",
    "Used by webmail, the administration console and System Control unless the user or administrator has chosen their own language.",
    "Choose the languages available across webmail, the administration console and System Control.",
    "Control which shipped languages this Alt8Mail system offers. Changes apply to webmail, the administration console and System Control on their next request.",
    "Disabling a language removes it from every language picker and rejects it if a stale client tries to save it. English (United States) always stays enabled as the fallback, and the current default language cannot be disabled until another default is chosen.",
    "Second factor verified", "Second factor verified · {method}", "Second factor verified · {value}",
    "Password verified · {method}", "Password verified · {value}",
    "Password verified; authenticator code required",
    "Password verified · second factor required",
    "Password verified · first-time second-factor enrollment required",
    "Failed second factor", "Authenticator verified", "Recovery code accepted",
    "Trusted device accepted", "Passkey verified", "WebAuthn passkey verified",
    "Email language", "Default language for new mailbox users in this organization.",
    "Default language for new users", "just now",
    "Password + authenticator code", "Single sign-on · {value}",
    "Delivered via MX · {value}", "Sieve ruleset saved · revision {value}",
    "Conversations archived from {value}", "Chrome on Windows",
    # Count units used in audit details and summaries. The pipe separates the
    # singular and plural translations; transport runtimes pick the branch
    # from the numeric {count} value.
    "{count} recipient", "{count} recipients", "{count} message", "{count} messages",
    "{count} conversation", "{count} conversations", "{count} rule", "{count} rules",
    "{count} file", "{count} files", "{count} alias", "{count} aliases",
    "{count} mailbox", "{count} mailboxes", "{count} domain", "{count} domains",
    "{count} contact", "{count} contacts", "{count} event", "{count} events",
    "{count} task", "{count} tasks", "{count} member", "{count} members",
    "{count} user", "{count} users", "{count} day", "{count} days",
    "{count} hour", "{count} hours", "{count} minute", "{count} minutes",
    "{count} week", "{count} weeks", "{count} month", "{count} months",
    "{count} Sieve rules",
    "Chrome on macOS", "Chrome on Linux", "Firefox on Windows", "Firefox on macOS",
    "Firefox on Linux", "Safari on macOS", "Safari on Windows", "Edge on Windows",
    "Edge on macOS", "Authenticator app", "Recovery code", "Passkey", "Trusted device",
    "Second factor verified · {value}", "Failed second factor · {value}",
    "{value} · trusted device",
    "Language policy updated · {count} disabled · default {value}",
    "Restored folder {folder} from backup {backup}",
    "OS package update {value}", "Pruned events older than {count} days",
    "Office monitoring {value}", "Office {value} for webmail",
    "enabled", "disabled", "completed", "failed", "running", "pending", "active", "inactive", "success",
    "sent today", "received today", "bounced (30d)", "deferred (30d)",
    "package updates", "System IPs used by Postfix · DNS blocklists", "Check now",
    "{percent} busy", "{used} of {total}", "Some blocklists declined the query",
    "Outbound and inbound events per day · last {value} days",
    "LTR · {value} · required fallback", "RTL · {value} · required fallback",
    "LTR · {value}", "RTL · {value}", "reviewed", "source", "available", "draft", "required fallback",
]
phrases.update(manual)
phrases.update({
    "Fix the connector validation errors before enabling it",
    "Fix the connector validation errors before sending a test",
    "Enter the validation recipient at the remote organization",
    "Add a mail domain before testing this connector",
    "A connector with this name already exists",
    "A connector's direction cannot be changed after creation",
    "Connector not found",
    "Unknown connector direction",
    "Unknown connector status filter",
    "Connector credential storage is not configured; install the shared connector secret file",
    "The stored SMTP password cannot be opened; check the shared connector secret file",
    "For an inbound connector, the validation recipient must be a mailbox or alias on one of this organization's domains",
    "Enter the validation recipient at the remote organization",
    "password stored", "no password", "IP allowlist", "IP allowlists",
    "outbound on this page", "inbound on this page",
    "Delete {name}? Affected domains: {domains}. Mail will immediately return to the default route or stop matching this inbound allowlist.",
    "Connector saved; changes apply within one refresh cycle",
    "Connector created; changes apply within one refresh cycle",
    "Connector created as a disabled draft; changes apply within one refresh cycle",
    "{count} connector", "{count} connectors",
    "{count} outbound on this page", "{count} inbound on this page",
    "{count} invalid", "{count} warning",
    "Page {page} of {pages}", "Page {page} of {pages} · {count} total",
    "connector", "connectors", "total",
    "No recent inbound deliveries match this connector's domains.",
    "No recent outbound deliveries match this connector's domains.",
    "TLS required · SMTP AUTH as {username}", "TLS required · No SMTP AUTH",
    "TLS + certificate validation · SMTP AUTH as {username}", "TLS + certificate validation · No SMTP AUTH",
    "Opportunistic TLS · SMTP AUTH as {username}", "Opportunistic TLS · No SMTP AUTH",
    "TLS required · {count} IP allowlist", "TLS required · {count} IP allowlists",
    "Opportunistic TLS · {count} IP allowlist", "Opportunistic TLS · {count} IP allowlists",
    "SMTP AUTH · {username} · password stored", "SMTP AUTH · {username} · no password",
    "SMTP AUTH · {username} · password set", "SMTP AUTH · {username} · password missing",
})

# Dynamic feature summaries and seeded query names. The phrase runtime matches
# these {placeholder} patterns against rendered text, so the counts and dates
# stay localized without translating the numeric or timestamp values.
phrases.update({
    "{count} report", "{count} reports", "{count} run", "{count} runs",
    "{count} batch", "{count} batches",
    "{columns} columns · {days} day default window",
    "{columns} columns · {days} days default window",
    "Artifacts are retained for {days} day.",
    "Artifacts are retained for {days} days.",
    "Retention: {days} days · events older than {cutoff} are removed",
    "Scanned {count} recent messages.",
    "Choose between 1 and {days} days.",
    "{days} days ahead",
    "{columns} columns",
    "{created} created · {failed} failed",
    "{count} rows", "{count} ms",
    "Messages above {count} MB are skipped for safety.",
    "Connection verified: {message} ({latency} ms)",
    "Connection failed: {message} ({latency} ms)",
    "Move mailboxes from IMAP, POP3, Gmail and Microsoft 365 into {tenant}. Batches are resumable and credentials stay sealed.",
    "Default query · last run {value}",
    "Start a trace to find what happened to a message.",
    "Sent from my primary domain (last day)",
    "Received by my primary domain (last day)",
    "Messages pending delivery to my organization",
    "Rejected or quarantined messages (last 7 days)",
    "Failed messages (last 7 days)",
})

# Audit details generated by the Go mail server. Keep the rendered shapes in
# the source catalog so the phrase layer can translate them with their values.
for verb in [
    "archived", "deleted", "marked read", "marked unread", "starred", "unstarred",
    "flagged for follow-up", "flag cleared", "marked as spam", "moved back to Inbox",
    "reported to security", "pinned", "unpinned", "categorized", "snoozed",
    "returned to Inbox", "ignored", "no longer ignored", "blocked", "copied",
]:
    phrases.add("{count} message " + verb)
    phrases.add("{count} messages " + verb)
phrases.update({
    "Ruleset saved · revision {value}",
    "Ruleset saved · revision {value} · vacation responder enabled",
    "Vacation responder", "Trusted external sender", "Removed trust for external sender",
    "Updated by organization administrator",
    "Moved {count} message to {folder}", "Moved {count} messages to {folder}",
    "{count} message deleted to Trash", "{count} messages deleted to Trash",
    "{deleted} message deleted · {removedCount} removed permanently",
    "{deleted} messages deleted · {removedCount} removed permanently",
    "{count} message reported · reason: {reason}", "{count} messages reported · reason: {reason}",
    "{count} message snoozed until {when}", "{count} messages snoozed until {when}",
    "{count} message blocked · sender added to the blocked list",
    "{count} messages blocked · sender added to the blocked list",
    "{count} message categorized as {categories}", "{count} messages categorized as {categories}",
    "Copied {count} message to {folder}", "Copied {count} messages to {folder}",
})

phrases.update({
    # Admin single sign-on and cross-organization grant messages. These are
    # returned by the API or used in the login redirect rather than appearing
    # as literals in a template, so they are listed explicitly.
    "Single sign-on", "SAML single sign-on",
    "Single sign-on is not configured", "Admin single sign-on needs a public admin URL",
    "That email domain is not allowed for single sign-on",
    "Enter your work email to continue with single sign-on",
    "This account does not have access to the administration console",
    "This account is suspended or closed", "The organization for this account is unavailable",
    "This network is not allowed to access the administration console",
    "Too many single sign-on attempts. Try again later.",
    "The identity provider could not be reached", "The identity provider did not complete sign-in",
    "The identity provider response is incomplete",
    "The identity provider could not complete the sign-in exchange",
    "The identity provider did not return an identity token",
    "The identity provider returned an invalid identity token",
    "The identity provider response did not match this sign-in request",
    "The identity provider returned unreadable identity claims",
    "The identity provider signed in a different account than the one requested",
    "The identity provider did not verify the email address",
    "Your organization requires multi-factor authentication, but the identity provider did not assert a second factor",
    "The SAML response must use HTTP POST", "The SAML response could not be read",
    "The SAML response did not match a sign-in request",
    "SAML single sign-on is not available", "The SAML response could not be verified",
    "SAML single sign-on is not available. Check the identity provider metadata.",
    "The identity provider does not offer the SAML HTTP-Redirect binding",
    "Could not start single sign-on", "Could not create the SAML sign-in request",
    "Could not build the SAML redirect", "Could not create an admin session",
    "Register the admin console callback as an additional allowed redirect URI at the identity provider. Admin sign-in is separate from webmail and never auto-provisions an administrator.",
    "Admin console callback", "Admin SP metadata", "Admin ACS URL",
    "Enter the administrator's work email", "No active user account matches that email",
    "That user account is not active", "System administrators already have access to every organization",
    "You cannot grant administration access to your own account",
    "Use a role assignment for a user in this organization",
    "Choose a role from this organization", "Choose a role or at least one permission",
    "Choose a valid access expiry", "Access must expire in the future",
    "Access cannot be granted for more than five years",
    "Could not save cross-organization access", "Choose an administrator to revoke",
    "That cross-organization grant no longer exists", "Could not revoke cross-organization access",
    "Granted cross-organization administrator access", "Revoked cross-organization administrator access",
    "Switched active organization", "No grant for the target organization",
    "Client IP is outside the organization allowlist",
    "You do not have access to this organization",
    "You do not have administrator permissions in this organization",
    "This network is not allowed to access that organization",
    "Could not verify organization access", "Could not load organization permissions",
    "Cross-organization access", "Grant access", "Granted", "Manage access",
    "Ownership verification",
    "{records} record is missing. Mail from this domain is not protected and cannot be fully verified.",
    "{records} records are missing. Mail from this domain is not protected and cannot be fully verified.",
    "Manage cross-organization access", "Grant or revoke another administrator's access to this organization.",
    "Let an administrator from another Alt8Mail organization manage this one, without changing their home-organization role.",
    "The person must already have an Alt8Mail account in another organization.",
    "Custom roles use only their granted permissions.", "Leave blank for an ongoing grant.",
    "Full organization administrator", "No expiry", "Administrator email",
    "Role in this organization", "Expires", "Granted",
    "No one from another organization can administer this one.",
    "Revoke cross-organization access", "will immediately lose access to this organization. Active sessions recalculate on their next request.",
    "Cross-organization access granted", "Cross-organization access revoked",
    "An organization owner can grant access to another organization from Roles & access.",
    "You can administer the organization your account belongs to. An organization owner can grant access to another organization from Roles & access.",
    "You have been granted administration access to this organization. An owner can revoke it from Roles & access.",
    "Location", "Unavailable", "Sign-in location", "GeoIP", "Local GeoIP database",
    "You will be redirected to your organization's identity provider. Your administrator account must already exist.",
    "Allowed domains:", "Enter your work email to continue with single sign-on",
    "The identity provider could not be reached", "Redirecting...",
    "This sign-in request did not originate in this browser",
    "SSO state is invalid, expired or already used", "missing SSO state",
    "SAML single sign-on is not configured", "Single sign-on is not configured",
    "GeoIP configured", "GeoIP not configured",
    "Single sign-on is not available. Check the identity provider metadata.",
    "The identity provider did not complete sign-in", "The identity provider response is incomplete",
    "The identity provider could not complete the sign-in exchange",
    "The identity provider did not return an identity token",
    "The identity provider returned an invalid identity token",
    "The identity provider returned unreadable identity claims",
    "The identity provider signed in a different account than the one requested",
    "The identity provider did not verify the email address",
    "Your organization requires multi-factor authentication, but the identity provider did not assert a second factor",
    "{page} of {pages} groups shown",
    "Step {step} of {steps} · {label}",
    "Choose an action",
    "{count} condition", "{count} conditions", "{count} action", "{count} actions",
    "{count} exception", "{count} exceptions",
    "All groups", "All resources", "Rooms",
    "{count} seats",
    "{count} booking · {minutes} min", "{count} bookings · {minutes} min",
    "+{count} nested group", "+{count} nested groups",
    "Create distribution and security groups; membership changes are audited.",
    "Transport rules run in order; every match and action is logged.",
    "Compose delegated roles from permissions; privileged actions stay guarded.",
})

clean = set()
for text in phrases:
    text = text.strip()
    if not text:
        continue
    if text[0] in "{}%" or text.startswith("+{"):
        clean.add(text)
        continue
    if not text[0].isalpha():
        continue
    if any(c in text for c in ["<", ">", chr(92)]):
        continue
    if re.match(r"^(?:https?|www|i-|data-|aria-)", text, re.I):
        continue
    if len(text) > 300:
        continue
    clean.add(text)

data = {text: text for text in sorted(clean)}
with open("public/console-locales/en.json", "w", encoding="utf-8") as handle:
    json.dump(data, handle, ensure_ascii=False, indent=2)
    handle.write("\n")
print("source phrases", len(data))
