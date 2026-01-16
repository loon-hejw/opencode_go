// Package storage provides data persistence
package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Storage defines the storage interface
type Storage interface {
	// Read reads data from storage
	Read(ctx context.Context, path []string) ([]byte, error)

	// Write writes data to storage
	Write(ctx context.Context, path []string, data []byte) error

	// Update atomically updates data using an editor function
	Update(ctx context.Context, path []string, editor func([]byte) ([]byte, error)) error

	// List lists items at a path
	List(ctx context.Context, path []string) ([]string, error)

	// Remove removes data at a path
	Remove(ctx context.Context, path []string) error

	// Exists checks if data exists at a path
	Exists(ctx context.Context, path []string) (bool, error)

	// ReadJSON reads and unmarshals JSON data
	ReadJSON(ctx context.Context, path []string, v interface{}) error

	// WriteJSON marshals and writes JSON data
	WriteJSON(ctx context.Context, path []string, v interface{}) error

	// UpdateJSON atomically updates JSON data
	UpdateJSON(ctx context.Context, path []string, v interface{}, editor func() error) error
}

// FileStorage implements Storage using the filesystem
type FileStorage struct {
	basePath string
	mu       sync.RWMutex
	locks    map[string]*sync.RWMutex
	locksMu  sync.Mutex
}

// NewFileStorage creates a new file-based storage
func NewFileStorage(basePath string) *FileStorage {
	return &FileStorage{
		basePath: basePath,
		locks:    make(map[string]*sync.RWMutex),
	}
}

// getPath converts path segments to a filesystem path
func (s *FileStorage) getPath(path []string) string {
	parts := append([]string{s.basePath}, path...)
	return filepath.Join(parts...) + ".json"
}

// getDirPath converts path segments to a directory path
func (s *FileStorage) getDirPath(path []string) string {
	parts := append([]string{s.basePath}, path...)
	return filepath.Join(parts...)
}

// getLock returns a lock for the given path
func (s *FileStorage) getLock(path string) *sync.RWMutex {
	s.locksMu.Lock()
	defer s.locksMu.Unlock()

	if lock, ok := s.locks[path]; ok {
		return lock
	}

	lock := &sync.RWMutex{}
	s.locks[path] = lock
	return lock
}

// Read reads data from storage
func (s *FileStorage) Read(ctx context.Context, path []string) ([]byte, error) {
	filePath := s.getPath(path)
	lock := s.getLock(filePath)

	lock.RLock()
	defer lock.RUnlock()

	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("storage: read failed: %w", err)
	}

	return data, nil
}

// Write writes data to storage
func (s *FileStorage) Write(ctx context.Context, path []string, data []byte) error {
	filePath := s.getPath(path)
	lock := s.getLock(filePath)

	lock.Lock()
	defer lock.Unlock()

	// Ensure directory exists
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("storage: create dir failed: %w", err)
	}

	if err := os.WriteFile(filePath, data, 0644); err != nil {
		return fmt.Errorf("storage: write failed: %w", err)
	}

	return nil
}

// Update atomically updates data using an editor function
func (s *FileStorage) Update(ctx context.Context, path []string, editor func([]byte) ([]byte, error)) error {
	filePath := s.getPath(path)
	lock := s.getLock(filePath)

	lock.Lock()
	defer lock.Unlock()

	// Ensure directory exists
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("storage: create dir failed: %w", err)
	}

	// Read existing data
	var data []byte
	var err error
	data, err = os.ReadFile(filePath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("storage: read failed: %w", err)
	}

	// Apply editor
	newData, err := editor(data)
	if err != nil {
		return err
	}

	// Write back
	if err := os.WriteFile(filePath, newData, 0644); err != nil {
		return fmt.Errorf("storage: write failed: %w", err)
	}

	return nil
}

// List lists items at a path
func (s *FileStorage) List(ctx context.Context, path []string) ([]string, error) {
	dirPath := s.getDirPath(path)

	entries, err := os.ReadDir(dirPath)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, fmt.Errorf("storage: list failed: %w", err)
	}

	var items []string
	for _, entry := range entries {
		name := entry.Name()
		// Remove .json extension if present
		if filepath.Ext(name) == ".json" {
			name = name[:len(name)-5]
		}
		items = append(items, name)
	}

	return items, nil
}

// Remove removes data at a path
func (s *FileStorage) Remove(ctx context.Context, path []string) error {
	filePath := s.getPath(path)
	lock := s.getLock(filePath)

	lock.Lock()
	defer lock.Unlock()

	// Try to remove as file first
	err := os.Remove(filePath)
	if err == nil {
		return nil
	}

	if !os.IsNotExist(err) {
		// Try as directory
		dirPath := s.getDirPath(path)
		if err := os.RemoveAll(dirPath); err != nil {
			return fmt.Errorf("storage: remove failed: %w", err)
		}
	}

	return nil
}

// Exists checks if data exists at a path
func (s *FileStorage) Exists(ctx context.Context, path []string) (bool, error) {
	filePath := s.getPath(path)

	_, err := os.Stat(filePath)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		// Check if directory exists
		dirPath := s.getDirPath(path)
		_, err = os.Stat(dirPath)
		if err == nil {
			return true, nil
		}
		if os.IsNotExist(err) {
			return false, nil
		}
	}
	return false, fmt.Errorf("storage: stat failed: %w", err)
}

// ReadJSON reads and unmarshals JSON data
func (s *FileStorage) ReadJSON(ctx context.Context, path []string, v interface{}) error {
	data, err := s.Read(ctx, path)
	if err != nil {
		return err
	}

	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("storage: unmarshal failed: %w", err)
	}

	return nil
}

// WriteJSON marshals and writes JSON data
func (s *FileStorage) WriteJSON(ctx context.Context, path []string, v interface{}) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("storage: marshal failed: %w", err)
	}

	return s.Write(ctx, path, data)
}

// UpdateJSON atomically updates JSON data
func (s *FileStorage) UpdateJSON(ctx context.Context, path []string, v interface{}, editor func() error) error {
	return s.Update(ctx, path, func(data []byte) ([]byte, error) {
		// Unmarshal existing data if present
		if len(data) > 0 {
			if err := json.Unmarshal(data, v); err != nil {
				return nil, fmt.Errorf("storage: unmarshal failed: %w", err)
			}
		}

		// Apply editor
		if err := editor(); err != nil {
			return nil, err
		}

		// Marshal back
		return json.MarshalIndent(v, "", "  ")
	})
}

// ErrNotFound is returned when data is not found
var ErrNotFound = fmt.Errorf("storage: not found")

// Global storage instance
var globalStorage *FileStorage
var globalStorageOnce sync.Once

// Global returns the global storage instance
func Global() *FileStorage {
	globalStorageOnce.Do(func() {
		// Default to ~/.opencode/storage
		home, _ := os.UserHomeDir()
		basePath := filepath.Join(home, ".opencode", "storage")
		globalStorage = NewFileStorage(basePath)
	})
	return globalStorage
}

// SetGlobal sets the global storage instance
func SetGlobal(s *FileStorage) {
	globalStorage = s
}

// New creates a new FileStorage (alias for NewFileStorage)
func New(basePath string) *FileStorage {
	return NewFileStorage(basePath)
}

// EnsureDir ensures a directory exists
func (s *FileStorage) EnsureDir(ctx context.Context, subPath string) error {
	dir := s.basePath
	if subPath != "" {
		dir = filepath.Join(s.basePath, subPath)
	}
	return os.MkdirAll(dir, 0755)
}
