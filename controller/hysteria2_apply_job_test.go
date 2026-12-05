package controller

import (
	"errors"
	"testing"
	"time"
)

func TestHysteria2ApplyJobsReportPendingFailureAndSuccess(t *testing.T) {
	jobs := operationJobs{name: "test"}
	if jobs.latest() != nil {
		t.Fatal("unexpected result before starting the first job")
	}
	gate := make(chan struct{})
	result, err := jobs.begin(func() error {
		<-gate
		return errors.New("previous configuration restored")
	})
	if err != nil {
		close(gate)
		t.Fatal(err)
	}
	pending, ok := jobs.status(result.ID)
	if latest := jobs.latest(); latest == nil || *latest != pending {
		close(gate)
		t.Fatalf("latest job = %+v, want pending job %+v", latest, pending)
	}
	_, concurrentErr := jobs.begin(func() error { return nil })
	close(gate)
	if !ok || pending.State != "pending" || concurrentErr == nil {
		t.Fatalf("expected one pending job and duplicate protection, got %+v, %v", pending, concurrentErr)
	}
	wait := func(id string) operationResult {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if status, ok := jobs.status(id); ok && status.State != "pending" {
				return status
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("configuration result remained pending")
		return operationResult{}
	}
	failed := wait(result.ID)
	if failed.State != "failed" || failed.Error != "previous configuration restored" {
		t.Fatalf("apply failure was not preserved: %+v", failed)
	}
	next, err := jobs.begin(func() error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if passed := wait(next.ID); passed.State != "succeeded" || passed.Error != "" {
		t.Fatalf("unexpected successful apply result: %+v", passed)
	}
	if latest := jobs.latest(); latest == nil || latest.ID != next.ID || latest.State != "succeeded" {
		t.Fatalf("latest job = %+v, want successful job %s", latest, next.ID)
	}
	if previous, ok := jobs.status(result.ID); !ok || previous != failed {
		t.Fatalf("earlier result was overwritten: %+v", previous)
	}
}
