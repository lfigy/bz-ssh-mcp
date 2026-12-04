package ticket

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"
)

var (
	ErrTokenInvalid = errors.New("session token is invalid, expired, or already used")
)

// IssuedTicket represents a newly created one-time session authorization token.
type IssuedTicket struct {
	Token           string    `json:"token"`
	TokenHash       string    `json:"token_hash"`
	HostID          string    `json:"host_id"`
	HostAlias       string    `json:"host_alias"`
	PolicyProfileID string    `json:"policy_profile_id"`
	PolicyName      string    `json:"policy_name"`
	CreatedAt       time.Time `json:"created_at"`
	ExpiresAt       time.Time `json:"expires_at"`
	SessionTTLSec   int       `json:"session_ttl_sec"`
}

// RedeemedTicket holds the target session details after consuming a one-time token.
type RedeemedTicket struct {
	TokenHash       string
	HostID          string
	HostAlias       string
	PolicyProfileID string
	PolicyName      string
	SessionTTL      time.Duration
}

type storedTicket struct {
	HostID          string
	HostAlias       string
	PolicyProfileID string
	PolicyName      string
	CreatedAt       time.Time
	ExpiresAt       time.Time
	SessionTTL      time.Duration
}

// Manager issues and redeems single-use high-entropy session tokens in memory.
type Manager struct {
	mu      sync.Mutex
	tickets map[string]storedTicket // keyed by SHA-256 hex of raw token
}

// NewManager creates an empty one-time token manager.
func NewManager() *Manager {
	return &Manager{
		tickets: make(map[string]storedTicket),
	}
}

// Issue creates a new single-use token valid for tokenTTL.
func (m *Manager) Issue(hostID, hostAlias, policyProfileID, policyName string, tokenTTL, sessionTTL time.Duration) (IssuedTicket, error) {
	if strings.TrimSpace(hostID) == "" {
		return IssuedTicket{}, errors.New("host_id is required")
	}
	if tokenTTL <= 0 {
		tokenTTL = 5 * time.Minute
	}
	if sessionTTL <= 0 {
		sessionTTL = 30 * time.Minute
	}

	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		return IssuedTicket{}, err
	}
	rawToken := "bzssh_" + hex.EncodeToString(rawBytes)
	tokenHash := HashToken(rawToken)

	now := time.Now().UTC()
	expiresAt := now.Add(tokenTTL)

	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupExpiredLocked(now)
	m.tickets[tokenHash] = storedTicket{
		HostID:          hostID,
		HostAlias:       hostAlias,
		PolicyProfileID: policyProfileID,
		PolicyName:      policyName,
		CreatedAt:       now,
		ExpiresAt:       expiresAt,
		SessionTTL:      sessionTTL,
	}

	return IssuedTicket{
		Token:           rawToken,
		TokenHash:       tokenHash,
		HostID:          hostID,
		HostAlias:       hostAlias,
		PolicyProfileID: policyProfileID,
		PolicyName:      policyName,
		CreatedAt:       now,
		ExpiresAt:       expiresAt,
		SessionTTLSec:   int(sessionTTL.Seconds()),
	}, nil
}

// Redeem validates and immediately consumes a one-time token.
func (m *Manager) Redeem(rawToken string) (RedeemedTicket, error) {
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		return RedeemedTicket{}, ErrTokenInvalid
	}
	tokenHash := HashToken(trimmed)
	now := time.Now().UTC()

	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupExpiredLocked(now)

	entry, ok := m.tickets[tokenHash]
	if !ok {
		return RedeemedTicket{}, ErrTokenInvalid
	}
	// Single-use: remove immediately upon lookup.
	delete(m.tickets, tokenHash)

	if now.After(entry.ExpiresAt) {
		return RedeemedTicket{}, ErrTokenInvalid
	}

	return RedeemedTicket{
		TokenHash:       tokenHash,
		HostID:          entry.HostID,
		HostAlias:       entry.HostAlias,
		PolicyProfileID: entry.PolicyProfileID,
		PolicyName:      entry.PolicyName,
		SessionTTL:      entry.SessionTTL,
	}, nil
}

// Revoke deletes a pending unredeemed ticket by its hash.
func (m *Manager) Revoke(tokenHash string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.tickets, tokenHash)
}

// PendingCount returns the number of unexpired, unredeemed tickets.
func (m *Manager) PendingCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupExpiredLocked(time.Now().UTC())
	return len(m.tickets)
}

func (m *Manager) cleanupExpiredLocked(now time.Time) {
	for k, v := range m.tickets {
		if now.After(v.ExpiresAt) {
			delete(m.tickets, k)
		}
	}
}

// HashToken returns the SHA-256 hex digest of a raw token.
func HashToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}
