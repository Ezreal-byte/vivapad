package texttools

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

type sqlTokenKind uint8

const (
	sqlWord sqlTokenKind = iota
	sqlNumber
	sqlString
	sqlQuotedIdent
	sqlLineComment
	sqlBlockComment
	sqlOp
	sqlPunct
)

type sqlToken struct {
	kind     sqlTokenKind
	raw      string
	upper    string
	linePrev bool
}

var sqlKeywords = map[string]bool{
	"SELECT": true, "DISTINCT": true, "FROM": true, "WHERE": true, "AND": true, "OR": true,
	"NOT": true, "IN": true, "IS": true, "NULL": true, "AS": true, "ON": true, "USING": true,
	"JOIN": true, "INNER": true, "LEFT": true, "RIGHT": true, "FULL": true, "OUTER": true,
	"CROSS": true, "NATURAL": true, "GROUP": true, "BY": true, "HAVING": true, "ORDER": true,
	"ASC": true, "DESC": true, "LIMIT": true, "OFFSET": true, "FETCH": true, "NEXT": true,
	"ROWS": true, "ONLY": true, "UNION": true, "ALL": true, "INTERSECT": true, "EXCEPT": true,
	"INSERT": true, "INTO": true, "VALUES": true, "UPDATE": true, "SET": true, "DELETE": true,
	"CREATE": true, "ALTER": true, "DROP": true, "TABLE": true, "INDEX": true, "VIEW": true,
	"IF": true, "EXISTS": true, "PRIMARY": true, "KEY": true, "FOREIGN": true, "REFERENCES": true,
	"DEFAULT": true, "AUTO_INCREMENT": true, "UNIQUE": true, "CHECK": true, "CONSTRAINT": true,
	"CASE": true, "WHEN": true, "THEN": true, "ELSE": true, "END": true, "BETWEEN": true,
	"LIKE": true, "ILIKE": true, "SIMILAR": true, "TO": true, "WITH": true, "RECURSIVE": true,
	"RETURNING": true, "CONFLICT": true, "DO": true, "NOTHING": true, "DUPLICATE": true,
	"CAST": true, "TRUE": true, "FALSE": true, "COUNT": true, "SUM": true, "AVG": true,
	"MIN": true, "MAX": true, "COALESCE": true, "NULLIF": true, "NULLS": true, "FIRST": true,
	"LAST": true, "OVER": true, "PARTITION": true, "WINDOW": true, "FOR": true,
}

var sqlClauseStart = map[string]bool{
	"SELECT": true, "FROM": true, "WHERE": true, "HAVING": true, "LIMIT": true, "OFFSET": true,
	"FETCH": true, "RETURNING": true, "VALUES": true, "UPDATE": true, "SET": true, "WITH": true,
	"UNION": true, "INTERSECT": true, "EXCEPT": true, "JOIN": true, "USING": true,
}

type sqlParenContext struct {
	subquery bool
	create   bool
	depth    int
}

