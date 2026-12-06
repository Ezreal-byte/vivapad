package workbench

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

// CommandContext exposes a narrow host contract to registered feature commands,
// doubling as the foundation for external process extensions.
type CommandContext interface {
	ActiveText() string
	ActiveSelection() string
	ActiveLanguage() string
	ActiveFilePath() string
	ReplaceActiveText(next string) error
	OpenScratchTab(title, content, language string)
	ShowToast(message string)
	ShowNotice(message string)
	ExecuteCommand(id string) bool
}

// Command describes one executable action registered in the workbench.
type Command struct {
	ID       string
	TitleEN  string
	TitleZH  string
	Category string
	Source   string // "core", "feature:<name>", or "ext:<id>"
	Run      func(ctx CommandContext)
	Enabled  func(ctx CommandContext) bool
}

// Title returns the localized display title for Command.
func (c Command) Title(chinese bool) string {
	if chinese && c.TitleZH != "" {
		return c.TitleZH
	}
	if c.TitleEN != "" {
		return c.TitleEN
	}
	return c.ID
}

// MenuContribution mounts a command into a top-level menu or submenu slot.
type MenuContribution struct {
	Menu      string // e.g. "File", "Edit", "Selection", "Search", "View", "Tools", "Help"
	Group     string
	CommandID string
	Order     int
	Source    string
}

// PanelContribution describes a bottom or side dock panel contributed by a feature or extension.
type PanelContribution struct {
	ID      string
	TitleEN string
	TitleZH string
	Dock    string // "bottom" or "left"
	Source  string
}

// LineDecoration describes an optional line highlight or gutter badge contributed by extensions/features.
type LineDecoration struct {
	Line   int    `json:"line"`
	Badge  string `json:"badge,omitempty"`
	Color  string `json:"color,omitempty"`
	Hover  string `json:"hover,omitempty"`
	Source string `json:"source,omitempty"`
}

// StatusContribution represents an item displayed on the workbench status bar.
type StatusContribution struct {
	ID        string
	Text      string
	Tooltip   string
	CommandID string
	Priority  int
	Source    string
}

// Registry is a concurrency-safe registry for commands, menus, panels, status items,
// and line decorations shared between built-in features and out-of-process extensions.
type Registry struct {
	mu          sync.RWMutex
	commands    map[string]Command
	order       []string
	menus       []MenuContribution
	panels      []PanelContribution
	status      map[string]StatusContribution
	decorations map[string][]LineDecoration // keyed by doc path/key
}

// NewRegistry initializes an empty workbench Registry.
func NewRegistry() *Registry {
	return &Registry{
		commands:    make(map[string]Command, 64),
		status:      make(map[string]StatusContribution),
		decorations: make(map[string][]LineDecoration),
	}
}

// RegisterCommand registers or updates a command by ID.
func (r *Registry) RegisterCommand(cmd Command) error {
	id := strings.TrimSpace(cmd.ID)
	if id == "" {
		return fmt.Errorf("workbench: command ID is required")
	}
	cmd.ID = id
	if cmd.Source == "" {
		cmd.Source = "core"
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.commands[id]; !exists {
		r.order = append(r.order, id)
	}
	r.commands[id] = cmd
	return nil
}

// Command returns a registered command by ID.
func (r *Registry) Command(id string) (Command, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cmd, ok := r.commands[id]
	return cmd, ok
}

// Execute invokes a registered command if found and enabled.
func (r *Registry) Execute(id string, ctx CommandContext) bool {
	cmd, ok := r.Command(id)
	if !ok || cmd.Run == nil {
		return false
	}
	if cmd.Enabled != nil && !cmd.Enabled(ctx) {
		return false
	}
	cmd.Run(ctx)
	return true
}

// Commands returns all registered commands in registration order.
func (r *Registry) Commands() []Command {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Command, 0, len(r.order))
	for _, id := range r.order {
		if cmd, ok := r.commands[id]; ok {
			out = append(out, cmd)
		}
	}
	return out
}

// AddMenu appends a menu contribution.
func (r *Registry) AddMenu(m MenuContribution) {
	if strings.TrimSpace(m.CommandID) == "" || strings.TrimSpace(m.Menu) == "" {
		return
	}
	r.mu.Lock()
	r.menus = append(r.menus, m)
	r.mu.Unlock()
}

// MenusFor returns menu contributions for the named menu sorted by Order.
func (r *Registry) MenusFor(menu string) []MenuContribution {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []MenuContribution
	for _, m := range r.menus {
		if strings.EqualFold(m.Menu, menu) {
			out = append(out, m)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Order < out[j].Order })
	return out
}

// AddPanel registers or replaces a panel contribution.
func (r *Registry) AddPanel(p PanelContribution) {
	if strings.TrimSpace(p.ID) == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i, existing := range r.panels {
		if existing.ID == p.ID {
			r.panels[i] = p
			return
		}
	}
	r.panels = append(r.panels, p)
}

// Panels returns all registered panels for dock (or all panels if dock == "").
func (r *Registry) Panels(dock string) []PanelContribution {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []PanelContribution
	for _, p := range r.panels {
		if dock == "" || p.Dock == dock {
			out = append(out, p)
		}
	}
	return out
}

// SetStatus adds or updates a status bar contribution.
func (r *Registry) SetStatus(item StatusContribution) {
	if item.ID == "" {
		return
	}
	r.mu.Lock()
	r.status[item.ID] = item
	r.mu.Unlock()
}

// StatusItems returns registered status items sorted by descending priority.
func (r *Registry) StatusItems() []StatusContribution {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]StatusContribution, 0, len(r.status))
	for _, s := range r.status {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// SetDecorations replaces line decorations from source for the given document key.
func (r *Registry) SetDecorations(docKey, source string, items []LineDecoration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur := r.decorations[docKey]
	kept := cur[:0]
	for _, d := range cur {
		if d.Source != source {
			kept = append(kept, d)
		}
	}
	for _, d := range items {
		d.Source = source
		kept = append(kept, d)
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].Line < kept[j].Line })
	if len(kept) == 0 {
		delete(r.decorations, docKey)
	} else {
		r.decorations[docKey] = append([]LineDecoration(nil), kept...)
	}
}

// Decorations returns a snapshot of all line decorations for docKey.
func (r *Registry) Decorations(docKey string) []LineDecoration {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]LineDecoration(nil), r.decorations[docKey]...)
}

// RemoveSource removes all commands, menus, panels, status items, and decorations owned by source.
func (r *Registry) RemoveSource(source string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, cmd := range r.commands {
		if cmd.Source == source {
			delete(r.commands, id)
		}
	}
	newOrder := r.order[:0]
	for _, id := range r.order {
		if _, ok := r.commands[id]; ok {
			newOrder = append(newOrder, id)
		}
	}
	r.order = newOrder

	newMenus := r.menus[:0]
	for _, m := range r.menus {
		if m.Source != source {
			newMenus = append(newMenus, m)
		}
	}
	r.menus = newMenus

	newPanels := r.panels[:0]
	for _, p := range r.panels {
		if p.Source != source {
			newPanels = append(newPanels, p)
		}
	}
	r.panels = newPanels

	for id, s := range r.status {
		if s.Source == source {
			delete(r.status, id)
		}
	}
	for k, list := range r.decorations {
		var kept []LineDecoration
		for _, d := range list {
			if d.Source != source {
				kept = append(kept, d)
			}
		}
		if len(kept) == 0 {
			delete(r.decorations, k)
		} else {
			r.decorations[k] = kept
		}
	}
}
