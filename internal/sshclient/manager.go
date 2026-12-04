package sshclient

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const maxOutputBytes = 64 * 1024

var (
	ErrSessionNotFound = errors.New("ssh session not found or already closed")
	ErrSessionExpired  = errors.New("ssh session has expired")
)

// ConnectConfig defines SSH connection parameters after decryption.
type ConnectConfig struct {
	Host       string
	Port       int
	Username   string
	AuthType   string // "password" or "key"
	Secret     string // password or PEM private key
	Passphrase string // optional key passphrase
}

// ActiveSession summarizes a currently open SSH session.
type ActiveSession struct {
	SessionID       string    `json:"session_id"`
	HostID          string    `json:"host_id"`
	HostAlias       string    `json:"host_alias"`
	PolicyProfileID string    `json:"policy_profile_id"`
	PolicyName      string    `json:"policy_name"`
	StrictReadonly  bool      `json:"strict_readonly"`
	AutoAllowAll    bool      `json:"auto_allow_all"`
	ApprovalTimeout int       `json:"approval_timeout"`
	CreatedAt       time.Time `json:"created_at"`
	ExpiresAt       time.Time `json:"expires_at"`
	CommandCount    int       `json:"command_count"`
}

// ExecResult captures command execution output and metadata.
type ExecResult struct {
	ExitCode   int
	Stdout     string
	Stderr     string
	DurationMs int64
	Truncated  bool
}

type sessionEntry struct {
	meta   ActiveSession
	client *ssh.Client
}

// Manager maintains active SSH client connections keyed by session_id.
type Manager struct {
	mu       sync.RWMutex
	sessions map[string]*sessionEntry
}

// NewManager creates an empty SSH session pool.
func NewManager() *Manager {
	return &Manager{
		sessions: make(map[string]*sessionEntry),
	}
}

