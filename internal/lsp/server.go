// Package lsp provides LSP server definitions
package lsp

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ServerDefinition defines an LSP server configuration
type ServerDefinition struct {
	ID           string
	Name         string
	Command      []string
	Extensions   []string
	RootMarkers  []string
	Env          map[string]string
	InitOptions  interface{}
	Disabled     bool
	Experimental bool
}

// LanguageServers contains built-in server definitions
var LanguageServers = map[string]*ServerDefinition{
	"typescript": {
		ID:          "typescript",
		Name:        "TypeScript Language Server",
		Command:     []string{"typescript-language-server", "--stdio"},
		Extensions:  []string{".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs"},
		RootMarkers: []string{"package.json", "tsconfig.json", "jsconfig.json"},
	},
	"gopls": {
		ID:          "gopls",
		Name:        "Go Language Server",
		Command:     []string{"gopls", "serve"},
		Extensions:  []string{".go"},
		RootMarkers: []string{"go.mod", "go.sum", "go.work"},
	},
	"rust-analyzer": {
		ID:          "rust-analyzer",
		Name:        "Rust Analyzer",
		Command:     []string{"rust-analyzer"},
		Extensions:  []string{".rs"},
		RootMarkers: []string{"Cargo.toml", "Cargo.lock"},
	},
	"pyright": {
		ID:          "pyright",
		Name:        "Pyright",
		Command:     []string{"pyright-langserver", "--stdio"},
		Extensions:  []string{".py", ".pyi"},
		RootMarkers: []string{"pyproject.toml", "setup.py", "requirements.txt", "pyrightconfig.json"},
	},
	"clangd": {
		ID:          "clangd",
		Name:        "Clangd",
		Command:     []string{"clangd"},
		Extensions:  []string{".c", ".cpp", ".cc", ".cxx", ".h", ".hpp", ".hxx"},
		RootMarkers: []string{"compile_commands.json", "CMakeLists.txt", ".clangd"},
	},
	"ruby-lsp": {
		ID:          "ruby-lsp",
		Name:        "Ruby LSP",
		Command:     []string{"ruby-lsp"},
		Extensions:  []string{".rb", ".rake", ".gemspec"},
		RootMarkers: []string{"Gemfile", ".ruby-version"},
	},
	"solargraph": {
		ID:          "solargraph",
		Name:        "Solargraph",
		Command:     []string{"solargraph", "stdio"},
		Extensions:  []string{".rb", ".rake"},
		RootMarkers: []string{"Gemfile"},
	},
	"java-jdtls": {
		ID:          "java-jdtls",
		Name:        "Eclipse JDT.LS",
		Command:     []string{"jdtls"},
		Extensions:  []string{".java"},
		RootMarkers: []string{"pom.xml", "build.gradle", ".project"},
	},
	"kotlin": {
		ID:          "kotlin",
		Name:        "Kotlin Language Server",
		Command:     []string{"kotlin-language-server"},
		Extensions:  []string{".kt", ".kts"},
		RootMarkers: []string{"build.gradle", "build.gradle.kts", "pom.xml"},
	},
	"lua-language-server": {
		ID:          "lua-language-server",
		Name:        "Lua Language Server",
		Command:     []string{"lua-language-server"},
		Extensions:  []string{".lua"},
		RootMarkers: []string{".luarc.json", ".luacheckrc"},
	},
	"zls": {
		ID:          "zls",
		Name:        "Zig Language Server",
		Command:     []string{"zls"},
		Extensions:  []string{".zig"},
		RootMarkers: []string{"build.zig", "build.zig.zon"},
	},
	"elixir-ls": {
		ID:          "elixir-ls",
		Name:        "Elixir LS",
		Command:     []string{"elixir-ls"},
		Extensions:  []string{".ex", ".exs"},
		RootMarkers: []string{"mix.exs", "mix.lock"},
	},
	"erlang-ls": {
		ID:          "erlang-ls",
		Name:        "Erlang LS",
		Command:     []string{"erlang_ls"},
		Extensions:  []string{".erl", ".hrl"},
		RootMarkers: []string{"rebar.config", "erlang.mk"},
	},
	"haskell": {
		ID:          "haskell",
		Name:        "Haskell Language Server",
		Command:     []string{"haskell-language-server-wrapper", "--lsp"},
		Extensions:  []string{".hs", ".lhs"},
		RootMarkers: []string{"stack.yaml", "cabal.project", "*.cabal"},
	},
	"ocaml-lsp": {
		ID:          "ocaml-lsp",
		Name:        "OCaml LSP",
		Command:     []string{"ocamllsp"},
		Extensions:  []string{".ml", ".mli"},
		RootMarkers: []string{"dune-project", "dune", "*.opam"},
	},
	"svelte": {
		ID:          "svelte",
		Name:        "Svelte Language Server",
		Command:     []string{"svelteserver", "--stdio"},
		Extensions:  []string{".svelte"},
		RootMarkers: []string{"svelte.config.js", "package.json"},
	},
	"vue": {
		ID:          "vue",
		Name:        "Vue Language Server",
		Command:     []string{"vue-language-server", "--stdio"},
		Extensions:  []string{".vue"},
		RootMarkers: []string{"vite.config.ts", "vite.config.js", "package.json"},
	},
	"astro": {
		ID:          "astro",
		Name:        "Astro Language Server",
		Command:     []string{"astro-ls", "--stdio"},
		Extensions:  []string{".astro"},
		RootMarkers: []string{"astro.config.mjs", "package.json"},
	},
	"bash": {
		ID:          "bash",
		Name:        "Bash Language Server",
		Command:     []string{"bash-language-server", "start"},
		Extensions:  []string{".sh", ".bash"},
		RootMarkers: []string{},
	},
	"yaml": {
		ID:          "yaml",
		Name:        "YAML Language Server",
		Command:     []string{"yaml-language-server", "--stdio"},
		Extensions:  []string{".yaml", ".yml"},
		RootMarkers: []string{},
	},
	"json": {
		ID:          "json",
		Name:        "JSON Language Server",
		Command:     []string{"vscode-json-language-server", "--stdio"},
		Extensions:  []string{".json", ".jsonc"},
		RootMarkers: []string{},
	},
	"css": {
		ID:          "css",
		Name:        "CSS Language Server",
		Command:     []string{"vscode-css-language-server", "--stdio"},
		Extensions:  []string{".css", ".scss", ".less"},
		RootMarkers: []string{},
	},
	"html": {
		ID:          "html",
		Name:        "HTML Language Server",
		Command:     []string{"vscode-html-language-server", "--stdio"},
		Extensions:  []string{".html", ".htm"},
		RootMarkers: []string{},
	},
	"terraform": {
		ID:          "terraform",
		Name:        "Terraform LS",
		Command:     []string{"terraform-ls", "serve"},
		Extensions:  []string{".tf", ".tfvars"},
		RootMarkers: []string{".terraform", "main.tf"},
	},
	"docker": {
		ID:          "docker",
		Name:        "Docker Language Server",
		Command:     []string{"docker-langserver", "--stdio"},
		Extensions:  []string{"Dockerfile"},
		RootMarkers: []string{},
	},
	"graphql": {
		ID:          "graphql",
		Name:        "GraphQL Language Server",
		Command:     []string{"graphql-lsp", "server", "-m", "stream"},
		Extensions:  []string{".graphql", ".gql"},
		RootMarkers: []string{".graphqlrc", "graphql.config.js"},
	},
	"prisma": {
		ID:          "prisma",
		Name:        "Prisma Language Server",
		Command:     []string{"prisma-language-server", "--stdio"},
		Extensions:  []string{".prisma"},
		RootMarkers: []string{"schema.prisma"},
	},
	"tailwindcss": {
		ID:          "tailwindcss",
		Name:        "Tailwind CSS Language Server",
		Command:     []string{"tailwindcss-language-server", "--stdio"},
		Extensions:  []string{".html", ".jsx", ".tsx", ".vue", ".svelte"},
		RootMarkers: []string{"tailwind.config.js", "tailwind.config.ts"},
	},
	"eslint": {
		ID:          "eslint",
		Name:        "ESLint Language Server",
		Command:     []string{"vscode-eslint-language-server", "--stdio"},
		Extensions:  []string{".js", ".jsx", ".ts", ".tsx", ".mjs"},
		RootMarkers: []string{".eslintrc", ".eslintrc.js", ".eslintrc.json", "eslint.config.js"},
	},
	"biome": {
		ID:          "biome",
		Name:        "Biome",
		Command:     []string{"biome", "lsp-proxy"},
		Extensions:  []string{".js", ".jsx", ".ts", ".tsx", ".json"},
		RootMarkers: []string{"biome.json", "biome.jsonc"},
	},
	"marksman": {
		ID:          "marksman",
		Name:        "Marksman",
		Command:     []string{"marksman", "server"},
		Extensions:  []string{".md", ".markdown"},
		RootMarkers: []string{".marksman.toml"},
	},
	"swift": {
		ID:          "swift",
		Name:        "SourceKit-LSP",
		Command:     []string{"sourcekit-lsp"},
		Extensions:  []string{".swift"},
		RootMarkers: []string{"Package.swift"},
	},
	"csharp": {
		ID:          "csharp",
		Name:        "OmniSharp",
		Command:     []string{"omnisharp", "-lsp"},
		Extensions:  []string{".cs"},
		RootMarkers: []string{"*.csproj", "*.sln"},
	},
	"fsharp": {
		ID:          "fsharp",
		Name:        "FsAutoComplete",
		Command:     []string{"fsautocomplete"},
		Extensions:  []string{".fs", ".fsx", ".fsi"},
		RootMarkers: []string{"*.fsproj", "*.sln"},
	},
	"php": {
		ID:          "php",
		Name:        "Intelephense",
		Command:     []string{"intelephense", "--stdio"},
		Extensions:  []string{".php"},
		RootMarkers: []string{"composer.json"},
	},
	"r": {
		ID:          "r",
		Name:        "R Language Server",
		Command:     []string{"R", "--slave", "-e", "languageserver::run()"},
		Extensions:  []string{".r", ".R", ".rmd"},
		RootMarkers: []string{".Rproj", "DESCRIPTION"},
	},
	"julia": {
		ID:          "julia",
		Name:        "Julia Language Server",
		Command:     []string{"julia", "--startup-file=no", "-e", "using LanguageServer; runserver()"},
		Extensions:  []string{".jl"},
		RootMarkers: []string{"Project.toml", "Manifest.toml"},
	},
	"nim": {
		ID:          "nim",
		Name:        "Nimlsp",
		Command:     []string{"nimlsp"},
		Extensions:  []string{".nim", ".nims"},
		RootMarkers: []string{"*.nimble"},
	},
	"scala": {
		ID:          "scala",
		Name:        "Metals",
		Command:     []string{"metals"},
		Extensions:  []string{".scala", ".sc"},
		RootMarkers: []string{"build.sbt", "build.sc", ".bloop"},
	},
	"clojure": {
		ID:          "clojure",
		Name:        "Clojure LSP",
		Command:     []string{"clojure-lsp"},
		Extensions:  []string{".clj", ".cljs", ".cljc", ".edn"},
		RootMarkers: []string{"deps.edn", "project.clj", "shadow-cljs.edn"},
	},
	"perl": {
		ID:          "perl",
		Name:        "Perl Navigator",
		Command:     []string{"perlnavigator"},
		Extensions:  []string{".pl", ".pm", ".t"},
		RootMarkers: []string{"Makefile.PL", "cpanfile"},
	},
	"toml": {
		ID:          "toml",
		Name:        "Taplo",
		Command:     []string{"taplo", "lsp", "stdio"},
		Extensions:  []string{".toml"},
		RootMarkers: []string{},
	},
	"cmake": {
		ID:          "cmake",
		Name:        "CMake Language Server",
		Command:     []string{"cmake-language-server"},
		Extensions:  []string{"CMakeLists.txt", ".cmake"},
		RootMarkers: []string{"CMakeLists.txt"},
	},
}

