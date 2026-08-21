package backend

import (
	"trace-browser/backend/internal/browser"
	"trace-browser/backend/internal/config"
	"trace-browser/backend/internal/database"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReserveAvailablePortHoldsBackendPortUntilClosed(t *testing.T) {
	reservation, err := reserveAvailablePort()
	if err != nil {
		t.Fatalf("reserveAvailablePort returned error: %v", err)
	}

	addr := fmt.Sprintf("127.0.0.1:%d", reservation.Port)
	listener, err := net.Listen("tcp", addr)
	if err == nil {
		listener.Close()
		reservation.Close()
		t.Fatalf("expected %s to remain reserved before Close", addr)
	}

	if err := reservation.Close(); err != nil {
		t.Fatalf("Close returned error: %v", err)
	}

	listener, err = net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("expected %s to be available after Close: %v", addr, err)
	}
	listener.Close()
}

func TestShortKeyPrefix(t *testing.T) {
	if got := shortKeyPrefix("abcdef123456"); got != "abcdef12" {
		t.Fatalf("shortKeyPrefix returned %q", got)
	}
	if got := shortKeyPrefix("tiny"); got != "tiny" {
		t.Fatalf("shortKeyPrefix changed short key to %q", got)
	}
}

func TestBrowserCoreScanRegistersChromeSubdirectories(t *testing.T) {
	root := t.TempDir()
	coreDir := filepath.Join(root, "chrome", "chromium-149")
	if err := os.MkdirAll(coreDir, 0o755); err != nil {
		t.Fatalf("创建内核目录失败: %v", err)
	}
	if err := os.WriteFile(filepath.Join(coreDir, "chrome.exe"), []byte("stub"), 0o755); err != nil {
		t.Fatalf("创建 chrome.exe 失败: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "chrome", "not-a-core"), 0o755); err != nil {
		t.Fatalf("创建非内核目录失败: %v", err)
	}

	app := NewApp(root)
	app.config = config.DefaultConfig()
	app.browserMgr = browser.NewManager(app.config, root)
	db, err := database.NewDB(filepath.Join(root, "data.db"))
	if err != nil {
		t.Fatalf("创建测试数据库失败: %v", err)
	}
	if err := db.Migrate(); err != nil {
		_ = db.Close()
		t.Fatalf("迁移测试数据库失败: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	app.browserMgr.CoreDAO = browser.NewCachedCoreDAO(browser.NewSQLiteCoreDAO(db.GetConn()))

	cores := app.BrowserCoreScan()
	if len(cores) != 1 {
		t.Fatalf("扫描结果数量错误: got=%d want=1, cores=%#v", len(cores), cores)
	}
	if got := strings.ReplaceAll(cores[0].CorePath, "\\", "/"); got != "chrome/chromium-149" {
		t.Fatalf("扫描到的内核路径错误: got=%q", got)
	}
	if !cores[0].IsDefault {
		t.Fatalf("首个扫描到的内核应设为默认内核: %#v", cores[0])
	}

	cores = app.BrowserCoreScan()
	if len(cores) != 1 {
		t.Fatalf("重复扫描不应重复注册内核: got=%d, cores=%#v", len(cores), cores)
	}
}
