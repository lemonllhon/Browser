package browser

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

var ErrUnsupportedProfileBatchMove = errors.New("profile DAO does not support batch move")

// CacheInvalidator is implemented by DAO decorators that keep in-memory list caches.
type CacheInvalidator interface {
	InvalidateCache()
}

type ProfileBatchMover interface {
	MoveToGroup(profileIds []string, groupId string) error
}

type CachedProfileDAO struct {
	inner ProfileDAO
	mu    sync.RWMutex
	list  []*Profile
	ok    bool
}

func NewCachedProfileDAO(inner ProfileDAO) *CachedProfileDAO {
	return &CachedProfileDAO{inner: inner}
}

func (d *CachedProfileDAO) InvalidateCache() {
	d.mu.Lock()
	d.list = nil
	d.ok = false
	d.mu.Unlock()
}

func (d *CachedProfileDAO) CommitFingerprintMigration(profileId string, intent FingerprintIntent, seed string, legacySnapshot, launchArgs []string) error {
	migrationDAO, ok := d.inner.(FingerprintMigrationDAO)
	if !ok {
		return errors.New("fingerprint migration transaction unavailable")
	}
	if err := migrationDAO.CommitFingerprintMigration(profileId, intent, seed, legacySnapshot, launchArgs); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedProfileDAO) List() ([]*Profile, error) {
	d.mu.RLock()
	if d.ok {
		out := cloneProfileList(d.list)
		d.mu.RUnlock()
		return out, nil
	}
	d.mu.RUnlock()

	list, err := d.inner.List()
	if err != nil {
		return nil, err
	}
	cloned := cloneProfileList(list)
	d.mu.Lock()
	d.list = cloned
	d.ok = true
	out := cloneProfileList(d.list)
	d.mu.Unlock()
	return out, nil
}

func (d *CachedProfileDAO) GetById(profileId string) (*Profile, error) {
	d.mu.RLock()
	if d.ok {
		for _, profile := range d.list {
			if profile != nil && strings.EqualFold(profile.ProfileId, profileId) {
				out := cloneProfile(profile)
				d.mu.RUnlock()
				return out, nil
			}
		}
	}
	d.mu.RUnlock()
	return d.inner.GetById(profileId)
}

