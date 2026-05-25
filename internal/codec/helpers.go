package codec

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// ParseError is returned by decoders when the input is malformed.
// Line and Col are 1-based; 0 means unknown.
type ParseError struct {
	Line int
	Col  int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 && e.Col > 0 {
		return fmt.Sprintf("line %d, col %d: %s", e.Line, e.Col, e.Msg)
	}
	if e.Line > 0 {
		return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
	}
	return e.Msg
}

// sortedKeys returns a sorted copy of keys.
func sortedKeys(keys []string) []string {
	cp := make([]string, len(keys))
	copy(cp, keys)
	sort.Strings(cp)
	return cp
}

// indentString returns a string of n spaces.
func indentString(n int) string {
	return strings.Repeat(" ", n)
}

// offsetToLineCol converts a 0-based byte offset in src to 1-based line and column.
func offsetToLineCol(src []byte, offset int) (line, col int) {
	if offset > len(src) {
		offset = len(src)
	}
	line = 1
	col = 1
	for i := 0; i < offset; i++ {
		if src[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}

// Math helpers used by yaml.go and toml.go to avoid importing math at codec level.
var (
	math_posInf = math.Inf(1)
	math_negInf = math.Inf(-1)
	math_nan    = math.NaN()
)
