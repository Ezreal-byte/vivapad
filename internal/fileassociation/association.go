package fileassociation

var devExtensions = []string{
	".txt", ".md", ".markdown", ".json", ".json5", ".jsonc",
	".yaml", ".yml", ".xml", ".csv", ".tsv", ".log",
	".ini", ".toml", ".conf", ".cfg", ".env",
	".go", ".py", ".js", ".ts", ".jsx", ".tsx",
	".html", ".css", ".scss", ".sql", ".sh", ".bat", ".ps1",
}

type entry struct {
	Path  string
	Name  string
	Value string
}

func extensionlessEntries(program string) []entry {
	return []entry{
		{Path: `Software\Classes\dev.vivapad.app.noext\shell\open\command`, Value: `"` + program + `" "%1"`},
		{Path: `Software\Classes\.\OpenWithProgids`, Name: "dev.vivapad.app.noext"},
		{Path: `Software\Classes\Applications\vivapad.exe\SupportedTypes`, Name: "."},
	}
}

func explorerContextEntries(program string) []entry {
	return []entry{
		{Path: `Software\Classes\*\shell\VivaPad`, Value: "Edit with VivaPad"},
		{Path: `Software\Classes\*\shell\VivaPad`, Name: "Icon", Value: program + ",0"},
		{Path: `Software\Classes\*\shell\VivaPad\command`, Value: `"` + program + `" "%1"`},
	}
}

func devExtensionEntries(program string) []entry {
	entries := make([]entry, 0, 1+len(devExtensions)*2)
	entries = append(entries, entry{
		Path:  `Software\Classes\dev.vivapad.app.text\shell\open\command`,
		Value: `"` + program + `" "%1"`,
	})
	for _, ext := range devExtensions {
		entries = append(entries,
			entry{Path: `Software\Classes\` + ext + `\OpenWithProgids`, Name: "dev.vivapad.app.text"},
			entry{Path: `Software\Classes\Applications\vivapad.exe\SupportedTypes`, Name: ext},
		)
	}
	return entries
}
