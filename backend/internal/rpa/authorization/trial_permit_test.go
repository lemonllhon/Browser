package authorization

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

type permitTestClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *permitTestClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *permitTestClock) Add(value time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(value)
	c.mu.Unlock()
}

type permitTestIDs struct {
	mu   sync.Mutex
	next int
}

func (g *permitTestIDs) NewID(prefix string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.next++
	return fmt.Sprintf("%s%d", prefix, g.next), nil
}

func TestTrialPermitIssueAndMismatch(t *testing.T) {
	service, snapshot, assessment := permitTestService()
	preflight, err := service.Preflight(snapshot, assessment)
	if err != nil {
		t.Fatal(err)
	}
	permit, err := service.Issue(preflight.PreflightID, snapshot, assessment)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.ProfileID = "different"
	err = service.Consume(permit.PermitID, snapshot, assessment)
	assertAuthorizationCode(t, err, CodeTrialPermitMismatch)
}

func TestTrialPermitConcurrentConsume(t *testing.T) {
	service, snapshot, assessment := permitTestService()
	preflight, _ := service.Preflight(snapshot, assessment)
	permit, _ := service.Issue(preflight.PreflightID, snapshot, assessment)
	var wg sync.WaitGroup
	results := make(chan error, 16)
	for index := 0; index < 16; index++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- service.Consume(permit.PermitID, snapshot, assessment) }()
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else {
			assertAuthorizationCode(t, err, CodeTrialPermitConsumed)
		}
	}
	if success != 1 {
		t.Fatalf("successful consumes = %d; want 1", success)
	}
}

func TestTrialPermitConcurrentIssue(t *testing.T) {
	service, snapshot, assessment := permitTestService()
	preflight, _ := service.Preflight(snapshot, assessment)
	var wg sync.WaitGroup
	results := make(chan error, 12)
	for index := 0; index < 12; index++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := service.Issue(preflight.PreflightID, snapshot, assessment)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else {
			assertAuthorizationCode(t, err, CodePreflightConsumed)
		}
	}
	if success != 1 {
		t.Fatalf("successful issues = %d; want 1", success)
	}
}

func TestTrialPermitConcurrentRevokeAndConsume(t *testing.T) {
	service, snapshot, assessment := permitTestService()
	preflight, _ := service.Preflight(snapshot, assessment)
	permit, _ := service.Issue(preflight.PreflightID, snapshot, assessment)
	results := make(chan error, 2)
	go func() { results <- service.Revoke(permit.PermitID) }()
	go func() { results <- service.Consume(permit.PermitID, snapshot, assessment) }()
	first, second := <-results, <-results
	if (first == nil) == (second == nil) {
		t.Fatalf("revoke/consume terminal results = %v, %v", first, second)
	}
}

func TestTrialPermitRevoke(t *testing.T) {
	service, snapshot, assessment := permitTestService()
	preflight, _ := service.Preflight(snapshot, assessment)
	permit, _ := service.Issue(preflight.PreflightID, snapshot, assessment)
	if err := service.Revoke(permit.PermitID); err != nil {
		t.Fatal(err)
	}
	assertAuthorizationCode(t, service.Consume(permit.PermitID, snapshot, assessment), CodeTrialPermitRevoked)
}

func TestTrialPermitExpire(t *testing.T) {
	service, snapshot, assessment := permitTestService()
	preflight, _ := service.Preflight(snapshot, assessment)
	permit, _ := service.Issue(preflight.PreflightID, snapshot, assessment)
	service.clock.(*permitTestClock).Add(TrialPermitTTL)
	assertAuthorizationCode(t, service.Consume(permit.PermitID, snapshot, assessment), CodeTrialPermitExpired)
}

func TestTrialPermitShutdown(t *testing.T) {
	service, snapshot, assessment := permitTestService()
	preflight, _ := service.Preflight(snapshot, assessment)
	permit, _ := service.Issue(preflight.PreflightID, snapshot, assessment)
	service.Shutdown()
	assertAuthorizationCode(t, service.Consume(permit.PermitID, snapshot, assessment), CodeAuthorizationShutdown)
	fresh, _, _ := permitTestService()
	assertAuthorizationCode(t, fresh.Consume(permit.PermitID, snapshot, assessment), CodeRiskApprovalRequired)
}

func TestTrialPermitDoesNotRetainNonHighPreflights(t *testing.T) {
	service, snapshot, assessment := permitTestService()
	for _, level := range []RiskLevel{RiskLow, RiskMedium, RiskProhibited} {
		assessment.Level = level
		if _, err := service.Preflight(snapshot, assessment); err != nil {
			t.Fatal(err)
		}
	}
	if len(service.preflights) != 0 || service.canonicalBytes != 0 {
		t.Fatalf("non-high preflights retained state: entries=%d bytes=%d", len(service.preflights), service.canonicalBytes)
	}
}

func TestTrialPermitRejectsWhenLiveEntryCountIsFull(t *testing.T) {
	service, snapshot, assessment := permitTestServiceWithOptions(withPermitLimits(1, 1, 1<<20, 2<<20))
	first, err := service.Preflight(snapshot, assessment)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Preflight(snapshot, assessment)
	assertAuthorizationCode(t, err, CodeAuthorizationCapacity)
	if _, err := service.SnapshotForIssue(first.PreflightID); err != nil {
		t.Fatalf("capacity rejection displaced live preflight: %v", err)
	}
}

