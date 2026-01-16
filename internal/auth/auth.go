// Package auth provides authentication management
package auth

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Type represents the type of authentication
type Type string

const (
	TypeAPI      Type = "api"
	TypeOAuth    Type = "oauth"
	TypeWellKnown Type = "wellknown"
)

// Info represents authentication information
type Info interface {
	AuthType() Type
	IsValid() bool
}

// APIKeyAuth represents API key authentication
type APIKeyAuth struct {
	Key string `json:"key"`
}

func (a *APIKeyAuth) AuthType() Type { return TypeAPI }
func (a *APIKeyAuth) IsValid() bool  { return a.Key != "" }

// MarshalJSON implements json.Marshaler
func (a *APIKeyAuth) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type": TypeAPI,
		"key":  a.Key,
	})
}

// OAuthAuth represents OAuth authentication
type OAuthAuth struct {
	AccessToken  string    `json:"access"`
	RefreshToken string    `json:"refresh"`
	ExpiresAt    time.Time `json:"expires"`
	AccountID    string    `json:"accountId,omitempty"`
	EnterpriseURL string   `json:"enterpriseUrl,omitempty"`
}

func (o *OAuthAuth) AuthType() Type { return TypeOAuth }
func (o *OAuthAuth) IsValid() bool  { return o.AccessToken != "" && time.Now().Before(o.ExpiresAt) }
func (o *OAuthAuth) IsExpired() bool { return time.Now().After(o.ExpiresAt) }

// MarshalJSON implements json.Marshaler
func (o *OAuthAuth) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":          TypeOAuth,
		"access":        o.AccessToken,
		"refresh":       o.RefreshToken,
		"expires":       o.ExpiresAt.Unix(),
		"accountId":     o.AccountID,
		"enterpriseUrl": o.EnterpriseURL,
	})
}

// WellKnownAuth represents well-known configuration authentication
type WellKnownAuth struct {
	Key   string `json:"key"`
	Token string `json:"token"`
}

func (w *WellKnownAuth) AuthType() Type { return TypeWellKnown }
func (w *WellKnownAuth) IsValid() bool  { return w.Token != "" }

// MarshalJSON implements json.Marshaler
func (w *WellKnownAuth) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string]interface{}{
		"type":  TypeWellKnown,
		"key":   w.Key,
		"token": w.Token,
	})
}

// Store manages authentication storage
type Store struct {
	mu       sync.RWMutex
	filepath string
	cache    map[string]Info
}

// NewStore creates a new auth store
func NewStore(basePath string) *Store {
	return &Store{
		filepath: filepath.Join(basePath, "auth.json"),
		cache:    make(map[string]Info),
	}
}

// Get retrieves authentication for a provider
func (s *Store) Get(providerID string) (Info, error) {
	s.mu.RLock()
	if auth, ok := s.cache[providerID]; ok {
		s.mu.RUnlock()
		return auth, nil
	}
	s.mu.RUnlock()

	// Load from file
	if err := s.load(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cache[providerID], nil
}

// Set stores authentication for a provider
func (s *Store) Set(providerID string, auth Info) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Load existing data
	s.loadLocked()

	s.cache[providerID] = auth
	return s.saveLocked()
}

// Delete removes authentication for a provider
func (s *Store) Delete(providerID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.loadLocked()
	delete(s.cache, providerID)
	return s.saveLocked()
}

// All returns all stored authentications
func (s *Store) All() (map[string]Info, error) {
	if err := s.load(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	result := make(map[string]Info, len(s.cache))
	for k, v := range s.cache {
		result[k] = v
	}
	return result, nil
}

// load loads authentication data from file
func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

func (s *Store) loadLocked() error {
	data, err := os.ReadFile(s.filepath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to read auth file: %w", err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("failed to parse auth file: %w", err)
	}

	for providerID, authData := range raw {
		auth, err := parseAuthInfo(authData)
		if err != nil {
			continue // Skip invalid entries
		}
		s.cache[providerID] = auth
	}

	return nil
}

// saveLocked saves authentication data to file (must hold lock)
func (s *Store) saveLocked() error {
	// Ensure directory exists
	dir := filepath.Dir(s.filepath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("failed to create auth directory: %w", err)
	}

	data, err := json.MarshalIndent(s.cache, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal auth data: %w", err)
	}

	// Write with restricted permissions
	if err := os.WriteFile(s.filepath, data, 0600); err != nil {
		return fmt.Errorf("failed to write auth file: %w", err)
	}

	return nil
}

// parseAuthInfo parses raw JSON into an Info type
func parseAuthInfo(data []byte) (Info, error) {
	var typeInfo struct {
		Type Type `json:"type"`
	}
	if err := json.Unmarshal(data, &typeInfo); err != nil {
		return nil, err
	}

	switch typeInfo.Type {
	case TypeAPI:
		var auth struct {
			Key string `json:"key"`
		}
		if err := json.Unmarshal(data, &auth); err != nil {
			return nil, err
		}
		return &APIKeyAuth{Key: auth.Key}, nil

	case TypeOAuth:
		var auth struct {
			Access        string `json:"access"`
			Refresh       string `json:"refresh"`
			Expires       int64  `json:"expires"`
			AccountID     string `json:"accountId"`
			EnterpriseURL string `json:"enterpriseUrl"`
		}
		if err := json.Unmarshal(data, &auth); err != nil {
			return nil, err
		}
		return &OAuthAuth{
			AccessToken:   auth.Access,
			RefreshToken:  auth.Refresh,
			ExpiresAt:     time.Unix(auth.Expires, 0),
			AccountID:     auth.AccountID,
			EnterpriseURL: auth.EnterpriseURL,
		}, nil

	case TypeWellKnown:
		var auth struct {
			Key   string `json:"key"`
			Token string `json:"token"`
		}
		if err := json.Unmarshal(data, &auth); err != nil {
			return nil, err
		}
		return &WellKnownAuth{
			Key:   auth.Key,
			Token: auth.Token,
		}, nil
	}

	return nil, fmt.Errorf("unknown auth type: %s", typeInfo.Type)
}

// Global store instance
var (
	globalStore     *Store
	globalStoreOnce sync.Once
)

// Global returns the global auth store
func Global() *Store {
	globalStoreOnce.Do(func() {
		homeDir, _ := os.UserHomeDir()
		globalStore = NewStore(filepath.Join(homeDir, ".opencode", "data"))
	})
	return globalStore
}

// SetAPIKey is a convenience function to set an API key
func SetAPIKey(providerID, apiKey string) error {
	return Global().Set(providerID, &APIKeyAuth{Key: apiKey})
}

// GetAPIKey is a convenience function to get an API key
func GetAPIKey(providerID string) (string, error) {
	info, err := Global().Get(providerID)
	if err != nil {
		return "", err
	}
	if info == nil {
		return "", nil
	}
	if apiAuth, ok := info.(*APIKeyAuth); ok {
		return apiAuth.Key, nil
	}
	return "", fmt.Errorf("auth for %s is not an API key", providerID)
}
