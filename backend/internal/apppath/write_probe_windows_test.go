package apppath

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsWriteProbeRunsWithAnImpersonationToken(t *testing.T) {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY, &token); err != nil {
		t.Fatal(err)
	}
	defer token.Close()
	dir := t.TempDir()
	if !directoryWritableWithWindowsToken(dir, token) {
		t.Fatal("the directory should be writable under this token")
	}
	if directoryWritableWithWindowsToken(filepath.Join(dir, "missing"), token) {
		t.Fatal("a missing directory should be inaccessible")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("write probe left files: %v, %v", entries, err)
	}
}

func TestWindowsWritableInstallPreservesExistingStateRoot(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", t.TempDir())
	if got := StateRoot(dir); got != dir {
		t.Fatalf("a writable install should retain its state directory: got %s, want %s", got, dir)
	}
}

func TestWindowsWriteProbeRespectsTheImpersonatedAccessControl(t *testing.T) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("requires an administrative token to set a synthetic administrator-only ACL")
	}
	dir := t.TempDir()
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
	if !dirWritable(dir) {
		t.Fatal("the current administrative token cannot write to the synthetic directory")
	}

	var processToken windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY, &processToken); err != nil {
		t.Fatal(err)
	}
	defer processToken.Close()
	restricted := restrictedWindowsTestToken(t, processToken)
	defer restricted.Close()
	if directoryWritableWithWindowsToken(dir, restricted) {
		t.Fatal("the impersonating thread probed with administrator rights")
	}
	if elevation, err := windowsTokenElevationType(processToken); err != nil {
		t.Fatal(err)
	} else if elevation == tokenElevationFull && windowsStandardDirWritable(dir) {
		t.Fatal("the elevated process should resolve the directory using its linked standard token")
	}
	if !dirWritable(dir) {
		t.Fatal("the impersonated probe changed the calling thread's rights")
	}
}

func restrictedWindowsTestToken(t *testing.T, token windows.Token) windows.Token {
	t.Helper()
	adminSID, err := windows.CreateWellKnownSid(windows.WinBuiltinAdministratorsSid)
	if err != nil {
		t.Fatal(err)
	}
	disableGroup := windows.SIDAndAttributes{Sid: adminSID}
	var restricted windows.Token
	const disableMaxPrivilege = 1
	createRestrictedToken := windows.NewLazySystemDLL("advapi32.dll").NewProc("CreateRestrictedToken")
	success, _, callErr := createRestrictedToken.Call(uintptr(token), disableMaxPrivilege, 1, uintptr(unsafe.Pointer(&disableGroup)), 0, 0, 0, 0, uintptr(unsafe.Pointer(&restricted)))
	runtime.KeepAlive(adminSID)
	if success == 0 {
		t.Fatalf("CreateRestrictedToken failed: %v", callErr)
	}
	return restricted
}

func TestUseLegacyWindowsInstallDataUsesTheExistingConfiguredDatabase(t *testing.T) {
	root, shared := t.TempDir(), t.TempDir()
	writeLegacyInstallFixture(t, root, "Uninstall.exe", "stub")
	writeLegacyInstallFixture(t, root, "config.yaml", "database:\n  sqlite:\n    path: db/historical.sqlite\n")
	writeLegacyInstallFixture(t, root, "db/historical.sqlite", "SQLite format 3\x00")
	rootsCache.Store(buildCacheKey("windows", root), roots{installRoot: root, stateRoot: shared, detached: true})
	if err := UseLegacyWindowsInstallData(root); err != nil {
		t.Fatal(err)
	}
	if got := StateRoot(root); got != root || IsDetached(root) || IsPortable(root) {
		t.Fatalf("legacy recovery selected the wrong layout: %+v", detect(root))
	}
	if _, err := os.Stat(filepath.Join(root, "data", "app.db")); !os.IsNotExist(err) {
		t.Fatalf("legacy recovery created a new database: %v", err)
	}
	if entries, err := os.ReadDir(shared); err != nil || len(entries) != 0 {
		t.Fatalf("legacy recovery affected the user state directory: %v, %v", entries, err)
	}
}

func TestUseLegacyWindowsInstallDataRequiresAUsableNonPortableInstall(t *testing.T) {
	for _, test := range []struct {
		name  string
		files map[string]string
	}{
		{name: "fresh installation", files: map[string]string{"Uninstall.exe": "stub", "config.yaml": "{}"}},
		{name: "no uninstaller", files: map[string]string{"data/app.db": "SQLite format 3\x00"}},
		{name: "portable", files: map[string]string{"Uninstall.exe": "stub", "data/app.db": "SQLite format 3\x00", "portable.flag": ""}},
		{name: "damaged database", files: map[string]string{"Uninstall.exe": "stub", "data/app.db": "invalid header"}},
		{name: "database outside install", files: map[string]string{"Uninstall.exe": "stub", "config.yaml": "database:\n  sqlite:\n    path: ../external.sqlite\n"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, shared := t.TempDir(), t.TempDir()
			for relative, contents := range test.files {
				writeLegacyInstallFixture(t, root, relative, contents)
			}
			rootsCache.Store(buildCacheKey("windows", root), roots{installRoot: root, stateRoot: shared, detached: true})
			if err := UseLegacyWindowsInstallData(root); err == nil {
				t.Fatal("accepted an unavailable history database")
			}
			if got := StateRoot(root); got != shared {
				t.Fatalf("failed legacy recovery altered the current root: %s", got)
			}
		})
	}
}

func writeLegacyInstallFixture(t *testing.T, root, relative, contents string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}
