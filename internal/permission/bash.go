// Package permission provides bash command arity detection
package permission

import (
	"strings"
)

// BashArity defines the number of tokens to extract from bash commands
// for permission matching. Helps normalize complex commands.
var BashArity = map[string]int{
	// Git commands
	"git":           2,
	"git remote":    3,
	"git submodule": 3,
	"git stash":     3,

	// Package managers
	"npm":        2,
	"npm run":    3,
	"npx":        2,
	"yarn":       2,
	"pnpm":       2,
	"bun":        2,
	"bun run":    3,
	"pip":        2,
	"pip3":       2,
	"pipenv":     2,
	"poetry":     2,
	"cargo":      2,
	"go":         2,
	"go mod":     3,
	"go generate": 3,

	// Docker
	"docker":         2,
	"docker compose": 3,
	"docker-compose": 2,
	"podman":         2,
	"podman compose": 3,

	// Kubernetes
	"kubectl":  2,
	"minikube": 2,
	"helm":     2,

	// Cloud CLIs
	"aws":     2,
	"gcloud":  2,
	"az":      2,
	"heroku":  2,
	"vercel":  2,
	"netlify": 2,
	"flyctl":  2,

	// Build tools
	"make":   2,
	"cmake":  2,
	"gradle": 2,
	"mvn":    2,
	"ant":    2,
	"meson":  2,
	"ninja":  2,

	// System commands
	"sudo":      2,
	"systemctl": 2,
	"service":   2,
	"apt":       2,
	"apt-get":   2,
	"yum":       2,
	"dnf":       2,
	"pacman":    2,
	"brew":      2,
	"port":      2,

	// File operations
	"rm":   2,
	"cp":   2,
	"mv":   2,
	"ln":   2,
	"chmod": 2,
	"chown": 2,

	// Default for unrecognized commands
	"": 1,
}

// GetBashPrefix extracts the command prefix for permission matching
// Returns the normalized command prefix based on arity rules
func GetBashPrefix(command string) string {
	// Clean the command
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}

	// Split into words
	words := strings.Fields(command)
	if len(words) == 0 {
		return ""
	}

	// Try to find matching arity
	for tryLen := min(3, len(words)); tryLen >= 1; tryLen-- {
		prefix := strings.Join(words[:tryLen], " ")

		if arity, ok := BashArity[prefix]; ok {
			// Use the specified arity
			resultLen := min(arity, len(words))
			return strings.Join(words[:resultLen], " ")
		}
	}

	// Default: use first word only
	return words[0]
}

// ParseBashCommand parses a bash command into patterns for permission checking
func ParseBashCommand(command string) []string {
	prefix := GetBashPrefix(command)
	if prefix == "" {
		return []string{command}
	}

	// Return both the prefix and the full command for matching
	patterns := []string{prefix}

	// Add full command if different
	fullCmd := strings.TrimSpace(command)
	if fullCmd != prefix {
		patterns = append(patterns, fullCmd)
	}

	return patterns
}

// IsDangerousCommand checks if a command is inherently dangerous
func IsDangerousCommand(command string) bool {
	// Clean and normalize
	command = strings.TrimSpace(strings.ToLower(command))

	// Known dangerous patterns
	dangerous := []string{
		"rm -rf /",
		"rm -rf /*",
		":(){:|:&};:",           // Fork bomb
		"> /dev/sda",            // Write to disk
		"dd if=/dev/zero of=/dev", // Disk destroy
		"mkfs",                  // Format disk
		"chmod -R 777 /",        // Dangerous permissions
		"chown -R",              // Recursive ownership
	}

	for _, d := range dangerous {
		if strings.Contains(command, d) {
			return true
		}
	}

	return false
}

// IsReadOnlyCommand checks if a command is read-only (safe)
func IsReadOnlyCommand(command string) bool {
	prefix := GetBashPrefix(command)

	readOnlyCommands := map[string]bool{
		"ls":      true,
		"cat":     true,
		"head":    true,
		"tail":    true,
		"less":    true,
		"more":    true,
		"grep":    true,
		"find":    true,
		"which":   true,
		"whereis": true,
		"file":    true,
		"stat":    true,
		"wc":      true,
		"diff":    true,
		"pwd":     true,
		"echo":    true,
		"printf":  true,
		"date":    true,
		"whoami":  true,
		"id":      true,
		"env":     true,
		"printenv": true,

		// Git read commands
		"git status":    true,
		"git log":       true,
		"git diff":      true,
		"git show":      true,
		"git branch":    true,
		"git tag":       true,
		"git remote":    true,
		"git rev-parse": true,
	}

	// First word check
	words := strings.Fields(prefix)
	if len(words) > 0 {
		if readOnlyCommands[words[0]] {
			return true
		}
	}

	return readOnlyCommands[prefix]
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
