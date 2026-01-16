// Package mcp provides MCP client implementation
package mcp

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

// Client represents an MCP client connection
type Client struct {
	mu sync.RWMutex

	name           string
	config         ServerConfig
	transport      Transport
	initialized    bool
	capabilities   ServerCapabilities
	serverInfo     ServerInfo

	pendingReqs    map[int64]chan *Response
	nextID         int64

	tools          []Tool
	resources      []Resource
	prompts        []Prompt

	onToolsChanged func()
	onError        func(error)

	ctx            context.Context
	cancel         context.CancelFunc
	wg             sync.WaitGroup
}

// Transport defines the interface for MCP transports
type Transport interface {
	// Send sends a message
	Send(data []byte) error
	// Receive receives messages
	Receive() <-chan []byte
	// Close closes the transport
	Close() error
}

// StdioTransport implements Transport for stdio-based servers
type StdioTransport struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  io.ReadCloser
	msgChan chan []byte
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	mu      sync.Mutex
}

// NewStdioTransport creates a new stdio transport
func NewStdioTransport(ctx context.Context, command []string, workDir string, env []string) (*StdioTransport, error) {
	if len(command) == 0 {
		return nil, fmt.Errorf("command is required")
	}

	ctx, cancel := context.WithCancel(ctx)

	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(), env...)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, fmt.Errorf("failed to create stdin pipe: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		cancel()
		return nil, fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		stdin.Close()
		stdout.Close()
		cancel()
		return nil, fmt.Errorf("failed to start process: %w", err)
	}

	t := &StdioTransport{
		cmd:     cmd,
		stdin:   stdin,
		stdout:  stdout,
		msgChan: make(chan []byte, 100),
		ctx:     ctx,
		cancel:  cancel,
	}

	t.wg.Add(1)
	go t.readLoop()

	return t, nil
}

// Send sends data via stdio
func (t *StdioTransport) Send(data []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.stdin == nil {
		return fmt.Errorf("transport closed")
	}

	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(data))

	if _, err := t.stdin.Write([]byte(header)); err != nil {
		return fmt.Errorf("failed to write header: %w", err)
	}

	if _, err := t.stdin.Write(data); err != nil {
		return fmt.Errorf("failed to write body: %w", err)
	}

	return nil
}

// Receive returns the message channel
func (t *StdioTransport) Receive() <-chan []byte {
	return t.msgChan
}

// Close closes the transport
func (t *StdioTransport) Close() error {
	t.cancel()

	t.mu.Lock()
	if t.stdin != nil {
		t.stdin.Close()
		t.stdin = nil
	}
	if t.stdout != nil {
		t.stdout.Close()
		t.stdout = nil
	}
	t.mu.Unlock()

	if t.cmd != nil {
		t.cmd.Wait()
	}

	t.wg.Wait()
	close(t.msgChan)

	return nil
}

// readLoop reads messages from stdout
func (t *StdioTransport) readLoop() {
	defer t.wg.Done()

	reader := bufio.NewReader(t.stdout)

	for {
		select {
		case <-t.ctx.Done():
			return
		default:
		}

		// Read headers
		contentLength := 0
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}

			line = strings.TrimSpace(line)
			if line == "" {
				break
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
			return
		}

		select {
		case t.msgChan <- body:
		case <-t.ctx.Done():
			return
		}
	}
}

// ClientOptions contains options for creating a client
type ClientOptions struct {
	Name           string
	Config         ServerConfig
	WorkDir        string
	OnToolsChanged func()
	OnError        func(error)
}

// NewClient creates a new MCP client
func NewClient(opts ClientOptions) *Client {
	ctx, cancel := context.WithCancel(context.Background())

	return &Client{
		name:           opts.Name,
		config:         opts.Config,
		pendingReqs:    make(map[int64]chan *Response),
		onToolsChanged: opts.OnToolsChanged,
		onError:        opts.OnError,
		ctx:            ctx,
		cancel:         cancel,
	}
}

