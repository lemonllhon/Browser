package backend

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"trace-browser/backend/internal/browser"
)

type ExtensionGroupState struct {
	GroupID      string              `json:"groupId"`
	ExtensionIDs []string            `json:"extensionIds"`
	Heads        map[string]string   `json:"heads"`
	Conflicts    map[string][]string `json:"conflicts"`
}

type ExtensionSnapshot struct {
	ID          string `json:"id"`
	GroupID     string `json:"groupId"`
	ExtensionID string `json:"extensionId"`
	ChromeID    string `json:"chromeId"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	ProfileID   string `json:"profileId"`
	ProfileName string `json:"profileName"`
	ClosedAt    string `json:"closedAt"`
	ParentID    string `json:"parentId"`
	Digest      string `json:"digest"`
	CodeDigest  string `json:"codeDigest"`
	HasData     bool   `json:"hasData"`
	Enabled     bool   `json:"enabled"`
}

type ExtensionProfileOrigin struct {
	CodeDigest string            `json:"codeDigest"`
	GroupID    string            `json:"groupId"`
	SnapshotID string            `json:"snapshotId"`
	ChromeID   string            `json:"chromeId"`
	Digest     string            `json:"digest"`
	Publish    bool              `json:"publish"`
	History    map[string]string `json:"history"`
}

type ExtensionSession struct {
	ID        string                            `json:"id"`
	GroupID   string                            `json:"groupId"`
	StartedAt string                            `json:"startedAt"`
	StoppedAt string                            `json:"stoppedAt"`
	PID       int                               `json:"pid"`
	Published bool                              `json:"published"`
	Origins   map[string]ExtensionProfileOrigin `json:"origins"`
}

type ExtensionProfileState struct {
	RetiredChromeIDs map[string]bool                   `json:"retiredChromeIds,omitempty"`
	GroupID          string                            `json:"groupId"`
	AppliedGroupID   string                            `json:"appliedGroupId"`
	GroupRevision    int64                             `json:"groupRevision"`
	Pending          bool                              `json:"pending"`
	PlanID           string                            `json:"planId"`
	Status           string                            `json:"status"`
	Error            string                            `json:"error"`
	Origins          map[string]ExtensionProfileOrigin `json:"origins"`
	Session          *ExtensionSession                 `json:"session,omitempty"`
	LastStartAt      string                            `json:"lastStartAt"`
	LastStopAt       string                            `json:"lastStopAt"`
	JournalID        string                            `json:"journalId"`
}

type ExtensionPlanItem struct {
	DecisionConfirmed   bool   `json:"decisionConfirmed,omitempty"`
	DataOnly            bool   `json:"dataOnly"`
	CurrentGroupName    string `json:"currentGroupName"`
	ExtensionID         string `json:"extensionId"`
	Name                string `json:"name"`
	Version             string `json:"version"`
	ChromeID            string `json:"chromeId"`
	SnapshotID          string `json:"snapshotId"`
	SourceProfileID     string `json:"sourceProfileId"`
	SourceProfileName   string `json:"sourceProfileName"`
	ClosedAt            string `json:"closedAt"`
	Status              string `json:"status"`
	CurrentGroupID      string `json:"currentGroupId"`
	RestoreSnapshotID   string `json:"restoreSnapshotId"`
	Decision            string `json:"decision"`
	HasData             bool   `json:"hasData"`
	SourceConflict      bool   `json:"sourceConflict"`
	ExistingExtensionID string `json:"existingExtensionId"`
	BeforeSnapshotID    string `json:"beforeSnapshotId"`
	BeforeCodeDir       string `json:"beforeCodeDir"`
}

type ExtensionInitPlan struct {
	GroupName     string              `json:"groupName"`
	ProfileName   string              `json:"profileName"`
	Frozen        bool                `json:"frozen"`
	ID            string              `json:"id"`
	GroupID       string              `json:"groupId"`
	ProfileID     string              `json:"profileId"`
	GroupRevision int64               `json:"groupRevision"`
	CreatedAt     string              `json:"createdAt"`
	Items         []ExtensionPlanItem `json:"items"`
	Status        string              `json:"status"`
}

func (a *App) extensionLifecycleStore() (browser.ExtensionLifecycleStore, error) {
	var db *sql.DB
	if a.browserMgr != nil && a.browserMgr.ExtensionDAO != nil {
		if provider, ok := a.browserMgr.ExtensionDAO.(interface{ ExtensionLifecycleDB() *sql.DB }); ok {
			db = provider.ExtensionLifecycleDB()
		}
	}
	if db == nil {
		return browser.ExtensionLifecycleStore{}, fmt.Errorf("插件数据服务未初始化")
	}
	s := browser.ExtensionLifecycleStore{DB: db}
	return s, s.EnsureSchema()
}

func readExtensionRecord[T any](a *App, kind, id string) (T, int64, error) {
	var value T
	s, err := a.extensionLifecycleStore()
	if err != nil {
		return value, 0, err
	}
	data, rev, err := s.Read(kind, id)
	if err == nil && len(data) > 0 {
		err = json.Unmarshal(data, &value)
	}
	return value, rev, err
}

func updateExtensionRecord[T any](a *App, kind, id string, change func(*T) error) error {
	s, err := a.extensionLifecycleStore()
	if err != nil {
		return err
	}
	for attempt := 0; attempt < 20; attempt++ {
		value, rev, err := readExtensionRecord[T](a, kind, id)
		if err != nil {
			return err
		}
		if err := change(&value); err != nil {
			return err
		}
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		ok, err := s.CompareAndSwap(kind, id, rev, data)
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
	}
	return fmt.Errorf("插件配置被其他窗口更新，请重试")
}

func putExtensionRecord(a *App, kind, id string, value any) error {
	s, err := a.extensionLifecycleStore()
	if err != nil {
		return err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return s.WriteNew(kind, id, data)
}

func extensionNow() string             { return time.Now().UTC().Format(time.RFC3339Nano) }
func extensionHash(data []byte) string { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }
func (a *App) extensionSnapshotDir(id string) (string, error) {
	if id == "" || filepath.Base(id) != id || strings.ContainsAny(id, `/\\:`) || id == "." || id == ".." {
		return "", fmt.Errorf("插件数据版本 ID 无效")
	}
	return a.resolveAppPath(filepath.Join("data", "extensions", "snapshots", id)), nil
}

func (a *App) lockExtensionProfile(profile *browser.Profile) (func(), error) {
	root := a.resolveAppPath(filepath.Join("data", "extensions", "locks"))
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	userDataDir, err := a.browserMgr.ResolveManagedUserDataDir(profile)
	if err != nil {
		return nil, err
	}
	path, err := filepath.Abs(userDataDir)
	if err != nil {
		return nil, err
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	file, err := os.OpenFile(filepath.Join(root, extensionHash([]byte(path))+".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	for attempt := 0; attempt < 80; attempt++ {
		if err := tryExtensionFileLock(file); err == nil {
			return func() { releaseExtensionFileLock(file) }, nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	_ = file.Close()
	return nil, fmt.Errorf("实例插件数据正在处理，请稍后重试")
}
