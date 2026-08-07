package backend

import (
	"context"
	"testing"
)

func TestRpaDesignerResolveDelayMSHonorsJitterRange(t *testing.T) {
	config := map[string]any{"time": 5000, "jitterMs": 1200}
	for index := 0; index < 64; index++ {
		baseMS, actualMS, offsetMS, err := rpaDesignerResolveDelayMS(config)
		if err != nil {
			t.Fatalf("resolve delay failed on iteration %d: %v", index, err)
		}
		if baseMS != 5000 {
			t.Fatalf("base delay = %d, want 5000", baseMS)
		}
		if offsetMS < -1200 || offsetMS > 1200 {
			t.Fatalf("jitter offset = %d, want range [-1200, 1200]", offsetMS)
		}
		if actualMS < 0 || actualMS != baseMS+offsetMS {
			t.Fatalf("actual delay = %d, want non-negative base+offset %d", actualMS, baseMS+offsetMS)
		}
	}
}

func TestRpaDesignerRunDelayReportsActualDuration(t *testing.T) {
	output, err := rpaDesignerRunDelay(context.Background(), map[string]any{"time": 1, "jitterMs": 0})
	if err != nil {
		t.Fatalf("run delay failed: %v", err)
	}
	if output["delayMs"] != 1 || output["baseDelayMs"] != 1 || output["jitterOffsetMs"] != 0 {
		t.Fatalf("unexpected delay output: %#v", output)
	}
}