// Connect connects to the MCP server
func (c *Client) Connect(workDir string) error {
	var transport Transport
	var err error

	switch c.config.Type {
	case ServerTypeLocal:
		// Build environment
		env := make([]string, 0)
		for k, v := range c.config.Environment {
			env = append(env, k+"="+v)
		}

		transport, err = NewStdioTransport(c.ctx, c.config.Command, workDir, env)
		if err != nil {
			return fmt.Errorf("failed to create stdio transport: %w", err)
		}

	case ServerTypeRemote:
		// TODO: Implement HTTP/SSE transport
		return fmt.Errorf("remote transport not yet implemented")

	default:
		return fmt.Errorf("unknown server type: %s", c.config.Type)
	}

	c.transport = transport

	// Start message handler
	c.wg.Add(1)
	go c.messageLoop()

	// Initialize
	if err := c.initialize(); err != nil {
		c.Close()
		return fmt.Errorf("failed to initialize: %w", err)
	}

	return nil
}

// messageLoop handles incoming messages
func (c *Client) messageLoop() {
	defer c.wg.Done()

	for {
		select {
		case <-c.ctx.Done():
			return
		case data, ok := <-c.transport.Receive():
			if !ok {
				return
			}
			c.handleMessage(data)
		}
	}
}

// handleMessage processes an incoming message
func (c *Client) handleMessage(data []byte) {
	// Try to parse as response
	var resp Response
	if err := json.Unmarshal(data, &resp); err == nil && resp.ID != nil {
		c.handleResponse(&resp)
		return
	}

	// Try to parse as notification
	var notif Notification
	if err := json.Unmarshal(data, &notif); err == nil && notif.Method != "" {
		c.handleNotification(&notif)
		return
	}
}

// handleResponse handles a response
func (c *Client) handleResponse(resp *Response) {
	// Convert ID to int64
	var id int64
	switch v := resp.ID.(type) {
	case float64:
		id = int64(v)
	case int64:
		id = v
	case string:
		id, _ = strconv.ParseInt(v, 10, 64)
	default:
		return
	}

	c.mu.Lock()
	ch, ok := c.pendingReqs[id]
	c.mu.Unlock()

	if ok {
		select {
		case ch <- resp:
		default:
		}
	}
}

// handleNotification handles a notification
func (c *Client) handleNotification(notif *Notification) {
	switch notif.Method {
	case "notifications/tools/list_changed":
		// Refresh tools
		go func() {
			if err := c.refreshTools(); err != nil && c.onError != nil {
				c.onError(err)
			}
			if c.onToolsChanged != nil {
				c.onToolsChanged()
			}
		}()

	case "notifications/resources/list_changed":
		// Refresh resources
		go func() {
			if err := c.refreshResources(); err != nil && c.onError != nil {
				c.onError(err)
			}
		}()

	case "notifications/prompts/list_changed":
		// Refresh prompts
		go func() {
			if err := c.refreshPrompts(); err != nil && c.onError != nil {
				c.onError(err)
			}
		}()
	}
}

// initialize performs MCP initialization
func (c *Client) initialize() error {
	ctx, cancel := context.WithTimeout(c.ctx, 30*time.Second)
	defer cancel()

	params := InitializeParams{
		ProtocolVersion: "2024-11-05",
		Capabilities: ClientCapabilities{
			Roots: &RootsCapability{
				ListChanged: true,
			},
		},
		ClientInfo: ClientInfo{
			Name:    "opencode",
			Version: "1.0.0",
		},
	}

	var result InitializeResult
	if err := c.Call(ctx, "initialize", params, &result); err != nil {
		return err
	}

	c.mu.Lock()
	c.capabilities = result.Capabilities
	c.serverInfo = result.ServerInfo
	c.initialized = true
	c.mu.Unlock()

	// Send initialized notification
	if err := c.Notify("notifications/initialized", nil); err != nil {
		return err
	}

	// Refresh tools, resources, and prompts
	if c.capabilities.Tools != nil {
		if err := c.refreshTools(); err != nil {
			// Non-fatal
		}
	}

	if c.capabilities.Resources != nil {
		if err := c.refreshResources(); err != nil {
			// Non-fatal
		}
	}

	if c.capabilities.Prompts != nil {
		if err := c.refreshPrompts(); err != nil {
			// Non-fatal
		}
	}

	return nil
}

