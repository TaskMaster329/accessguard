package agentcore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
)

type BreakGlassStore struct {
	path string
	mu   sync.Mutex
}

func NewBreakGlassStore(stateDir string) *BreakGlassStore {
	return &BreakGlassStore{path: filepath.Join(stateDir, "breakglass_events.jsonl")}
}

func (s *BreakGlassStore) Record(username, authType, result string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := uuid.NewString()
	ev := map[string]any{
		"local_event_id": id,
		"username":       username,
		"auth_type":      authType,
		"result":         result,
		"occurred_at":    time.Now().UTC(),
	}
	b, _ := json.Marshal(ev)
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return id, err
}

func (s *BreakGlassStore) Pending() ([]map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []map[string]any
	for _, line := range splitLines(b) {
		if len(line) == 0 {
			continue
		}
		var m map[string]any
		if json.Unmarshal(line, &m) == nil {
			out = append(out, m)
		}
	}
	return out, nil
}

func (s *BreakGlassStore) Ack(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	set := map[string]bool{}
	for _, id := range ids {
		set[id] = true
	}
	b, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var keep [][]byte
	for _, line := range splitLines(b) {
		var m map[string]any
		if json.Unmarshal(line, &m) != nil {
			continue
		}
		id, _ := m["local_event_id"].(string)
		if set[id] {
			continue
		}
		keep = append(keep, line)
	}
	tmp := s.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	for _, line := range keep {
		_, _ = f.Write(append(line, '\n'))
	}
	_ = f.Close()
	return os.Rename(tmp, s.path)
}

func splitLines(b []byte) [][]byte {
	var lines [][]byte
	start := 0
	for i, c := range b {
		if c == '\n' {
			lines = append(lines, b[start:i])
			start = i + 1
		}
	}
	if start < len(b) {
		lines = append(lines, b[start:])
	}
	return lines
}
