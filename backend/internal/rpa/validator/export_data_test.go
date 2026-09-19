package validator

import (
	"testing"

	sharedrpa "trace-browser/shared/rpa"
)

func TestExportDataVariableSourceAndConflictPolicies(t *testing.T) {
	catalog, err := sharedrpa.LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	node := catalogNodeByType(t, catalog, "export-data")
	for _, policy := range []string{"uniquify", "overwrite", "prompt", "increment", "append"} {
		for _, format := range []string{"json", "csv", "plain-text"} {
			t.Run(policy+"/"+format, func(t *testing.T) {
				config := cloneConfig(node.LegacyDefaultConfig)
				config["dataToExport"] = "variable"
				config["variableName"] = ""
				config["onConflict"] = policy
				config["type"] = format
				findings := validateNodeConfig(sharedrpa.WorkflowNode{ID: "export", Type: "export-data", Config: config}, node)
				if len(findings) != 0 {
					t.Fatalf("all-variable export rejected: %+v", findings)
				}
			})
		}
	}
}
