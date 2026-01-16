// Package filewatcher provides file system watching functionality
package filewatcher

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/opencode/internal/bus"
	"github.com/fsnotify/fsnotify"
)

// Event types for file watcher
const (
	EventFileUpdated = "file.watcher.updated"
)

// EventType represents the type of file event
type EventType string

const (
	EventAdd    EventType = "add"
	EventChange EventType = "change"
	EventUnlink EventType = "unlink"
)

// FileEvent represents a file change event
type FileEvent struct {
	Type      string    `json:"type"`
	File      string    `json:"file"`
	Event     EventType `json:"event"`
	Timestamp time.Time `json:"timestamp"`
}

// Watcher watches for file changes in a directory
type Watcher struct {
	mu sync.RWMutex

	// Root directory to watch
	root string

	// Git directory for VCS changes
	gitDir string

	// fsnotify watcher
	watcher *fsnotify.Watcher

	// Event bus
	eventBus *bus.EventBus

	// Ignore patterns
	ignorePatterns []string
	ignoreFolders  map[string]bool

	// Context for shutdown
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// Started flag
	started bool
}

// Options for creating a watcher
type Options struct {
	Root           string
	GitDir         string
	EventBus       *bus.EventBus
	IgnorePatterns []string
}

// DefaultIgnoreFolders returns default folders to ignore
func DefaultIgnoreFolders() map[string]bool {
	return map[string]bool{
		"node_modules":  true,
		".git":          true,
		".svn":          true,
		".hg":           true,
		".vscode":       true,
		".idea":         true,
		"dist":          true,
		"build":         true,
		"target":        true,
		".turbo":        true,
		"__pycache__":   true,
		".next":         true,
		".nuxt":         true,
		".output":       true,
		".cache":        true,
		".parcel-cache": true,
		"coverage":      true,
		".nyc_output":   true,
		"vendor":        true,
		".terraform":    true,
		".serverless":   true,
		".sst":          true,
		".amplify":      true,
	}
}

// DefaultIgnorePatterns returns default file patterns to ignore
func DefaultIgnorePatterns() []string {
	return []string{
		"*.swp",
		"*.swo",
		"*~",
		"*.pyc",
		"*.pyo",
		"*.class",
		".DS_Store",
		"Thumbs.db",
		"*.log",
		"*.tmp",
		"*.temp",
		"*.lock",
	}
}

// NewWatcher creates a new file watcher
func NewWatcher(opts Options) (*Watcher, error) {
	eventBus := opts.EventBus
	if eventBus == nil {
		eventBus = bus.Global()
	}

	ignorePatterns := opts.IgnorePatterns
	if len(ignorePatterns) == 0 {
		ignorePatterns = DefaultIgnorePatterns()
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &Watcher{
		root:           opts.Root,
		gitDir:         opts.GitDir,
		eventBus:       eventBus,
		ignorePatterns: ignorePatterns,
		ignoreFolders:  DefaultIgnoreFolders(),
		ctx:            ctx,
		cancel:         cancel,
	}, nil
}

// Start starts watching for file changes
func (w *Watcher) Start() error {
	w.mu.Lock()
	if w.started {
		w.mu.Unlock()
		return nil
	}
	w.mu.Unlock()

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}

	w.mu.Lock()
	w.watcher = watcher
	w.started = true
	w.mu.Unlock()

	// Add root directory and subdirectories
	if err := w.addRecursive(w.root); err != nil {
		watcher.Close()
		return err
	}

	// Add git directory separately if exists
	if w.gitDir != "" {
		headPath := filepath.Join(w.gitDir, ".git", "HEAD")
		if _, err := os.Stat(headPath); err == nil {
			watcher.Add(filepath.Dir(headPath))
		}
	}

	// Start event loop
	w.wg.Add(1)
	go w.eventLoop()

	return nil
}

// Stop stops the file watcher
func (w *Watcher) Stop() error {
	w.cancel()

	w.mu.Lock()
	watcher := w.watcher
	w.watcher = nil
	w.started = false
	w.mu.Unlock()

	if watcher != nil {
		watcher.Close()
	}

	w.wg.Wait()
	return nil
}

// addRecursive adds a directory and its subdirectories to watch
func (w *Watcher) addRecursive(root string) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip errors
		}

		if !info.IsDir() {
			return nil
		}

		// Check if should be ignored
		if w.shouldIgnoreDir(path) {
			return filepath.SkipDir
		}

		// Add directory to watcher
		w.mu.RLock()
		watcher := w.watcher
		w.mu.RUnlock()

		if watcher != nil {
			watcher.Add(path)
		}

		return nil
	})
}

// shouldIgnoreDir checks if a directory should be ignored
func (w *Watcher) shouldIgnoreDir(path string) bool {
	name := filepath.Base(path)
	return w.ignoreFolders[name]
}

// shouldIgnoreFile checks if a file should be ignored
func (w *Watcher) shouldIgnoreFile(path string) bool {
	name := filepath.Base(path)

	// Check ignore patterns
	for _, pattern := range w.ignorePatterns {
		if matched, _ := filepath.Match(pattern, name); matched {
			return true
		}
	}

	return false
}

