package ticket

import (
	"testing"
	"time"
)

func TestIssueAndRedeemSingleUse(t *testing.T) {
	mgr := NewManager()
	issued, err := mgr.Issue("host-1", "prod-web", "prof-1", "常规审批", 2*time.Minute, 30*time.Minute)
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	if len(issued.Token) < 20 {
		t.Fatalf("unexpected short token: %q", issued.Token)
	}
	if mgr.PendingCount() != 1 {
		t.Fatalf("expected 1 pending ticket, got %d", mgr.PendingCount())
	}

	redeemed, err := mgr.Redeem(issued.Token)
	if err != nil {
		t.Fatalf("Redeem failed: %v", err)
	}
	if redeemed.HostID != "host-1" || redeemed.HostAlias != "prod-web" {
		t.Fatalf("unexpected redeemed payload: %+v", redeemed)
	}
	if mgr.PendingCount() != 0 {
		t.Fatalf("expected 0 pending tickets after redeem, got %d", mgr.PendingCount())
	}

	// Second redeem must fail.
	if _, err := mgr.Redeem(issued.Token); err == nil {
		t.Fatalf("expected second redeem to fail")
	}
}

func TestTicketExpiration(t *testing.T) {
	mgr := NewManager()
	issued, err := mgr.Issue("host-1", "prod-web", "prof-1", "常规审批", 20*time.Millisecond, 10*time.Minute)
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	time.Sleep(40 * time.Millisecond)

	if _, err := mgr.Redeem(issued.Token); err == nil {
		t.Fatalf("expected expired token redeem to fail")
	}
}

func TestTicketRevoke(t *testing.T) {
	mgr := NewManager()
	issued, err := mgr.Issue("host-1", "prod-web", "prof-1", "常规审批", 2*time.Minute, 10*time.Minute)
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	mgr.Revoke(issued.TokenHash)
	if _, err := mgr.Redeem(issued.Token); err == nil {
		t.Fatalf("expected revoked token redeem to fail")
	}
}
