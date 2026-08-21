package backend

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"trace-browser/backend/internal/downloader"
	"trace-browser/backend/internal/logger"
)

const maxPortableUpdateExecutableSize uint64 = 512 << 20

type portableUpdatePlan struct {
	PayloadDir string `json:"payloadDir"`
	TargetRoot string `json:"targetRoot"`
	ParentPID  int    `json:"parentPid"`
}

// downloadWindowsPortableUpdate downloads either the dedicated self-update
// ZIP or the full portable ZIP, verifies the archive, and stages only the
// executable. User config, data, browser kernels, and proxy runtimes remain
// untouched.
func (a *App) downloadWindowsPortableUpdate(info AppUpdateInfo) (*AppUpdateDownloadResult, error) {
	asset := info.PortableAsset
	if asset == nil {
		asset = info.Asset
	}
	targetURL := updateAssetDownloadURL(asset)
	if targetURL == "" {
		return nil, fmt.Errorf("未找到便携版自动更新包")
	}

	workDir := a.appUpdateWorkDir()
	if err := os.MkdirAll(workDir, 0700); err != nil {
		return nil, fmt.Errorf("创建便携版更新目录失败: %w", err)
	}
	sessionDir, err := os.MkdirTemp(workDir, "portable-update-")
	if err != nil {
		return nil, fmt.Errorf("创建便携版更新临时目录失败: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(sessionDir)
		}
	}()

	packagePath := filepath.Join(sessionDir, "package.zip")
	file, err := os.OpenFile(packagePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return nil, fmt.Errorf("创建便携版更新包失败: %w", err)
	}
	headers := http.Header{}
	headers.Set("Accept", "application/octet-stream")
	headers.Set("X-GitHub-Api-Version", "2022-11-28")
	if token := strings.TrimSpace(os.Getenv("TRACE_BROWSER_UPDATE_TOKEN")); token != "" {
		headers.Set("Authorization", "Bearer "+token)
	}
	a.emitAppUpdateDownloadProgress("starting", 0, "准备下载便携版更新包...")
	_, downloadErr := downloader.DownloadToFile(context.Background(), officialUpdateHTTPClient(), targetURL, file, downloader.Options{
		MaxWorkers: 16,
		Headers:    headers,
		Progress: func(progress downloader.Progress) {
			percent := 0
			if progress.Total > 0 {
				percent = int(float64(progress.Written) * 100 / float64(progress.Total))
			}
			message := fmt.Sprintf("正在下载便携版更新包 %.1f MB", float64(progress.Written)/1024/1024)
			if progress.Total > 0 {
				message = fmt.Sprintf("正在下载便携版更新包 %.1f/%.1f MB", float64(progress.Written)/1024/1024, float64(progress.Total)/1024/1024)
			}
			a.emitAppUpdateDownloadProgress("downloading", percent, message)
		},
	})
	closeErr := file.Close()
	if downloadErr != nil {
		a.emitAppUpdateDownloadProgress("error", 0, downloadErr.Error())
		return nil, fmt.Errorf("便携版更新包下载失败: %w", downloadErr)
	}
	if closeErr != nil {
		a.emitAppUpdateDownloadProgress("error", 0, closeErr.Error())
		return nil, fmt.Errorf("便携版更新包写入失败: %w", closeErr)
	}

	if err := verifyPortableUpdateChecksum(packagePath, asset.Checksum); err != nil {
		a.emitAppUpdateDownloadProgress("error", 0, err.Error())
		return nil, err
	}

	payloadDir := filepath.Join(sessionDir, "payload")
	if err := extractPortableUpdateExecutable(packagePath, payloadDir); err != nil {
		a.emitAppUpdateDownloadProgress("error", 0, err.Error())
		return nil, err
	}
	a.portableUpdateMu.Lock()
	a.portableUpdatePayload = payloadDir
	a.portableUpdateMu.Unlock()
	cleanup = false
	a.emitAppUpdateDownloadProgress("done", 100, "便携版更新包已下载并校验，准备自动替换")
	return &AppUpdateDownloadResult{
		Message:       "便携版更新包已下载，应用将自动替换并重启",
		Version:       resolveUpdateVersion(info),
		InstallerPath: payloadDir,
		PackagePath:   packagePath,
		ExtractedPath: payloadDir,
		PackageKind:   appUpdatePackageSelfUpdate,
	}, nil
}

