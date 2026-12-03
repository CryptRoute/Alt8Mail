/* Enterprise feature showcases: marketing-quality pages shown when a paid
   capability is not licensed, and as the preview surface for catalog cards. */

const ENTERPRISE_SHOWCASE = {
  identity: {
    shortTitle: "Identity & SSO",
    icon: "shield",
    eyebrow: "Identity & access",
    title: "One sign-in for webmail, admin and the apps your team already uses",
    lead: "Connect Okta, Entra ID, Google Workspace or any SAML 2.0 or OpenID Connect provider. People sign in with the account IT already controls, and leavers lose access everywhere at once.",
    chips: ["SAML 2.0", "OpenID Connect", "Group mapping", "Admin SSO"],
    benefits: [
      ["No second password to audit", "Your identity provider decides who gets in. Alt8Mail keeps the mailbox, not another credential store.", "key"],
      ["Group rules do the admin work", "Map an IdP group to an admin role or a distribution list once. Joiners and leavers then follow your org chart.", "group"],
      ["SSO that covers the console", "Administrators sign in through the same provider. Break-glass local access stays available if the IdP is down.", "sliders"]
    ],
    steps: [
      ["Connect the provider", "Paste the metadata URL or upload the SAML metadata. Test with one admin account before touching the rest of the directory."],
      ["Map groups to roles", "Choose which IdP groups become owners, admins or members. Unmapped users keep the default member role."],
      ["Turn off password sign-in", "Once SSO is proven, disable password login for managed users. Leave one break-glass owner outside the IdP."]
    ],
    tip: "Pilot with a single admin group before enforcing SSO for everyone. Keep one break-glass owner outside the IdP until you have signed in successfully twice in a row."
  },
  "team-inboxes": {
    shortTitle: "Team inboxes",
    icon: "inbox",
    eyebrow: "Shared mail",
    title: "Shared addresses that behave like a real team queue",
    lead: "Support@ and sales@ stop being a forwarder into one person's inbox. Assign conversations, leave internal notes, and see who is handling what without forwarding screenshots around.",
    chips: ["Shared assignment", "Internal notes", "Team SLA view", "No shared password"],
    benefits: [
      ["Clear ownership on every thread", "A conversation has an assignee, a status and a history. Two people cannot quietly answer the same message.", "users"],
      ["Context stays with the address", "Notes, tags and attachments live on the shared thread, not in somebody's personal mailbox.", "layers"],
      ["No shared password to rotate", "People use their own account. Removing someone from the team removes their access immediately.", "lock"]
    ],
    steps: [
      ["Create the queue", "Choose the address, the owning team and who may reply. The address can use an existing domain."],
      ["Set the rota", "Decide who triages new mail and what happens outside working hours. Assignment is explicit, not assumed."],
      ["Publish the reply rules", "Agree when to use internal notes and when to hand a thread to another team."]
    ],
    tip: "Start with one queue and one rota. Teams that open five shared inboxes on day one usually end up triaging five half-empty queues."
  },
  provisioning: {
    shortTitle: "Provisioning",
    icon: "refresh",
    eyebrow: "Directory sync",
    title: "Joiners and leavers handled by your directory",
    lead: "SCIM keeps users, groups and roles in step with Entra ID, Okta or another directory. Create an account once and disable it once; the mailbox follows.",
    chips: ["SCIM 2.0", "Group sync", "Role mapping", "Audited tokens"],
    benefits: [
      ["No stale accounts after offboarding", "A disabled directory account loses mailbox access on the next sync, including webmail and connected clients.", "logout"],
      ["Groups stay accurate", "Distribution lists and team memberships follow the directory instead of a spreadsheet maintained by hand.", "group"],
      ["Every sync is attributable", "SCIM tokens are scoped and audited. You can see which token created or changed an account.", "list"]
    ],
    steps: [
      ["Create a scoped SCIM token", "One token per directory tenant. Copy it once and store it in the IdP, not in a shared document."],
      ["Map the attributes", "Confirm which directory field supplies the primary email and display name. Ambiguous mappings create duplicate accounts."],
      ["Run a dry comparison", "Compare the directory count with the Alt8Mail user list before enabling deactivation."]
    ],
    tip: "Run SCIM in preview for a week and compare the user count with your directory before you let it deactivate accounts. The first mismatch is almost always a shared mailbox."
  },
  compliance: {
    shortTitle: "Compliance",
    icon: "shield",
    eyebrow: "Governance",
    title: "Legal requests without exporting the whole mailbox",
    lead: "Search across mailboxes, place holds on the messages that matter, and export only what counsel asked for. Every search, hold and export is recorded.",
    chips: ["eDiscovery", "Legal hold", "Scoped export", "Audit trail"],
    benefits: [
      ["Search first, export second", "Narrow by custodian, date, sender and keywords before a single message leaves the platform.", "search"],
      ["Hold before anything disappears", "A hold prevents deletion even if a user empties their deleted items or retention would normally remove the message.", "lock"],
      ["A defensible record", "Each matter has a named owner, a scope and a timestamped export history.", "list"]
    ],
    steps: [
      ["Open a matter", "Name it the way your legal team names matters. Attach the custodians and the date range."],
      ["Place holds", "Hold the mailboxes or the specific conversations. Confirm the hold count before you notify the custodians."],
      ["Export and close", "Export only the reviewed set, record the destination and close the matter when counsel confirms."]
    ],
    tip: "Agree the matter naming convention with legal before the first request. It saves hours when three matters arrive in the same week."
  },
  integrations: {
    shortTitle: "Integrations",
    icon: "globe",
    eyebrow: "Operations",
    title: "Your mail events, in the tools that already watch the estate",
    lead: "Stream audit and delivery events to Splunk, Sentinel or your SIEM, and pull reports through the API. No mailbox scraping and no shared admin password.",
    chips: ["SIEM streaming", "Signed webhooks", "Scoped API keys", "CSV exports"],
    benefits: [
      ["One event stream for security", "Authentication, admin changes and delivery events arrive with consistent ids and timestamps.", "send"],
      ["Retries without duplicates", "Signed deliveries retry after a receiver outage, and idempotent event ids stop double-counting.", "refresh"],
      ["Access narrower than an admin", "API keys carry explicit scopes, so a reporting job cannot read mailboxes or change policy.", "key"]
    ],
    steps: [
      ["Create the receiver", "Use an HTTPS endpoint with a valid certificate. Confirm it can return a 2xx quickly."],
      ["Choose the event set", "Start with authentication and admin changes. Add delivery events once correlation rules are tuned."],
      ["Rotate the signing secret", "Store the secret in the receiver's secret manager, not in the endpoint URL."]
    ],
    tip: "Start with authentication and admin events. Delivery noise can wait until the SIEM team has tuned its correlation rules."
  },
  analytics: {
    shortTitle: "Usage analytics",
    icon: "chart",
    eyebrow: "Reporting",
    title: "See how the mail system is actually used",
    lead: "Storage, send volume, collaboration and AI usage by organization, without asking the platform team for a database query before the monthly review.",
    chips: ["Storage", "Send volume", "Adoption", "AI spend"],
    benefits: [
      ["Capacity planning with evidence", "See which mailboxes and domains are growing before a quota becomes an incident.", "drive"],
      ["Adoption you can discuss", "Compare active users with licensed seats and see which collaboration features are actually used.", "users"],
      ["Numbers that leave the console", "Export the same figures your finance and platform teams already track.", "download"]
    ],
    steps: [
      ["Pick the review cadence", "Monthly is enough for most organizations. Weekly is useful during a migration."],
      ["Agree the definitions", "Decide whether a 'sent message' includes internal mail before comparing months."],
      ["Share the export", "Use one export format for finance and operations so the numbers match."]
    ],
    tip: "Review storage at the same time each month. Spikes are easier to explain while the sender still remembers the campaign."
  },
  crm: {
    shortTitle: "CRM sync",
    icon: "users",
    eyebrow: "Customer context",
    title: "Know who is writing before you reply",
    lead: "Match incoming senders to HubSpot, Salesforce, Zoho or Pipedrive records so the inbox shows the company, deal stage and owner without a second tab.",
    chips: ["HubSpot", "Salesforce", "Zoho", "Pipedrive"],
    benefits: [
      ["Context beside the message", "The sender's company, deal stage and account owner appear with the thread, not after a manual lookup.", "search"],
      ["Fewer duplicate records", "A single sync key keeps mail contacts aligned with the CRM instead of creating a parallel address book.", "layers"],
      ["Permissions still apply", "Users see the CRM data their CRM account already allows. Mail does not widen access.", "shield"]
    ],
    steps: [
      ["Connect the CRM", "Store credentials in the provider add-on, then run the first sync from the console."],
      ["Match on email", "Confirm the field used for matching. Generic addresses such as info@ need a fallback rule."],
      ["Decide the refresh window", "Hourly is enough for most sales teams. A shorter window costs API quota."]
    ],
    tip: "Sync contacts before deals. A contact match is what makes the deal panel useful on the first reply."
  },
  workspace: {
    shortTitle: "Workspace features",
    icon: "layers",
    eyebrow: "Collaboration",
    title: "The small collaboration features people ask for every week",
    lead: "Shared drafts, team templates, follow-ups, booking pages, mail merge and campaign tracking, managed from one console instead of six browser extensions.",
    chips: ["Shared drafts", "Team templates", "Follow-ups", "Booking pages", "Mail merge"],
    benefits: [
      ["A consistent voice", "Team templates put the approved reply at hand without asking a colleague for the latest version.", "mail"],
      ["Work that survives handover", "Shared drafts and follow-ups belong to the team, not to one person's drafts folder.", "users"],
      ["Less context switching", "Booking links and merge campaigns use the same contacts and permissions as mail.", "calendar"]
    ],
    steps: [
      ["Publish a small template set", "Start with the three replies the team sends most often."],
      ["Choose who owns shared drafts", "A named owner prevents orphaned drafts when someone leaves."],
      ["Enable booking on one calendar", "Test the round-robin and timezone behavior before rolling it out."]
    ],
    tip: "Publish three templates that cover most replies. A 40-template gallery nobody can search is worse than no gallery."
  },
  mcp: {
    shortTitle: "MCP governance",
    icon: "plug",
    eyebrow: "AI governance",
    title: "Give AI tools a narrow, auditable path into mail",
    lead: "MCP clients get scoped access to the actions you approve, tied to a named user and recorded in the audit log. Revoke a tool without changing anyone's password.",
    chips: ["Per-client scopes", "Named users", "Audit log", "Instant revoke"],
    benefits: [
      ["Least privilege by default", "A client that reads calendar availability cannot read message bodies or send mail.", "lock"],
      ["One client, one purpose", "Each tool has its own credential and scope, so an incident has a small blast radius.", "key"],
      ["Visible in the audit trail", "Every tool action resolves to a user and a client id, not an anonymous service account.", "list"]
    ],
    steps: [
      ["Name the client", "Use the tool's real name and owner. 'AI test' becomes impossible to revoke safely."],
      ["Grant the minimum scopes", "Add mail read only if the tool genuinely needs it. Calendar-only tools should stay calendar-only."],
      ["Review quarterly", "Remove clients nobody recognizes. The list should be short enough to read in one sitting."]
    ],
    tip: "Create one MCP client per tool, not one shared client for the whole team. Revoking a tool is then a single click."
  },
  "support-ops": {
    shortTitle: "Support operations",
    icon: "info",
    eyebrow: "Support",
    title: "Support that starts with evidence, not a screenshare",
    lead: "Download a redacted support bundle with versions, migrations, counts and licence state, and send an optional heartbeat so your account team sees problems early.",
    chips: ["Support bundle", "Version history", "Optional telemetry", "No mailbox content"],
    benefits: [
      ["Faster first response", "The bundle answers the usual version, migration and count questions before the call starts.", "download"],
      ["Safe to share", "Counts and diagnostics only. No message bodies, attachments or passwords.", "shield"],
      ["You control telemetry", "The heartbeat is off by default and can be disabled again at any time.", "sliders"]
    ],
    steps: [
      ["Generate after a change", "A bundle captured right after a deployment tells a clearer story than one from last month."],
      ["Attach it to the ticket", "Share it only with Alt8Mail support, not in a public channel."],
      ["Enable telemetry if asked", "Use the endpoint provided by your account team and confirm the first heartbeat arrived."]
    ],
    tip: "Generate a bundle right after a change window. The migration list and timestamps answer most 'what changed?' questions."
  },
  backup: {
    shortTitle: "Backup & restore",
    icon: "drive",
    eyebrow: "Recovery",
    title: "Restore a mailbox without restoring the server",
    lead: "Create audited archives, preview a restore, and put a single mailbox back after an accidental deletion. The rest of the organization keeps working.",
    chips: ["Mailbox restore", "Preview first", "Audited actions", "Offline archive"],
    benefits: [
      ["A smaller recovery unit", "Restore one mailbox or one folder instead of rolling the whole server back to last night.", "users"],
      ["Preview before writing", "See what the archive contains and where it will land before a single message is restored.", "search"],
      ["A record of every restore", "Who restored what, for whom, and when. The audit trail is part of the operation, not an afterthought.", "list"]
    ],
    steps: [
      ["Agree the retention window", "A restore is only possible inside the period your operator keeps archives for."],
      ["Test one mailbox", "Restore a test mailbox into a separate account and check folder structure and dates."],
      ["Write the runbook", "Name who may request a restore, who approves it and where the archive lives."]
    ],
    tip: "Test one mailbox restore per quarter. A backup you have never restored is a hope, not a recovery plan."
  },
  "migration-endpoints": {
    shortTitle: "Migration endpoints",
    icon: "plug",
    eyebrow: "Migration",
    title: "Move mail from the systems you are leaving",
    lead: "Connect IMAP endpoints, stage batches and verify counts before cutover. Keep the old server read-only until the last batch lands.",
    chips: ["IMAP sources", "Resumable batches", "Per-user mapping", "Pre-cutover reports"],
    benefits: [
      ["Batches that survive interruptions", "A dropped connection resumes where it stopped instead of starting a 40 GB mailbox again.", "refresh"],
      ["Explicit user mapping", "Every source account has a destination. Unmapped accounts are visible before the batch runs.", "users"],
      ["Cutover with evidence", "Reconcile message and folder counts before you turn off the old server.", "check"]
    ],
    steps: [
      ["Connect the source", "Use a dedicated migration account with read access, not a personal password."],
      ["Map the pilot users", "Start with one domain and include calendar and contacts in the test."],
      ["Schedule the cutover", "Stop delivery to the source, run the final delta and reconcile before switching MX."]
    ],
    tip: "Migrate a pilot domain first, including calendar and contacts, before scheduling the company-wide cutover."
  },
  "migration-reports": {
    shortTitle: "Migration reports",
    icon: "list",
    eyebrow: "Migration",
    title: "Prove the migration finished",
    lead: "Per-batch reports show what moved, what was skipped and what needs a second pass before you retire the source server.",
    chips: ["Reconciliation", "Skipped-item detail", "Batch history", "Exportable"],
    benefits: [
      ["Counts you can defend", "Compare source and destination totals per user before anyone declares the migration complete.", "check"],
      ["Failures with names", "See the exact mailbox, folder or message that did not move instead of a single failed-batch number.", "search"],
      ["A clean audit trail", "The report records the batch, the operator and the destination tenant.", "list"]
    ],
    steps: [
      ["Run the reconciliation", "Do it after the final delta, with delivery stopped on the source."],
      ["Review skipped items", "Decide whether each skip is expected (junk, duplicates) or needs a retry."],
      ["Attach the report to sign-off", "Keep the final report with the cutover record."]
    ],
    tip: "Reconcile message counts on a Friday, not the morning of cutover. Weekend batches hide small failures."
  },
  ai: {
    shortTitle: "AI assistant",
    icon: "sparkles",
    eyebrow: "AI & intelligence",
    title: "AI that works inside the mailbox, not beside it",
    lead: "Triage, search, meeting briefs and obligation tracking run against the mail your team already has. The provider, model and monthly budget are yours to set.",
    chips: ["AI triage", "Mailbox search", "Meeting prep", "Spend limits", "Provider choice"],
    benefits: [
      ["Answers with the mail in front of it", "A brief or a search result cites the threads it used, so people can check the reasoning instead of trusting a summary.", "search"],
      ["A budget the finance team can see", "Choose the provider and model, then cap monthly spend before the first request runs.", "chart"],
      ["Rules that match your policy", "Organization prompts and policy guidance shape tone and escalation without retraining a model.", "shield"]
    ],
    steps: [
      ["Connect a provider", "Use an OpenAI-compatible endpoint or an approved provider. Test with one mailbox before enabling a team."],
      ["Set the monthly budget", "Agree the cap with finance and set it before the pilot starts."],
      ["Publish the guidance", "Write the tone, escalation and data-handling rules people should expect from every answer."]
    ],
    tip: "Pilot AI triage on a shared inbox with a clear definition of 'urgent'. Personal inboxes make the results hard to compare and the pilot hard to judge."
  },
  domains: {
    shortTitle: "Deliverability & DMARC",
    icon: "globe",
    eyebrow: "Deliverability",
    title: "Deliverability you can explain to the board",
    lead: "See authentication posture, DMARC aggregate results and the sources sending as your domains, then fix the ones that fail before a customer notices.",
    chips: ["DMARC reports", "Source visibility", "MTA-STS", "Domain analytics"],
    benefits: [
      ["Failures grouped by source", "Instead of a single pass rate, see which IPs and services fail DMARC and whether they are yours.", "search"],
      ["Authentication in one view", "SPF, DKIM, DMARC and MTA-STS posture per domain, with the exact DNS values to publish.", "shield"],
      ["A story for leadership", "Delivery rate, deferred volume and authentication trends on one page, not four vendor dashboards.", "chart"]
    ],
    steps: [
      ["Publish DMARC reporting", "Start at p=none with a reporting address. You cannot fix what you cannot see."],
      ["Identify every sender", "Match failing sources to known applications before tightening policy."],
      ["Move to quarantine, then reject", "Tighten gradually and keep an eye on the deferred and failed counts after each change."]
    ],
    tip: "Do not jump from p=none to p=reject in one week. The sources that break are usually the ones nobody remembered to inventory."
  },
  policies: {
    shortTitle: "Advanced policy",
    icon: "sliders",
    eyebrow: "Governance",
    title: "Policy that can explain itself when someone asks",
    lead: "Advanced DLP, retention and white-label controls with named exceptions, review steps and a record of who changed what. Built for the request that arrives six months later.",
    chips: ["Advanced DLP", "Named exceptions", "Retention", "White label"],
    benefits: [
      ["Exceptions with an owner", "Every exception names a person and a reason, so policy does not quietly accumulate permanent holes.", "users"],
      ["Review before enforcement", "Test a rule against recent mail and see what it would have caught before it starts blocking anything.", "search"],
      ["Branding that matches the company", "Your logo, colors and support links replace the default webmail identity for entitled hosts.", "sparkles"]
    ],
    steps: [
      ["Write the rule in plain language", "Describe what should be blocked or retained before choosing the technical conditions."],
      ["Test against recent mail", "Use the dry-run view to check false positives on real traffic."],
      ["Name the exception owner", "An exception without an owner is a permanent exception."]
    ],
    tip: "Review exceptions on the same calendar as access reviews. The exception list is where policy quietly stops matching the business."
  },
  generic: {
    shortTitle: "Enterprise capability",
    icon: "sparkles",
    eyebrow: "Alt8Mail Enterprise",
    title: "A paid capability that fits the mail system you already run",
    lead: "Enterprise capabilities extend the same mailboxes, domains and admin console. Nothing is migrated to a separate product and nothing stops working if you let the trial lapse.",
    chips: ["Same mailboxes", "Same domains", "Same admin console", "No data migration"],
    benefits: [
      ["Add without rebuilding", "Users keep their addresses and existing mail. The new capability appears in the console you already use.", "layers"],
      ["One permission model", "Enterprise screens reuse the same roles, tenant boundaries and audit trail as the community console.", "shield"],
      ["Start small", "Pilot with one team or one domain, then extend when the result is clear.", "users"]
    ],
    steps: [
      ["Pick a pilot group", "Choose a team with a real need and a short decision path."],
      ["Agree what success looks like", "A concrete outcome such as 'support replies stop living in one inbox' beats a feature checklist."],
      ["Review after two weeks", "Keep it, widen it, or turn it off. The community mail flow is unchanged either way."]
    ],
    tip: "Judge an enterprise feature by the work it removes, not the screens it adds. If the pilot does not save the team a weekly ritual, widen the pilot before you widen the rollout."
  }
};

