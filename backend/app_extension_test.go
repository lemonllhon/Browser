package backend

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadExtensionManifestLocalizesNameAndDescription(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "manifest.json"), `{
		"manifest_version": 3,
		"default_locale": "en",
		"name": "__MSG_extName__",
		"description": "__MSG_extDescription__",
		"version": "1.2.3"
	}`)
	writeTestFile(t, filepath.Join(dir, "_locales", "en", "messages.json"), `{
		"extName": { "message": "Tampermonkey" },
		"extDescription": { "message": "The world's most popular userscript manager" }
	}`)

	info, err := readExtensionManifest(dir)
	if err != nil {
		t.Fatalf("readExtensionManifest returned error: %v", err)
	}
	if info.Name != "Tampermonkey" {
		t.Fatalf("expected localized name, got %q", info.Name)
	}
	if info.Description != "The world's most popular userscript manager" {
		t.Fatalf("expected localized description, got %q", info.Description)
	}
	if info.Version != "1.2.3" {
		t.Fatalf("expected version 1.2.3, got %q", info.Version)
	}
}

func TestReadExtensionManifestFallsBackToActionDefaultTitle(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "manifest.json"), `{
		"manifest_version": 3,
		"name": "__MSG_extName__",
		"description": "__MSG_extDescription__",
		"action": {
			"default_title": "Tampermonkey"
		},
		"version": "5.3.3"
	}`)

	info, err := readExtensionManifest(dir)
	if err != nil {
		t.Fatalf("readExtensionManifest returned error: %v", err)
	}
	if info.Name != "Tampermonkey" {
		t.Fatalf("expected action default title fallback, got %q", info.Name)
	}
	if info.Description != "" {
		t.Fatalf("expected unresolved description placeholder to be hidden, got %q", info.Description)
	}
}

func TestReadExtensionManifestLocalizesActionDefaultTitleFallback(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "manifest.json"), `{
		"manifest_version": 2,
		"default_locale": "en_US",
		"name": "__MSG_missingName__",
		"browser_action": {
			"default_title": "__MSG_actionTitle__"
		},
		"version": "1.0.0"
	}`)
	writeTestFile(t, filepath.Join(dir, "_locales", "en_US", "messages.json"), `{
		"actionTitle": { "message": "Extension Toolbar Name" }
	}`)

	info, err := readExtensionManifest(dir)
	if err != nil {
		t.Fatalf("readExtensionManifest returned error: %v", err)
	}
	if info.Name != "Extension Toolbar Name" {
		t.Fatalf("expected localized browser_action title fallback, got %q", info.Name)
	}
}

func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("MkdirAll(%s) returned error: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("WriteFile(%s) returned error: %v", path, err)
	}
}
