// Package lsp provides LSP client implementation
package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Client represents an LSP client connection
type Client struct {
	mu sync.RWMutex

	serverID   string
	serverName string
	root       string
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	stdout     io.ReadCloser

	initialized   bool
	capabilities  ServerCapabilities
	diagnostics   map[string][]Diagnostic
	fileVersions  map[string]int
	pendingReqs   map[int64]chan *Response
	nextID        int64

	onDiagnostics func(uri string, diagnostics []Diagnostic)
	onError       func(error)

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// Request represents a JSON-RPC request
type Request struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      int64       `json:"id,omitempty"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
}

// Response represents a JSON-RPC response
type Response struct {
	JSONRPC string           `json:"jsonrpc"`
	ID      int64            `json:"id,omitempty"`
	Result  json.RawMessage  `json:"result,omitempty"`
	Error   *ResponseError   `json:"error,omitempty"`
}

// Notification represents a JSON-RPC notification
type Notification struct {
	JSONRPC string      `json:"jsonrpc"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
}

// ResponseError represents an error in a JSON-RPC response
type ResponseError struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

func (e *ResponseError) Error() string {
	return fmt.Sprintf("LSP error %d: %s", e.Code, e.Message)
}

// ClientOptions contains options for creating a client
type ClientOptions struct {
	ServerID      string
	ServerName    string
	Command       []string
	Root          string
	Env           []string
	InitOptions   interface{}
	OnDiagnostics func(uri string, diagnostics []Diagnostic)
	OnError       func(error)
}

// NewClient creates a new LSP client
func NewClient(opts ClientOptions) (*Client, error) {
	if len(opts.Command) == 0 {
		return nil, fmt.Errorf("command is required")
	}
	if opts.Root == "" {
		return nil, fmt.Errorf("root is required")
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &Client{
		serverID:      opts.ServerID,
		serverName:    opts.ServerName,
		root:          opts.Root,
		diagnostics:   make(map[string][]Diagnostic),
		fileVersions:  make(map[string]int),
		pendingReqs:   make(map[int64]chan *Response),
		onDiagnostics: opts.OnDiagnostics,
		onError:       opts.OnError,
		ctx:           ctx,
		cancel:        cancel,
	}, nil
}

// Start starts the LSP server process
func (c *Client) Start(command []string, env []string, initOptions interface{}) error {
	if len(command) == 0 {
		return fmt.Errorf("command is required")
	}

	cmd := exec.CommandContext(c.ctx, command[0], command[1:]...)
	cmd.Dir = c.root
	cmd.Env = append(os.Environ(), env...)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdin pipe: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		stdin.Close()
		stdout.Close()
		return fmt.Errorf("failed to start LSP server: %w", err)
	}

	c.cmd = cmd
	c.stdin = stdin
	c.stdout = stdout

	// Start reading responses
	c.wg.Add(1)
	go c.readLoop()

	// Initialize
	if err := c.initialize(initOptions); err != nil {
		c.Shutdown()
		return fmt.Errorf("failed to initialize: %w", err)
	}

	return nil
}

// initialize sends the initialize request
func (c *Client) initialize(initOptions interface{}) error {
	ctx, cancel := context.WithTimeout(c.ctx, 45*time.Second)
	defer cancel()

	params := InitializeParams{
		ProcessID: os.Getpid(),
		RootURI:   FilePathToURI(c.root),
		RootPath:  c.root,
		Capabilities: DefaultClientCapabilities(),
		InitializationOptions: initOptions,
		WorkspaceFolders: []WorkspaceFolder{
			{
				URI:  FilePathToURI(c.root),
				Name: c.root,
			},
		},
	}

	var result InitializeResult
	if err := c.Call(ctx, "initialize", params, &result); err != nil {
		return err
	}

	c.mu.Lock()
	c.capabilities = result.Capabilities
	c.initialized = true
	c.mu.Unlock()

	// Send initialized notification
	if err := c.Notify("initialized", struct{}{}); err != nil {
		return err
	}

	return nil
}