function enterpriseShowcaseContent(view, featureKey) {
  const known = ENTERPRISE_SHOWCASE[view];
  const base = known || ENTERPRISE_SHOWCASE.generic;
  const catalog = Array.isArray(state.license?.featureCatalog) ? state.license.featureCatalog : [];
  const feature = featureKey ? catalog.find((item) => item.key === featureKey) : null;
  // Without a license snapshot the catalog is empty. Fall back to the nav
  // title so Connectors, Transport rules and the other locked surfaces still
  // open a plainly named marketing page.
  const label = feature?.label || enterpriseViewTitles[view] || "";
  return {
    ...base,
    title: !known && label ? label : base.title,
    label: !known && label ? label : base.shortTitle || feature?.label || enterpriseViewTitles[view] || "Enterprise feature",
    lead: !known && feature?.description ? feature.description : base.lead,
    featureKey: featureKey || ""
  };
}

function enterpriseShowcaseActions() {
  const portal = String(state.license?.portalUrl || "").replace(/\/$/, "");
  if (portal) {
    return `<a class="btn primary" href="${esc(portal)}/trial" target="_blank" rel="noopener noreferrer">${icon("sparkles")}Start a free trial</a><a class="btn secondary" href="${esc(portal)}/pricing" target="_blank" rel="noopener noreferrer">${icon("external")}Compare editions</a>`;
  }
  return `<button class="btn primary" type="button" data-enterprise-cta="trial">${icon("sparkles")}Start a free trial</button><button class="btn secondary" type="button" data-enterprise-cta="pricing">${icon("chart")}Compare editions</button>`;
}