// FormatSQL formats SQL queries and statements while preserving literals, quoted identifiers, and comments.
func FormatSQL(src, indent string) (string, error) {
	if len(src) > maxFormattedBytes {
		return "", fmt.Errorf("SQL exceeds the formatting size limit")
	}
	if !utf8.ValidString(src) {
		return "", positionError("SQL", src, 0, "expected decoded UTF-8 text")
	}
	if indent == "" {
		indent = "  "
	}
	bom := ""
	if strings.HasPrefix(src, "\xef\xbb\xbf") {
		bom, src = src[:3], src[3:]
	}
	tokens := lexSQL(src)
	if len(tokens) == 0 {
		return bom, nil
	}

	var out strings.Builder
	out.Grow(len(src) + len(bom))
	out.WriteString(bom)

	depth := 0
	var stack []sqlParenContext
	betweenPending := false
	inClauseBody := false
	lineStart := true
	var prev *sqlToken

	writeIndent := func(level int) bool {
		if int64(out.Len())+int64(level)*int64(len(indent)) > maxFormattedBytes {
			return false
		}
		for i := 0; i < level; i++ {
			out.WriteString(indent)
		}
		return true
	}
	newLine := func(level int) bool {
		if out.Len() > len(bom) {
			out.WriteByte('\n')
		}
		lineStart = true
		return writeIndent(level)
	}
	needsSpaceBefore := func(curr sqlToken) bool {
		if lineStart || prev == nil {
			return false
		}
		if prev.kind == sqlPunct && (prev.raw == "(" || prev.raw == ".") {
			return false
		}
		if prev.kind == sqlOp && prev.raw == "::" {
			return false
		}
		if curr.kind == sqlPunct && (curr.raw == "," || curr.raw == ";" || curr.raw == ")" || curr.raw == ".") {
			return false
		}
		if curr.kind == sqlOp && curr.raw == "::" {
			return false
		}
		if curr.kind == sqlPunct && curr.raw == "(" {
			// Function call: ident(...) has no space; keywords/operators get a space before '('.
			if prev.kind == sqlWord && !sqlKeywords[prev.upper] {
				return false
			}
			if prev.kind == sqlWord && isSQLAggregate(prev.upper) {
				return false
			}
			if prev.kind == sqlQuotedIdent {
				return false
			}
		}
		// Unary +/- after (, [, comma, keyword, or another operator
		if prev.kind == sqlOp && (prev.raw == "+" || prev.raw == "-") {
			// Checked when emitting prev; handled by unary check below.
			return true
		}
		return true
	}

	baseDepth := func() int {
		if len(stack) == 0 {
			return 0
		}
		return stack[len(stack)-1].depth
	}

	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		text := tok.raw
		if tok.kind == sqlWord && sqlKeywords[tok.upper] {
			text = tok.upper
		}

		// Comments
		if tok.kind == sqlLineComment || tok.kind == sqlBlockComment {
			if !lineStart && !tok.linePrev {
				out.WriteByte(' ')
				out.WriteString(text)
				if tok.kind == sqlLineComment && i+1 < len(tokens) {
					if !newLine(depth) {
						return "", fmt.Errorf("formatted SQL exceeds the size limit")
					}
				}
			} else {
				if !lineStart {
					if !newLine(depth) {
						return "", fmt.Errorf("formatted SQL exceeds the size limit")
					}
				}
				out.WriteString(text)
				lineStart = false
				if tok.kind == sqlLineComment && i+1 < len(tokens) {
					if !newLine(depth) {
						return "", fmt.Errorf("formatted SQL exceeds the size limit")
					}
				}
			}
			continue
		}

		// Statement separator ';'
		if tok.kind == sqlPunct && tok.raw == ";" {
			out.WriteByte(';')
			betweenPending = false
			inClauseBody = false
			depth = baseDepth()
			prevTok := tok
			prev = &prevTok
			lineStart = false
			if i+1 < len(tokens) {
				if !newLine(depth) {
					return "", fmt.Errorf("formatted SQL exceeds the size limit")
				}
			}
			continue
		}

		// Closing ')'
		if tok.kind == sqlPunct && tok.raw == ")" {
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if top.subquery || top.create {
					depth = max(0, top.depth-1)
					if !newLine(depth) {
						return "", fmt.Errorf("formatted SQL exceeds the size limit")
					}
				} else {
					depth = top.depth
				}
			}
			out.WriteByte(')')
			lineStart = false
			prevTok := tok
			prev = &prevTok
			continue
		}

		// Opening '('
		if tok.kind == sqlPunct && tok.raw == "(" {
			subquery := i+1 < len(tokens) && tokens[i+1].kind == sqlWord && (tokens[i+1].upper == "SELECT" || tokens[i+1].upper == "WITH")
			createTable := prev != nil && prev.kind == sqlWord && i >= 2 && tokens[i-2].upper == "CREATE" && tokens[i-1].upper == "TABLE"
			if needsSpaceBefore(tok) {
				out.WriteByte(' ')
			}
			out.WriteByte('(')
			newDepth := depth
			if subquery || createTable {
				newDepth = depth + 1
			}
			stack = append(stack, sqlParenContext{subquery: subquery, create: createTable, depth: newDepth})
			depth = newDepth
			lineStart = false
			prevTok := tok
			prev = &prevTok
			if subquery || createTable {
				if !newLine(depth) {
					return "", fmt.Errorf("formatted SQL exceeds the size limit")
				}
			}
			continue
		}

		// Comma inside CREATE TABLE (...)
		if tok.kind == sqlPunct && tok.raw == "," && len(stack) > 0 && stack[len(stack)-1].create {
			out.WriteByte(',')
			prevTok := tok
			prev = &prevTok
			if !newLine(depth) {
				return "", fmt.Errorf("formatted SQL exceeds the size limit")
			}
			continue
		}

		// Multi-word clauses and major clause keywords
		if tok.kind == sqlWord && sqlKeywords[tok.upper] {
			if phrase, consumed, clauseIndent := matchSQLClause(tokens, i); consumed > 0 {
				depth = baseDepth()
				if out.Len() > len(bom) && !lineStart {
					if !newLine(depth) {
						return "", fmt.Errorf("formatted SQL exceeds the size limit")
					}
				} else if lineStart && out.Len() > len(bom) {
					// Already at line start (e.g. after subquery '(' or ';')
					// Adjust indent if needed by rewriting line if depth changed.
				}
				out.WriteString(phrase)
				lineStart = false
				last := tokens[i+consumed-1]
				prev = &last
				i += consumed - 1
				inClauseBody = clauseIndent
				betweenPending = false
				continue
			}

			if tok.upper == "BETWEEN" {
				betweenPending = true
			} else if tok.upper == "AND" && betweenPending {
				betweenPending = false
				if needsSpaceBefore(tok) {
					out.WriteByte(' ')
				}
				out.WriteString("AND")
				lineStart = false
				prevTok := tok
				prev = &prevTok
				continue
			}

			if (tok.upper == "AND" || tok.upper == "OR") && inClauseBody && !isInsideRegularParen(stack) {
				if !newLine(baseDepth() + 1) {
					return "", fmt.Errorf("formatted SQL exceeds the size limit")
				}
				out.WriteString(tok.upper)
				lineStart = false
				prevTok := tok
				prev = &prevTok
				continue
			}

			if sqlClauseStart[tok.upper] && !isInsideRegularParen(stack) && !(tok.upper == "FROM" && prev != nil && prev.upper == "DELETE") {
				depth = baseDepth()
				if out.Len() > len(bom) && !lineStart {
					if !newLine(depth) {
						return "", fmt.Errorf("formatted SQL exceeds the size limit")
					}
				}
				out.WriteString(text)
				lineStart = false
				prevTok := tok
				prev = &prevTok
				inClauseBody = tok.upper == "WHERE" || tok.upper == "HAVING" || tok.upper == "ON"
				betweenPending = false
				continue
			}
		}

		// Check unary '+' / '-' / '*' after SELECT/COUNT/etc.
		unary := false
		if tok.kind == sqlOp && (tok.raw == "+" || tok.raw == "-") && isSQLUnaryContext(prev) {
			unary = true
		}
		if prev != nil && prev.kind == sqlOp && (prev.raw == "+" || prev.raw == "-") && isSQLPrevUnary(tokens, i) {
			// previous token was unary, no space after it
			out.WriteString(text)
			lineStart = false
			prevTok := tok
			prev = &prevTok
			continue
		}
		_ = unary
		if needsSpaceBefore(tok) {
			out.WriteByte(' ')
		}
		out.WriteString(text)
		lineStart = false
		prevTok := tok
		prev = &prevTok
		if out.Len() > maxFormattedBytes {
			return "", fmt.Errorf("formatted SQL exceeds the size limit")
		}
	}
	if out.Len() > maxFormattedBytes {
		return "", fmt.Errorf("formatted SQL exceeds the size limit")
	}
	return out.String(), nil
}

