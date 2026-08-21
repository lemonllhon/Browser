package backend

import (
	"testing"

	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/config"
)

type bookmarkDAOStub struct {
	items []config.BrowserBookmark
}

func (d *bookmarkDAOStub) List() ([]config.BrowserBookmark, error) {
	return append([]config.BrowserBookmark{}, d.items...), nil
}

func (d *bookmarkDAOStub) ReplaceAll(items []config.BrowserBookmark) error {
	d.items = append([]config.BrowserBookmark{}, items...)
	return nil
}

func TestBookmarkListPreservesExplicitlyEmptySQLiteList(t *testing.T) {
	app := NewApp(t.TempDir())
	app.config = config.DefaultConfig()
	app.config.Browser.DefaultBookmarks = append([]config.BrowserBookmark{}, defaultBookmarkList...)
	app.browserMgr = browser.NewManager(app.config, app.appRoot)
	app.browserMgr.BookmarkDAO = &bookmarkDAOStub{}

	items := app.BookmarkList()
	if len(items) != 0 {
		t.Fatalf("explicitly empty SQLite bookmark list should stay empty, got %#v", items)
	}
}

func TestBookmarkSaveEmptyPersistsExplicitEmptyMarker(t *testing.T) {
	root := t.TempDir()
	app := NewApp(root)
	app.config = config.DefaultConfig()
	app.browserMgr = browser.NewManager(app.config, root)
	app.browserMgr.BookmarkDAO = &bookmarkDAOStub{}

	if err := app.BookmarkSave(nil); err != nil {
		t.Fatalf("BookmarkSave returned error: %v", err)
	}
	if !app.config.Browser.DefaultBookmarksSet {
		t.Fatal("expected empty bookmark save to set explicit marker")
	}

	loaded, err := LoadConfig(app.resolveAppPath("config.yaml"))
	if err != nil {
		t.Fatalf("saved config could not be loaded: %v", err)
	}
	if !loaded.Browser.DefaultBookmarksSet {
		t.Fatal("expected explicit empty bookmark marker to persist in config")
	}
}