function enterpriseShowcaseBenefit(item) {
  const [title, copy, iconName] = item;
  return `<article class="showcase-benefit"><span class="showcase-benefit-icon">${icon(iconName)}</span><h3>${esc(title)}</h3><p>${esc(copy)}</p></article>`;
}

function enterpriseShowcaseStep(item, index) {
  const [title, copy] = item;
  return `<li class="showcase-step"><span class="showcase-step-number">${String(index + 1).padStart(2, "0")}</span><div><b>${esc(title)}</b><p>${esc(copy)}</p></div></li>`;
}

function renderEnterpriseShowcase(view, featureKey = "") {
  const content = enterpriseShowcaseContent(view, featureKey);
  const preview = enterprisePreviewSkeleton(view);
  const title = content.title;
  $("#viewRoot").innerHTML = `<div class="enterprise-showcase">
    <section class="showcase-hero">
      <div class="showcase-hero-copy">
        <span class="showcase-eyebrow">${icon("sparkles")}${esc(content.eyebrow)}<span class="showcase-eyebrow-tag">Enterprise</span></span>
        <h1>${esc(title)}</h1>
        <p class="showcase-lead">${esc(content.lead)}</p>
        <div class="showcase-chips">${content.chips.map((chip) => `<span>${esc(chip)}</span>`).join("")}</div>
        <div class="showcase-actions">${enterpriseShowcaseActions()}</div>
        <p class="showcase-note">${icon("info", "icon-sm")}Community mail keeps working. A paid edition adds this capability to the same mailboxes and domains.</p>
      </div>
      <div class="showcase-visual">
        <div class="showcase-visual-chrome"><span class="showcase-dots"><i></i><i></i><i></i></span><em>Admin console preview</em></div>
        <div class="showcase-visual-body" aria-hidden="true">${preview}</div>
        <div class="showcase-visual-foot">${icon("lock", "icon-sm")}Illustrative screen. Forms unlock with a paid edition licence.</div>
      </div>
    </section>
    <section class="showcase-why">
      <div class="showcase-section-head"><span class="showcase-kicker">Why teams add it</span><h2>${esc(content.label)} earns its place by removing work, not adding a tab.</h2></div>
      <div class="showcase-benefits">${content.benefits.map(enterpriseShowcaseBenefit).join("")}</div>
    </section>
    <section class="showcase-how">
      <div class="showcase-how-main">
        <div class="showcase-section-head"><span class="showcase-kicker">What changes on day one</span><h2>A short path from licence to a result your team can see.</h2></div>
        <ol class="showcase-steps">${content.steps.map(enterpriseShowcaseStep).join("")}</ol>
      </div>
      <aside class="showcase-tip">
        <span class="showcase-tip-label">${icon("info")}From the admin's chair</span>
        <blockquote>${esc(content.tip)}</blockquote>
        <span class="showcase-tip-byline">Field note · Alt8Mail administration</span>
      </aside>
    </section>
    <section class="showcase-cta">
      <div><span class="showcase-kicker">Ready when you are</span><h2>Try ${esc(content.label)} on your own mailboxes.</h2><p>Start a trial or compare what each edition includes. Your existing users, domains and community features stay exactly where they are.</p></div>
      <div class="showcase-actions">${enterpriseShowcaseActions()}</div>
    </section>
  </div>`;
  $$("[data-enterprise-cta]").forEach((button) => button.addEventListener("click", () => openEnterpriseCTA(button.dataset.enterpriseCta, content.label)));
}

