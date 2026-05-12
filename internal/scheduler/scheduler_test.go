package scheduler

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestScheduler_RunsTask(t *testing.T) {
	s := New()
	var count atomic.Int32

	err := s.Add("test-task", "@every 1s", func() {
		count.Add(1)
	})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}

	s.Start()
	defer s.Stop()

	time.Sleep(2500 * time.Millisecond)
	if c := count.Load(); c < 2 {
		t.Errorf("expected at least 2 runs, got %d", c)
	}
}
