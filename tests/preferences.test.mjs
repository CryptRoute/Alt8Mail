import assert from "node:assert/strict";
import test from "node:test";

globalThis.localStorage = {
  getItem: () => null,
  setItem: () => {},
  removeItem: () => {}
};
const { DEFAULT_PREFERENCES, hasEnterpriseWorkspaceLicense } = await import("../public/src/core/state.js");

test("reading pane defaults to the right-hand layout", () => {
  assert.equal(DEFAULT_PREFERENCES.readingPane, "right");
  assert.equal(DEFAULT_PREFERENCES.readingPaneWidth, 0);
  assert.equal(DEFAULT_PREFERENCES.bottomPaneSplit, 50);
  assert.equal(DEFAULT_PREFERENCES.folderPaneWidth, 236);
});

test("enterprise workspace label requires an active enterprise license", () => {
  assert.equal(hasEnterpriseWorkspaceLicense(null), false);
  assert.equal(hasEnterpriseWorkspaceLicense({ edition: "oss", state: "unlicensed" }), false);
  assert.equal(hasEnterpriseWorkspaceLicense({ edition: "enterprise", state: "expired" }), false);
  assert.equal(hasEnterpriseWorkspaceLicense({ edition: "business", state: "valid" }), false);
  assert.equal(hasEnterpriseWorkspaceLicense({ edition: "enterprise", state: "valid" }), true);
  assert.equal(hasEnterpriseWorkspaceLicense({ edition: "Enterprise", state: "grace" }), true);
});