func isSQLAggregate(upper string) bool {
	switch upper {
	case "COUNT", "SUM", "AVG", "MIN", "MAX", "COALESCE", "NULLIF", "CAST":
		return true
	}
	return false
}

func isInsideRegularParen(stack []sqlParenContext) bool {
	if len(stack) == 0 {
		return false
	}
	top := stack[len(stack)-1]
	return !top.subquery && !top.create
}

func isSQLUnaryContext(prev *sqlToken) bool {
	if prev == nil {
		return true
	}
	if prev.kind == sqlOp {
		return true
	}
	if prev.kind == sqlPunct && (prev.raw == "(" || prev.raw == "," || prev.raw == ";") {
		return true
	}
	if prev.kind == sqlWord && sqlKeywords[prev.upper] {
		return true
	}
	return false
}

func isSQLPrevUnary(tokens []sqlToken, currIdx int) bool {
	if currIdx <= 1 {
		return currIdx == 1 && tokens[0].kind == sqlOp && (tokens[0].raw == "+" || tokens[0].raw == "-")
	}
	if tokens[currIdx-1].kind != sqlOp || (tokens[currIdx-1].raw != "+" && tokens[currIdx-1].raw != "-") {
		return false
	}
	var prev *sqlToken
	for k := currIdx - 2; k >= 0; k-- {
		if tokens[k].kind != sqlLineComment && tokens[k].kind != sqlBlockComment {
			prev = &tokens[k]
			break
		}
	}
	return isSQLUnaryContext(prev)
}

