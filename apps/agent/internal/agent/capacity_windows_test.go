package agent

import (
	"context"
	"testing"
	"time"
)

func TestWindowsCapacityIsThisComputers(t *testing.T) {
	started := time.Now()
	cpu, total, available, ok := windowsCapacity(context.Background())
	if !ok || total < 1<<29 || available == 0 || available > total {
		t.Fatalf("memory: total %d, available %d, ok %v", total, available, ok)
	}
	if cpu < 0 || cpu > 100 {
		t.Fatalf("cpu = %v", cpu)
	}
	if took := time.Since(started); took > 2*time.Second {
		t.Errorf("took %s", took)
	}
}
