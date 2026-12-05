package plang

import (
	"go/scanner"
	"go/token"
	"regexp"
	"strings"
)

// NormalizeSource returns a comparison key for source code. It ignores
// ordinary comments and formatting while retaining token boundaries, literal
// contents and language-specific significant whitespace. Unrecognized input
// falls back to exact comparison. The key is never compiled or displayed.
func NormalizeSource(langID, source string) string {
	switch {
	case strings.HasPrefix(langID, "cpp"):
		return normalizeCLike(source, cppTokens, true)
	case strings.HasPrefix(langID, "java"):
		return normalizeCLike(source, javaTokens, false)
	case strings.HasPrefix(langID, "go"):
		return normalizeGo(source)
	case strings.HasPrefix(langID, "python"):
		return normalizePython(source)
	default:
		return exactSource(source)
	}
}

func exactSource(source string) string { return "raw\x00" + source }

// NUL separates tokens even when the original tokens were adjacent. Prefixes
// keep exact-source keys and normalized keys in separate namespaces.
const tokenPrefix = "tokens\x00"

const identifier = `[\pL_$][\pL\pN_$]*`
const quoted = `"(?:\\[^\n]|[^"\\\n])*"|'(?:\\[^\n]|[^'\\\n])*'`

var cppTokens = regexp.MustCompile(`^(?:` +
	`(?:u8|u|U|L)?(?:` + quoted + `)(?:` + identifier + `)?` +
	`|(?:[0-9]|\.[0-9])(?:[eEpP][+-]|[\pL\pN_.'$])*` +
	`|` + identifier +
	`|%:%:|<=>|>>=|<<=|->\*|\.\.\.|::|->|\.\*|\+\+|--|<<|>>|<=|>=|==|!=|&&|\|\||[+\-*/%&|^]=|##|<:|:>|<%|%>|%:` +
	`|[{}\[\]();:,.?~!+\-*/%&|^<>=#])`)

var javaTokens = regexp.MustCompile(`^(?:` +
	quoted +
	`|(?:[0-9]|\.[0-9])(?:[eEpP][+-]|[\pL\pN_.])*` +
	`|` + identifier +
	`|>>>=|>>>|>>=|<<=|\.\.\.|::|->|\+\+|--|<<|>>|<=|>=|==|!=|&&|\|\||[+\-*/%&|^]=` +
	`|[{}\[\]();:,.?~!+\-*/%&|^<>=@])`)

var cppRawStart = regexp.MustCompile(`^(?:u8|u|U|L)?R"([^ ()\\\t\r\n]{0,16})\(`)
var identifierStart = regexp.MustCompile(`^` + identifier)
var cppLineSplice = regexp.MustCompile(`\\[ \t]*\r?\n`)
var cppInclude = regexp.MustCompile(`^#[ \t]*include[ \t]*(<[^>\n]+>)[ \t\r]*(?://.*)?$`)
var cppAssert = regexp.MustCompile(`\bassert\b`)

// Keep this allowlist intentionally bounded: arbitrary headers can define
// location-sensitive macros whose behavior depends on otherwise ignored lines.
var cppStandardHeaders = map[string]bool{
	"<bits/stdc++.h>": true, "<iostream>": true, "<algorithm>": true,
	"<vector>": true, "<string>": true, "<map>": true, "<set>": true,
	"<unordered_map>": true, "<unordered_set>": true, "<queue>": true,
	"<stack>": true, "<deque>": true, "<array>": true, "<utility>": true,
	"<tuple>": true, "<cmath>": true, "<cstdio>": true, "<cstdlib>": true,
	"<cstring>": true, "<cassert>": true, "<climits>": true, "<limits>": true,
	"<numeric>": true, "<functional>": true, "<iomanip>": true, "<sstream>": true,
	"<bitset>": true, "<random>": true, "<chrono>": true,
}

