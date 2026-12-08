package agentcore

import (
	"context"
	"encoding/json"
	"net"
	"time"

	"github.com/google/uuid"
)

// IPCRequest is exchanged with PAM / Credential Provider over local socket.
type IPCRequest struct {
	Action   string `json:"action"` // approve | breakglass_record | health
	Username string `json:"username"`
	Domain   string `json:"domain"`
	AuthType string `json:"auth_type"`
	SourceIP string `json:"source_ip"`
}

type IPCResponse struct {
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

type IPCServer struct {
	Client      *Client
	BreakGlass  *BreakGlassStore
	BreakGlassUser string // local emergency username; bypasses Approval
}

func (s *IPCServer) HandleConn(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Minute))
	dec := json.NewDecoder(conn)
	enc := json.NewEncoder(conn)
	var req IPCRequest
	if err := dec.Decode(&req); err != nil {
		_ = enc.Encode(IPCResponse{Status: "ERROR", Message: "bad request"})
		return
	}
	switch req.Action {
	case "health":
		_ = enc.Encode(IPCResponse{Status: "OK"})
	case "breakglass_record":
		_, err := s.BreakGlass.Record(req.Username, req.AuthType, "success")
		if err != nil {
			_ = enc.Encode(IPCResponse{Status: "ERROR", Message: err.Error()})
			return
		}
		_ = enc.Encode(IPCResponse{Status: "OK"})
	case "approve":
		if s.BreakGlassUser != "" && equalFold(req.Username, s.BreakGlassUser) {
			_, _ = s.BreakGlass.Record(req.Username, req.AuthType, "BREAK_GLASS_LOGIN")
			_ = enc.Encode(IPCResponse{Status: "APPROVED", Message: "break-glass"})
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		session := uuid.NewString()
		res, err := s.Client.RequestApproval(ctx, session, req.AuthType, req.SourceIP, req.Username, req.Domain)
		if err != nil {
			_ = enc.Encode(IPCResponse{Status: "ERROR", Message: err.Error()})
			return
		}
		// Fail closed: only APPROVED allows login
		if res.Status != "APPROVED" {
			if res.Status == "TIMEOUT" || res.Status == "ERROR" {
				_ = enc.Encode(IPCResponse{Status: res.Status})
				return
			}
			_ = enc.Encode(IPCResponse{Status: res.Status})
			return
		}
		_ = enc.Encode(IPCResponse{Status: "APPROVED"})
	default:
		_ = enc.Encode(IPCResponse{Status: "ERROR", Message: "unknown action"})
	}
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		// still use simple compare lower
	}
	for i := 0; i < len(a) && i < len(b); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return len(a) == len(b)
}
