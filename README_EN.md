# OpenCode Go

English | [中文](./README.md)

> **Disclaimer: This project is for learning and educational purposes only, not for any commercial use.**

## About

This project is a Go language learning implementation of [OpenCode](https://github.com/anomalyco/opencode.git).

As I am not very familiar with TypeScript, I translated the original project into Go to better understand OpenCode's architecture design and implementation principles.

### Acknowledgments

- The architecture design and feature implementation are all based on the original TypeScript version
- If there are any copyright concerns, please contact me for removal

## Features

- Interactive TUI terminal interface
- Support for multiple AI providers (Anthropic, OpenAI)
- Built-in tool system (file read/write, Bash execution, code search, etc.)
- Session management and history
- Event-driven architecture

## Project Structure

```
opencode_go/
├── cmd/
│   └── opencode/           # CLI entry point
├── internal/               # Internal packages
│   ├── agent/             # AI agent executor
│   ├── bus/               # Event bus
│   ├── cli/               # CLI commands
│   ├── config/            # Configuration management
│   ├── message/           # Message management
│   ├── provider/          # AI provider adapters
│   ├── session/           # Session management
│   ├── storage/           # Data persistence
│   ├── tool/              # Tool registry
│   └── tui/               # Terminal UI
├── pkg/
│   └── types/             # Public type definitions
├── go.mod
└── go.sum
```

## Quick Start

### Requirements

- Go 1.21+
- Set `ANTHROPIC_API_KEY` environment variable

### Build and Run

```bash
# Clone the project
git clone https://github.com/anomalyco/opencode.git
cd opencode_go

# Build
go build -o opencode ./cmd/opencode

# Run TUI mode
./opencode run

# Or run directly with go run
go run ./cmd/opencode run
```

## Configuration

Configuration file location: `~/.opencode/config.yaml`

```yaml
server:
  host: 127.0.0.1
  port: 8080

default_provider: anthropic
default_model: claude-3-5-sonnet-20241022

providers:
  anthropic:
    api_key: ${ANTHROPIC_API_KEY}
  openai:
    api_key: ${OPENAI_API_KEY}

log_level: info
```

## Learning Notes

### Key Differences from Original TypeScript Version

| Aspect | TypeScript Original | Go Translation |
|--------|---------------------|----------------|
| Type System | Interfaces & Type Aliases | Structs & Interfaces |
| Async Handling | Promise/async-await | Goroutine/Channel |
| Event System | EventEmitter | Custom EventBus |
| TUI Framework | Ink (React) | Bubbletea |
| Dependency Injection | Constructor Injection | Function Parameters |

### Core Module Overview

1. **Provider**: AI provider abstraction layer, unifying different LLM API calls
2. **Agent/Executor**: Handles user requests, manages tool call loops
3. **Tool**: Tool system providing file operations, command execution, etc.
4. **TUI**: Terminal user interface based on Bubbletea
5. **EventBus**: Publish-subscribe pattern for event communication

## Disclaimer

1. This project is solely for personal learning of Go and AI application development
2. No guarantees are made regarding correctness, completeness, or security
3. Please do not use this project in production or for commercial purposes
4. All design concepts and implementation ideas are credited to the original OpenCode project

## License

This project follows the same open-source license as the original OpenCode.
