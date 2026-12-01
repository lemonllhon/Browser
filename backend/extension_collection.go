package backend

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"trace-browser/backend/internal/browser"
)

type collectedProfileExtension struct {
	ChromeID, CodeDir string
	Enabled           bool
}

func (a *App) discoverProfileExtensions(profile *browser.Profile) ([]collectedProfileExtension, error) {
	userDir, err := a.browserMgr.ResolveManagedUserDataDir(profile)
	if err != nil {
		return nil, err
	}
	state, _, err := readExtensionRecord[ExtensionProfileState](a, "profile", profile.ProfileId)
	if err != nil {
		return nil, err
	}
	found := map[string]collectedProfileExtension{}
	for _, codeDir := range extractLoadExtensionDirs(profile.LaunchArgs, a.resolveAppPath) {
		if !pathExists(filepath.Join(codeDir, "manifest.json")) {
			continue
		}
		id, err := chromeExtensionIDForDirectory(codeDir)
		if err != nil {
			return nil, err
		}
		if state.RetiredChromeIDs[id] {
			continue
		}
		found[id] = collectedProfileExtension{ChromeID: id, CodeDir: codeDir, Enabled: true}
	}
	// A registered copy can have been explicitly installed again after a
	// switch. Only ignore retired packages found via old args or leftover files.
	for _, name := range []string{"Preferences", "Secure Preferences"} {
		data, err := os.ReadFile(filepath.Join(userDir, "Default", name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var root struct {
			Extensions struct {
				Settings map[string]struct {
					Path     string `json:"path"`
					State    *int   `json:"state"`
					Location int    `json:"location"`
				} `json:"settings"`
			} `json:"extensions"`
		}
		if err := json.Unmarshal(data, &root); err != nil {
			return nil, err
		}
		for id, entry := range root.Extensions.Settings {
			if !isChromeExtensionID(id) || entry.Path == "" || entry.Location == 5 {
				continue
			} // Browser component extensions are not user plugins.
			code := filepath.FromSlash(entry.Path)
			if !filepath.IsAbs(code) {
				code = filepath.Join(userDir, "Default", code)
			}
			if !pathExists(filepath.Join(code, "manifest.json")) {
				continue
			}
			found[id] = collectedProfileExtension{ChromeID: id, CodeDir: code, Enabled: entry.State == nil || *entry.State == 1}
		}
	}
	entries, err := os.ReadDir(filepath.Join(userDir, "Default", "Extensions"))
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	for _, entry := range entries {
		id := entry.Name()
		if !isChromeExtensionID(id) || state.RetiredChromeIDs[id] {
			continue
		}
		if _, ok := found[id]; ok {
			continue
		}
		versions, err := os.ReadDir(filepath.Join(userDir, "Default", "Extensions", id))
		if err != nil {
			return nil, err
		}
		// Prefer the most recently written installed package, avoiding lexical 9 > 10.
		sort.SliceStable(versions, func(i, j int) bool {
			left, _ := versions[i].Info()
			right, _ := versions[j].Info()
			return left != nil && right != nil && left.ModTime().After(right.ModTime())
		})
		for _, version := range versions {
			code := filepath.Join(userDir, "Default", "Extensions", id, version.Name())
			if pathExists(filepath.Join(code, "manifest.json")) {
				found[id] = collectedProfileExtension{ChromeID: id, CodeDir: code, Enabled: true}
				break
			}
		}
	}
	out := []collectedProfileExtension{}
	for _, entry := range found {
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ChromeID < out[j].ChromeID })
	return out, nil
}

func (a *App) collectExtensionPackage(entry collectedProfileExtension) (*browser.Extension, error) {
	dao, err := a.extensionDAO()
	if err != nil {
		return nil, err
	}
	manifest, err := readExtensionManifest(entry.CodeDir)
	if err != nil {
		return nil, err
	}
	all, err := dao.List()
	if err != nil {
		return nil, err
	}
	for _, extension := range all {
		if extension.Version != manifest.Version {
			continue
		}
		dir, err := a.extensionContentDir(&extension)
		if err != nil {
			continue
		}
		id, err := chromeExtensionIDForDirectory(dir)
		if err == nil && id == entry.ChromeID {
			return &extension, nil
		}
	}
	result, err := a.importExtensionFromDirectory(entry.CodeDir, "instance", "", "", BrowserExtensionImportInput{Mode: "new"})
	if err != nil {
		return nil, err
	}
	if result.Extension == nil {
		return nil, fmt.Errorf("收录插件未返回代码信息")
	}
	dir, err := a.extensionContentDir(result.Extension)
	if err != nil {
		return nil, err
	}
	if err := pinClonedExtensionID(entry.CodeDir, dir, entry.ChromeID); err != nil {
		return nil, err
	}
	manifest, err = readExtensionManifest(dir)
	if err != nil {
		return nil, err
	}
	result.Extension.ManifestJSON = manifest.ManifestJSON
	if err := dao.Upsert(*result.Extension); err != nil {
		return nil, err
	}
	return result.Extension, nil
}

// Capture is explicit. Merely allocating a plugin to a group does not import
// unrelated browser extensions or overwrite any existing group source.
func (a *App) BrowserExtensionCollectProfile(profileID, groupID string) ([]string, error) {
	profile, err := a.requireStoppedProfileForExtensionSync(profileID, "收录来源")
	if err != nil {
		return nil, err
	}
	if groupID != "" && profile.GroupId != groupID {
		return nil, fmt.Errorf("来源实例不属于该分组")
	}
	lock := a.profileOperationLock(profileID)
	lock.Lock()
	defer lock.Unlock()
	unlock, err := a.lockExtensionProfile(profile)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if a.isProfileRunning(profileID) {
		return nil, fmt.Errorf("来源实例正在运行")
	}
	if err := a.publishStoppedExtensionSession(profile); err != nil {
		return nil, err
	}
	if err := a.recoverExtensionInitialization(profile); err != nil {
		return nil, err
	}
	if err := a.migrateIndependentExtensionBindings(profile); err != nil {
		return nil, err
	}
	entries, err := a.discoverProfileExtensions(profile)
	if err != nil {
		return nil, err
	}
	dao, err := a.extensionDAO()
	if err != nil {
		return nil, err
	}
	bindings, err := dao.ListBindingsByProfile(profileID)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, entry := range entries {
		var extension *browser.Extension
		for _, binding := range bindings {
			candidate, err := dao.Get(binding.ExtensionId)
			if err != nil {
				return nil, err
			}
			id, _, _, err := a.chromeExtensionIDForProfileBinding(profile, binding, candidate)
			if err != nil {
				return nil, err
			}
			if id == entry.ChromeID {
				extension = candidate
				entry.Enabled = entry.Enabled && binding.Enabled
				break
			}
		}
		if extension == nil {
			extension, err = a.collectExtensionPackage(entry)
			if err != nil {
				return nil, err
			}
		}
		parent := ""
		if groupID != "" {
			groups, err := a.BrowserExtensionGroups(extension.ExtensionId)
			if err != nil {
				return nil, err
			}
			if err := a.BrowserExtensionSetGroups(extension.ExtensionId, append(groups, groupID)); err != nil {
				return nil, err
			}
			group, _, err := readExtensionRecord[ExtensionGroupState](a, "group", groupID)
			if err != nil {
				return nil, err
			}
			parent = group.Heads[extension.ExtensionId]
		}
		snapshot, err := a.exportExtensionSnapshotFromDirectory(profile, extension, entry.Enabled, entry.ChromeID, entry.CodeDir, groupID, parent, extensionNow())
		if err != nil {
			return nil, err
		}
		codeDir := filepath.Join(a.extensionExclusiveRoot(), profileID, extension.ExtensionId+"-"+snapshot.ID)
		if err := copyExtensionSnapshotPath(entry.CodeDir, codeDir, []string{entry.CodeDir}); err != nil {
			return nil, err
		}
		if err := pinClonedExtensionID(entry.CodeDir, codeDir, entry.ChromeID); err != nil {
			return nil, err
		}
		if err := dao.UpsertBinding(browser.ExtensionBinding{ProfileId: profileID, ExtensionId: extension.ExtensionId, Mode: "independent", Enabled: snapshot.Enabled, ExclusiveDir: codeDir, UpdatedAt: extensionNow()}); err != nil {
			return nil, err
		}
		if groupID != "" {
			if err := a.BrowserExtensionSelectGroupSnapshot(groupID, extension.ExtensionId, snapshot.ID); err != nil {
				return nil, err
			}
		}
		if err := updateExtensionRecord[ExtensionProfileState](a, "profile", profileID, func(state *ExtensionProfileState) error {
			if state.Origins == nil {
				state.Origins = map[string]ExtensionProfileOrigin{}
			}
			if groupID == "" && state.Origins[extension.ExtensionId].ChromeID != "" {
				return nil
			}
			state.Origins[extension.ExtensionId] = ExtensionProfileOrigin{GroupID: groupID, SnapshotID: snapshot.ID, ChromeID: snapshot.ChromeID, Digest: snapshot.Digest, CodeDigest: snapshot.CodeDigest, Publish: groupID != ""}
			return nil
		}); err != nil {
			return nil, err
		}
		ids = append(ids, extension.ExtensionId)
	}
	if err := a.invalidateExtensionInitialization(profileID); err != nil {
		return nil, err
	}
	a.emitBrowserExtensionsUpdated()
	return ids, nil
}

func (a *App) cloneIndependentProfileExtensions(source *browser.Profile, target *browser.Profile) error {
	dao, err := a.extensionDAO()
	if err != nil {
		return err
	}
	bindings, err := dao.ListBindingsByProfile(source.ProfileId)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	origins := map[string]ExtensionProfileOrigin{}
	sourceState, _, err := readExtensionRecord[ExtensionProfileState](a, "profile", source.ProfileId)
	if err != nil {
		return err
	}
	for _, binding := range bindings {
		extension, err := dao.Get(binding.ExtensionId)
		if err != nil {
			return err
		}
		snapshot, err := a.exportExtensionSnapshot(source, extension, binding, source.GroupId, sourceState.Origins[binding.ExtensionId].SnapshotID, extensionNow())
		if err != nil {
			return err
		}
		if _, err := a.installExtensionSnapshot(target, snapshot, snapshot.Enabled); err != nil {
			return err
		}
		seen[snapshot.ChromeID] = true
		origin := sourceState.Origins[binding.ExtensionId]
		origin.ChromeID = snapshot.ChromeID
		origin.Digest = snapshot.Digest
		origin.CodeDigest = snapshot.CodeDigest
		origin.Publish = origin.Publish && origin.GroupID == target.GroupId
		origins[binding.ExtensionId] = origin
	}
	manual, err := a.discoverProfileExtensions(source)
	if err != nil {
		return err
	}
	for _, entry := range manual {
		if seen[entry.ChromeID] {
			continue
		}
		extension, err := a.collectExtensionPackage(entry)
		if err != nil {
			return err
		}
		snapshot, err := a.exportExtensionSnapshotFromDirectory(source, extension, entry.Enabled, entry.ChromeID, entry.CodeDir, source.GroupId, "", extensionNow())
		if err != nil {
			return err
		}
		if _, err := a.installExtensionSnapshot(target, snapshot, entry.Enabled); err != nil {
			return err
		}
		seen[entry.ChromeID] = true
		origins[extension.ExtensionId] = ExtensionProfileOrigin{GroupID: source.GroupId, ChromeID: entry.ChromeID, Digest: snapshot.Digest}
	}
	return updateExtensionRecord[ExtensionProfileState](a, "profile", target.ProfileId, func(state *ExtensionProfileState) error {
		state.Origins = origins
		// Cloning retains old data directories and launch arguments too. Keep
		// retired copies inactive, unless the source explicitly installed one again.
		state.RetiredChromeIDs = map[string]bool{}
		for id, retired := range sourceState.RetiredChromeIDs {
			if retired && !seen[id] {
				state.RetiredChromeIDs[id] = true
			}
		}
		state.AppliedGroupID = source.GroupId
		return nil
	})
}

func (a *App) ensureProfileExtensionDataIdle(profileID string) error {
	if strings.TrimSpace(profileID) == "" {
		return fmt.Errorf("实例 ID 不能为空")
	}
	if a.isProfileRunning(profileID) {
		return fmt.Errorf("运行中的实例只能调整组织分组，插件变更请在停止后操作")
	}
	return nil
}
