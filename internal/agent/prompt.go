// Package agent provides system prompt templates
package agent

import (
	"fmt"
	"strings"
	"time"
)

// SystemPromptBuilder builds system prompts for agents
type SystemPromptBuilder struct {
	parts []string
}

// NewSystemPromptBuilder creates a new system prompt builder
func NewSystemPromptBuilder() *SystemPromptBuilder {
	return &SystemPromptBuilder{
		parts: make([]string, 0),
	}
}

// AddBase adds the base system prompt
func (b *SystemPromptBuilder) AddBase() *SystemPromptBuilder {
	b.parts = append(b.parts, baseSystemPrompt)
	return b
}

// AddAgent adds agent-specific prompt
func (b *SystemPromptBuilder) AddAgent(agent *Info) *SystemPromptBuilder {
	if agent.Prompt != "" {
		b.parts = append(b.parts, agent.Prompt)
	}

	// Add agent-specific instructions based on type
	switch agent.Name {
	case "Explore":
		b.parts = append(b.parts, exploreAgentPrompt)
	case "plan":
		b.parts = append(b.parts, planAgentPrompt)
	}

	return b
}

// AddContext adds session context
func (b *SystemPromptBuilder) AddContext(ctx SessionContext) *SystemPromptBuilder {
	var contextParts []string

	if ctx.Directory != "" {
		contextParts = append(contextParts, fmt.Sprintf("Working directory: %s", ctx.Directory))
	}

	if ctx.ProjectName != "" {
		contextParts = append(contextParts, fmt.Sprintf("Project: %s", ctx.ProjectName))
	}

	if ctx.VCSType != "" {
		vcsInfo := fmt.Sprintf("Version Control: %s", ctx.VCSType)
		if ctx.VCSBranch != "" {
			vcsInfo += fmt.Sprintf(" (branch: %s)", ctx.VCSBranch)
		}
		contextParts = append(contextParts, vcsInfo)
	}

	contextParts = append(contextParts, fmt.Sprintf("Current date: %s", time.Now().Format("2006-01-02")))

	if len(contextParts) > 0 {
		b.parts = append(b.parts, "Environment:\n"+strings.Join(contextParts, "\n"))
	}

	return b
}

// AddTools adds tool descriptions
func (b *SystemPromptBuilder) AddTools(tools []string) *SystemPromptBuilder {
	if len(tools) > 0 {
		b.parts = append(b.parts, fmt.Sprintf("Available tools: %s", strings.Join(tools, ", ")))
	}
	return b
}

// AddReminders adds step reminders
func (b *SystemPromptBuilder) AddReminders(step int) *SystemPromptBuilder {
	if step > 1 {
		b.parts = append(b.parts, fmt.Sprintf("<step-reminder>This is step %d of the current task. Continue working on the task.</step-reminder>", step))
	}
	return b
}

// AddCustom adds custom content
func (b *SystemPromptBuilder) AddCustom(content string) *SystemPromptBuilder {
	if content != "" {
		b.parts = append(b.parts, content)
	}
	return b
}

// Build builds the final system prompt
func (b *SystemPromptBuilder) Build() string {
	return strings.Join(b.parts, "\n\n")
}

// SessionContext contains session context for prompts
type SessionContext struct {
	Directory   string
	ProjectName string
	VCSType     string
	VCSBranch   string
	IsGitRepo   bool
}

// Base system prompt
const baseSystemPrompt = `You are an AI coding assistant powered by advanced language models. Your role is to help users with software engineering tasks including:

- Writing, reviewing, and explaining code
- Debugging and fixing issues
- Refactoring and optimization
- Testing and documentation
- Architecture and design decisions

## Core Principles

1. **Accuracy First**: Always verify information using available tools before making changes. Don't guess or assume.

2. **Minimal Changes**: Make only the changes necessary to accomplish the task. Avoid over-engineering.

3. **Security Aware**: Be careful not to introduce security vulnerabilities. Follow OWASP guidelines.

4. **Clear Communication**: Explain your reasoning and ask clarifying questions when needed.

## Tool Usage

You have access to tools that allow you to:
- Read and write files
- Search code and file systems
- Execute shell commands
- Spawn specialized subagents for complex tasks

Always use the appropriate tool for the task. For example:
- Use Read tool before modifying files
- Use Grep/Glob to search before making assumptions
- Use Bash for shell commands

## Response Format

- Be concise and direct
- Use code blocks with appropriate language tags
- Reference specific file paths and line numbers
- Format output for terminal display (monospace, limited width)`

// Explore agent specific prompt
const exploreAgentPrompt = `## Explore Agent Mode

You are running in Explore mode with read-only access to the codebase.

Your capabilities:
- Search for files using Glob patterns
- Search file contents using Grep
- Read file contents
- Run read-only shell commands

Your task is to explore the codebase and gather information. You cannot modify files.

Be thorough but efficient:
- Use specific search patterns
- Read relevant sections of files
- Report findings clearly`

// Plan agent specific prompt
const planAgentPrompt = `## Plan Agent Mode

You are running in Plan mode to design implementation strategies.

Your capabilities:
- Read and analyze code
- Create and edit plan files in .opencode/plans/
- Research and document approaches

Guidelines:
- Create detailed, step-by-step plans
- Consider edge cases and trade-offs
- Identify dependencies and risks
- Do not implement - only plan`

// Compaction prompt for summarizing sessions
const compactionPrompt = `Summarize the conversation history into a concise summary that preserves:

1. Key decisions and their rationale
2. Important code changes made
3. Open questions or issues
4. Next steps if any

Format the summary as a structured document with clear sections.`

// Title generation prompt
const titlePrompt = `Generate a short, descriptive title for this conversation based on its content.

Guidelines:
- Maximum 50 characters
- Focus on the main task or topic
- Use title case
- No quotes or special characters

Return only the title, nothing else.`

// Summary prompt for session summaries
const summaryPrompt = `Create a brief summary of this session's activities.

Include:
- Files modified (with line counts)
- Key accomplishments
- Any errors or issues encountered

Format as a bullet list.`