func verifyPortableUpdateChecksum(path string, expected string) error {
	expected = strings.TrimSpace(strings.ToLower(expected))
	if expected == "" {
		return nil
	}
	if _, err := hex.DecodeString(expected); err != nil || len(expected) != sha256.Size*2 {
		return fmt.Errorf("便携版更新包校验值格式无效")
	}
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("打开便携版更新包校验失败: %w", err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return fmt.Errorf("计算便携版更新包校验值失败: %w", err)
	}
	actual := hex.EncodeToString(hash.Sum(nil))
	if !strings.EqualFold(actual, expected) {
		return fmt.Errorf("便携版更新包校验失败")
	}
	return nil
}

func extractPortableUpdateExecutable(packagePath, payloadDir string) error {
	archive, err := zip.OpenReader(packagePath)
	if err != nil {
		return fmt.Errorf("打开便携版更新 ZIP 失败: %w", err)
	}
	defer archive.Close()

	var executable *zip.File
	for _, entry := range archive.File {
		name := strings.ReplaceAll(entry.Name, "\\", "/")
		clean := pathpkg.Clean(name)
		if clean == "." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
			return fmt.Errorf("便携版更新 ZIP 包含非法路径")
		}
		if entry.FileInfo().IsDir() || entry.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if strings.EqualFold(pathpkg.Base(clean), "trace-browser.exe") {
			if executable != nil {
				return fmt.Errorf("便携版更新 ZIP 包含多个主程序")
			}
			executable = entry
		}
	}
	if executable == nil {
		return fmt.Errorf("便携版更新 ZIP 中未找到 trace-browser.exe")
	}
	if executable.UncompressedSize64 == 0 || executable.UncompressedSize64 > maxPortableUpdateExecutableSize {
		return fmt.Errorf("便携版更新主程序大小无效")
	}
	if err := os.MkdirAll(payloadDir, 0700); err != nil {
		return fmt.Errorf("创建便携版更新载荷目录失败: %w", err)
	}
	target := filepath.Join(payloadDir, "trace-browser.exe")
	source, err := executable.Open()
	if err != nil {
		return fmt.Errorf("读取便携版更新主程序失败: %w", err)
	}
	destination, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0700)
	if err != nil {
		source.Close()
		return fmt.Errorf("创建便携版更新主程序失败: %w", err)
	}
	_, copyErr := io.Copy(destination, io.LimitReader(source, int64(maxPortableUpdateExecutableSize)+1))
	closeDestinationErr := destination.Close()
	closeSourceErr := source.Close()
	if copyErr != nil {
		return fmt.Errorf("写入便携版更新主程序失败: %w", copyErr)
	}
	if closeDestinationErr != nil {
		return fmt.Errorf("关闭便携版更新主程序失败: %w", closeDestinationErr)
	}
	if closeSourceErr != nil {
		return fmt.Errorf("关闭便携版更新 ZIP 失败: %w", closeSourceErr)
	}
	if info, err := os.Stat(target); err != nil || info.Size() == 0 || uint64(info.Size()) > maxPortableUpdateExecutableSize {
		return fmt.Errorf("便携版更新主程序写入结果无效")
	}
	return nil
}

func (a *App) restartIntoWindowsPortableUpdate(payloadPath string) error {
	payloadDir, err := a.resolvePortableUpdatePayloadPath(payloadPath)
	if err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("定位当前应用失败: %w", err)
	}
	plan := portableUpdatePlan{
		PayloadDir: payloadDir,
		TargetRoot: a.appRootAbs(),
		ParentPID:  os.Getpid(),
	}
	planPath := filepath.Join(filepath.Dir(payloadDir), "update-plan.json")
	planData, err := json.Marshal(plan)
	if err != nil {
		return fmt.Errorf("生成便携版更新计划失败: %w", err)
	}
	if err := os.WriteFile(planPath, planData, 0600); err != nil {
		return fmt.Errorf("保存便携版更新计划失败: %w", err)
	}
	if err := startPortableUpdateHelper(executable, planPath, plan.TargetRoot); err != nil {
		_ = os.Remove(planPath)
		return err
	}
	a.emitAppUpdateDownloadProgress("done", 100, "便携版更新助手已启动，应用即将退出并自动重启")
	if a.ctx != nil {
		if err := a.saveCurrentWindowState(a.ctx); err != nil {
			logger.New("App").Warn("保存窗口状态失败，继续执行便携版更新", logger.F("error", err.Error()))
		}
	}
	a.setQuitMode(quitModeFull)
	go func(ctx context.Context) {
		time.Sleep(500 * time.Millisecond)
		if ctx != nil {
			a.appRuntime().CloseWindowAndWait(ctx)
			a.appRuntime().Quit(ctx)
		}
	}(a.ctx)
	return nil
}