// Call makes a request and waits for response
func (c *Client) Call(ctx context.Context, method string, params interface{}, result interface{}) error {
	id := atomic.AddInt64(&c.nextID, 1)

	req := Request{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
		Params:  params,
	}

	data, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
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
	if err := c.transport.Send(data); err != nil {
		return err
	}

	// Wait for response
	select {
	case <-ctx.Done():
		return ctx.Err()
	case resp := <-respCh:
		if resp.Error != nil {
			return fmt.Errorf("MCP error %d: %s", resp.Error.Code, resp.Error.Message)
		}
		if result != nil && resp.Result != nil {
			return json.Unmarshal(resp.Result, result)
		}
		return nil
	}
}

// Notify sends a notification
func (c *Client) Notify(method string, params interface{}) error {
	notif := Notification{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
	}

	data, err := json.Marshal(notif)
	if err != nil {
		return fmt.Errorf("failed to marshal notification: %w", err)
	}

	return c.transport.Send(data)
}

// refreshTools fetches the tool list
func (c *Client) refreshTools() error {
	ctx, cancel := context.WithTimeout(c.ctx, 10*time.Second)
	defer cancel()

	var result ListToolsResult
	if err := c.Call(ctx, "tools/list", nil, &result); err != nil {
		return err
	}

	c.mu.Lock()
	c.tools = result.Tools
	c.mu.Unlock()

	return nil
}

// refreshResources fetches the resource list
func (c *Client) refreshResources() error {
	ctx, cancel := context.WithTimeout(c.ctx, 10*time.Second)
	defer cancel()

	var result ListResourcesResult
	if err := c.Call(ctx, "resources/list", nil, &result); err != nil {
		return err
	}

	c.mu.Lock()
	c.resources = result.Resources
	c.mu.Unlock()

	return nil
}

// refreshPrompts fetches the prompt list
func (c *Client) refreshPrompts() error {
	ctx, cancel := context.WithTimeout(c.ctx, 10*time.Second)
	defer cancel()

	var result ListPromptsResult
	if err := c.Call(ctx, "prompts/list", nil, &result); err != nil {
		return err
	}

	c.mu.Lock()
	c.prompts = result.Prompts
	c.mu.Unlock()

	return nil
}

// Close closes the client
func (c *Client) Close() error {
	c.cancel()

	if c.transport != nil {
		c.transport.Close()
	}

	c.wg.Wait()
	return nil
}

// Name returns the client name
func (c *Client) Name() string {
	return c.name
}

// IsInitialized returns whether the client is initialized
func (c *Client) IsInitialized() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.initialized
}

// Capabilities returns server capabilities
func (c *Client) Capabilities() ServerCapabilities {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.capabilities
}

// ServerInfo returns server info
func (c *Client) ServerInfo() ServerInfo {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.serverInfo
}

// Tools returns the list of tools
func (c *Client) Tools() []Tool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	result := make([]Tool, len(c.tools))
	copy(result, c.tools)
	return result
}

// Resources returns the list of resources
func (c *Client) Resources() []Resource {
	c.mu.RLock()
	defer c.mu.RUnlock()

	result := make([]Resource, len(c.resources))
	copy(result, c.resources)
	return result
}

// Prompts returns the list of prompts
func (c *Client) Prompts() []Prompt {
	c.mu.RLock()
	defer c.mu.RUnlock()

	result := make([]Prompt, len(c.prompts))
	copy(result, c.prompts)
	return result
}

// CallTool calls a tool
func (c *Client) CallTool(ctx context.Context, name string, args map[string]interface{}) (*CallToolResult, error) {
	params := CallToolParams{
		Name:      name,
		Arguments: args,
	}

	var result CallToolResult
	if err := c.Call(ctx, "tools/call", params, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// ReadResource reads a resource
func (c *Client) ReadResource(ctx context.Context, uri string) (*ReadResourceResult, error) {
	params := ReadResourceParams{
		URI: uri,
	}

	var result ReadResourceResult
	if err := c.Call(ctx, "resources/read", params, &result); err != nil {
		return nil, err
	}

	return &result, nil
}

// GetPrompt gets a prompt
func (c *Client) GetPrompt(ctx context.Context, name string, args map[string]string) (*GetPromptResult, error) {
	params := GetPromptParams{
		Name:      name,
		Arguments: args,
	}

	var result GetPromptResult
	if err := c.Call(ctx, "prompts/get", params, &result); err != nil {
		return nil, err
	}

	return &result, nil
}
