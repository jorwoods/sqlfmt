package formatter

import (
	"sort"
	"strings"

	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

// indentSubqueries indents every subquery that spans several lines: its
// contents go 2 spaces past the indentation of the line the '(' is on, and
// the ')' starts its own line at that indentation:
//
//	  FROM (
//	    SELECT a
//	      FROM t
//	  ) AS s
//
// With forceBreak (indent_subquery), a subquery that fits on one line is
// broken out the same way; otherwise it's left inline.
//
// A subquery is a '(' whose next token is SELECT or WITH, found by lexing,
// so parens and keywords inside string literals are ignored. Nested
// subqueries are handled innermost first, so each level's indentation adds
// up. The result is idempotent: indenting already-indented SQL (including a
// CTE body cte_formatting has indented) changes nothing.
func indentSubqueries(sql string, forceBreak bool) string {
	parens, ok := subqueryParens(sql)
	if !ok {
		return sql
	}
	sort.SliceStable(parens, func(i, j int) bool { return parens[i].depth > parens[j].depth })
	for _, p := range parens {
		sql = indentSubquery(sql, p.ordinal, forceBreak)
	}
	return sql
}

// subqueryParen identifies a subquery's '(' by its ordinal among all '('
// tokens, which only whitespace changes leave stable, and its nesting depth.
type subqueryParen struct {
	ordinal, depth int
}

// subqueryParens finds every subquery-opening '(' in sql. ok is false if sql
// doesn't lex cleanly.
func subqueryParens(sql string) (parens []subqueryParen, ok bool) {
	tokens, ok := lexAll(sql)
	if !ok {
		return nil, false
	}
	ordinal, depth := 0, 0
	for i, tok := range tokens {
		switch tok.GetTokenType() {
		case parser.SnowflakeLexerLR_BRACKET:
			if next := nextDefault(tokens, i); next != nil && opensStatement(next) {
				parens = append(parens, subqueryParen{ordinal: ordinal, depth: depth})
			}
			ordinal++
			depth++
		case parser.SnowflakeLexerRR_BRACKET:
			depth--
		}
	}
	return parens, true
}

// indentSubquery indents the subquery whose '(' is the ordinal-th '(' in sql.
func indentSubquery(sql string, ordinal int, forceBreak bool) string {
	tokens, ok := lexAll(sql)
	if !ok {
		return sql
	}
	open, close := -1, -1
	seen, depth := 0, 0
	for i, tok := range tokens {
		switch tok.GetTokenType() {
		case parser.SnowflakeLexerLR_BRACKET:
			if seen == ordinal {
				open, depth = i, 0
			}
			seen++
			if open != -1 {
				depth++
			}
		case parser.SnowflakeLexerRR_BRACKET:
			if open != -1 {
				depth--
				if depth == 0 {
					close = i
				}
			}
		}
		if close != -1 {
			break
		}
	}
	if open == -1 || close == -1 {
		return sql
	}

	runes := []rune(sql)
	from, to := tokens[open].GetStop()+1, tokens[close].GetStart() // the text between the parens
	inner := string(runes[from:to])
	if !strings.Contains(inner, "\n") && !forceBreak {
		return sql
	}

	openIndent := lineIndent(runes, tokens[open].GetStart())
	indent := openIndent + 2

	// Lines that start inside a multi-line token (a string literal or
	// comment) are part of that token's text and must not be re-indented.
	insideToken := map[int]bool{} // rune offset of a line start
	for _, tok := range tokens[open+1 : close] {
		if tok.GetChannel() != antlr.TokenDefaultChannel && strings.TrimSpace(tok.GetText()) == "" {
			continue // whitespace: its line breaks are the ones being re-indented
		}
		for p := tok.GetStart(); p < tok.GetStop(); p++ {
			if runes[p] == '\n' {
				insideToken[p+1] = true
			}
		}
	}

	// The content's own indentation is measured from its first line when
	// that line starts after the '(' line, and from 0 otherwise.
	trimmedStart := from
	for trimmedStart < to && isSpaceRune(runes[trimmedStart]) {
		trimmedStart++
	}
	trimmedEnd := to
	for trimmedEnd > trimmedStart && isSpaceRune(runes[trimmedEnd-1]) {
		trimmedEnd--
	}
	if trimmedStart == trimmedEnd {
		return sql // nothing inside
	}
	baseline := 0
	if strings.Contains(string(runes[from:trimmedStart]), "\n") {
		baseline = lineIndent(runes, trimmedStart)
	}

	var b strings.Builder
	b.WriteString("\n")
	lineStart := trimmedStart
	first := true
	for lineStart <= trimmedEnd {
		lineEnd := lineStart
		for lineEnd < trimmedEnd && runes[lineEnd] != '\n' {
			lineEnd++
		}
		line := string(runes[lineStart:lineEnd])
		if !first {
			b.WriteString("\n")
		}
		switch {
		case insideToken[lineStart]:
			b.WriteString(line)
		case strings.TrimSpace(line) == "":
			// blank line: no trailing spaces
		default:
			own := 0
			if !first {
				own = len(line) - len(strings.TrimLeft(line, " "))
			}
			b.WriteString(strings.Repeat(" ", max(indent+own-baseline, indent)))
			b.WriteString(strings.TrimLeft(line, " "))
		}
		first = false
		if lineEnd >= trimmedEnd {
			break
		}
		lineStart = lineEnd + 1
	}
	b.WriteString("\n")
	b.WriteString(strings.Repeat(" ", openIndent))

	result := make([]rune, 0, len(runes)+b.Len())
	result = append(result, runes[:from]...)
	result = append(result, []rune(b.String())...)
	return string(append(result, runes[to:]...))
}

// lexAll returns every token of sql, including hidden-channel whitespace
// and comments; ok is false on a lexer error.
func lexAll(sql string) (tokens []antlr.Token, ok bool) {
	errs := &syntaxErrorCounter{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := parser.NewSnowflakeLexer(antlr.NewInputStream(sql))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	for tok := lexer.NextToken(); tok.GetTokenType() != antlr.TokenEOF; tok = lexer.NextToken() {
		tokens = append(tokens, tok)
	}
	return tokens, errs.count == 0
}

// nextDefault returns the first default-channel token after tokens[i].
func nextDefault(tokens []antlr.Token, i int) antlr.Token {
	for _, tok := range tokens[i+1:] {
		if tok.GetChannel() == antlr.TokenDefaultChannel {
			return tok
		}
	}
	return nil
}

func opensStatement(tok antlr.Token) bool {
	return tok.GetTokenType() == parser.SnowflakeLexerSELECT || tok.GetTokenType() == parser.SnowflakeLexerWITH
}

// lineIndent returns the number of leading spaces on the line containing
// rune offset pos.
func lineIndent(runes []rune, pos int) int {
	start := pos
	for start > 0 && runes[start-1] != '\n' {
		start--
	}
	n := 0
	for start+n < len(runes) && runes[start+n] == ' ' {
		n++
	}
	return n
}

func isSpaceRune(r rune) bool {
	return r == ' ' || r == '\t' || r == '\r' || r == '\n'
}