func buildClientConfig(cfg ConnectConfig) (*ssh.ClientConfig, error) {
	if strings.TrimSpace(cfg.Host) == "" || strings.TrimSpace(cfg.Username) == "" {
		return nil, errors.New("host and username are required")
	}

	var authMethods []ssh.AuthMethod
	switch cfg.AuthType {
	case "key":
		var signer ssh.Signer
		var err error
		if cfg.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(cfg.Secret), []byte(cfg.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(cfg.Secret))
		}
		if err != nil {
			return nil, fmt.Errorf("parse private key: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	default:
		authMethods = append(authMethods, ssh.Password(cfg.Secret))
	}

	return &ssh.ClientConfig{
		User: cfg.Username,
		Auth: authMethods,
		// TODO(phase2): replace InsecureIgnoreHostKey with local known_hosts verification.
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         15 * time.Second,
	}, nil
}

// TestConnection validates SSH connectivity and authentication without keeping the session open.
func TestConnection(cfg ConnectConfig) error {
	sshCfg, err := buildClientConfig(cfg)
	if err != nil {
		return err
	}
	port := cfg.Port
	if port <= 0 {
		port = 22
	}
	addr := net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", port))
	client, err := ssh.Dial("tcp", addr, sshCfg)
	if err != nil {
		return err
	}
	return client.Close()
}

// Open dials an SSH connection and registers it under sessionID.
func (m *Manager) Open(meta ActiveSession, cfg ConnectConfig) error {
	sshCfg, err := buildClientConfig(cfg)
	if err != nil {
		return err
	}
	port := cfg.Port
	if port <= 0 {
		port = 22
	}
	addr := net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", port))
	client, err := ssh.Dial("tcp", addr, sshCfg)
	if err != nil {
		return fmt.Errorf("ssh dial %s: %w", addr, err)
	}

	m.mu.Lock()
	m.sessions[meta.SessionID] = &sessionEntry{
		meta:   meta,
		client: client,
	}
	m.mu.Unlock()
	return nil
}

// Get returns active session metadata if present and not expired.
func (m *Manager) Get(sessionID string) (ActiveSession, error) {
	m.mu.RLock()
	entry, ok := m.sessions[sessionID]
	if !ok {
		m.mu.RUnlock()
		return ActiveSession{}, ErrSessionNotFound
	}
	meta := entry.meta
	m.mu.RUnlock()

	if !meta.ExpiresAt.IsZero() && time.Now().UTC().After(meta.ExpiresAt) {
		_ = m.Close(sessionID)
		return ActiveSession{}, ErrSessionExpired
	}
	return meta, nil
}

// Execute runs a single non-interactive command over a fresh SSH session channel.
func (m *Manager) Execute(ctx context.Context, sessionID, command string, timeout time.Duration) (ExecResult, error) {
	if timeout <= 0 {
		timeout = 60 * time.Second
	}

	m.mu.RLock()
	entry, ok := m.sessions[sessionID]
	if !ok {
		m.mu.RUnlock()
		return ExecResult{}, ErrSessionNotFound
	}
	client := entry.client
	expiresAt := entry.meta.ExpiresAt
	m.mu.RUnlock()

	if !expiresAt.IsZero() && time.Now().UTC().After(expiresAt) {
		_ = m.Close(sessionID)
		return ExecResult{}, ErrSessionExpired
	}

	sess, err := client.NewSession()
	if err != nil {
		return ExecResult{}, fmt.Errorf("new ssh session: %w", err)
	}
	defer sess.Close()

	var stdoutBuf, stderrBuf bytes.Buffer
	sess.Stdout = &stdoutBuf
	sess.Stderr = &stderrBuf

	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	errCh := make(chan error, 1)
	go func() {
		errCh <- sess.Run(command)
	}()

	var runErr error
	select {
	case runErr = <-errCh:
	case <-execCtx.Done():
		_ = sess.Signal(ssh.SIGKILL)
		_ = sess.Close()
		runErr = execCtx.Err()
	}
	durationMs := time.Since(start).Milliseconds()

	exitCode := 0
	if runErr != nil {
		var exitErr *ssh.ExitError
		if errors.As(runErr, &exitErr) {
			exitCode = exitErr.ExitStatus()
		} else {
			return ExecResult{
				ExitCode:   -1,
				Stdout:     truncateOutput(stdoutBuf.String()),
				Stderr:     truncateOutput(stderrBuf.String()),
				DurationMs: durationMs,
			}, runErr
		}
	}

	m.mu.Lock()
	if e, exists := m.sessions[sessionID]; exists {
		e.meta.CommandCount++
	}
	m.mu.Unlock()

	outStr := stdoutBuf.String()
	errStr := stderrBuf.String()
	truncated := len(outStr) > maxOutputBytes || len(errStr) > maxOutputBytes

	return ExecResult{
		ExitCode:   exitCode,
		Stdout:     truncateOutput(outStr),
		Stderr:     truncateOutput(errStr),
		DurationMs: durationMs,
		Truncated:  truncated,
	}, nil
}

// IncrementCommandCount bumps the in-memory command counter (e.g., for blocked/rejected commands).
func (m *Manager) IncrementCommandCount(sessionID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.sessions[sessionID]; ok {
		e.meta.CommandCount++
	}
}

// Close closes and removes an active SSH session.
func (m *Manager) Close(sessionID string) error {
	m.mu.Lock()
	entry, ok := m.sessions[sessionID]
	if ok {
		delete(m.sessions, sessionID)
	}
	m.mu.Unlock()

	if !ok {
		return ErrSessionNotFound
	}
	return entry.client.Close()
}

// CloseAll terminates every active SSH session (called on app shutdown).
func (m *Manager) CloseAll() {
	m.mu.Lock()
	entries := make([]*sessionEntry, 0, len(m.sessions))
	for id, entry := range m.sessions {
		entries = append(entries, entry)
		delete(m.sessions, id)
	}
	m.mu.Unlock()

	for _, entry := range entries {
		_ = entry.client.Close()
	}
}

// ListActive returns all unexpired active sessions.
func (m *Manager) ListActive() []ActiveSession {
	now := time.Now().UTC()
	var expiredIDs []string

	m.mu.RLock()
	out := make([]ActiveSession, 0, len(m.sessions))
	for id, entry := range m.sessions {
		if !entry.meta.ExpiresAt.IsZero() && now.After(entry.meta.ExpiresAt) {
			expiredIDs = append(expiredIDs, id)
			continue
		}
		out = append(out, entry.meta)
	}
	m.mu.RUnlock()

	for _, id := range expiredIDs {
		_ = m.Close(id)
	}
	return out
}

func truncateOutput(s string) string {
	if len(s) <= maxOutputBytes {
		return s
	}
	tail := s[len(s)-maxOutputBytes:]
	return fmt.Sprintf("[output truncated: kept last %d of %d bytes]\n%s", maxOutputBytes, len(s), tail)
}