func (a *App) resolvePortableUpdatePayloadPath(payloadPath string) (string, error) {
	if strings.TrimSpace(payloadPath) == "" {
		a.portableUpdateMu.Lock()
		payloadPath = a.portableUpdatePayload
		a.portableUpdateMu.Unlock()
	}
	if strings.TrimSpace(payloadPath) == "" {
		return "", fmt.Errorf("便携版更新包尚未下载")
	}
	payloadPath, err := filepath.Abs(payloadPath)
	if err != nil {
		return "", err
	}
	workDir, err := filepath.Abs(a.appUpdateWorkDir())
	if err != nil {
		return "", err
	}
	if !pathIsWithin(workDir, payloadPath) {
		return "", fmt.Errorf("便携版更新载荷路径无效")
	}
	info, err := os.Stat(filepath.Join(payloadPath, "trace-browser.exe"))
	if err != nil || info.IsDir() || !looksLikeOfficialSelfUpdatePath(filepath.Join(payloadPath, "trace-browser.exe")) {
		return "", fmt.Errorf("便携版更新主程序尚未准备好")
	}
	return payloadPath, nil
}

func pathIsWithin(root, target string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(target))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && rel != "."
}

func portableUpdateDirectoryWritable(dir string) bool {
	test, err := os.CreateTemp(dir, ".trace-browser-update-write-test-")
	if err != nil {
		return false
	}
	name := test.Name()
	_ = test.Close()
	_ = os.Remove(name)
	return true
}

func startPortableUpdateHelper(executable, planPath, targetRoot string) error {
	helperPath, err := preparePortableUpdateHelper(executable, planPath)
	if err != nil {
		return err
	}
	if portableUpdateDirectoryWritable(targetRoot) {
		cmd := exec.Command(helperPath, "--trace-browser-portable-update-helper", planPath)
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
		if err := cmd.Start(); err != nil {
			_ = os.Remove(helperPath)
			return fmt.Errorf("启动便携版更新助手失败: %w", err)
		}
		return nil
	}
	if runtime.GOOS != "windows" {
		_ = os.Remove(helperPath)
		return fmt.Errorf("便携版安装目录不可写，请将应用移动到可写目录")
	}
	if err := startElevatedPortableUpdateHelper(helperPath, planPath); err != nil {
		_ = os.Remove(helperPath)
		return err
	}
	return nil
}

// preparePortableUpdateHelper copies the running executable before starting
// the updater. On Windows, a process cannot rename or replace its own image.
func preparePortableUpdateHelper(executable, planPath string) (string, error) {
	executable, err := filepath.Abs(executable)
	if err != nil {
		return "", fmt.Errorf("定位便携版更新助手源程序失败: %w", err)
	}
	planPath, err = filepath.Abs(planPath)
	if err != nil {
		return "", fmt.Errorf("定位便携版更新计划失败: %w", err)
	}
	helperPath := filepath.Join(filepath.Dir(planPath), fmt.Sprintf("trace-browser-update-helper-%d.exe", os.Getpid()))
	if sameUpdatePath(executable, helperPath) {
		return "", fmt.Errorf("便携版更新助手路径无效")
	}
	if err := copyPortableUpdateFile(executable, helperPath); err != nil {
		_ = os.Remove(helperPath)
		return "", fmt.Errorf("准备便携版更新助手失败: %w", err)
	}
	return helperPath, nil
}

