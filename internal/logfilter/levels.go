package logfilter

import (
	"path/filepath"
	"strings"
)

// Level represents the semantic severity detected in a log line.
type Level uint8

const (
	LevelNone Level = iota
	LevelDebug
	LevelInfo
	LevelWarn
	LevelError
)

// IsLogFileName reports whether name looks like a log or console trace file.
func IsLogFileName(name string) bool {
	base := strings.ToLower(filepath.Base(strings.TrimSpace(name)))
	if base == "" {
		return false
	}
	switch filepath.Ext(base) {
	case ".log", ".out", ".trace", ".err":
		return true
	}
	return strings.Contains(base, "syslog") || strings.Contains(base, "messages") || strings.Contains(base, "catalina")
}

// DetectLevel scans the prefix of a log line for a semantic log severity token
// without heap allocations. Highest severity on the line wins (Error > Warn > Info > Debug).
func DetectLevel(line string) Level {
	limit := min(len(line), 512)
	best := LevelNone
	for i := 0; i < limit; {
		if !isASCIIAlpha(line[i]) {
			i++
			continue
		}
		if i > 0 && isIdentByte(line[i-1]) {
			i++
			continue
		}
		start := i
		for i < limit && isIdentByte(line[i]) {
			i++
		}
		if i < limit && isIdentByte(line[i]) {
			continue
		}
		token := line[start:i]
		if len(token) < 3 || len(token) > 8 {
			continue
		}
		prev := byte(0)
		if start > 0 {
			prev = line[start-1]
		}
		next := byte(0)
		if i < len(line) {
			next = line[i]
		}
		lvl := classifyToken(token, prev, next)
		if lvl > best {
			best = lvl
			if best == LevelError {
				return LevelError
			}
		}
	}
	return best
}

func classifyToken(token string, prev, next byte) Level {
	delimited := prev == '[' || prev == '=' || next == ']' || next == ':'
	switch {
	case equalFoldASCII(token, "ERROR"),
		equalFoldASCII(token, "FATAL"),
		equalFoldASCII(token, "PANIC"),
		equalFoldASCII(token, "CRIT"),
		equalFoldASCII(token, "CRITICAL"),
		equalFoldASCII(token, "SEVERE"):
		return LevelError
	case equalFoldASCII(token, "ERR") && delimited:
		return LevelError
	case equalFoldASCII(token, "WARN"),
		equalFoldASCII(token, "WARNING"):
		return LevelWarn
	case equalFoldASCII(token, "WRN") && delimited:
		return LevelWarn
	case equalFoldASCII(token, "INFO"):
		return LevelInfo
	case equalFoldASCII(token, "INF") && delimited:
		return LevelInfo
	case equalFoldASCII(token, "DEBUG"),
		equalFoldASCII(token, "TRACE"):
		return LevelDebug
	case equalFoldASCII(token, "DBG") && delimited:
		return LevelDebug
	default:
		return LevelNone
	}
}

func equalFoldASCII(a, upperB string) bool {
	if len(a) != len(upperB) {
		return false
	}
	for i := 0; i < len(a); i++ {
		c := a[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c != upperB[i] {
			return false
		}
	}
	return true
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isIdentByte(b byte) bool {
	return isASCIIAlpha(b) || (b >= '0' && b <= '9') || b == '_'
}
