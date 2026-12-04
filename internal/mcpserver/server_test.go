package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bzsshmcp/internal/approval"
	"bzsshmcp/internal/audit"
	"bzsshmcp/internal/sshclient"
	"bzsshmcp/internal/ticket"
)

func postMCP(t *testing.T, url, sessionHeader string, payload map[string]any) (int, http.Header, string) {
	t.Helper()
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if sessionHeader != "" {
		req.Header.Set("Mcp-Session-Id", sessionHeader)
	}

	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatalf("http post %s: %v", url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(raw)
}

func TestStreamableHTTPInitializeToolsListAndInvalidToken(t *testing.T) {
	store, err := audit.Open(filepath.Join(t.TempDir(), "mcp.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	srv := New(Deps{
		Store:         store,
		Tickets:       ticket.NewManager(),
		Approvals:     approval.NewQueue(),
		SSH:           sshclient.NewManager(),
		DecryptSecret: func(s string) (string, error) { return s, nil },
	})

	addr, err := srv.Start("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer func() {
		_ = srv.Shutdown(context.Background())
	}()

	endpoint := "http://" + addr + "/mcp"

	// 1. Initialize
	status, hdr, body := postMCP(t, endpoint, "", map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]any{},
			"clientInfo": map[string]any{
				"name":    "bzssh-test-client",
				"version": "1.0.0",
			},
		},
	})
	if status != http.StatusOK {
		t.Fatalf("initialize status=%d body=%s", status, body)
	}
	if !strings.Contains(body, "BzSSHMCP") {
		t.Fatalf("initialize response missing BzSSHMCP server name: %s", body)
	}
	mcpSess := hdr.Get("Mcp-Session-Id")

	// 2. notifications/initialized
	status, _, body = postMCP(t, endpoint, mcpSess, map[string]any{
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	})
	if status != http.StatusOK && status != http.StatusAccepted {
		t.Fatalf("initialized notification status=%d body=%s", status, body)
	}

	// 3. tools/list
	status, _, body = postMCP(t, endpoint, mcpSess, map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
		"params":  map[string]any{},
	})
	if status != http.StatusOK {
		t.Fatalf("tools/list status=%d body=%s", status, body)
	}
	for _, toolName := range []string{"open_session", "execute_command", "get_session_status", "close_session"} {
		if !strings.Contains(body, toolName) {
			t.Fatalf("tools/list missing %q in body: %s", toolName, body)
		}
	}
	if strings.Contains(body, "list_active_sessions") {
		t.Fatalf("tools/list should not expose list_active_sessions: %s", body)
	}

	// 4. Call get_session_status for an unknown session_id -> valid=false, closed_or_not_found
	status, _, body = postMCP(t, endpoint, mcpSess, map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "get_session_status",
			"arguments": map[string]any{
				"session_id": "sess_unknown_000",
			},
		},
	})
	if status != http.StatusOK {
		t.Fatalf("get_session_status status=%d body=%s", status, body)
	}
	if !strings.Contains(body, "closed_or_not_found") || (!strings.Contains(body, `"valid": false`) && !strings.Contains(body, `\"valid\": false`)) {
		t.Fatalf("expected valid=false closed_or_not_found, got: %s", body)
	}

	// 5. Call open_session with invalid token -> clean tool error
	status, _, body = postMCP(t, endpoint, mcpSess, map[string]any{
		"jsonrpc": "2.0",
		"id":      4,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "open_session",
			"arguments": map[string]any{
				"token": "bzssh_invalid_token_123",
			},
		},
	})
	if status != http.StatusOK {
		t.Fatalf("tools/call status=%d body=%s", status, body)
	}
	if !strings.Contains(body, `"isError":true`) || !strings.Contains(body, "invalid") {
		t.Fatalf("expected tool error for invalid token, got: %s", body)
	}
}

func TestServerRebindPort(t *testing.T) {
	store, err := audit.Open(filepath.Join(t.TempDir(), "rebind.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	srv := New(Deps{
		Store:         store,
		Tickets:       ticket.NewManager(),
		Approvals:     approval.NewQueue(),
		SSH:           sshclient.NewManager(),
		DecryptSecret: func(s string) (string, error) { return s, nil },
	})

	addr1, err := srv.Start("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer func() {
		_ = srv.Shutdown(context.Background())
	}()

	checkHealth := func(addr string) {
		t.Helper()
		resp, err := (&http.Client{Timeout: 3 * time.Second}).Get("http://" + addr + "/healthz")
		if err != nil {
			t.Fatalf("GET /healthz on %s failed: %v", addr, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /healthz on %s status=%d", addr, resp.StatusCode)
		}
	}
	checkHealth(addr1)

	busyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen busy port: %v", err)
	}
	defer busyLn.Close()

	if _, err := srv.Rebind(busyLn.Addr().String()); err == nil {
		t.Fatalf("expected Rebind to busy port to fail")
	}
	// Previous listener must remain active after failed rebind.
	checkHealth(addr1)

	addr2, err := srv.Rebind("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Rebind to new port failed: %v", err)
	}
	if addr2 == addr1 {
		t.Fatalf("expected new address different from %s", addr1)
	}
	checkHealth(addr2)

	status, _, body := postMCP(t, "http://"+addr2+"/mcp", "", map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]any{},
			"clientInfo": map[string]any{
				"name":    "bzssh-rebind-test",
				"version": "1.0.0",
			},
		},
	})
	if status != http.StatusOK || !strings.Contains(body, "BzSSHMCP") {
		t.Fatalf("initialize on rebound port failed: status=%d body=%s", status, body)
	}
}
