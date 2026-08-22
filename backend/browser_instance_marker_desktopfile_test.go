package backend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	goruntime "runtime"
)

func TestLinuxInstanceWindowClass(t *testing.T) {
	if got := linuxInstanceWindowClass(3); got != "trace-browser-instance-03" {
		t.Fatalf("linuxInstanceWindowClass(3)=%q", got)
	}
	if got := linuxInstanceWindowClass(0); got != "trace-browser-instance-01" {
		t.Fatalf("linuxInstanceWindowClass(0)=%q", got)
	}
}

func TestRenderLinuxInstanceDesktopFile(t *testing.T) {
	content := string(renderLinuxInstanceDesktopFile(
		"trace-browser-instance-02",
		"Trace Browser 02",
		"/opt/trace browser/chrome",
		"/data/icons/trace-instance-02.png",
	))
	for _, want := range []string{
		"[Desktop Entry]",
		`Exec="/opt/trace browser/chrome" %U`,
		"Icon=/data/icons/trace-instance-02.png",
		"StartupWMClass=trace-browser-instance-02",
		"NoDisplay=true",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("desktop 文件缺少 %q\ngot:\n%s", want, content)
		}
	}
}

func TestEnsureLinuxInstanceDesktopFile(t *testing.T) {
	xdgDataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", xdgDataHome)

	app := NewApp(t.TempDir())
	identity := browserInstanceIdentity{ProfileId: "p-1234", Index: 5}
	chromeBinary := filepath.Join(app.appRoot, "chrome")

	if err := app.ensureLinuxInstanceDesktopFile(identity, chromeBinary); err != nil {
		t.Fatalf("ensureLinuxInstanceDesktopFile 返回错误: %v", err)
	}

	class := linuxInstanceWindowClass(5)
	desktopPath := filepath.Join(xdgDataHome, "applications", class+".desktop")
	data, err := os.ReadFile(desktopPath)
	if err != nil {
		t.Fatalf("desktop 文件未创建: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "StartupWMClass="+class) {
		t.Fatalf("desktop 文件 StartupWMClass 不正确:\n%s", content)
	}
	if !strings.Contains(content, `Exec="`+linuxDesktopValue(chromeBinary)+`" %U`) {
		t.Fatalf("desktop 文件 Exec 不正确:\n%s", content)
	}

	iconLine := ""
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "Icon=") {
			iconLine = strings.TrimPrefix(line, "Icon=")
		}
	}
	if iconLine == "" {
		t.Fatalf("desktop 文件缺少 Icon 行:\n%s", content)
	}
	wantExt := "ico"
	if goruntime.GOOS == "linux" || goruntime.GOOS == "darwin" {
		wantExt = "png"
	}
	if ext := strings.TrimPrefix(filepath.Ext(iconLine), "."); ext != wantExt {
		t.Fatalf("Icon 扩展名=%q want=%q（%s）", ext, wantExt, goruntime.GOOS)
	}
	iconData, err := os.ReadFile(iconLine)
	if err != nil {
		t.Fatalf("Icon 指向的文件不存在 %s: %v", iconLine, err)
	}
	if len(iconData) < 8 {
		t.Fatalf("Icon 文件过短: %s", iconLine)
	}
	if wantExt == "png" && string(iconData[1:4]) != "PNG" {
		t.Fatalf("Icon 不是有效 PNG: %s", iconLine)
	}

	before, _ := os.Stat(desktopPath)
	if err := app.ensureLinuxInstanceDesktopFile(identity, chromeBinary); err != nil {
		t.Fatalf("重复写入返回错误: %v", err)
	}
	after, _ := os.Stat(desktopPath)
	if before.ModTime() != after.ModTime() {
		t.Fatal("内容未变化时不应重写 desktop 文件")
	}
}