// LanguageExtensions maps file extensions to language IDs
var LanguageExtensions = map[string]string{
	".ts":        "typescript",
	".tsx":       "typescriptreact",
	".js":        "javascript",
	".jsx":       "javascriptreact",
	".mjs":       "javascript",
	".cjs":       "javascript",
	".go":        "go",
	".rs":        "rust",
	".py":        "python",
	".pyi":       "python",
	".c":         "c",
	".cpp":       "cpp",
	".cc":        "cpp",
	".cxx":       "cpp",
	".h":         "c",
	".hpp":       "cpp",
	".hxx":       "cpp",
	".rb":        "ruby",
	".rake":      "ruby",
	".gemspec":   "ruby",
	".java":      "java",
	".kt":        "kotlin",
	".kts":       "kotlin",
	".lua":       "lua",
	".zig":       "zig",
	".ex":        "elixir",
	".exs":       "elixir",
	".erl":       "erlang",
	".hrl":       "erlang",
	".hs":        "haskell",
	".lhs":       "haskell",
	".ml":        "ocaml",
	".mli":       "ocaml",
	".svelte":    "svelte",
	".vue":       "vue",
	".astro":     "astro",
	".sh":        "shellscript",
	".bash":      "shellscript",
	".yaml":      "yaml",
	".yml":       "yaml",
	".json":      "json",
	".jsonc":     "jsonc",
	".css":       "css",
	".scss":      "scss",
	".less":      "less",
	".html":      "html",
	".htm":       "html",
	".tf":        "terraform",
	".tfvars":    "terraform",
	".graphql":   "graphql",
	".gql":       "graphql",
	".prisma":    "prisma",
	".md":        "markdown",
	".markdown":  "markdown",
	".swift":     "swift",
	".cs":        "csharp",
	".fs":        "fsharp",
	".fsx":       "fsharp",
	".fsi":       "fsharp",
	".php":       "php",
	".r":         "r",
	".R":         "r",
	".rmd":       "rmarkdown",
	".jl":        "julia",
	".nim":       "nim",
	".nims":      "nim",
	".scala":     "scala",
	".sc":        "scala",
	".clj":       "clojure",
	".cljs":      "clojurescript",
	".cljc":      "clojure",
	".edn":       "clojure",
	".pl":        "perl",
	".pm":        "perl",
	".t":         "perl",
	".toml":      "toml",
	".cmake":     "cmake",
}

