package backend

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestWindowsReleasePublishesSuccessfulArchitecturesIndependently(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", ".github", "workflows", "publish-windows.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]struct {
			Needs    any `yaml:"needs"`
			Strategy struct {
				FailFast *bool `yaml:"fail-fast"`
			} `yaml:"strategy"`
			Steps []struct {
				Uses string         `yaml:"uses"`
				Run  string         `yaml:"run"`
				With map[string]any `yaml:"with"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(content, &workflow); err != nil {
		t.Fatal(err)
	}
	build, ok := workflow.Jobs["build"]
	if !ok || build.Strategy.FailFast == nil || *build.Strategy.FailFast {
		t.Fatal("one failed architecture must not cancel successful Windows builds")
	}
	publications := 0
	checksumStep := false
	for _, step := range build.Steps {
		if strings.Contains(step.Run, "write-windows-update-checksums.ps1") {
			checksumStep = true
		}
		if !strings.HasPrefix(step.Uses, "softprops/action-gh-release@") {
			continue
		}
		publications++
		if !checksumStep {
			t.Fatal("release upload precedes this architecture's checksums")
		}
		files, _ := step.With["files"].(string)
		if !strings.Contains(files, "-windows-${{ matrix.arch }}.sha256.txt") || strings.Contains(files, "publish/output/SHA256SUMS") {
			t.Fatalf("parallel architectures must publish distinct checksum files: %s", files)
		}
	}
	if publications != 2 {
		t.Fatal("successful architecture must publish directly to either configured release repository, without waiting for the matrix")
	}
	if _, exists := workflow.Jobs["publish"]; exists {
		t.Fatal("Windows release upload still depends on a separate all-builds publish job")
	}
}

func TestWindowsUpdateChecksumsRequireOnlyTheirOwnArchitecture(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows packaging script")
	}
	shell, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skip("PowerShell 7 is unavailable")
	}
	script, err := filepath.Abs(filepath.Join("..", "scripts", "write-windows-update-checksums.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, arch := range []string{"amd64", "arm64"} {
		t.Run(arch, func(t *testing.T) {
			root := t.TempDir()
			suffix := "win-x64"
			if arch == "arm64" {
				suffix = "win-arm64"
			}
			names := []string{
				"TraceBrowser-Setup-2.1.60-" + suffix + ".exe",
				"TraceBrowser-Portable-2.1.60-" + suffix + ".zip",
				"TraceBrowser-SelfUpdate-2.1.60-windows-" + arch + ".zip",
			}
			for _, name := range names {
				if err := os.WriteFile(filepath.Join(root, name), []byte("package:"+name), 0600); err != nil {
					t.Fatal(err)
				}
			}
			command := exec.Command(shell, "-NoProfile", "-File", script, "-OutputDirectory", root, "-Version", "2.1.60", "-Architecture", arch)
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("checksum generation required the other architecture: %v\n%s", err, output)
			}
			checksumFile := filepath.Join(root, "TraceBrowser-2.1.60-windows-"+arch+".sha256.txt")
			data, err := os.ReadFile(checksumFile)
			if err != nil {
				t.Fatal(err)
			}
			if len(strings.Split(strings.TrimSpace(string(data)), "\n")) != 3 {
				t.Fatalf("unexpected checksum manifest: %s", data)
			}
			for _, name := range names {
				got, err := parseOfficialSHA256Checksum(string(data), name)
				expected := sha256.Sum256([]byte("package:" + name))
				if err != nil || hex.EncodeToString(got) != hex.EncodeToString(expected[:]) {
					t.Fatalf("incorrect checksum for %s: %x, %v", name, got, err)
				}
			}
		})
	}
	t.Run("own-package-missing", func(t *testing.T) {
		root := t.TempDir()
		output, err := exec.Command(shell, "-NoProfile", "-File", script, "-OutputDirectory", root, "-Version", "2.1.60", "-Architecture", "amd64").CombinedOutput()
		if err == nil {
			t.Fatalf("missing own architecture packages unexpectedly succeeded: %s", output)
		}
		if _, err := os.Stat(filepath.Join(root, "TraceBrowser-2.1.60-windows-amd64.sha256.txt")); !os.IsNotExist(err) {
			t.Fatal("checksum manifest was published without its packages")
		}
	})
}
