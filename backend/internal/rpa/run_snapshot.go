package rpa

// RunSnapshot is a transaction-consistent view of every persisted value that
// can affect one Designer run before browser execution starts.
type RunSnapshot struct {
	Workflow  *Workflow
	Settings  DesignerSettingsRecord
	Storage   DesignerStorageSnapshot
	Workflows map[string]Workflow
	Packages  map[string]DesignerPackageRecord
}
