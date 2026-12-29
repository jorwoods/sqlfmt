package formatter

import (
	"fmt"
	"strings"

	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

// Format formats input like FormatSQLWithConfig, but refuses -- returning an
// error and no output -- unless the result is provably the same SQL:
//
//   - the input must tokenize without lexer errors, since a character the
//     lexer can't tokenize is silently dropped from the output; and
//   - the output, re-tokenized, must have the same tokens and comments as
//     the input, apart from the changes the enabled rules are meant to make
//     (see normalizeGuardTokens).
//
// FormatSQLWithConfig itself does no checking.
func Format(input string, cfg *Config) (string, error) {
	rules := effectiveRules(cfg)
	inTokens, inComments, err := lexForGuard(input, rules)
	if err != nil {
		return "", fmt.Errorf("refusing to format: input can't be fully tokenized: %w", err)
	}
	out := FormatSQLWithConfig(input, cfg)
	outTokens, outComments, err := lexForGuard(out, rules)
	if err != nil {
		return "", fmt.Errorf("refusing to format: formatted output can't be tokenized: %w", err)
	}
	if err := compareGuardItems(normalizeGuardTokens(inTokens, rules), normalizeGuardTokens(outTokens, rules), ""); err != nil {
		return "", fmt.Errorf("refusing to format: %w", err)
	}
	if err := compareGuardItems(inComments, outComments, "comment "); err != nil {
		return "", fmt.Errorf("refusing to format: %w", err)
	}
	return out, nil
}

// guardItem is one token or comment, with the key it's compared by.
// start and stop are rune offsets into the lexed text (stop inclusive).
type guardItem struct {
	ttype       int
	key         string
	text        string
	line, col   int
	start, stop int
}

var commentTokenTypes = map[int]bool{
	parser.SnowflakeLexerSQL_COMMENT:    true,
	parser.SnowflakeLexerLINE_COMMENT:   true,
	parser.SnowflakeLexerLINE_COMMENT_2: true,
}

// lexForGuard tokenizes sql into default-channel tokens and comments,
// failing on the first lexer error. Tokens are keyed case-insensitively
// (every casing rule only changes the case of unquoted text), except string
// literals and quoted identifiers, which are case-sensitive; with
// strip_quotes, a quoted identifier is keyed like the unquoted one it
// becomes. Comments are keyed with trailing whitespace trimmed from each
// line, for strip_trailing_whitespace.
func lexForGuard(sql string, rules RulesConfig) (tokens, comments []guardItem, err error) {
	errs := &firstLexerError{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := parser.NewSnowflakeLexer(antlr.NewInputStream(sql))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	for tok := lexer.NextToken(); tok.GetTokenType() != antlr.TokenEOF; tok = lexer.NextToken() {
		item := guardItem{ttype: tok.GetTokenType(), text: tok.GetText(), line: tok.GetLine(), col: tok.GetColumn() + 1, start: tok.GetStart(), stop: tok.GetStop()}
		switch {
		case commentTokenTypes[item.ttype]:
			lines := strings.Split(item.text, "\n")
			for i, l := range lines {
				lines[i] = strings.TrimRight(l, " \t\r")
			}
			item.key = strings.Join(lines, "\n")
			comments = append(comments, item)
		case tok.GetChannel() != antlr.TokenDefaultChannel:
			// whitespace
		default:
			item.key = guardTokenKey(item, rules)
			tokens = append(tokens, item)
		}
	}
	if errs.err != nil {
		return nil, nil, errs.err
	}
	return tokens, comments, nil
}

func guardTokenKey(item guardItem, rules RulesConfig) string {
	switch item.ttype {
	case parser.SnowflakeLexerSTRING:
		return item.text
	case parser.SnowflakeLexerDOUBLE_QUOTE_ID, parser.SnowflakeLexerDOUBLE_QUOTE_BLANK:
		if rules.StripQuotes {
			return strings.ToUpper(item.text[1 : len(item.text)-1])
		}
		return item.text
	}
	return strings.ToUpper(item.text)
}

// normalizeGuardTokens rewrites a token sequence the way the enabled rules
// legitimately add, remove or replace tokens, so input and output compare
// equal when formatting changed nothing else. Every rule that changes
// tokens (rather than only whitespace or case) must be accounted for here.
func normalizeGuardTokens(tokens []guardItem, rules RulesConfig) []guardItem {
	var out []guardItem
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		switch {
		case rules.RequireExplicitAS && t.ttype == parser.SnowflakeLexerAS:
			continue // inserted before implicit aliases
		case rules.NormalizeOrderDirection && t.ttype == parser.SnowflakeLexerASC:
			continue // inserted where ORDER BY items had no direction
		case rules.RemoveRedundantParens && (t.ttype == parser.SnowflakeLexerLR_BRACKET || t.ttype == parser.SnowflakeLexerRR_BRACKET):
			continue
		case rules.NormalizeNullComparison && isNullComparisonOp(t.ttype) && i+1 < len(tokens) && tokens[i+1].ttype == parser.SnowflakeLexerNULL_:
			// = NULL -> IS NULL, != NULL / <> NULL -> IS NOT NULL
			t.ttype, t.key = parser.SnowflakeLexerIS, "IS"
			out = append(out, t)
			if tokens[i].ttype != parser.SnowflakeLexerEQ {
				out = append(out, guardItem{ttype: parser.SnowflakeLexerNOT, key: "NOT", text: "NOT", line: t.line, col: t.col, start: t.start, stop: t.stop})
			}
			continue
		case rules.NormalizeNotEqual && t.ttype == parser.SnowflakeLexerLTGT:
			t.key = "!="
		}
		out = append(out, t)
	}
	if rules.TrailingSemicolon {
		// ensureTrailingSemicolon collapses any trailing semicolons to one
		for len(out) > 0 && out[len(out)-1].ttype == parser.SnowflakeLexerSEMI {
			out = out[:len(out)-1]
		}
	}
	return out
}

func isNullComparisonOp(ttype int) bool {
	return ttype == parser.SnowflakeLexerEQ || ttype == parser.SnowflakeLexerNE || ttype == parser.SnowflakeLexerLTGT
}

// compareGuardItems reports the first difference between the input's and
// the output's items, located in the input.
func compareGuardItems(in, out []guardItem, kind string) error {
	for i := 0; i < len(in) || i < len(out); i++ {
		switch {
		case i >= len(out):
			return fmt.Errorf("%s%s at line %d:%d would be dropped", kind, quoteGuardText(in[i].text), in[i].line, in[i].col)
		case i >= len(in):
			return fmt.Errorf("formatting would add %s%s", kind, quoteGuardText(out[i].text))
		case in[i].key != out[i].key:
			return fmt.Errorf("%s%s at line %d:%d would become %s", kind, quoteGuardText(in[i].text), in[i].line, in[i].col, quoteGuardText(out[i].text))
		}
	}
	return nil
}

func quoteGuardText(s string) string {
	const max = 60
	if len(s) > max {
		s = s[:max] + "..."
	}
	return fmt.Sprintf("%q", s)
}

// firstLexerError records the first error the lexer reports.
type firstLexerError struct {
	*antlr.DefaultErrorListener
	err error
}

func (l *firstLexerError) SyntaxError(_ antlr.Recognizer, _ interface{}, line, column int, msg string, _ antlr.RecognitionException) {
	if l.err == nil {
		l.err = fmt.Errorf("line %d:%d: %s", line, column+1, msg)
	}
}
