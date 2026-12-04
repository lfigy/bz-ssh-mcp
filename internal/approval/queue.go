package approval

import (
	"context"
	"errors"
	"sync"
	"time"
)

var ErrApprovalNotFound = errors.New("approval request not found or already resolved")

// ApprovalRequest describes a pending command execution waiting for user decision.
type ApprovalRequest struct {
	ID          string    `json:"id"`
	SessionID   string    `json:"session_id"`
	HostAlias   string    `json:"host_alias"`
	Command     string    `json:"command"`
	Reason      string    `json:"reason"`
	MatchedRule string    `json:"matched_rule"`
	CreatedAt   time.Time `json:"created_at"`
	ExpiresAt   time.Time `json:"expires_at"`
	TimeoutSec  int       `json:"timeout_sec"`
}

// ApprovalResponse captures the user's decision from the desktop UI.
type ApprovalResponse struct {
	Approved        bool   `json:"approved"`
	ModifiedCommand string `json:"modified_command"`
	Note            string `json:"note"`
	TimedOut        bool   `json:"timed_out"`
}

type pendingEntry struct {
	req ApprovalRequest
	ch  chan ApprovalResponse
}

// Queue manages in-flight human approval prompts backed by Go channels.
type Queue struct {
	mu      sync.Mutex
	pending map[string]*pendingEntry
}

// NewQueue creates a new approval queue.
func NewQueue() *Queue {
	return &Queue{
		pending: make(map[string]*pendingEntry),
	}
}

// Request registers an approval prompt, invokes onEmit, and blocks until resolved, timed out, or canceled.
func (q *Queue) Request(ctx context.Context, req ApprovalRequest, timeout time.Duration, onEmit func(ApprovalRequest)) ApprovalResponse {
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	now := time.Now().UTC()
	req.CreatedAt = now
	req.ExpiresAt = now.Add(timeout)
	req.TimeoutSec = int(timeout.Seconds())

	entry := &pendingEntry{
		req: req,
		ch:  make(chan ApprovalResponse, 1),
	}

	q.mu.Lock()
	q.pending[req.ID] = entry
	q.mu.Unlock()

	if onEmit != nil {
		onEmit(req)
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	defer func() {
		q.mu.Lock()
		delete(q.pending, req.ID)
		q.mu.Unlock()
	}()

	select {
	case resp := <-entry.ch:
		return resp
	case <-timer.C:
		return ApprovalResponse{
			Approved: false,
			TimedOut: true,
			Note:     "approval timed out waiting for user confirmation",
		}
	case <-ctx.Done():
		return ApprovalResponse{
			Approved: false,
			Note:     "request canceled: " + ctx.Err().Error(),
		}
	}
}

// Resolve delivers a user decision for a pending approval request.
func (q *Queue) Resolve(approvalID string, resp ApprovalResponse) error {
	q.mu.Lock()
	entry, ok := q.pending[approvalID]
	if ok {
		delete(q.pending, approvalID)
	}
	q.mu.Unlock()

	if !ok {
		return ErrApprovalNotFound
	}
	select {
	case entry.ch <- resp:
	default:
	}
	return nil
}

// ListPending returns a snapshot of all currently waiting approval requests.
func (q *Queue) ListPending() []ApprovalRequest {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]ApprovalRequest, 0, len(q.pending))
	for _, entry := range q.pending {
		out = append(out, entry.req)
	}
	return out
}
