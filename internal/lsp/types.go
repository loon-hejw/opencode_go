// Package lsp provides Language Server Protocol client implementation
package lsp

import (
	"fmt"
	"net/url"
	"strings"
)

// Position represents a position in a text document
type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

// Range represents a range in a text document
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// Location represents a location in a document
type Location struct {
	URI   string `json:"uri"`
	Range Range  `json:"range"`
}

// DiagnosticSeverity represents the severity of a diagnostic
type DiagnosticSeverity int

const (
	DiagnosticSeverityError       DiagnosticSeverity = 1
	DiagnosticSeverityWarning     DiagnosticSeverity = 2
	DiagnosticSeverityInformation DiagnosticSeverity = 3
	DiagnosticSeverityHint        DiagnosticSeverity = 4
)

// Diagnostic represents a diagnostic message
type Diagnostic struct {
	Range              Range              `json:"range"`
	Severity           DiagnosticSeverity `json:"severity,omitempty"`
	Code               interface{}        `json:"code,omitempty"` // string | int
	CodeDescription    *CodeDescription   `json:"codeDescription,omitempty"`
	Source             string             `json:"source,omitempty"`
	Message            string             `json:"message"`
	Tags               []int              `json:"tags,omitempty"`
	RelatedInformation []DiagnosticRelatedInformation `json:"relatedInformation,omitempty"`
	Data               interface{}        `json:"data,omitempty"`
}

// CodeDescription describes a diagnostic code
type CodeDescription struct {
	Href string `json:"href"`
}

// DiagnosticRelatedInformation represents related diagnostic info
type DiagnosticRelatedInformation struct {
	Location Location `json:"location"`
	Message  string   `json:"message"`
}

// TextDocumentIdentifier identifies a text document
type TextDocumentIdentifier struct {
	URI string `json:"uri"`
}

// TextDocumentPositionParams represents position in a document
type TextDocumentPositionParams struct {
	TextDocument TextDocumentIdentifier `json:"textDocument"`
	Position     Position               `json:"position"`
}

// VersionedTextDocumentIdentifier identifies a versioned text document
type VersionedTextDocumentIdentifier struct {
	TextDocumentIdentifier
	Version int `json:"version"`
}

// TextDocumentItem represents a text document
type TextDocumentItem struct {
	URI        string `json:"uri"`
	LanguageID string `json:"languageId"`
	Version    int    `json:"version"`
	Text       string `json:"text"`
}

// TextDocumentContentChangeEvent represents a change to a text document
type TextDocumentContentChangeEvent struct {
	Range       *Range `json:"range,omitempty"`
	RangeLength int    `json:"rangeLength,omitempty"`
	Text        string `json:"text"`
}

