package fileassociation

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
