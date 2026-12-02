package nppimport

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"vivapad/internal/macro"
	"vivapad/internal/preferences"
	"vivapad/internal/runcommand"
	"vivapad/internal/shortcuts"
	"vivapad/internal/syntax"
)

// Apply preflights all merges before touching Writer, then backs up once and
// writes in a deterministic order, stopping on the first error. Pending includes
// the failed step and every step not attempted. An empty plan is a no-op.
func Apply(plan *Plan, writer Writer, opts ApplyOptions) (ApplyResult, error) {
	var result ApplyResult
	if plan == nil || writer == nil {
		return result, fmt.Errorf("plan and writer are required")
	}
	if opts.Conflict > ConflictRename {
		return result, fmt.Errorf("unknown conflict policy")
	}
	steps, err := prepare(plan, writer, opts, &result)
	if err != nil {
		return result, err
	}
	for _, step := range steps {
		result.Pending = append(result.Pending, step.kind)
	}
	if len(steps) == 0 {
		return result, nil
	}
	if err := writer.Backup(); err != nil {
		return result, fmt.Errorf("backup failed; no writes attempted: %w", err)
	}
	for _, step := range steps {
		if err := step.write(); err != nil {
			result.Failed = step.kind
			return result, fmt.Errorf("%s: %w", step.kind, err)
		}
		result.Completed = append(result.Completed, step.kind)
		result.Pending = result.Pending[1:]
	}
	result.Pending = nil
	return result, nil
}

type writeStep struct {
	kind  Kind
	write func() error
}