func matchSQLClause(tokens []sqlToken, i int) (phrase string, consumed int, clauseBody bool) {
	u0 := tokens[i].upper
	u1, u2, u3 := "", "", ""
	if i+1 < len(tokens) && tokens[i+1].kind == sqlWord {
		u1 = tokens[i+1].upper
	}
	if i+2 < len(tokens) && tokens[i+2].kind == sqlWord {
		u2 = tokens[i+2].upper
	}
	if i+3 < len(tokens) && tokens[i+3].kind == sqlWord {
		u3 = tokens[i+3].upper
	}
	switch {
	case u0 == "ON" && u1 == "DUPLICATE" && u2 == "KEY" && u3 == "UPDATE":
		return "ON DUPLICATE KEY UPDATE", 4, false
	case (u0 == "LEFT" || u0 == "RIGHT" || u0 == "FULL") && u1 == "OUTER" && u2 == "JOIN":
		return u0 + " OUTER JOIN", 3, true
	case (u0 == "INNER" || u0 == "LEFT" || u0 == "RIGHT" || u0 == "FULL" || u0 == "CROSS" || u0 == "NATURAL") && u1 == "JOIN":
		return u0 + " JOIN", 2, true
	case u0 == "GROUP" && u1 == "BY":
		return "GROUP BY", 2, false
	case u0 == "ORDER" && u1 == "BY":
		return "ORDER BY", 2, false
	case u0 == "UNION" && u1 == "ALL":
		return "UNION ALL", 2, false
	case u0 == "INSERT" && u1 == "INTO":
		return "INSERT INTO", 2, false
	case u0 == "DELETE" && u1 == "FROM":
		return "DELETE FROM", 2, false
	case u0 == "ON" && u1 == "CONFLICT":
		return "ON CONFLICT", 2, false
	case (u0 == "CREATE" || u0 == "ALTER" || u0 == "DROP") && (u1 == "TABLE" || u1 == "VIEW" || u1 == "INDEX"):
		return u0 + " " + u1, 2, false
	}
	return "", 0, false
}