func (d *CachedProfileDAO) Upsert(profile *Profile) error {
	if err := d.inner.Upsert(profile); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedProfileDAO) Delete(profileId string) error {
	if err := d.inner.Delete(profileId); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedProfileDAO) MoveToGroup(profileIds []string, groupId string) error {
	mover, ok := d.inner.(ProfileBatchMover)
	if !ok {
		return ErrUnsupportedProfileBatchMove
	}
	if err := mover.MoveToGroup(profileIds, groupId); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

type CachedProxyDAO struct {
	inner ProxyDAO
	mu    sync.RWMutex
	list  []Proxy
	ok    bool
}

type CachedProxyRouteDAO struct {
	inner ProxyRouteDAO
	mu    sync.RWMutex
	list  []ProxyRoute
	ok    bool
}

func NewCachedProxyRouteDAO(inner ProxyRouteDAO) *CachedProxyRouteDAO {
	return &CachedProxyRouteDAO{inner: inner}
}

func (d *CachedProxyRouteDAO) InvalidateCache() {
	d.mu.Lock()
	d.list = nil
	d.ok = false
	d.mu.Unlock()
}

func (d *CachedProxyRouteDAO) List() ([]ProxyRoute, error) {
	d.mu.RLock()
	if d.ok {
		out := cloneProxyRouteList(d.list)
		d.mu.RUnlock()
		return out, nil
	}
	d.mu.RUnlock()
	list, err := d.inner.List()
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	d.list = cloneProxyRouteList(list)
	d.ok = true
	out := cloneProxyRouteList(d.list)
	d.mu.Unlock()
	return out, nil
}

func (d *CachedProxyRouteDAO) GetByID(routeID string) (ProxyRoute, error) {
	list, err := d.List()
	if err != nil {
		return ProxyRoute{}, err
	}
	for _, route := range list {
		if strings.EqualFold(strings.TrimSpace(route.RouteId), strings.TrimSpace(routeID)) {
			return route, nil
		}
	}
	return d.inner.GetByID(routeID)
}

func (d *CachedProxyRouteDAO) Upsert(route ProxyRoute) error {
	if err := d.inner.Upsert(route); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedProxyRouteDAO) Delete(routeID string) error {
	if err := d.inner.Delete(routeID); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func NewCachedProxyDAO(inner ProxyDAO) *CachedProxyDAO {
	return &CachedProxyDAO{inner: inner}
}

func (d *CachedProxyDAO) InvalidateCache() {
	d.mu.Lock()
	d.list = nil
	d.ok = false
	d.mu.Unlock()
}

func (d *CachedProxyDAO) List() ([]Proxy, error) {
	// Serialize cache fill with invalidation. An old read must never republish a
	// directory after a refresh transaction has invalidated it.
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.ok {
		return cloneProxyList(d.list), nil
	}
	list, err := d.inner.List()
	if err != nil {
		return nil, err
	}
	d.list = cloneProxyList(list)
	d.ok = true
	return cloneProxyList(list), nil
}

func (d *CachedProxyDAO) ReplaceSource(sourceID string, items []Proxy, policy ProxySourceProbePolicy) error {
	inner, ok := d.inner.(interface {
		ReplaceSource(string, []Proxy, ProxySourceProbePolicy) error
	})
	if !ok {
		return fmt.Errorf("代理存储不支持订阅事务")
	}
	if err := inner.ReplaceSource(sourceID, items, policy); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedProxyDAO) ListByGroup(groupName string) ([]Proxy, error) {
	list, err := d.List()
	if err != nil {
		return nil, err
	}
	out := make([]Proxy, 0)
	for _, proxy := range list {
		if proxy.GroupName == groupName {
			out = append(out, proxy)
		}
	}
	return out, nil
}

func (d *CachedProxyDAO) ListGroups() ([]string, error) {
	list, err := d.List()
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{})
	for _, proxy := range list {
		group := strings.TrimSpace(proxy.GroupName)
		if group != "" {
			seen[group] = struct{}{}
		}
	}
	groups := make([]string, 0, len(seen))
	for group := range seen {
		groups = append(groups, group)
	}
	sort.Strings(groups)
	return groups, nil
}

func (d *CachedProxyDAO) Upsert(proxy Proxy) error {
	if err := d.inner.Upsert(proxy); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedProxyDAO) Delete(proxyId string) error {
	if err := d.inner.Delete(proxyId); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedProxyDAO) UpdateSpeedResult(proxyId string, ok bool, latencyMs int64, testedAt string) error {
	if err := d.inner.UpdateSpeedResult(proxyId, ok, latencyMs, testedAt); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedProxyDAO) UpdateIPHealthResult(proxyId string, healthJSON string) error {
	if err := d.inner.UpdateIPHealthResult(proxyId, healthJSON); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedProxyDAO) UpdateProbeMeta(proxyId string, metaJSON string) error {
	inner, ok := d.inner.(ProxyProbeMetaDAO)
	if !ok {
		return nil
	}
	if err := inner.UpdateProbeMeta(proxyId, metaJSON); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

type CachedCoreDAO struct {
	inner CoreDAO
	mu    sync.RWMutex
	list  []Core
	ok    bool
}

func NewCachedCoreDAO(inner CoreDAO) *CachedCoreDAO {
	return &CachedCoreDAO{inner: inner}
}

func (d *CachedCoreDAO) InvalidateCache() {
	d.mu.Lock()
	d.list = nil
	d.ok = false
	d.mu.Unlock()
}

func (d *CachedCoreDAO) List() ([]Core, error) {
	d.mu.RLock()
	if d.ok {
		out := append([]Core{}, d.list...)
		d.mu.RUnlock()
		return out, nil
	}
	d.mu.RUnlock()

	list, err := d.inner.List()
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	d.list = append([]Core{}, list...)
	out := append([]Core{}, d.list...)
	d.ok = true
	d.mu.Unlock()
	return out, nil
}

func (d *CachedCoreDAO) Upsert(core Core) error {
	if err := d.inner.Upsert(core); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedCoreDAO) Delete(coreId string) error {
	if err := d.inner.Delete(coreId); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedCoreDAO) SetDefault(coreId string) error {
	if err := d.inner.SetDefault(coreId); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

type CachedGroupDAO struct {
	inner GroupDAO
	mu    sync.RWMutex
	list  []*Group
	ok    bool
}

func NewCachedGroupDAO(inner GroupDAO) *CachedGroupDAO {
	return &CachedGroupDAO{inner: inner}
}

func (d *CachedGroupDAO) InvalidateCache() {
	d.mu.Lock()
	d.list = nil
	d.ok = false
	d.mu.Unlock()
}

func (d *CachedGroupDAO) List() ([]*Group, error) {
	d.mu.RLock()
	if d.ok {
		out := cloneGroupList(d.list)
		d.mu.RUnlock()
		return out, nil
	}
	d.mu.RUnlock()

	list, err := d.inner.List()
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	d.list = cloneGroupList(list)
	out := cloneGroupList(d.list)
	d.ok = true
	d.mu.Unlock()
	return out, nil
}

func (d *CachedGroupDAO) GetById(groupId string) (*Group, error) {
	d.mu.RLock()
	if d.ok {
		for _, group := range d.list {
			if group != nil && group.GroupId == groupId {
				out := *group
				d.mu.RUnlock()
				return &out, nil
			}
		}
	}
	d.mu.RUnlock()
	return d.inner.GetById(groupId)
}

func (d *CachedGroupDAO) Create(input GroupInput) (*Group, error) {
	group, err := d.inner.Create(input)
	if err != nil {
		return nil, err
	}
	d.InvalidateCache()
	return group, nil
}

func (d *CachedGroupDAO) Update(groupId string, input GroupInput) (*Group, error) {
	group, err := d.inner.Update(groupId, input)
	if err != nil {
		return nil, err
	}
	d.InvalidateCache()
	return group, nil
}

func (d *CachedGroupDAO) Delete(groupId string) error {
	if err := d.inner.Delete(groupId); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedGroupDAO) GetChildren(parentId string) ([]*Group, error) {
	list, err := d.List()
	if err != nil {
		return nil, err
	}
	out := make([]*Group, 0)
	for _, group := range list {
		if group != nil && group.ParentId == parentId {
			item := *group
			out = append(out, &item)
		}
	}
	return out, nil
}

func (d *CachedGroupDAO) MoveChildren(fromGroupId, toGroupId string) error {
	if err := d.inner.MoveChildren(fromGroupId, toGroupId); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

type CachedExtensionDAO struct {
	inner      ExtensionDAO
	mu         sync.RWMutex
	list       []Extension
	listOK     bool
	autoBind   []Extension
	autoBindOK bool
}

func NewCachedExtensionDAO(inner ExtensionDAO) *CachedExtensionDAO {
	return &CachedExtensionDAO{inner: inner}
}

func (d *CachedExtensionDAO) InvalidateCache() {
	d.mu.Lock()
	d.list = nil
	d.listOK = false
	d.autoBind = nil
	d.autoBindOK = false
	d.mu.Unlock()
}

func (d *CachedExtensionDAO) EnsureSchema() error { return d.inner.EnsureSchema() }

func (d *CachedExtensionDAO) List() ([]Extension, error) {
	d.mu.RLock()
	if d.listOK {
		out := append([]Extension{}, d.list...)
		d.mu.RUnlock()
		return out, nil
	}
	d.mu.RUnlock()

	list, err := d.inner.List()
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	d.list = append([]Extension{}, list...)
	out := append([]Extension{}, d.list...)
	d.listOK = true
	d.mu.Unlock()
	return out, nil
}

func (d *CachedExtensionDAO) Get(extensionId string) (*Extension, error) {
	d.mu.RLock()
	if d.listOK {
		for _, extension := range d.list {
			if extension.ExtensionId == extensionId {
				out := extension
				d.mu.RUnlock()
				return &out, nil
			}
		}
	}
	d.mu.RUnlock()
	return d.inner.Get(extensionId)
}

func (d *CachedExtensionDAO) FindByNameVersion(name string, version string) (*Extension, error) {
	d.mu.RLock()
	if d.listOK {
		for _, extension := range d.list {
			if strings.EqualFold(extension.Name, name) && extension.Version == version {
				out := extension
				d.mu.RUnlock()
				return &out, nil
			}
		}
		d.mu.RUnlock()
		return nil, nil
	}
	d.mu.RUnlock()
	return d.inner.FindByNameVersion(name, version)
}

func (d *CachedExtensionDAO) Upsert(extension Extension) error {
	if err := d.inner.Upsert(extension); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedExtensionDAO) Delete(extensionId string) error {
	if err := d.inner.Delete(extensionId); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedExtensionDAO) CountBindings(extensionId string) (int, error) {
	return d.inner.CountBindings(extensionId)
}

func (d *CachedExtensionDAO) ListAutoBindEnabled() ([]Extension, error) {
	d.mu.RLock()
	if d.autoBindOK {
		out := append([]Extension{}, d.autoBind...)
		d.mu.RUnlock()
		return out, nil
	}
	d.mu.RUnlock()

	list, err := d.inner.ListAutoBindEnabled()
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	d.autoBind = append([]Extension{}, list...)
	out := append([]Extension{}, d.autoBind...)
	d.autoBindOK = true
	d.mu.Unlock()
	return out, nil
}

func (d *CachedExtensionDAO) SetAutoBind(extensionId string, enabled bool, mode string) error {
	if err := d.inner.SetAutoBind(extensionId, enabled, mode); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedExtensionDAO) ListBindings(extensionId string) ([]ExtensionBinding, error) {
	return d.inner.ListBindings(extensionId)
}

func (d *CachedExtensionDAO) ListBindingsByProfile(profileId string) ([]ExtensionBinding, error) {
	return d.inner.ListBindingsByProfile(profileId)
}

func (d *CachedExtensionDAO) UpsertBinding(binding ExtensionBinding) error {
	if err := d.inner.UpsertBinding(binding); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func (d *CachedExtensionDAO) DeleteBinding(profileId string, extensionId string) error {
	if err := d.inner.DeleteBinding(profileId, extensionId); err != nil {
		return err
	}
	d.InvalidateCache()
	return nil
}

func cloneProfileList(items []*Profile) []*Profile {
	if len(items) == 0 {
		return nil
	}
	out := make([]*Profile, 0, len(items))
	for _, item := range items {
		out = append(out, cloneProfile(item))
	}
	return out
}

func cloneProfile(profile *Profile) *Profile {
	if profile == nil {
		return nil
	}
	out := *profile
	out.FingerprintArgs = append([]string{}, profile.FingerprintArgs...)
	out.LaunchArgs = append([]string{}, profile.LaunchArgs...)
	out.Tags = append([]string{}, profile.Tags...)
	out.Keywords = append([]string{}, profile.Keywords...)
	out.AutoProxySwitchUsedProxyIds = append([]string{}, profile.AutoProxySwitchUsedProxyIds...)
	return &out
}

func cloneProxyList(items []Proxy) []Proxy {
	if len(items) == 0 {
		return nil
	}
	return append([]Proxy{}, items...)
}

func cloneProxyRouteList(items []ProxyRoute) []ProxyRoute {
	if len(items) == 0 {
		return nil
	}
	out := make([]ProxyRoute, 0, len(items))
	for _, item := range items {
		clone := item
		clone.Rules = append([]ProxyRouteRule{}, item.Rules...)
		out = append(out, clone)
	}
	return out
}

func cloneGroupList(items []*Group) []*Group {
	if len(items) == 0 {
		return nil
	}
	out := make([]*Group, 0, len(items))
	for _, item := range items {
		if item == nil {
			out = append(out, nil)
			continue
		}
		cloned := *item
		out = append(out, &cloned)
	}
	return out
}

func (d *CachedProxyDAO) UpdateIPHealthResultIfCurrent(expected Proxy, payload string) (bool, error) {
	if inner, ok := d.inner.(interface {
		UpdateIPHealthResultIfCurrent(Proxy, string) (bool, error)
	}); ok {
		updated, err := inner.UpdateIPHealthResultIfCurrent(expected, payload)
		if updated {
			d.InvalidateCache()
		}
		return updated, err
	}
	err := d.UpdateIPHealthResult(expected.ProxyId, payload)
	return err == nil, err
}