func prepare(p *Plan, w Writer, opts ApplyOptions, result *ApplyResult) ([]writeStep, error) {
	var steps []writeStep
	if len(p.UDLs) > 0 {
		udls, err := mergeUDLs(opts.Existing.UDLs, p.UDLs, opts.Conflict, result)
		if err != nil {
			return nil, err
		}
		if err := storageSize(udls, 256<<10); err != nil {
			return nil, fmt.Errorf("UDLs: %w", err)
		}
		steps = append(steps, writeStep{UDL, func() error { return w.SaveUDLs(udls) }})
	}
	if len(p.Shortcuts) > 0 {
		bindings, err := mergeShortcuts(opts.Existing.Shortcuts, p.Shortcuts, opts.Conflict, result, opts.Existing.ShortcutCatalog)
		if err != nil {
			return nil, err
		}
		steps = append(steps, writeStep{Shortcut, func() error { return w.SaveShortcuts(bindings) }})
	}
	if len(p.Macros) > 0 {
		for _, m := range append(slices.Clone(opts.Existing.Macros), p.Macros...) {
			if err := macro.ValidateNamed([]macro.Named{m}); err != nil {
				return nil, err
			}
		}
		if err := macro.ValidateNamed(opts.Existing.Macros); err != nil {
			return nil, err
		}
		items := mergeNamed(opts.Existing.Macros, p.Macros, func(m macro.Named) string { return m.Name }, func(m macro.Named, n string) macro.Named { m.Name = n; return m }, Macro, opts.Conflict, result)
		for i := range items {
			items[i].Steps = slices.Clone(items[i].Steps)
		}
		if err := macro.ValidateNamed(items); err != nil {
			return nil, err
		}
		if err := macroStorageSize(items); err != nil {
			return nil, fmt.Errorf("macros: %w", err)
		}
		steps = append(steps, writeStep{Macro, func() error { return w.SaveMacros(items) }})
	}
	if len(p.RunCommands) > 0 {
		for _, r := range append(slices.Clone(opts.Existing.RunCommands), p.RunCommands...) {
			if err := runcommand.ValidateNamed([]runcommand.Named{r}); err != nil {
				return nil, err
			}
		}
		if err := runcommand.ValidateNamed(opts.Existing.RunCommands); err != nil {
			return nil, err
		}
		items := mergeNamed(opts.Existing.RunCommands, p.RunCommands, func(r runcommand.Named) string { return r.Name }, func(r runcommand.Named, n string) runcommand.Named { r.Name = n; return r }, RunCommand, opts.Conflict, result)
		if err := runcommand.ValidateNamed(items); err != nil {
			return nil, err
		}
		steps = append(steps, writeStep{RunCommand, func() error { return w.SaveRunCommands(items) }})
	}
	patch := p.Preferences
	if len(p.Themes) > 0 {
		name := opts.ThemeName
		if name == "" {
			for _, theme := range p.Themes {
				if theme.Name == "stylers.xml" {
					name = theme.Name
					break
				}
			}
			if name == "" && len(p.Themes) == 1 {
				name = p.Themes[0].Name
			}
		}
		found := false
		target := opts.TargetTheme
		if target == "" {
			target = preferences.ClassicLight
		}
		for _, theme := range p.Themes {
			if theme.Name == name {
				patch.Styles = &StylePatch{target, theme.Colors}
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("select one imported theme using ThemeName")
		}
	}
	if !patch.Empty() {
		if err := validatePatch(patch); err != nil {
			return nil, err
		}
		steps = append(steps, writeStep{Preference, func() error { return w.MergePreferences(patch) }})
	}
	if p.Session != nil {
		// The loader already validates metadata with session.LoadNPP. Writers
		// must still validate a caller-constructed or subsequently edited plan.
		steps = append(steps, writeStep{Session, func() error { return w.SaveSession(*p.Session) }})
	}
	return steps, nil
}

func validatePatch(p PreferencesPatch) error {
	if p.TabWidth != nil && (*p.TabWidth < 1 || *p.TabWidth > 16) {
		return fmt.Errorf("invalid patch tab width")
	}
	if p.IndentMode != nil && *p.IndentMode != "tabs" && *p.IndentMode != "spaces" && *p.IndentMode != "language" {
		return fmt.Errorf("invalid patch indent mode")
	}
	if p.Styles != nil {
		if p.Styles.Theme != preferences.ClassicLight && p.Styles.Theme != preferences.ModernDark && p.Styles.Theme != preferences.Monokai {
			return fmt.Errorf("invalid target style theme")
		}
		return p.Styles.Colors.Validate()
	}
	return nil
}

func resolution(r *ApplyResult, kind Kind, name string, status Status, reason string) {
	r.Resolutions = append(r.Resolutions, Item{kind, name, status, reason})
}

func storageSize(value any, limit int) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(data) > limit {
		return fmt.Errorf("merged configuration exceeds %d bytes", limit)
	}
	return nil
}

func macroStorageSize(items []macro.Named) error {
	return storageSize(struct {
		Version int           `json:"version"`
		Macros  []macro.Named `json:"macros"`
	}{1, items}, 1<<20)
}

