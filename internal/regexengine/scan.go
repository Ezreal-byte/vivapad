package regexengine

import "strings"

// scan chooses an engine before compilation. whole conservatively identifies
// expressions whose meaning may depend on more than one newline-aligned block.
func scan(pattern string, multiline bool) (pcre, whole bool, unsupported string) {
	markUnsupported := func(feature string) {
		pcre = true
		if unsupported == "" {
			unsupported = feature
		}
	}
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch c {
		case '\\':
			i++
			if i == len(pattern) {
				break
			}
			c = pattern[i]
			if c == 'Q' {
				end := strings.Index(pattern[i+1:], `\E`)
				if end < 0 {
					whole = whole || strings.ContainsAny(pattern[i+1:], "\r\n")
					return
				}
				whole = whole || strings.ContainsAny(pattern[i+1:i+1+end], "\r\n")
				i += end + 2
				continue
			}
			if c >= '1' && c <= '9' || c == 'k' && strings.HasPrefix(pattern[i+1:], "<") {
				pcre = true
			}
			if c == 'K' {
				markUnsupported(`\K`)
			}
			// Includes encoded newlines and classes that can consume newlines,
			// as well as absolute anchors that must not see artificial EOFs.
			if strings.ContainsRune("nrRsSDWpPxuUcCAzZ", rune(c)) {
				whole = true
			}
		case '[':
			end := classEnd(pattern, i)
			class := pattern[i:end]
			if strings.HasPrefix(class, "[^") || strings.ContainsAny(class, "\r\n") ||
				strings.Contains(class, "[:") {
				whole = true
			}
			for j := 1; j+1 < len(class); j++ {
				if class[j] == '\\' {
					j++
					if strings.ContainsRune("nrRsSDWpPxuUcC", rune(class[j])) {
						whole = true
					}
				}
			}
			i = end - 1
		case '(':
			rest := pattern[i:]
			for _, prefix := range []string{"(?=", "(?!", "(?<=", "(?<!", "(?>", "(?(", "(?P="} {
				if strings.HasPrefix(rest, prefix) {
					pcre = true
				}
			}
			recursiveNumber := len(rest) > 2 && rest[1] == '?' && rest[2] >= '0' && rest[2] <= '9'
			recursiveRelative := len(rest) > 3 && rest[1] == '?' && (rest[2] == '+' || rest[2] == '-') && rest[3] >= '0' && rest[3] <= '9'
			if strings.HasPrefix(rest, "(?R") || strings.HasPrefix(rest, "(?&") || strings.HasPrefix(rest, "(?P>") || recursiveNumber || recursiveRelative {
				markUnsupported("recursion")
			}
			// Inline flags can change dot/anchor semantics in nested scopes.
			if len(rest) > 2 && rest[1] == '?' && strings.ContainsRune("imsUx-", rune(rest[2])) {
				whole = true
			}
		case '*', '+', '?':
			if i+1 < len(pattern) && pattern[i+1] == '+' {
				markUnsupported("possessive quantifier")
			}
		case '{':
			// Only an actual bounded quantifier can be possessive. A literal
			// or escaped brace followed by '+' must stay on the RE2 path.
			j := i + 1
			for j < len(pattern) && pattern[j] >= '0' && pattern[j] <= '9' {
				j++
			}
			if j == i+1 {
				continue
			}
			if j < len(pattern) && pattern[j] == ',' {
				j++
				for j < len(pattern) && pattern[j] >= '0' && pattern[j] <= '9' {
					j++
				}
			}
			if j+1 < len(pattern) && pattern[j] == '}' && pattern[j+1] == '+' {
				markUnsupported("possessive quantifier")
			}
		case '^', '$':
			whole = whole || !multiline
		case '\n', '\r':
			whole = true
		}
	}
	return
}

// RequiresPCRE reports whether syntax scanning selects the backtracking engine,
// including syntax that engine cannot yet implement. Escaped literals, quoted
// literals and character classes do not trigger a switch. It does not compile
// or validate the pattern.
func RequiresPCRE(pattern string) bool {
	pcre, _, _ := scan(pattern, false)
	return pcre
}

// classEnd skips escapes, literal initial ']', POSIX classes and .NET class
// subtraction. It returns len(pattern) for an unfinished class (Compile errs).
func classEnd(pattern string, start int) int {
	i := start + 1
	if i < len(pattern) && pattern[i] == '^' {
		i++
	}
	if i < len(pattern) && pattern[i] == ']' {
		i++
	}
	for ; i < len(pattern); i++ {
		switch pattern[i] {
		case '\\':
			i++
		case '[':
			if i+1 < len(pattern) && pattern[i+1] == ':' {
				if end := strings.Index(pattern[i+2:], ":]"); end >= 0 {
					i += end + 3
				}
			} else if i > start && pattern[i-1] == '-' {
				i = classEnd(pattern, i) - 1
			}
		case ']':
			return i + 1
		}
	}
	return len(pattern)
}
