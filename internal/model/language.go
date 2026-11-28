package model

import (
	"path"
	"strings"
)

var languageByFilename = map[string]string{
	"cmakelists.txt": "CMake",
	"dockerfile":     "Dockerfile",
	"gemfile":        "Ruby",
	"jenkinsfile":    "Groovy",
	"makefile":       "Makefile",
	"rakefile":       "Ruby",
}

var languageByExtension = map[string]string{
	".bash":  "Shell",
	".c":     "C",
	".cc":    "C++",
	".cjs":   "JavaScript",
	".clj":   "Clojure",
	".cmake": "CMake",
	".cpp":   "C++",
	".cs":    "C#",
	".css":   "CSS",
	".cxx":   "C++",
	".dart":  "Dart",
	".ex":    "Elixir",
	".exs":   "Elixir",
	".go":    "Go",
	".h":     "C",
	".hpp":   "C++",
	".html":  "HTML",
	".java":  "Java",
	".js":    "JavaScript",
	".json":  "JSON",
	".jsx":   "JavaScript",
	".kt":    "Kotlin",
	".kts":   "Kotlin",
	".lua":   "Lua",
	".md":    "Markdown",
	".mjs":   "JavaScript",
	".php":   "PHP",
	".pl":    "Perl",
	".py":    "Python",
	".rb":    "Ruby",
	".rs":    "Rust",
	".scala": "Scala",
	".sh":    "Shell",
	".sql":   "SQL",
	".swift": "Swift",
	".toml":  "TOML",
	".ts":    "TypeScript",
	".tsx":   "TypeScript",
	".vue":   "Vue",
	".xml":   "XML",
	".yaml":  "YAML",
	".yml":   "YAML",
	".zsh":   "Shell",
}

// LanguageForPath classifies text files by known filenames and extensions.
func LanguageForPath(filePath string) string {
	name := strings.ToLower(path.Base(filePath))
	if language, ok := languageByFilename[name]; ok {
		return language
	}
	return languageByExtension[path.Ext(name)]
}
