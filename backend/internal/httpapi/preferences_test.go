package httpapi

import "testing"

func TestIntegerPreferenceRejectsFractionsAndStrings(t *testing.T) {
	if value, ok := integerPreference(float64(440)); !ok || value != 440 {
		t.Fatalf("integerPreference(440) = %d, %v", value, ok)
	}
	if _, ok := integerPreference(440.5); ok {
		t.Fatal("fractional width was accepted")
	}
	if _, ok := integerPreference("440"); ok {
		t.Fatal("string width was accepted")
	}
}

func TestPreferencesDefaultInboxViewIsGrouped(t *testing.T) {
	prefs := preferencesFor(userRecord{})
	if prefs["inboxView"] != "grouped" {
		t.Fatalf("default inboxView = %v, want grouped", prefs["inboxView"])
	}
	if prefs["composeMode"] != "html" {
		t.Fatalf("default composeMode = %v, want html", prefs["composeMode"])
	}
	if prefs["cabinetView"] != "list" {
		t.Fatalf("default cabinetView = %v, want list", prefs["cabinetView"])
	}
	if prefs["readingPane"] != "right" {
		t.Fatalf("default readingPane = %v, want right", prefs["readingPane"])
	}
	if prefs["readingPaneWidth"] != 0 {
		t.Fatalf("default readingPaneWidth = %v, want auto", prefs["readingPaneWidth"])
	}
	if prefs["bottomPaneSplit"] != 50 {
		t.Fatalf("default bottomPaneSplit = %v, want 50", prefs["bottomPaneSplit"])
	}
	if prefs["folderPaneWidth"] != 236 {
		t.Fatalf("default folderPaneWidth = %v, want 236", prefs["folderPaneWidth"])
	}
}
