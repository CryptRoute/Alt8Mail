from pathlib import Path

p = Path('public/src/notifications/push.js')
s = p.read_text(encoding='utf-8')


def rep(old, new):
    global s
    n = s.count(old)
    if n != 1:
        raise SystemExit(f"COUNT {n}: {old[:90]!r}")
    s = s.replace(old, new)


rep('''import { t } from "../../i18n.mjs";''', '''import { t, tn } from "../../i18n.mjs";''')
s = s.replace('''new Error("The service worker is not ready")''', '''new Error(t("push.service-worker-not-ready"))''')
rep('''let status = "Checking this browser…";
  let badge = "Checking";
  let note = "Alerts arrive through your operating system, so they still appear when the Alt8Mail tab is closed.";''', '''let status = t("push.status.checking");
  let badge = t("push.badge.checking");
  let note = t("push.note.background-alerts");''')
rep('''status = window.isSecureContext
      ? "This browser does not support background push notifications."
      : "Background push requires HTTPS with a valid certificate.";
    badge = "Unsupported";
    note = window.isSecureContext
      ? "Install Alt8Mail as an app or use a browser with Service Worker and Push API support."
      : "Open Alt8Mail over HTTPS, then reload this page.";''', '''status = window.isSecureContext
      ? t("push.status.unsupported")
      : t("push.status.https-required");
    badge = t("push.badge.unsupported");
    note = window.isSecureContext
      ? t("push.note.install-app")
      : t("push.note.open-https");''')
rep('''status = "Browser push is not enabled by your organization.";
    badge = "Off";
    note = "In-app notifications and sounds continue to work while Alt8Mail is open.";''', '''status = t("push.status.disabled");
    badge = t("push.badge.off");
    note = t("push.note.in-app");''')
rep('''status = "Notifications are blocked for this site in your browser settings.";
    badge = "Blocked";
    note = "Allow notifications for this site, then reload Alt8Mail to enable background delivery.";''', '''status = t("push.status.blocked");
    badge = t("push.badge.blocked");
    note = t("push.note.allow-notifications");''')
rep('''status = "Active on this browser. Alerts arrive even when the tab is closed.";
    badge = "Active";
    note = config.includeSender !== false || config.includeSubject !== false
      ? "Notifications can include the sender and subject, according to your organization’s push settings."
      : "Your organization hides sender and subject details in push notifications.";''', '''status = t("push.status.active");
    badge = t("push.badge.active");
    note = config.includeSender !== false || config.includeSubject !== false
      ? t("push.note.details-included")
      : t("push.note.details-hidden");''')
rep('''status = "Available. Enable background delivery on this device.";
    badge = "Available";''', '''status = t("push.status.available");
    badge = t("push.badge.available");''')
rep('''status = state.pushError;
    badge = "Issue";
    note = "Fix the browser or server condition above, then try again.";''', '''status = state.pushError;
    badge = t("push.badge.issue");
    note = t("push.note.fix-condition");''')
rep('''enableButton.textContent = state.pushBusy ? "Enabling…" : "Enable on this device";''', '''enableButton.textContent = state.pushBusy ? t("push.enabling") : t("push.enable-device");''')
rep('''if (code === "PUSH_OWNED") return "This browser is already registered to another Alt8Mail account. Disable push in that account, then try again.";
  if (code === "PUSH_DISABLED") return "Browser push is no longer enabled by your organization.";
  if (code === "PUSH_KEY") return "The server’s push signing key is unavailable. Ask an administrator to check Web push in System Control.";
  if (code === "PUSH_NO_SUBSCRIPTION") return "The server has no subscription for this browser yet. Enable background delivery again.";
  if (code === "PUSH_DELIVERY") return error.message || "The browser push gateway rejected the notification.";
  if (error && error.name === "NotAllowedError") return "Notifications are blocked for this site in your browser settings.";
  if (error && error.message) return error.message;
  return "Background notifications could not be enabled on this device.";''', '''if (code === "PUSH_OWNED") return t("push.error.owned");
  if (code === "PUSH_DISABLED") return t("push.error.disabled");
  if (code === "PUSH_KEY") return t("push.error.key");
  if (code === "PUSH_NO_SUBSCRIPTION") return t("push.error.no-subscription");
  if (code === "PUSH_DELIVERY") return error.message || t("push.error.delivery");
  if (error && error.name === "NotAllowedError") return t("push.error.blocked");
  if (error && error.message) return error.message;
  return t("push.error.generic");''')
rep('''if (!quiet) showToast("This browser does not support background push notifications");''', '''if (!quiet) showToast(t("push.toast.unsupported"));''')
rep('''state.pushError = "Browser push is not enabled by your organization.";
    if (!quiet) showToast("Browser push is not enabled by your organization");''', '''state.pushError = t("push.status.disabled");
    if (!quiet) showToast(t("push.toast.disabled"));''')
rep('''state.pushError = "Notifications are blocked for this site in your browser settings.";
      if (!quiet) showToast("Allow notifications in your browser to enable background alerts");''', '''state.pushError = t("push.status.blocked");
      if (!quiet) showToast(t("push.toast.allow-notifications"));''')
rep('''if (!quiet) showToast("Background notifications enabled on this device");''', '''if (!quiet) showToast(t("push.toast.enabled"));''')
rep('''if (!silent) showToast("Background notifications disabled on this device");''', '''if (!silent) showToast(t("push.toast.disabled-device"));''')
rep('''showToast(state.pushError || "This browser is no longer registered for push");''', '''showToast(state.pushError || t("push.toast.not-registered"));''')
rep('''const extra = failed > 0 ? ` ${failed} other browser${failed === 1 ? "" : "s"} failed.` : "";
      showToast(`Test notification sent to ${sent} browser${sent === 1 ? "" : "s"}.${extra}`);''', '''const extra = failed > 0 ? tn("push.test.other-browsers-failed", failed, { count: failed }) : "";
      showToast(tn("push.test.sent", sent, { count: sent, extra }));''')
rep('''state.pushError = lastError
        ? `The push gateway rejected the test: ${lastError}`
        : "No subscribed browser was available for the test";''', '''state.pushError = lastError
        ? t("push.test.gateway-rejected", { error: lastError })
        : t("push.test.no-browser");''')
rep('''const body = `${event.start} · ${event.where || "Calendar"}`;
    showBrowserNotification(`Event in ${label}`, `${event.title} — ${body}`, "a8m-calendar-" + key);''', '''const body = `${event.start} · ${event.where || t("push.calendar-fallback")}`;
    showBrowserNotification(t("push.event-in", { in: label }), `${event.title} — ${body}`, "a8m-calendar-" + key);''')

p.write_text(s, encoding='utf-8')
print('push ok')