func normalizeCLike(source string, tokens *regexp.Regexp, cpp bool) string {
	// Location-sensitive constructs and ambiguous lexical forms require exact
	// comparison. Other directives are checked individually below.
	if strings.ContainsRune(source, 0) || hasBareCR(source) ||
		(cpp && (cppLineSplice.MatchString(source) ||
			strings.Contains(source, "??") || strings.Contains(source, "%:") ||
			strings.Contains(source, `\u`) || strings.Contains(source, `\U`) ||
			strings.Contains(source, "<::") || strings.Contains(source, "__LINE__") ||
			strings.Contains(source, "__builtin_LINE") || strings.Contains(source, "source_location") ||
			cppAssert.MatchString(source))) ||
		(!cpp && (strings.Contains(source, `\u`) || strings.Contains(source, `"""`))) {
		return exactSource(source)
	}
	var key strings.Builder
	key.WriteString(tokenPrefix)
	lineStart, whitespace := true, false
	depth := 0
	previous := ""
	// Standard headers can define stringifying macros (notably assert).
	// Preserve whitespace presence inside all possible call arguments, including
	// nested parentheses, whenever the source may contain a directive.
	preserveArgSpace := cpp && strings.Contains(source, "#")
	for rest := source; rest != ""; {
		switch {
		case rest[0] == '\n':
			lineStart, whitespace = true, true
			rest = rest[1:]
		case strings.ContainsRune(" \t\r\v\f", rune(rest[0])):
			whitespace = true
			rest = rest[1:]
		case strings.HasPrefix(rest, "//"):
			whitespace = true
			rest = rest[lineEnd(rest):]
		case strings.HasPrefix(rest, "/*"):
			end := strings.Index(rest[2:], "*/")
			if end < 0 {
				return exactSource(source)
			}
			lineStart = lineStart || strings.Contains(rest[:end+4], "\n")
			whitespace = true
			rest = rest[end+4:]
		case cpp && lineStart && rest[0] == '#':
			end := lineEnd(rest)
			include := cppInclude.FindStringSubmatch(rest[:end])
			if include == nil || !cppStandardHeaders[include[1]] {
				return exactSource(source)
			}
			key.WriteString("\x00directive\x00#include ")
			key.WriteString(include[1])
			key.WriteByte(0)
			rest = rest[end:]
			whitespace = false
		default:
			if cpp && rest[0] == '#' {
				return exactSource(source)
			}
			match := ""
			if cpp {
				if raw := cppRawStart.FindStringSubmatch(rest); raw != nil {
					closing := ")" + raw[1] + `"`
					end := strings.Index(rest[len(raw[0]):], closing)
					if end < 0 {
						return exactSource(source)
					}
					end += len(raw[0]) + len(closing)
					match = rest[:end] + identifierStart.FindString(rest[end:])
				}
			}
			if match == "" {
				match = tokens.FindString(rest)
			}
			if match == "" {
				return exactSource(source)
			}
			if preserveArgSpace && whitespace && depth > 0 &&
				(depth > 1 || (previous != "(" && match != ")")) {
				key.WriteString("\x00space\x00")
			}
			key.WriteString(match)
			key.WriteByte(0)
			if cpp {
				if match == "(" {
					depth++
				} else if match == ")" && depth > 0 {
					depth--
				}
			}
			previous, lineStart, whitespace = match, false, false
			rest = rest[len(match):]
		}
	}
	return key.String()
}

func lineEnd(s string) int {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return i
	}
	return len(s)
}

func hasBareCR(source string) bool {
	return strings.ContainsRune(strings.ReplaceAll(source, "\r\n", "\n"), '\r')
}

func normalizeGo(source string) string {
	if strings.ContainsRune(source, 0) || strings.Contains(source, "//go:") ||
		strings.Contains(source, "//line ") || strings.Contains(source, "/*line ") ||
		strings.Contains(source, "// +build") || strings.Contains(source, `"C"`) {
		return exactSource(source)
	}
	var lex scanner.Scanner
	lex.Init(token.NewFileSet().AddFile("", -1, len(source)), []byte(source), nil, 0)
	var key strings.Builder
	key.WriteString(tokenPrefix)
	for {
		_, tok, lit := lex.Scan()
		if tok == token.EOF {
			break
		}
		if lit == "" || tok == token.SEMICOLON {
			lit = tok.String()
		}
		key.WriteString(lit)
		key.WriteByte(0)
	}
	if lex.ErrorCount != 0 {
		return exactSource(source)
	}
	return key.String()
}

var pythonTokens = regexp.MustCompile(`^(?:` +
	`[rRbBuU]?(?:"""(?:\\[\s\S]|[^\\])*?"""|'''(?:\\[\s\S]|[^\\])*?'''|` + quoted + `)` +
	`|(?:[0-9]|\.[0-9])(?:[eE][+-]|[\pL\pN_.])*` +
	`|` + identifier +
	`|\*\*=|//=|>>=|<<=|\.\.\.|:=|->|\*\*|//|<<|>>|<=|>=|==|!=|[+\-*/%@&|^]=` +
	`|[{}\[\]();:,.~+\-*/%@&|^<>=])`)

var pythonSpecial = regexp.MustCompile(`(?i)(?:\b(?:f|fr|rf)["']|coding[:=])`)

func normalizePython(source string) string {
	// F-strings have their own nested lexing rules. Encoding declarations
	// and explicit line continuations can also affect lexical interpretation.
	if strings.ContainsRune(source, 0) || hasBareCR(source) || strings.Contains(source, "\\\n") ||
		strings.Contains(source, "\\\r") || pythonSpecial.MatchString(source) {
		return exactSource(source)
	}
	var key strings.Builder
	key.WriteString(tokenPrefix)
	for rest := source; rest != ""; {
		line := strings.TrimLeft(rest, " \t")
		if line == "" {
			break
		}
		if line[0] == '#' || line[0] == '\n' || strings.HasPrefix(line, "\r\n") {
			end := lineEnd(line)
			rest = line[end:]
			if rest != "" {
				rest = rest[1:]
			}
			continue
		}
		// Keep indentation and physical line breaks for nonempty lines.
		// This intentionally does not equate different indentation styles.
		key.WriteString(rest[:len(rest)-len(line)])
		key.WriteByte(0)
		rest = line
		for rest != "" && rest[0] != '\n' {
			switch {
			case strings.ContainsRune(" \t\r", rune(rest[0])):
				rest = rest[1:]
			case rest[0] == '#':
				rest = rest[lineEnd(rest):]
			default:
				match := pythonTokens.FindString(rest)
				if match == "" {
					return exactSource(source)
				}
				key.WriteString(match)
				key.WriteByte(0)
				rest = rest[len(match):]
			}
		}
		key.WriteString("\n\x00")
		if rest != "" {
			rest = rest[1:]
		}
	}
	return key.String()
}