// Call makes a request and waits for a response
func (c *Client) Call(ctx context.Context, method string, params interface{}, result interface{}) error {
	id := atomic.AddInt64(&c.nextID, 1)

	req := Request{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	}

	// Create response channel
	respCh := make(chan *Response, 1)
	c.mu.Lock()
	c.pendingReqs[id] = respCh
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		delete(c.pendingReqs, id)
		c.mu.Unlock()
	}()

	// Send request
	if err := c.send(req); err != nil {
		return err
	}

	// Wait for response
	select {
	case <-ctx.Done():
		return ctx.Err()
	case resp := <-respCh:
		if resp.Error != nil {
			return resp.Error
		}
		if result != nil && resp.Result != nil {
			return json.Unmarshal(resp.Result, result)
		}
		return nil
	}
}

// Notify sends a notification (no response expected)
func (c *Client) Notify(method string, params interface{}) error {
	notif := Notification{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
	}
	return c.send(notif)
}

// send sends a message
func (c *Client) send(msg interface{}) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(data))

	c.mu.Lock()
	defer c.mu.Unlock()

	if c.stdin == nil {
		return fmt.Errorf("connection closed")
	}

	if _, err := c.stdin.Write([]byte(header)); err != nil {
		return fmt.Errorf("failed to write header: %w", err)
	}

	if _, err := c.stdin.Write(data); err != nil {
		return fmt.Errorf("failed to write body: %w", err)
	}

	return nil
}

// readLoop reads messages from the server
func (c *Client) readLoop() {
	defer c.wg.Done()

	reader := bufio.NewReader(c.stdout)

	for {
		select {
		case <-c.ctx.Done():
			return
		default:
		}

		// Read headers
		contentLength := 0
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				if c.onError != nil && err != io.EOF {
					c.onError(fmt.Errorf("read error: %w", err))
				}
				return
			}

			line = strings.TrimSpace(line)
			if line == "" {
				break // End of headers
			}

			if strings.HasPrefix(line, "Content-Length:") {
				lengthStr := strings.TrimSpace(strings.TrimPrefix(line, "Content-Length:"))
				length, err := strconv.Atoi(lengthStr)
				if err != nil {
					continue
				}
				contentLength = length
			}
		}

		if contentLength == 0 {
			continue
		}

		// Read body
		body := make([]byte, contentLength)
		if _, err := io.ReadFull(reader, body); err != nil {
			if c.onError != nil && err != io.EOF {
				c.onError(fmt.Errorf("read body error: %w", err))
			}
			return
		}

		// Parse message
		c.handleMessage(body)
	}
}

// handleMessage handles an incoming message
func (c *Client) handleMessage(data []byte) {
	// Try to parse as response first
	var resp Response
	if err := json.Unmarshal(data, &resp); err == nil && resp.ID != 0 {
		c.handleResponse(&resp)
		return
	}

	// Try to parse as notification
	var notif struct {
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(data, &notif); err == nil && notif.Method != "" {
		c.handleNotification(notif.Method, notif.Params)
		return
	}
}

// handleResponse handles a response
func (c *Client) handleResponse(resp *Response) {
	c.mu.Lock()
	ch, ok := c.pendingReqs[resp.ID]
	c.mu.Unlock()

	if ok {
		select {
		case ch <- resp:
		default:
		}
	}
}

// handleNotification handles a notification
func (c *Client) handleNotification(method string, params json.RawMessage) {
	switch method {
	case "textDocument/publishDiagnostics":
		var p PublishDiagnosticsParams
		if err := json.Unmarshal(params, &p); err != nil {
			return
		}
		c.handleDiagnostics(p)

	case "window/workDoneProgress/create":
		// Acknowledge work progress
		// Respond with empty result

	case "client/registerCapability", "client/unregisterCapability":
		// Handle capability registration
		// These are typically acknowledgments

	case "workspace/configuration":
		// Handle configuration request
		// Return empty config
	}
}

// handleDiagnostics handles diagnostic notifications
func (c *Client) handleDiagnostics(params PublishDiagnosticsParams) {
	filePath, err := URIToFilePath(params.URI)
	if err != nil {
		filePath = params.URI
	}

	c.mu.Lock()
	c.diagnostics[filePath] = params.Diagnostics
	c.mu.Unlock()

	if c.onDiagnostics != nil {
		c.onDiagnostics(filePath, params.Diagnostics)
	}
}

// Shutdown shuts down the client
func (c *Client) Shutdown() error {
	c.cancel()

	// Send shutdown request
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = c.Call(ctx, "shutdown", nil, nil)

	// Send exit notification
	_ = c.Notify("exit", nil)

	// Close pipes
	c.mu.Lock()
	if c.stdin != nil {
		c.stdin.Close()
		c.stdin = nil
	}
	if c.stdout != nil {
		c.stdout.Close()
		c.stdout = nil
	}
	c.mu.Unlock()

	// Wait for process
	if c.cmd != nil {
		c.cmd.Wait()
	}

	c.wg.Wait()
	return nil
}

// ServerID returns the server ID
func (c *Client) ServerID() string {
	return c.serverID
}

// ServerName returns the server name
func (c *Client) ServerName() string {
	return c.serverName
}

// Root returns the workspace root
func (c *Client) Root() string {
	return c.root
}

// IsInitialized returns whether the client is initialized
func (c *Client) IsInitialized() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.initialized
}