// GetLanguageID returns the language ID for a file path
func GetLanguageID(filePath string) string {
	ext := strings.ToLower(filepath.Ext(filePath))

	// Special cases for files without extensions
	base := filepath.Base(filePath)
	switch base {
	case "Dockerfile":
		return "dockerfile"
	case "Makefile":
		return "makefile"
	case "CMakeLists.txt":
		return "cmake"
	case "Gemfile":
		return "ruby"
	case "Rakefile":
		return "ruby"
	}

	if lang, ok := LanguageExtensions[ext]; ok {
		return lang
	}
	return ""
}

// GetServersForFile returns server definitions that can handle a file
func GetServersForFile(filePath string) []*ServerDefinition {
	ext := strings.ToLower(filepath.Ext(filePath))
	base := filepath.Base(filePath)

	var servers []*ServerDefinition
	for _, def := range LanguageServers {
		if def.Disabled {
			continue
		}

		for _, e := range def.Extensions {
			if strings.ToLower(e) == ext || strings.ToLower(e) == base {
				servers = append(servers, def)
				break
			}
		}
	}
	return servers
}

// FindRoot finds the project root for an LSP server
func FindRoot(filePath string, markers []string, stopAt string) string {
	dir := filepath.Dir(filePath)
	if dir == "" {
		dir = "."
	}

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return dir
	}

	absStopAt := stopAt
	if stopAt != "" {
		absStopAt, _ = filepath.Abs(stopAt)
	}

	current := absDir
	for {
		// Check for markers
		for _, marker := range markers {
			if strings.Contains(marker, "*") {
				// Glob pattern
				matches, _ := filepath.Glob(filepath.Join(current, marker))
				if len(matches) > 0 {
					return current
				}
			} else {
				path := filepath.Join(current, marker)
				if _, err := os.Stat(path); err == nil {
					return current
				}
			}
		}

		// Stop if we reached the stop directory
		if absStopAt != "" && current == absStopAt {
			return current
		}

		// Move up
		parent := filepath.Dir(current)
		if parent == current {
			// Reached root
			return absDir
		}
		current = parent
	}
}

// CommandExists checks if a command exists in PATH
func CommandExists(cmd string) bool {
	_, err := exec.LookPath(cmd)
	return err == nil
}
