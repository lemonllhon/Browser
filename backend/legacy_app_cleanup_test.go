package backend

import (
	"path/filepath"
	"strings"
	"testing"

	goruntime "runtime"
)

func TestLegacyMacAppSearchDirsIncludeApplications(t *testing.T) {
	dirs := legacyMacAppSearchDirs()
	if len(dirs) == 0 || filepath.Base(filepath.Clean(dirs[0])) != "Applications" {
		t.Fatalf("搜索目录应包含系统 Applications 目录，got=%v", dirs)
	}
}

func TestIsUnderLegacyMacAppSearchDir(t *testing.T) {
	dirs := legacyMacAppSearchDirs()

	insideSystem := filepath.Join(dirs[0], legacyMacAppBundleName)
	if !isUnderLegacyMacAppSearchDir(insideSystem) {
		t.Fatalf("系统 Applications 下的旧版应用应被接受: %s", insideSystem)
	}

	nested := filepath.Join(dirs[0], "Tools", legacyMacAppBundleName)
	if isUnderLegacyMacAppSearchDir(nested) {
		t.Fatalf("子目录下的路径不应被接受: %s", nested)
	}

	if len(dirs) > 1 {
		insideHome := filepath.Join(dirs[1], legacyMacAppBundleName)
		if !isUnderLegacyMacAppSearchDir(insideHome) {
			t.Fatalf("用户 Applications 下的旧版应用应被接受: %s", insideHome)
		}
	}

	if isUnderLegacyMacAppSearchDir(filepath.Clean(dirs[0])) {
		t.Fatal("安装目录本身不应被接受")
	}
}

func TestMacAppBundleRootForExe(t *testing.T) {
	dirs := legacyMacAppSearchDirs()
	bundle, err := filepath.Abs(filepath.Join(dirs[0], "Trace Browser.app"))
	if err != nil {
		t.Fatalf("解析 bundle 路径失败: %v", err)
	}
	exe := filepath.Join(bundle, "Contents", "MacOS", "trace-browser")
	got := macAppBundleRootForExe(exe)
	if !strings.EqualFold(got, bundle) {
		t.Fatalf("macAppBundleRootForExe=%s want=%s", got, bundle)
	}

	plainExe := filepath.Join(dirs[0], "bin", "trace-browser")
	if macAppBundleRootForExe(plainExe) != "" {
		t.Fatal("非 .app 布局不应解析出 bundle 根目录")
	}
}

func TestDetectLegacyAppBundleSkipsUnsupportedPlatform(t *testing.T) {
	if goruntime.GOOS != "darwin" {
		if _, found := DetectLegacyAppBundle(); found {
			t.Fatal("非 darwin 平台不应报告旧版应用")
		}
	}
}
