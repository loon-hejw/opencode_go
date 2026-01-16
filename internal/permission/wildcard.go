// Package permission provides wildcard pattern matching
package permission

import (
	"path/filepath"
	"strings"
)

// Wildcard provides pattern matching utilities
type Wildcard struct{}

// Match checks if a pattern matches a value
// Supports * as wildcard for any characters
func (w Wildcard) Match(pattern, value string) bool {
	// Exact match
	if pattern == value {
		return true
	}

	// Wildcard matches everything
	if pattern == "*" {
		return true
	}

	// Use filepath.Match for glob patterns
	if strings.Contains(pattern, "*") {
		matched, err := filepath.Match(pattern, value)
		if err == nil && matched {
			return true
		}

		// Also try matching just the basename for file patterns
		if strings.Contains(value, "/") {
			basename := filepath.Base(value)
			matched, err = filepath.Match(pattern, basename)
			if err == nil && matched {
				return true
			}
		}
	}

	// Prefix match for command patterns (e.g., "docker compose" matches "docker compose up")
	if strings.HasSuffix(pattern, "*") {
		prefix := strings.TrimSuffix(pattern, "*")
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}

	// Check if value starts with pattern for command-like patterns
	if !strings.Contains(pattern, "*") && !strings.Contains(pattern, "/") {
		// For bash commands, pattern might be a prefix
		words := strings.Fields(value)
		patternWords := strings.Fields(pattern)

		if len(words) >= len(patternWords) {
			match := true
			for i, pw := range patternWords {
				if words[i] != pw {
					match = false
					break
				}
			}
			if match {
				return true
			}
		}
	}

	return false
}

// MatchAny checks if any pattern matches the value
func (w Wildcard) MatchAny(patterns []string, value string) bool {
	for _, pattern := range patterns {
		if w.Match(pattern, value) {
			return true
		}
	}
	return false
}

// EvaluateRuleset evaluates a ruleset against patterns
// Returns the action for the first matching rule, or nil if no match
func EvaluateRuleset(ruleset Ruleset, permission PermissionType, patterns []string) *Action {
	wc := Wildcard{}

	// Check rules in order, last matching rule wins
	var lastMatch *Action

	for i := range ruleset {
		rule := &ruleset[i]
		if rule.Permission != permission {
			continue
		}

		for _, pattern := range patterns {
			if wc.Match(rule.Pattern, pattern) {
				action := rule.Action
				lastMatch = &action
			}
		}
	}

	return lastMatch
}

// EvaluateRulesetSingle evaluates a ruleset against a single pattern
func EvaluateRulesetSingle(ruleset Ruleset, permission PermissionType, pattern string) *Action {
	return EvaluateRuleset(ruleset, permission, []string{pattern})
}

// Merge merges multiple rulesets, later rulesets take precedence
func Merge(rulesets ...Ruleset) Ruleset {
	var result Ruleset
	for _, rs := range rulesets {
		result = append(result, rs...)
	}
	return result
}

// DefaultRuleset returns the default permission ruleset
func DefaultRuleset() Ruleset {
	return Ruleset{
		// Allow most operations by default
		{Permission: PermissionRead, Pattern: "*", Action: ActionAllow},
		{Permission: PermissionEdit, Pattern: "*", Action: ActionAllow},
		{Permission: PermissionWrite, Pattern: "*", Action: ActionAllow},
		{Permission: PermissionBash, Pattern: "*", Action: ActionAllow},
		{Permission: PermissionGlob, Pattern: "*", Action: ActionAllow},
		{Permission: PermissionGrep, Pattern: "*", Action: ActionAllow},
		{Permission: PermissionList, Pattern: "*", Action: ActionAllow},
		{Permission: PermissionTask, Pattern: "*", Action: ActionAllow},
		{Permission: PermissionWebFetch, Pattern: "*", Action: ActionAllow},
		{Permission: PermissionWebSearch, Pattern: "*", Action: ActionAllow},

		// Sensitive operations require asking
		{Permission: PermissionDoomLoop, Pattern: "*", Action: ActionAsk},
		{Permission: PermissionExternalDirectory, Pattern: "*", Action: ActionAsk},

		// Block sensitive files by default
		{Permission: PermissionRead, Pattern: "*.env", Action: ActionAsk},
		{Permission: PermissionRead, Pattern: ".env*", Action: ActionAsk},
		{Permission: PermissionRead, Pattern: "*.env.example", Action: ActionAllow}, // Allow examples
		{Permission: PermissionEdit, Pattern: "*.env", Action: ActionAsk},
		{Permission: PermissionEdit, Pattern: ".env*", Action: ActionAsk},

		// Block destructive bash commands
		{Permission: PermissionBash, Pattern: "rm -rf /", Action: ActionDeny},
		{Permission: PermissionBash, Pattern: "rm -rf /*", Action: ActionDeny},
		{Permission: PermissionBash, Pattern: ":(){:|:&};:", Action: ActionDeny}, // Fork bomb

		// Question permission is typically denied
		{Permission: PermissionQuestion, Pattern: "*", Action: ActionDeny},
	}
}

// ExploreAgentRuleset returns ruleset for explore/read-only agents
func ExploreAgentRuleset() Ruleset {
	return Ruleset{
		// Read-only operations
		{Permission: PermissionRead, Pattern: "*", Action: ActionAllow},
		{Permission: PermissionGlob, Pattern: "*", Action: ActionAllow},
		{Permission: PermissionGrep, Pattern: "*", Action: ActionAllow},
		{Permission: PermissionList, Pattern: "*", Action: ActionAllow},

		// Deny write operations
		{Permission: PermissionEdit, Pattern: "*", Action: ActionDeny},
		{Permission: PermissionWrite, Pattern: "*", Action: ActionDeny},
		{Permission: PermissionBash, Pattern: "*", Action: ActionDeny},
	}
}

// PlanAgentRuleset returns ruleset for plan agents
func PlanAgentRuleset() Ruleset {
	return Ruleset{
		// Read operations
		{Permission: PermissionRead, Pattern: "*", Action: ActionAllow},
		{Permission: PermissionGlob, Pattern: "*", Action: ActionAllow},
		{Permission: PermissionGrep, Pattern: "*", Action: ActionAllow},
		{Permission: PermissionList, Pattern: "*", Action: ActionAllow},

		// Limited write to plan files only
		{Permission: PermissionEdit, Pattern: "*", Action: ActionDeny},
		{Permission: PermissionEdit, Pattern: ".opencode/plans/*", Action: ActionAllow},
		{Permission: PermissionWrite, Pattern: "*", Action: ActionDeny},
		{Permission: PermissionWrite, Pattern: ".opencode/plans/*", Action: ActionAllow},

		// Deny bash
		{Permission: PermissionBash, Pattern: "*", Action: ActionDeny},
	}
}