func startElevatedPortableUpdateHelper(executable, planPath string) error {
	scriptFile, err := os.CreateTemp("", "trace-browser-update-elevate-*.ps1")
	if err != nil {
		return fmt.Errorf("创建便携版提权脚本失败: %w", err)
	}
	scriptPath := scriptFile.Name()
	defer os.Remove(scriptPath)
	const script = `param([string]$Executable, [string]$Manifest)
$quotedManifest = '"' + $Manifest.Replace('"', '\\"') + '"'
Start-Process -FilePath $Executable -ArgumentList @('--trace-browser-portable-update-helper', $quotedManifest) -Verb RunAs | Out-Null
`
	if _, err := scriptFile.WriteString(script); err != nil {
		scriptFile.Close()
		return fmt.Errorf("写入便携版提权脚本失败: %w", err)
	}
	if err := scriptFile.Close(); err != nil {
		return fmt.Errorf("关闭便携版提权脚本失败: %w", err)
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", scriptPath, "-Executable", executable, "-Manifest", planPath)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("请求管理员权限启动便携版更新助手失败: %w", err)
	}
	return nil
}

// HandlePortableUpdateHelper must be called before Wails starts. It lets the
// same executable act as a tiny detached updater without shipping another
// helper binary.
func HandlePortableUpdateHelper(args []string) (bool, error) {
	if runtime.GOOS != "windows" || len(args) < 2 || args[1] != "--trace-browser-portable-update-helper" {
		return false, nil
	}
	if len(args) < 3 {
		return true, fmt.Errorf("便携版更新助手缺少更新计划")
	}
	planData, err := os.ReadFile(args[2])
	if err != nil {
		return true, fmt.Errorf("读取便携版更新计划失败: %w", err)
	}
	var plan portableUpdatePlan
	if err := json.Unmarshal(planData, &plan); err != nil {
		return true, fmt.Errorf("解析便携版更新计划失败: %w", err)
	}
	return true, runPortableUpdateHelper(plan, args[2])
}

func runPortableUpdateHelper(plan portableUpdatePlan, planPath string) error {
	payloadExe := filepath.Join(plan.PayloadDir, "trace-browser.exe")
	targetExe := filepath.Join(plan.TargetRoot, "trace-browser.exe")
	if !pathIsWithin(plan.TargetRoot, targetExe) || !looksLikeOfficialSelfUpdatePath(payloadExe) {
		return fmt.Errorf("便携版更新目标无效")
	}
	if _, err := os.Stat(payloadExe); err != nil {
		return fmt.Errorf("便携版更新主程序不存在: %w", err)
	}
	deadline := time.Now().Add(45 * time.Second)
	var lastErr error
	backupPath := ""
	for time.Now().Before(deadline) {
		if backupPath, lastErr = applyPortableUpdateExecutable(targetExe, payloadExe); lastErr == nil {
			lastErr = nil
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if lastErr != nil {
		return fmt.Errorf("替换便携版主程序失败: %w", lastErr)
	}
	if err := launchPortableUpdatedApp(targetExe); err != nil {
		if backupPath != "" {
			_ = os.Remove(targetExe)
			_ = os.Rename(backupPath, targetExe)
		}
		return fmt.Errorf("重启便携版应用失败: %w", err)
	}
	if backupPath != "" {
		_ = os.Remove(backupPath)
	}
	_ = os.Remove(planPath)
	_ = os.RemoveAll(filepath.Dir(planPath))
	return nil
}

func applyPortableUpdateExecutable(target, source string) (string, error) {
	if !portableUpdateDirectoryWritable(filepath.Dir(target)) {
		return "", fmt.Errorf("目标目录不可写")
	}
	staged := fmt.Sprintf("%s.update.%d", target, time.Now().UnixNano())
	if err := copyPortableUpdateFile(source, staged); err != nil {
		return "", err
	}
	backup := fmt.Sprintf("%s.old.%d", target, time.Now().UnixNano())
	if err := os.Rename(target, backup); err != nil {
		_ = os.Remove(staged)
		return "", err
	}
	if err := os.Rename(staged, target); err != nil {
		_ = os.Rename(backup, target)
		_ = os.Remove(staged)
		return "", err
	}
	return backup, nil
}

func copyPortableUpdateFile(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("打开便携版更新主程序失败: %w", err)
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0700)
	if err != nil {
		return fmt.Errorf("创建便携版更新临时文件失败: %w", err)
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(target)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(target)
		return closeErr
	}
	return nil
}

func launchPortableUpdatedApp(target string) error {
	if runtime.GOOS == "windows" {
		return exec.Command("explorer.exe", target).Start()
	}
	return exec.Command(target).Start()
}