// PublishDiagnosticsParams represents diagnostics for a document
type PublishDiagnosticsParams struct {
	URI         string       `json:"uri"`
	Version     *int         `json:"version,omitempty"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}

// InitializeParams represents initialization parameters
type InitializeParams struct {
	ProcessID             int                 `json:"processId"`
	RootPath              string              `json:"rootPath,omitempty"`
	RootURI               string              `json:"rootUri"`
	Capabilities          ClientCapabilities  `json:"capabilities"`
	InitializationOptions interface{}         `json:"initializationOptions,omitempty"`
	Trace                 string              `json:"trace,omitempty"`
	WorkspaceFolders      []WorkspaceFolder   `json:"workspaceFolders,omitempty"`
}

// ClientCapabilities represents client capabilities
type ClientCapabilities struct {
	Workspace    *WorkspaceClientCapabilities    `json:"workspace,omitempty"`
	TextDocument *TextDocumentClientCapabilities `json:"textDocument,omitempty"`
	Window       *WindowClientCapabilities       `json:"window,omitempty"`
	General      *GeneralClientCapabilities      `json:"general,omitempty"`
}

// WorkspaceClientCapabilities represents workspace capabilities
type WorkspaceClientCapabilities struct {
	ApplyEdit              bool                           `json:"applyEdit,omitempty"`
	WorkspaceEdit          *WorkspaceEditCapabilities     `json:"workspaceEdit,omitempty"`
	DidChangeConfiguration *DidChangeConfigurationCapabilities `json:"didChangeConfiguration,omitempty"`
	DidChangeWatchedFiles  *DidChangeWatchedFilesCapabilities  `json:"didChangeWatchedFiles,omitempty"`
	Symbol                 *WorkspaceSymbolCapabilities   `json:"symbol,omitempty"`
	WorkspaceFolders       bool                           `json:"workspaceFolders,omitempty"`
	Configuration          bool                           `json:"configuration,omitempty"`
}

// WorkspaceEditCapabilities represents workspace edit capabilities
type WorkspaceEditCapabilities struct {
	DocumentChanges bool `json:"documentChanges,omitempty"`
}

// DidChangeConfigurationCapabilities represents config change capabilities
type DidChangeConfigurationCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
}

// DidChangeWatchedFilesCapabilities represents file watch capabilities
type DidChangeWatchedFilesCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
}

// WorkspaceSymbolCapabilities represents workspace symbol capabilities
type WorkspaceSymbolCapabilities struct {
	DynamicRegistration bool                        `json:"dynamicRegistration,omitempty"`
	SymbolKind          *SymbolKindCapabilities     `json:"symbolKind,omitempty"`
}

// SymbolKindCapabilities represents symbol kind capabilities
type SymbolKindCapabilities struct {
	ValueSet []int `json:"valueSet,omitempty"` // SymbolKind values
}

// TextDocumentClientCapabilities represents text document capabilities
type TextDocumentClientCapabilities struct {
	Synchronization    *TextDocumentSyncCapabilities    `json:"synchronization,omitempty"`
	Completion         *CompletionCapabilities          `json:"completion,omitempty"`
	Hover              *HoverCapabilities               `json:"hover,omitempty"`
	SignatureHelp      *SignatureHelpCapabilities       `json:"signatureHelp,omitempty"`
	Declaration        *DeclarationCapabilities         `json:"declaration,omitempty"`
	Definition         *DefinitionCapabilities          `json:"definition,omitempty"`
	TypeDefinition     *TypeDefinitionCapabilities      `json:"typeDefinition,omitempty"`
	Implementation     *ImplementationCapabilities      `json:"implementation,omitempty"`
	References         *ReferenceCapabilities           `json:"references,omitempty"`
	DocumentHighlight  *DocumentHighlightCapabilities   `json:"documentHighlight,omitempty"`
	DocumentSymbol     *DocumentSymbolCapabilities      `json:"documentSymbol,omitempty"`
	CodeAction         *CodeActionCapabilities          `json:"codeAction,omitempty"`
	CodeLens           *CodeLensCapabilities            `json:"codeLens,omitempty"`
	DocumentLink       *DocumentLinkCapabilities        `json:"documentLink,omitempty"`
	Formatting         *FormattingCapabilities          `json:"formatting,omitempty"`
	RangeFormatting    *RangeFormattingCapabilities     `json:"rangeFormatting,omitempty"`
	OnTypeFormatting   *OnTypeFormattingCapabilities    `json:"onTypeFormatting,omitempty"`
	Rename             *RenameCapabilities              `json:"rename,omitempty"`
	PublishDiagnostics *PublishDiagnosticsCapabilities  `json:"publishDiagnostics,omitempty"`
	CallHierarchy      *CallHierarchyCapabilities       `json:"callHierarchy,omitempty"`
}

// TextDocumentSyncCapabilities represents sync capabilities
type TextDocumentSyncCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
	WillSave            bool `json:"willSave,omitempty"`
	WillSaveWaitUntil   bool `json:"willSaveWaitUntil,omitempty"`
	DidSave             bool `json:"didSave,omitempty"`
}

// Various capability types (simplified for brevity)
type CompletionCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
}
type HoverCapabilities struct {
	DynamicRegistration bool     `json:"dynamicRegistration,omitempty"`
	ContentFormat       []string `json:"contentFormat,omitempty"`
}
type SignatureHelpCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
}
type DeclarationCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
	LinkSupport         bool `json:"linkSupport,omitempty"`
}
type DefinitionCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
	LinkSupport         bool `json:"linkSupport,omitempty"`
}
type TypeDefinitionCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
	LinkSupport         bool `json:"linkSupport,omitempty"`
}
type ImplementationCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
	LinkSupport         bool `json:"linkSupport,omitempty"`
}
type ReferenceCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
}
type DocumentHighlightCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
}
type DocumentSymbolCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
}
type CodeActionCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
}
type CodeLensCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
}
type DocumentLinkCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
}
type FormattingCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
}
type RangeFormattingCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
}
type OnTypeFormattingCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
}
type RenameCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
	PrepareSupport      bool `json:"prepareSupport,omitempty"`
}
type PublishDiagnosticsCapabilities struct {
	RelatedInformation     bool `json:"relatedInformation,omitempty"`
	TagSupport             *TagSupportCapabilities `json:"tagSupport,omitempty"`
	VersionSupport         bool `json:"versionSupport,omitempty"`
	CodeDescriptionSupport bool `json:"codeDescriptionSupport,omitempty"`
	DataSupport            bool `json:"dataSupport,omitempty"`
}
type TagSupportCapabilities struct {
	ValueSet []int `json:"valueSet,omitempty"`
}
type CallHierarchyCapabilities struct {
	DynamicRegistration bool `json:"dynamicRegistration,omitempty"`
}

// WindowClientCapabilities represents window capabilities
type WindowClientCapabilities struct {
	WorkDoneProgress bool `json:"workDoneProgress,omitempty"`
}

// GeneralClientCapabilities represents general capabilities
type GeneralClientCapabilities struct {
	StaleRequestSupport *StaleRequestSupport `json:"staleRequestSupport,omitempty"`
}

// StaleRequestSupport for cancellation
type StaleRequestSupport struct {
	Cancel                bool     `json:"cancel,omitempty"`
	RetryOnContentModified []string `json:"retryOnContentModified,omitempty"`
}

// WorkspaceFolder represents a workspace folder
type WorkspaceFolder struct {
	URI  string `json:"uri"`
	Name string `json:"name"`
}

// InitializeResult represents initialization result
type InitializeResult struct {
	Capabilities ServerCapabilities `json:"capabilities"`
	ServerInfo   *ServerInfo        `json:"serverInfo,omitempty"`
}

// ServerCapabilities represents server capabilities
type ServerCapabilities struct {
	TextDocumentSync           interface{}                    `json:"textDocumentSync,omitempty"`
	CompletionProvider         *CompletionOptions             `json:"completionProvider,omitempty"`
	HoverProvider              interface{}                    `json:"hoverProvider,omitempty"`
	SignatureHelpProvider      *SignatureHelpOptions          `json:"signatureHelpProvider,omitempty"`
	DeclarationProvider        interface{}                    `json:"declarationProvider,omitempty"`
	DefinitionProvider         interface{}                    `json:"definitionProvider,omitempty"`
	TypeDefinitionProvider     interface{}                    `json:"typeDefinitionProvider,omitempty"`
	ImplementationProvider     interface{}                    `json:"implementationProvider,omitempty"`
	ReferencesProvider         interface{}                    `json:"referencesProvider,omitempty"`
	DocumentHighlightProvider  interface{}                    `json:"documentHighlightProvider,omitempty"`
	DocumentSymbolProvider     interface{}                    `json:"documentSymbolProvider,omitempty"`
	CodeActionProvider         interface{}                    `json:"codeActionProvider,omitempty"`
	CodeLensProvider           *CodeLensOptions               `json:"codeLensProvider,omitempty"`
	DocumentLinkProvider       *DocumentLinkOptions           `json:"documentLinkProvider,omitempty"`
	DocumentFormattingProvider interface{}                    `json:"documentFormattingProvider,omitempty"`
	RenameProvider             interface{}                    `json:"renameProvider,omitempty"`
	WorkspaceSymbolProvider    interface{}                    `json:"workspaceSymbolProvider,omitempty"`
	ExecuteCommandProvider     *ExecuteCommandOptions         `json:"executeCommandProvider,omitempty"`
	CallHierarchyProvider      interface{}                    `json:"callHierarchyProvider,omitempty"`
}

// CompletionOptions for completion provider
type CompletionOptions struct {
	TriggerCharacters   []string `json:"triggerCharacters,omitempty"`
	ResolveProvider     bool     `json:"resolveProvider,omitempty"`
	WorkDoneProgress    bool     `json:"workDoneProgress,omitempty"`
}

// SignatureHelpOptions for signature help
type SignatureHelpOptions struct {
	TriggerCharacters   []string `json:"triggerCharacters,omitempty"`
	RetriggerCharacters []string `json:"retriggerCharacters,omitempty"`
}

// CodeLensOptions for code lens
type CodeLensOptions struct {
	ResolveProvider bool `json:"resolveProvider,omitempty"`
}

// DocumentLinkOptions for document links
type DocumentLinkOptions struct {
	ResolveProvider bool `json:"resolveProvider,omitempty"`
}

// ExecuteCommandOptions for commands
type ExecuteCommandOptions struct {
	Commands []string `json:"commands,omitempty"`
}

// ServerInfo represents server information
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

// SymbolKind represents the kind of a symbol
type SymbolKind int

const (
	SymbolKindFile          SymbolKind = 1
	SymbolKindModule        SymbolKind = 2
	SymbolKindNamespace     SymbolKind = 3
	SymbolKindPackage       SymbolKind = 4
	SymbolKindClass         SymbolKind = 5
	SymbolKindMethod        SymbolKind = 6
	SymbolKindProperty      SymbolKind = 7
	SymbolKindField         SymbolKind = 8
	SymbolKindConstructor   SymbolKind = 9
	SymbolKindEnum          SymbolKind = 10
	SymbolKindInterface     SymbolKind = 11
	SymbolKindFunction      SymbolKind = 12
	SymbolKindVariable      SymbolKind = 13
	SymbolKindConstant      SymbolKind = 14
	SymbolKindString        SymbolKind = 15
	SymbolKindNumber        SymbolKind = 16
	SymbolKindBoolean       SymbolKind = 17
	SymbolKindArray         SymbolKind = 18
	SymbolKindObject        SymbolKind = 19
	SymbolKindKey           SymbolKind = 20
	SymbolKindNull          SymbolKind = 21
	SymbolKindEnumMember    SymbolKind = 22
	SymbolKindStruct        SymbolKind = 23
	SymbolKindEvent         SymbolKind = 24
	SymbolKindOperator      SymbolKind = 25
	SymbolKindTypeParameter SymbolKind = 26
)

// DocumentSymbol represents a symbol in a document
type DocumentSymbol struct {
	Name           string           `json:"name"`
	Detail         string           `json:"detail,omitempty"`
	Kind           SymbolKind       `json:"kind"`
	Tags           []int            `json:"tags,omitempty"`
	Deprecated     bool             `json:"deprecated,omitempty"`
	Range          Range            `json:"range"`
	SelectionRange Range            `json:"selectionRange"`
	Children       []DocumentSymbol `json:"children,omitempty"`
}

// SymbolInformation represents symbol information
type SymbolInformation struct {
	Name          string     `json:"name"`
	Kind          SymbolKind `json:"kind"`
	Tags          []int      `json:"tags,omitempty"`
	Deprecated    bool       `json:"deprecated,omitempty"`
	Location      Location   `json:"location"`
	ContainerName string     `json:"containerName,omitempty"`
}

// Hover represents hover information
type Hover struct {
	Contents MarkupContent `json:"contents"`
	Range    *Range        `json:"range,omitempty"`
}

// MarkupContent represents markup content
type MarkupContent struct {
	Kind  string `json:"kind"` // "plaintext" | "markdown"
	Value string `json:"value"`
}

// CallHierarchyItem represents a call hierarchy item
type CallHierarchyItem struct {
	Name           string `json:"name"`
	Kind           SymbolKind `json:"kind"`
	Tags           []int  `json:"tags,omitempty"`
	Detail         string `json:"detail,omitempty"`
	URI            string `json:"uri"`
	Range          Range  `json:"range"`
	SelectionRange Range  `json:"selectionRange"`
	Data           interface{} `json:"data,omitempty"`
}

// CallHierarchyIncomingCall represents an incoming call
type CallHierarchyIncomingCall struct {
	From       CallHierarchyItem `json:"from"`
	FromRanges []Range           `json:"fromRanges"`
}

// CallHierarchyOutgoingCall represents an outgoing call
type CallHierarchyOutgoingCall struct {
	To         CallHierarchyItem `json:"to"`
	FromRanges []Range           `json:"fromRanges"`
}

// Helper functions

// FilePathToURI converts a file path to a URI
func FilePathToURI(path string) string {
	if strings.HasPrefix(path, "file://") {
		return path
	}
	u := &url.URL{
		Scheme: "file",
		Path:   path,
	}
	return u.String()
}

// URIToFilePath converts a URI to a file path
func URIToFilePath(uri string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil {
		return "", err
	}
	if u.Scheme != "file" {
		return "", fmt.Errorf("not a file URI: %s", uri)
	}
	return u.Path, nil
}

// SeverityString returns a string representation of the severity
func (s DiagnosticSeverity) String() string {
	switch s {
	case DiagnosticSeverityError:
		return "error"
	case DiagnosticSeverityWarning:
		return "warning"
	case DiagnosticSeverityInformation:
		return "info"
	case DiagnosticSeverityHint:
		return "hint"
	default:
		return "unknown"
	}
}

// FormatDiagnostic formats a diagnostic for display
func FormatDiagnostic(d Diagnostic, filePath string) string {
	severity := d.Severity.String()
	line := d.Range.Start.Line + 1
	col := d.Range.Start.Character + 1

	source := ""
	if d.Source != "" {
		source = fmt.Sprintf("[%s] ", d.Source)
	}

	return fmt.Sprintf("%s:%d:%d: %s%s: %s", filePath, line, col, source, severity, d.Message)
}

// DefaultClientCapabilities returns default client capabilities
func DefaultClientCapabilities() ClientCapabilities {
	return ClientCapabilities{
		Workspace: &WorkspaceClientCapabilities{
			ApplyEdit: true,
			WorkspaceEdit: &WorkspaceEditCapabilities{
				DocumentChanges: true,
			},
			DidChangeConfiguration: &DidChangeConfigurationCapabilities{
				DynamicRegistration: true,
			},
			Symbol: &WorkspaceSymbolCapabilities{
				DynamicRegistration: true,
			},
			WorkspaceFolders: true,
			Configuration:    true,
		},
		TextDocument: &TextDocumentClientCapabilities{
			Synchronization: &TextDocumentSyncCapabilities{
				DynamicRegistration: true,
				WillSave:            true,
				WillSaveWaitUntil:   true,
				DidSave:             true,
			},
			Hover: &HoverCapabilities{
				DynamicRegistration: true,
				ContentFormat:       []string{"markdown", "plaintext"},
			},
			Definition: &DefinitionCapabilities{
				DynamicRegistration: true,
				LinkSupport:         true,
			},
			Implementation: &ImplementationCapabilities{
				DynamicRegistration: true,
				LinkSupport:         true,
			},
			References: &ReferenceCapabilities{
				DynamicRegistration: true,
			},
			DocumentSymbol: &DocumentSymbolCapabilities{
				DynamicRegistration: true,
			},
			PublishDiagnostics: &PublishDiagnosticsCapabilities{
				RelatedInformation:     true,
				VersionSupport:         true,
				CodeDescriptionSupport: true,
				DataSupport:            true,
			},
			CallHierarchy: &CallHierarchyCapabilities{
				DynamicRegistration: true,
			},
		},
		Window: &WindowClientCapabilities{
			WorkDoneProgress: true,
		},
	}
}
