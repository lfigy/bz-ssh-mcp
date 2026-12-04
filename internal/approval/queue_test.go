package approval

import (
	"context"
	"testing"
	"time"
)

func TestApprovalQueueResolve(t *testing.T) {
	q := NewQueue()
	emitted := make(chan ApprovalRequest, 1)

	done := make(chan ApprovalResponse, 1)
	go func() {
		resp := q.Request(context.Background(), ApprovalRequest{
			ID:        "apr-1",
			SessionID: "sess-1",
			HostAlias: "prod",
			Command:   "systemctl restart nginx",
			Reason:    "reload config",
		}, 2*time.Second, func(r ApprovalRequest) {
			emitted <- r
		})
		done <- resp
	}()

	req := <-emitted
	if req.ID != "apr-1" {
		t.Fatalf("unexpected request ID: %s", req.ID)
	}
	if len(q.ListPending()) != 1 {
		t.Fatalf("expected 1 pending request")
	}

	err := q.Resolve("apr-1", ApprovalResponse{
		Approved:        true,
		ModifiedCommand: "systemctl reload nginx",
		Note:            "use reload instead",
	})
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}

	resp := <-done
	if !resp.Approved || resp.ModifiedCommand != "systemctl reload nginx" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if len(q.ListPending()) != 0 {
		t.Fatalf("expected 0 pending requests after resolve")
	}
}

func TestApprovalQueueTimeout(t *testing.T) {
	q := NewQueue()
	resp := q.Request(context.Background(), ApprovalRequest{
		ID:        "apr-timeout",
		SessionID: "sess-1",
		HostAlias: "prod",
		Command:   "touch /tmp/test",
	}, 40*time.Millisecond, nil)

	if resp.Approved || !resp.TimedOut {
		t.Fatalf("expected timeout rejection, got %+v", resp)
	}
	if len(q.ListPending()) != 0 {
		t.Fatalf("expected cleanup after timeout")
	}
}