func mergeUDLs(existing, incoming []syntax.UDL, policy ConflictPolicy, r *ApplyResult) ([]syntax.UDL, error) {
	merged, _, err := syntax.MergeUDLs(existing, nil, policy)
	if err != nil {
		return nil, err
	}
	reserved := map[string]bool{}
	for _, u := range append(slices.Clone(existing), incoming...) {
		reserved[strings.ToLower(strings.TrimSpace(u.Name))] = true
	}
	for _, u := range incoming {
		// Validate/normalize each candidate independently; batch conflicts are
		// resolved here instead of invalidating otherwise usable languages.
		one, _, err := syntax.MergeUDLs(nil, []syntax.UDL{u}, policy)
		if err != nil {
			return nil, err
		}
		u = one[0]
		index := -1
		for i, old := range merged {
			if old.Mode() == u.Mode() {
				index = i
				break
			}
		}
		if index >= 0 && policy == ConflictSkip {
			resolution(r, UDL, u.Name, Skipped, "existing name retained")
			continue
		}
		if index >= 0 && policy == ConflictRename {
			original := u.Name
			for n := 2; ; n++ {
				suffix := fmt.Sprintf(" (%d)", n)
				base := u.Name
				for len(base)+len(suffix) > 96 {
					_, size := utf8.DecodeLastRuneInString(base)
					base = base[:len(base)-size]
				}
				candidate := strings.TrimSpace(base) + suffix
				if reserved[strings.ToLower(candidate)] {
					continue
				}
				u.Name = candidate
				reserved[strings.ToLower(candidate)] = true
				break
			}
			resolution(r, UDL, original, Degraded, "renamed to "+u.Name)
		}
		for _, old := range merged {
			if old.Mode() == u.Mode() && policy == ConflictOverwrite {
				continue
			}
			for _, ext := range old.Extensions {
				if slices.Contains(u.Extensions, ext) && policy != ConflictOverwrite {
					u.Extensions = slices.DeleteFunc(slices.Clone(u.Extensions), func(s string) bool { return s == ext })
					resolution(r, UDL, u.Name, Degraded, "conflicting extension "+ext+" left assigned to "+old.Name)
				}
			}
		}
		if policy == ConflictOverwrite {
			for i := range merged {
				if i == index {
					continue
				}
				old := &merged[i]
				before := len(old.Extensions)
				old.Extensions = slices.DeleteFunc(slices.Clone(old.Extensions), func(s string) bool { return slices.Contains(u.Extensions, s) })
				if before != len(old.Extensions) {
					resolution(r, UDL, old.Name, Degraded, "extension reassigned to "+u.Name)
				}
			}
		}
		var report syntax.MergeReport
		merged, report, err = syntax.MergeUDLs(merged, []syntax.UDL{u}, policy)
		if err != nil {
			return nil, err
		}
		if report.Renamed > 0 {
			resolution(r, UDL, u.Name, Degraded, "renamed to "+merged[len(merged)-1].Name)
		}
		if report.Overwritten > 0 {
			resolution(r, UDL, u.Name, Degraded, "existing language overwritten")
		}
	}
	return merged, nil
}

func mergeNamed[T any](existing, incoming []T, name func(T) string, rename func(T, string) T, kind Kind, policy ConflictPolicy, r *ApplyResult) []T {
	merged := slices.Clone(existing)
	indices := map[string]int{}
	reserved := map[string]bool{}
	for i, item := range merged {
		key := strings.ToLower(name(item))
		indices[key] = i
		reserved[key] = true
	}
	for _, item := range incoming {
		reserved[strings.ToLower(name(item))] = true
	}
	for _, item := range incoming {
		key := strings.ToLower(name(item))
		if index, ok := indices[key]; ok {
			switch policy {
			case ConflictSkip:
				resolution(r, kind, name(item), Skipped, "existing name retained")
				continue
			case ConflictOverwrite:
				// Dynamic macro/Run shortcut IDs include the case-sensitive name.
				merged[index] = rename(item, name(merged[index]))
				resolution(r, kind, name(item), Degraded, "existing item overwritten")
				continue
			case ConflictRename:
				for n := 2; ; n++ {
					suffix := fmt.Sprintf(" (%d)", n)
					base := []rune(name(item))
					limit := 80 - utf8.RuneCountInString(suffix)
					if len(base) > limit {
						base = base[:limit]
					}
					candidate := strings.TrimSpace(string(base)) + suffix
					if reserved[strings.ToLower(candidate)] {
						continue
					}
					resolution(r, kind, name(item), Degraded, "renamed to "+candidate)
					item = rename(item, candidate)
					key = strings.ToLower(candidate)
					break
				}
			}
		}
		indices[key] = len(merged)
		reserved[key] = true
		merged = append(merged, item)
	}
	return merged
}