// Capabilities returns the server capabilities
func (c *Client) Capabilities() ServerCapabilities {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.capabilities
}

// GetDiagnostics returns diagnostics for a file
func (c *Client) GetDiagnostics(filePath string) []Diagnostic {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.diagnostics[filePath]
}

// GetAllDiagnostics returns all diagnostics
func (c *Client) GetAllDiagnostics() map[string][]Diagnostic {
	c.mu.RLock()
	defer c.mu.RUnlock()

	result := make(map[string][]Diagnostic)
	for k, v := range c.diagnostics {
		result[k] = v
	}
	return result
}

// OpenFile notifies the server that a file was opened
func (c *Client) OpenFile(ctx context.Context, filePath, languageID, content string) error {
	uri := FilePathToURI(filePath)

	c.mu.Lock()
	c.fileVersions[filePath] = 1
	c.mu.Unlock()

	return c.Notify("textDocument/didOpen", struct {
		TextDocument TextDocumentItem `json:"textDocument"`
	}{
		TextDocument: TextDocumentItem{
			URI:        uri,
			LanguageID: languageID,
			Version:    1,
			Text:       content,
		},
	})
}

// ChangeFile notifies the server that a file changed
func (c *Client) ChangeFile(ctx context.Context, filePath, content string) error {
	uri := FilePathToURI(filePath)

	c.mu.Lock()
	c.fileVersions[filePath]++
	version := c.fileVersions[filePath]
	c.mu.Unlock()

	return c.Notify("textDocument/didChange", struct {
		TextDocument   VersionedTextDocumentIdentifier  `json:"textDocument"`
		ContentChanges []TextDocumentContentChangeEvent `json:"contentChanges"`
	}{
		TextDocument: VersionedTextDocumentIdentifier{
			TextDocumentIdentifier: TextDocumentIdentifier{URI: uri},
			Version:                version,
		},
		ContentChanges: []TextDocumentContentChangeEvent{
			{Text: content},
		},
	})
}

// CloseFile notifies the server that a file was closed
func (c *Client) CloseFile(ctx context.Context, filePath string) error {
	uri := FilePathToURI(filePath)

	return c.Notify("textDocument/didClose", struct {
		TextDocument TextDocumentIdentifier `json:"textDocument"`
	}{
		TextDocument: TextDocumentIdentifier{URI: uri},
	})
}

// SaveFile notifies the server that a file was saved
func (c *Client) SaveFile(ctx context.Context, filePath string) error {
	uri := FilePathToURI(filePath)

	return c.Notify("textDocument/didSave", struct {
		TextDocument TextDocumentIdentifier `json:"textDocument"`
	}{
		TextDocument: TextDocumentIdentifier{URI: uri},
	})
}
