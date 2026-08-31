package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestAttemptReservationConcurrentAndExhausted(t *testing.T) {
	privateStore, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	now := time.Now().UTC()
	chain := FailureChainRecord{ChainID: "chain", RunID: "run", StepID: "step", WorkflowID: "workflow", NodeID: "node", ExpiresAt: now.Add(24 * time.Hour)}
	var wait sync.WaitGroup
	ordinals := make(chan int, 8)
	for index := 0; index < 8; index++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			attempt, reserveErr := privateStore.ReserveRepairAttempt(context.Background(), chain, fmt.Sprintf("scope-%d", index), fmt.Sprintf("digest-%d", index), now)
			if reserveErr == nil {
				ordinals <- attempt.Ordinal
			}
		}(index)
	}
	wait.Wait()
	close(ordinals)
	seen := map[int]bool{}
	for ordinal := range ordinals {
		seen[ordinal] = true
	}
	if len(seen) != 2 || !seen[1] || !seen[2] {
		t.Fatalf("ordinals = %v", seen)
	}
	if _, err := privateStore.ReserveRepairAttempt(context.Background(), chain, "scope-extra", "digest-extra", now); !errors.Is(err, ErrRepairAttemptsExhausted) {
		t.Fatalf("expected exhausted, got %v", err)
	}
}

func TestRepairRoundTerminalOutcomesAndRestart(t *testing.T) {
	root := t.TempDir()
	privateStore, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	chain := FailureChainRecord{ChainID: "chain", RunID: "run", StepID: "step", WorkflowID: "workflow", NodeID: "node", ExpiresAt: now.Add(24 * time.Hour)}
	first, err := privateStore.ReserveRepairAttempt(context.Background(), chain, "scope-1", "digest-1", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := privateStore.FinalizeRepairAttempt(context.Background(), first.ChainID, first.Ordinal, "validation_rejected", "scope", now); err != nil {
		t.Fatal(err)
	}
	second, err := privateStore.ReserveRepairAttempt(context.Background(), chain, "scope-2", "digest-2", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := privateStore.Close(); err != nil {
		t.Fatal(err)
	}
	privateStore, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer privateStore.Close()
	recovered, err := privateStore.LoadRepairAttempt(context.Background(), second.ChainID, second.Ordinal)
	if err != nil {
		t.Fatal(err)
	}
	if recovered.Outcome != "process_interrupted" {
		t.Fatalf("outcome = %q", recovered.Outcome)
	}
}

func TestFailureChainEveryTerminalOutcome(t *testing.T) {
	outcomes := []string{"admission_created", "validation_rejected", "provider_failed", "cancelled", "invalid_output", "policy_rejected", "process_interrupted"}
	for _, outcome := range outcomes {
		t.Run(outcome, func(t *testing.T) {
			privateStore, err := Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer privateStore.Close()
			now := time.Now().UTC()
			chain := FailureChainRecord{ChainID: "chain", RunID: "run", StepID: "step", WorkflowID: "workflow", NodeID: "node", ExpiresAt: now.Add(time.Hour)}
			attempt, err := privateStore.ReserveRepairAttempt(context.Background(), chain, "scope", "digest", now)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := privateStore.FinalizeRepairAttempt(context.Background(), attempt.ChainID, attempt.Ordinal, outcome, "typed_reason", now); err != nil {
				t.Fatal(err)
			}
			if _, err := privateStore.FinalizeRepairAttempt(context.Background(), attempt.ChainID, attempt.Ordinal, outcome, "refund", now); !errors.Is(err, ErrRepairAttemptConflict) {
				t.Fatalf("terminal outcome changed twice: %v", err)
			}
		})
	}
}
