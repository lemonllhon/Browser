package backend

import (
	"testing"
)

func TestLemonMailSelectedDomainsPersistedAndDefaulted(t *testing.T) {
	service := map[string]any{
		"availableDomains": []any{"a.example", "b.example"},
		"domains":          []any{"b.example"},
		"defaultDomain":    "b.example",
		"domainStrategy":   "random",
	}
	available, selected, defaultDomain := rpaDesignerLemonMailDomainState(service)
	if len(available) != 2 || len(selected) != 1 || selected[0] != "b.example" || defaultDomain != "b.example" {
		t.Fatalf("domain state = %v/%v/%q", available, selected, defaultDomain)
	}
}

func TestLemonMailSelectedDomainsDefaultsToAllAvailable(t *testing.T) {
	service := map[string]any{"availableDomains": []any{"a.example", "b.example"}, "domains": []any{}}
	available, selected, defaultDomain := rpaDesignerLemonMailDomainState(service)
	if len(available) != 2 || len(selected) != 2 || defaultDomain != "a.example" {
		t.Fatalf("empty selection should default to all: %v/%v/%q", available, selected, defaultDomain)
	}
}

func TestLemonMailGenerateOnlyUsesSelectedDomains(t *testing.T) {
	service := map[string]any{
		"availableDomains": []any{"a.example", "b.example"},
		"domains":          []any{"b.example"},
		"defaultDomain":    "b.example",
		"localPartMode":    "fixed",
		"localPartPrefix":  "trace",
	}
	if got := rpaDesignerLemonMailSelectDomain(service, map[string]any{}); got != "b.example" {
		t.Fatalf("selected domains must be used for generation, got %q", got)
	}
}