func mergeShortcuts(existing map[string]shortcuts.Chord, incoming []ShortcutOverride, policy ConflictPolicy, r *ApplyResult, extra ...[]shortcuts.Command) (map[string]shortcuts.Chord, error) {
	merged := maps.Clone(existing)
	if merged == nil {
		merged = map[string]shortcuts.Chord{}
	}
	catalog := map[string]shortcuts.Command{}
	for _, c := range importShortcutCatalog(extra...) {
		catalog[c.ID] = c
	}
	for id, chord := range merged {
		c, ok := catalog[id]
		if !ok || c.Fixed || !chord.Valid() {
			return nil, fmt.Errorf("invalid existing shortcut %q", id)
		}
	}
	if _, err := effectiveBindings(merged, extra...); err != nil {
		return nil, err
	}
	for _, item := range incoming {
		c, ok := catalog[item.CommandID]
		if !ok || c.Fixed || !item.Chord.Valid() {
			return nil, fmt.Errorf("invalid incoming shortcut %q", item.CommandID)
		}
		if prior, exists := merged[item.CommandID]; exists && prior != item.Chord && policy != ConflictOverwrite {
			resolution(r, Shortcut, item.CommandID, Skipped, "existing override retained; command IDs cannot be renamed")
			continue
		}
		keys, err := effectiveBindings(merged, extra...)
		if err != nil {
			return nil, err
		}
		var conflicts []string
		for key, other := range keys {
			if other != item.CommandID && physicalEqual(key, item.Chord) && !slices.Contains(conflicts, other) {
				conflicts = append(conflicts, other)
			}
		}
		slices.Sort(conflicts)
		blocked := false
		for _, other := range conflicts {
			if policy != ConflictOverwrite || catalog[other].Fixed {
				blocked = true
			}
		}
		if blocked {
			resolution(r, Shortcut, item.CommandID, Skipped, "binding conflicts with "+strings.Join(conflicts, ", ")+"; key/command cannot be renamed and native bindings cannot be displaced")
			continue
		}
		for _, other := range conflicts {
			merged[other] = shortcuts.Chord{}
			resolution(r, Shortcut, other, Degraded, "unbound to allow "+item.CommandID)
		}
		merged[item.CommandID] = item.Chord
	}
	if _, err := effectiveBindings(merged, extra...); err != nil {
		return nil, err
	}
	return merged, nil
}

func effectiveBindings(overrides map[string]shortcuts.Chord, extra ...[]shortcuts.Command) (map[shortcuts.Chord]string, error) {
	keys := map[shortcuts.Chord]string{}
	// Match Registry.index: required defaults/overrides first, optional defaults
	// only claim keys still available. Compare Control and Primary physically.
	for _, optional := range []bool{false, true} {
		for _, c := range importShortcutCatalog(extra...) {
			binding, override := overrides[c.ID]
			if (c.OptionalDefault && !override) != optional {
				continue
			}
			bindings := append([]shortcuts.Chord{c.Default}, c.Aliases...)
			if override {
				bindings = []shortcuts.Chord{binding}
			}
			for _, key := range bindings {
				if key.Empty() {
					continue
				}
				conflict := ""
				for old, id := range keys {
					if id != c.ID && physicalEqual(old, key) {
						conflict = id
						break
					}
				}
				if conflict != "" {
					if optional {
						continue
					}
					return nil, fmt.Errorf("shortcut conflict: %s and %s", c.ID, conflict)
				}
				keys[key] = c.ID
			}
		}
	}
	return keys, nil
}

// Static defaults cannot be replaced by application catalog metadata.
func importShortcutCatalog(extra ...[]shortcuts.Command) []shortcuts.Command {
	catalog := shortcuts.Defaults()
	seen := map[string]bool{}
	for _, command := range catalog {
		seen[command.ID] = true
	}
	for _, group := range extra {
		for _, command := range group {
			if !seen[command.ID] {
				catalog = append(catalog, command)
				seen[command.ID] = true
			}
		}
	}
	return catalog
}