function openEnterpriseCTA(kind, label = "Enterprise") {
  const pricing = kind === "pricing";
  const deploymentId = state.license?.deploymentId || "";
  openModal({
    title: pricing ? "Compare editions" : "Start a paid-edition trial",
    subtitle: pricing ? `Find the right edition for ${label}.` : `Activate ${label} against this deployment.`,
    iconName: pricing ? "chart" : "sparkles",
    wide: true,
    body: `<div class="showcase-modal-lead">${icon(pricing ? "chart" : "sparkles")}<div><b>${pricing ? "Editions differ by capability, seat count and support." : "Trials are activated by your Alt8Mail account team."}</b><p>${pricing ? "Your account team will map the capabilities you need to an edition. Nothing is migrated, and community mail keeps running while you decide." : "Send them the deployment ID below. They will issue a trial licence and confirm when it is ready to upload in System Control."}</p></div></div>
      ${deploymentId ? `<div class="showcase-deployment"><span>Deployment ID</span><code>${esc(deploymentId)}</code><button class="btn secondary small" type="button" data-copy-deployment="${esc(deploymentId)}">${icon("copy")}Copy</button></div>` : `<div class="settings-hint">${icon("info", "icon-sm")}No deployment ID is available in this session. Include your organization name and mail hostname when you contact the account team.</div>`}
      <div class="showcase-modal-points"><div>${icon("check")}<span>Community mail, users and domains stay in place.</span></div><div>${icon("check")}<span>The trial is licensed per deployment, not per browser.</span></div><div>${icon("check")}<span>You can turn the capability off without deleting mail.</span></div></div>`,
    footer: `<button class="btn secondary" type="button" data-modal-close>Close</button>${pricing ? `<a class="btn primary" href="#/enterprise-features" data-modal-close>${icon("list")}Browse the feature catalog</a>` : `<a class="btn primary" href="#/enterprise-features" data-modal-close>${icon("sparkles")}Browse Enterprise features</a>`}`
  });
  $("[data-copy-deployment]")?.addEventListener("click", async (event) => {
    try { await navigator.clipboard.writeText(event.currentTarget.dataset.copyDeployment); toast("Deployment ID copied"); }
    catch { toast("Could not copy the deployment ID", "error"); }
  });
}