func lexSQL(src string) []sqlToken {
	var tokens []sqlToken
	linePrev := false
	for i := 0; i < len(src); {
		b := src[i]
		if b == ' ' || b == '\t' || b == '\r' || b == '\n' || b == '\v' || b == '\f' {
			if b == '\r' || b == '\n' {
				linePrev = true
			}
			i++
			continue
		}
		if b == '-' && i+1 < len(src) && src[i+1] == '-' {
			start := i
			i += 2
			for i < len(src) && src[i] != '\n' && src[i] != '\r' {
				i++
			}
			tokens = append(tokens, sqlToken{kind: sqlLineComment, raw: src[start:i], linePrev: linePrev})
			linePrev = false
			continue
		}
		if b == '/' && i+1 < len(src) && src[i+1] == '*' {
			start := i
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				i = len(src)
			} else {
				i += 2 + end + 2
			}
			tokens = append(tokens, sqlToken{kind: sqlBlockComment, raw: src[start:i], linePrev: linePrev})
			linePrev = false
			continue
		}
		if b == '\'' {
			start := i
			i++
			for i < len(src) {
				if src[i] == '\\' && i+1 < len(src) {
					i += 2
					continue
				}
				if src[i] == '\'' {
					i++
					if i < len(src) && src[i] == '\'' {
						i++
						continue
					}
					break
				}
				i++
			}
			tokens = append(tokens, sqlToken{kind: sqlString, raw: src[start:i], linePrev: linePrev})
			linePrev = false
			continue
		}
		if b == '"' || b == '`' {
			start := i
			quote := b
			i++
			for i < len(src) {
				if src[i] == quote {
					i++
					if i < len(src) && src[i] == quote {
						i++
						continue
					}
					break
				}
				i++
			}
			tokens = append(tokens, sqlToken{kind: sqlQuotedIdent, raw: src[start:i], linePrev: linePrev})
			linePrev = false
			continue
		}
		if b == '[' {
			start := i
			i++
			for i < len(src) && src[i] != ']' {
				i++
			}
			if i < len(src) {
				i++
			}
			tokens = append(tokens, sqlToken{kind: sqlQuotedIdent, raw: src[start:i], linePrev: linePrev})
			linePrev = false
			continue
		}
		if b >= '0' && b <= '9' {
			start := i
			for i < len(src) && (src[i] >= '0' && src[i] <= '9' || src[i] == '.' || src[i] == 'x' || src[i] == 'X' ||
				src[i] >= 'a' && src[i] <= 'f' || src[i] >= 'A' && src[i] <= 'F') {
				i++
			}
			tokens = append(tokens, sqlToken{kind: sqlNumber, raw: src[start:i], linePrev: linePrev})
			linePrev = false
			continue
		}
		if isSQLIdentStart(b) || b > 0x7f {
			start := i
			for i < len(src) {
				if src[i] <= 0x7f {
					if !isSQLIdentChar(src[i]) {
						break
					}
					i++
				} else {
					_, w := utf8.DecodeRuneInString(src[i:])
					i += w
				}
			}
			raw := src[start:i]
			tokens = append(tokens, sqlToken{kind: sqlWord, raw: raw, upper: strings.ToUpper(raw), linePrev: linePrev})
			linePrev = false
			continue
		}
		if strings.IndexByte("(),;.", b) >= 0 {
			tokens = append(tokens, sqlToken{kind: sqlPunct, raw: src[i : i+1], linePrev: linePrev})
			linePrev = false
			i++
			continue
		}
		// Operators
		opLen := 1
		for _, multi := range []string{"->>", "#>>", "<=", ">=", "<>", "!=", "||", "::", ":=", "->", "#>"} {
			if strings.HasPrefix(src[i:], multi) {
				opLen = len(multi)
				break
			}
		}
		tokens = append(tokens, sqlToken{kind: sqlOp, raw: src[i : i+opLen], linePrev: linePrev})
		linePrev = false
		i += opLen
	}
	return tokens
}

func isSQLIdentStart(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '_' || b == '@' || b == '$' || b == '#'
}

func isSQLIdentChar(b byte) bool {
	return isSQLIdentStart(b) || b >= '0' && b <= '9'
}