// eventLoop processes file system events
func (w *Watcher) eventLoop() {
	defer w.wg.Done()

	// Debounce map to prevent duplicate events
	pending := make(map[string]time.Time)
	debounceDelay := 100 * time.Millisecond
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-w.ctx.Done():
			return

		case event, ok := <-w.watcher.Events:
			if !ok {
				return
			}

			// Skip ignored files
			if w.shouldIgnoreFile(event.Name) {
				continue
			}

			// Determine event type
			var eventType EventType
			switch {
			case event.Has(fsnotify.Create):
				eventType = EventAdd
				// Add new directories to watch
				if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
					if !w.shouldIgnoreDir(event.Name) {
						w.watcher.Add(event.Name)
					}
				}
			case event.Has(fsnotify.Write):
				eventType = EventChange
			case event.Has(fsnotify.Remove), event.Has(fsnotify.Rename):
				eventType = EventUnlink
			default:
				continue
			}

			// Add to pending with debounce
			pending[event.Name] = time.Now().Add(debounceDelay)
			w.publishEvent(event.Name, eventType)

		case err, ok := <-w.watcher.Errors:
			if !ok {
				return
			}
			// Log error but continue
			_ = err

		case <-ticker.C:
			// Clean up old pending entries
			now := time.Now()
			for path, expiry := range pending {
				if now.After(expiry) {
					delete(pending, path)
				}
			}
		}
	}
}

// publishEvent publishes a file event
func (w *Watcher) publishEvent(path string, eventType EventType) {
	// Make path relative to root
	relPath, err := filepath.Rel(w.root, path)
	if err != nil {
		relPath = path
	}

	event := FileEvent{
		Type:      EventFileUpdated,
		File:      relPath,
		Event:     eventType,
		Timestamp: time.Now(),
	}

	w.eventBus.Publish(EventFileUpdated, event)
}

// IsStarted returns whether the watcher is running
func (w *Watcher) IsStarted() bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.started
}

// AddIgnoreFolder adds a folder to the ignore list
func (w *Watcher) AddIgnoreFolder(name string) {
	w.mu.Lock()
	w.ignoreFolders[name] = true
	w.mu.Unlock()
}

// AddIgnorePattern adds a pattern to the ignore list
func (w *Watcher) AddIgnorePattern(pattern string) {
	w.mu.Lock()
	w.ignorePatterns = append(w.ignorePatterns, pattern)
	w.mu.Unlock()
}

// WatchedPaths returns the list of watched paths
func (w *Watcher) WatchedPaths() []string {
	w.mu.RLock()
	watcher := w.watcher
	w.mu.RUnlock()

	if watcher == nil {
		return nil
	}

	return watcher.WatchList()
}

// Global watcher instance
var (
	globalWatcher     *Watcher
	globalWatcherOnce sync.Once
)

// Global returns the global file watcher
func Global() *Watcher {
	globalWatcherOnce.Do(func() {
		cwd, _ := os.Getwd()
		globalWatcher, _ = NewWatcher(Options{
			Root: cwd,
		})
	})
	return globalWatcher
}

// SetGlobal sets the global file watcher
func SetGlobal(w *Watcher) {
	globalWatcher = w
}

// FileTimeTracker tracks file modification times for sessions
type FileTimeTracker struct {
	mu    sync.RWMutex
	times map[string]map[string]time.Time // sessionID -> filepath -> modtime
	locks map[string]map[string]bool       // sessionID -> filepath -> locked
}

// NewFileTimeTracker creates a new file time tracker
func NewFileTimeTracker() *FileTimeTracker {
	return &FileTimeTracker{
		times: make(map[string]map[string]time.Time),
		locks: make(map[string]map[string]bool),
	}
}

// GetLastModTime returns the last modification time recorded for a file
func (t *FileTimeTracker) GetLastModTime(sessionID, filePath string) (time.Time, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if sessionTimes, ok := t.times[sessionID]; ok {
		if modTime, ok := sessionTimes[filePath]; ok {
			return modTime, true
		}
	}
	return time.Time{}, false
}

// SetLastModTime sets the modification time for a file
func (t *FileTimeTracker) SetLastModTime(sessionID, filePath string, modTime time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if _, ok := t.times[sessionID]; !ok {
		t.times[sessionID] = make(map[string]time.Time)
	}
	t.times[sessionID][filePath] = modTime
}

// IsLocked checks if a file is locked
func (t *FileTimeTracker) IsLocked(sessionID, filePath string) bool {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if sessionLocks, ok := t.locks[sessionID]; ok {
		return sessionLocks[filePath]
	}
	return false
}

// Lock locks a file
func (t *FileTimeTracker) Lock(sessionID, filePath string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if _, ok := t.locks[sessionID]; !ok {
		t.locks[sessionID] = make(map[string]bool)
	}
	t.locks[sessionID][filePath] = true
}

// Unlock unlocks a file
func (t *FileTimeTracker) Unlock(sessionID, filePath string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if sessionLocks, ok := t.locks[sessionID]; ok {
		delete(sessionLocks, filePath)
	}
}

// CheckFileModified checks if a file has been modified externally
func (t *FileTimeTracker) CheckFileModified(sessionID, filePath string) (bool, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return false, err
	}

	lastMod, exists := t.GetLastModTime(sessionID, filePath)
	if !exists {
		return false, nil
	}

	return info.ModTime().After(lastMod), nil
}

// CleanSession clears all tracked files for a session
func (t *FileTimeTracker) CleanSession(sessionID string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	delete(t.times, sessionID)
	delete(t.locks, sessionID)
}

// FormatPath normalizes and formats a file path
func FormatPath(path, root string) string {
	// Make absolute if relative
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}

	// Clean the path
	path = filepath.Clean(path)

	return path
}

// IsWithinRoot checks if a path is within the root directory
func IsWithinRoot(path, root string) bool {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return false
	}

	return strings.HasPrefix(absPath, absRoot+string(filepath.Separator)) || absPath == absRoot
}
