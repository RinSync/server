package apps

import (
 "errors"
 "net/url"
 "strings"
 "sync"
)

var ErrDenied = errors.New("application action denied")
var ErrConflict = errors.New("installation already exists")
var ErrInvalid = errors.New("invalid installation")

type Installation struct {
 ID string
 Community string
 Application string
 Scopes []string
 Epoch uint64
 Revoked bool
}

type Store struct {
 mu sync.RWMutex
 installations map[string]Installation
}

func NewStore() *Store { return &Store{installations: make(map[string]Installation)} }

func validResource(s string) bool {
 u, err := url.Parse(s)
 return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil &&
 u.Path != "" && u.Path != "/" && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && !strings.ContainsAny(s, "#?")
}

func validScope(s string) bool {
 switch s {
 case "messages.read", "messages.write", "commands.receive", "voice.connect":
  return true
 default:
  return false
 }
}

// Install must be called only after the community authority authenticates an
// administrator and verifies the remote application manifest. This store is
// an in-memory domain component, not an externally accessible API.
func (s *Store) Install(id, community, application string, scopes []string) (Installation, error) {
 if !validResource(id) || !validResource(community) || !validResource(application) || len(scopes)==0 { return Installation{}, ErrInvalid }
 seen := make(map[string]bool)
 for _, scope := range scopes {
  if !validScope(scope) || seen[scope] { return Installation{}, ErrInvalid }
  seen[scope] = true
 }
 i := Installation{ID:id, Community:community, Application:application, Scopes:append([]string(nil), scopes...), Epoch:1}
 s.mu.Lock()
 defer s.mu.Unlock()
 if _, exists := s.installations[id]; exists { return Installation{}, ErrConflict }
 s.installations[id] = i
 i.Scopes = append([]string(nil), i.Scopes...)
 return i,nil
}

// Authorize checks an already authenticated application identity and grant epoch.
// Callers must enforce channel-level permissions separately.
func (s *Store) Authorize(id, community, application, scope string, epoch uint64) error {
 s.mu.RLock()
 defer s.mu.RUnlock()
 i, exists := s.installations[id]
 if !exists || i.Revoked || i.Community != community || i.Application != application || i.Epoch != epoch { return ErrDenied }
 for _, v := range i.Scopes { if v == scope { return nil } }
 return ErrDenied
}

// Revoke must be called by the authenticated community authority.
func (s *Store) Revoke(id, community string) error {
 s.mu.Lock()
 defer s.mu.Unlock()
 i, exists := s.installations[id]
 if !exists || i.Community != community { return ErrDenied }
 if !i.Revoked { i.Revoked=true; i.Epoch++; s.installations[id]=i }
 return nil
}