func TestTrialPermitRejectsWhenLivePermitCountIsFull(t *testing.T) {
	service, snapshot, assessment := permitTestServiceWithOptions(withPermitLimits(2, 1, 1<<20, 2<<20))
	firstPreflight, _ := service.Preflight(snapshot, assessment)
	firstPermit, err := service.Issue(firstPreflight.PreflightID, snapshot, assessment)
	if err != nil {
		t.Fatal(err)
	}
	secondPreflight, err := service.Preflight(snapshot, assessment)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Issue(secondPreflight.PreflightID, snapshot, assessment)
	assertAuthorizationCode(t, err, CodeAuthorizationCapacity)
	if err := service.Consume(firstPermit.PermitID, snapshot, assessment); err != nil {
		t.Fatalf("permit capacity rejection displaced live permit: %v", err)
	}
}

func TestTrialPermitEvictsOldestTerminalEntryDeterministically(t *testing.T) {
	service, snapshot, assessment := permitTestServiceWithOptions(withPermitLimits(2, 2, 1<<20, 2<<20))
	first, _ := service.Preflight(snapshot, assessment)
	firstPermit, _ := service.Issue(first.PreflightID, snapshot, assessment)
	if err := service.Revoke(firstPermit.PermitID); err != nil {
		t.Fatal(err)
	}
	second, _ := service.Preflight(snapshot, assessment)
	secondPermit, _ := service.Issue(second.PreflightID, snapshot, assessment)
	if err := service.Revoke(secondPermit.PermitID); err != nil {
		t.Fatal(err)
	}
	third, err := service.Preflight(snapshot, assessment)
	if err != nil {
		t.Fatal(err)
	}
	assertAuthorizationCode(t, snapshotForIssueError(service, first.PreflightID), CodeTrialPermitMismatch)
	assertAuthorizationCode(t, snapshotForIssueError(service, second.PreflightID), CodePreflightRevoked)
	if _, err := service.SnapshotForIssue(third.PreflightID); err != nil {
		t.Fatalf("new preflight missing after deterministic eviction: %v", err)
	}
}

func TestTrialPermitBoundsCanonicalBytes(t *testing.T) {
	_, snapshot, assessment := permitTestService()
	entryBytes, err := preflightCanonicalBytes(snapshot, assessment)
	if err != nil {
		t.Fatal(err)
	}
	tooLarge, _, _ := permitTestServiceWithOptions(withPermitLimits(2, 2, entryBytes-1, 2*entryBytes))
	_, err = tooLarge.Preflight(snapshot, assessment)
	assertAuthorizationCode(t, err, CodeAuthorizationCapacity)

	totalBound, _, _ := permitTestServiceWithOptions(withPermitLimits(2, 2, entryBytes, entryBytes))
	if _, err := totalBound.Preflight(snapshot, assessment); err != nil {
		t.Fatal(err)
	}
	_, err = totalBound.Preflight(snapshot, assessment)
	assertAuthorizationCode(t, err, CodeAuthorizationCapacity)
	if totalBound.canonicalBytes > entryBytes {
		t.Fatalf("canonical bytes = %d; limit %d", totalBound.canonicalBytes, entryBytes)
	}
}

func permitTestService() (*TrialPermitService, RunStartSnapshot, RiskAssessment) {
	return permitTestServiceWithOptions()
}

func permitTestServiceWithOptions(options ...PermitOption) (*TrialPermitService, RunStartSnapshot, RiskAssessment) {
	clock := &permitTestClock{now: time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)}
	options = append([]PermitOption{WithPermitClock(clock), WithPermitIDSource(&permitTestIDs{})}, options...)
	service := NewTrialPermitService(options...)
	snapshot := RunStartSnapshot{
		SchemaVersion: 1, RunID: "run", WorkflowID: "workflow", ExecutionHash: "execution", CatalogHash: "catalog",
		ProfileID: "profile", TargetID: "target", TargetOrigin: "https://example.com", Mode: InteractiveRunWorkflow,
		Origin: "interactive", Settings: map[string]any{}, Storage: map[string]any{}, InitialVariables: map[string]any{}, ReservedState: map[string]any{},
		Resume: map[string]any{}, RenderedInitialValues: map[string]string{}, BindingVerificationDigest: "binding",
		Dependencies: map[string]DependencySnapshot{}, DependencySnapshotDigest: "dependencies",
	}
	finding := RiskFinding{ActionID: "action", Risk: RiskHigh, Effect: "notification", OwnerID: "workflow", CallPath: "root", NodeID: "node", NodeType: "notification"}
	assessment := RiskAssessment{Level: RiskHigh, Findings: []RiskFinding{finding}, ActionIDs: []string{"action"}}
	return service, snapshot, assessment
}

func snapshotForIssueError(service *TrialPermitService, preflightID string) error {
	_, err := service.SnapshotForIssue(preflightID)
	return err
}

func assertAuthorizationCode(t *testing.T, err error, code string) {
	t.Helper()
	var authErr *Error
	if !errors.As(err, &authErr) || authErr.Code != code {
		t.Fatalf("error = %v; want authorization code %s", err, code)
	}
}
