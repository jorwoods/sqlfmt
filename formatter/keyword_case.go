package formatter

import (
	"regexp"
	"strings"
	"sync"

	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

// uppercaseKeywords uppercases every keyword: a token whose lexer rule is a
// literal word (ALTER : 'ALTER'), taken from the generated lexer rather
// than a hand-maintained list. Keywords the grammar parses as names (id_,
// such as a column called range) keep their case, as do function names,
// whose casing is uppercase_functions'. Statements the grammar can't parse
// are left as written (see forEachTrustedTree).
func uppercaseKeywords(tokens antlr.TokenStream, tree antlr.Tree, cleanParse bool) {
	keywords := keywordTokenTypes()
	forEachTrustedTree(tokens, tree, cleanParse, func(tree antlr.Tree, index func(antlr.Token) (int, bool)) {
		// parent is passed down rather than read from the token: in the Go
		// runtime a terminal's GetParent() is the embedded
		// *antlr.BaseParserRuleContext, not the concrete rule type.
		var visit func(n antlr.Tree, parent antlr.ParserRuleContext)
		visit = func(n antlr.Tree, parent antlr.ParserRuleContext) {
			if _, ok := n.(*parser.Id_Context); ok {
				return // a name, even if it's spelled like a keyword
			}
			if term, ok := n.(antlr.TerminalNode); ok {
				tok := term.GetSymbol()
				if !keywords[tok.GetTokenType()] {
					return
				}
				idx, ok := index(tok)
				if !ok || isFunctionNameToken(tok, parent, tokens, idx) {
					return
				}
				t := tokens.Get(idx).(*antlr.CommonToken)
				t.SetText(strings.ToUpper(t.GetText()))
				return
			}
			ctx, _ := n.(antlr.ParserRuleContext)
			for i := 0; i < n.GetChildCount(); i++ {
				visit(n.GetChild(i), ctx)
			}
		}
		visit(tree, nil)
	})
}

var wordLiteral = regexp.MustCompile(`^'[A-Z_][A-Z0-9_]*'$`)

// keywordTokenTypes returns the token types whose lexer rule is a literal
// word, from the generated lexer's literal names.
var keywordTokenTypes = sync.OnceValue(func() map[int]bool {
	lexer := parser.NewSnowflakeLexer(antlr.NewInputStream(""))
	types := map[int]bool{}
	for ttype, literal := range lexer.LiteralNames {
		if wordLiteral.MatchString(literal) {
			types[ttype] = true
		}
	}
	return types
})

// isFunctionNameToken reports whether tok -- a child of parent, at index
// idx in tokens -- names a function: it's followed by '(' and starts a
// function call (or CAST, TRY_CAST, IFF or TRIM). Climbing only through
// rules tok starts keeps keywords that merely precede a paren -- IN (,
// EXISTS (, OVER (, a data type's NUMBER( -- out.
func isFunctionNameToken(tok antlr.Token, parent antlr.ParserRuleContext, tokens antlr.TokenStream, idx int) bool {
	next := nextDefaultTokenIndex(tokens, idx)
	if parent == nil || next == -1 || tokens.Get(next).GetTokenType() != parser.SnowflakeLexerLR_BRACKET {
		return false
	}
	for node := antlr.Tree(parent); node != nil; node = node.GetParent() {
		ctx, ok := node.(antlr.ParserRuleContext)
		if !ok || ctx.GetStart() != tok {
			return false
		}
		switch ctx.(type) {
		case *parser.Function_callContext, *parser.Cast_exprContext, *parser.Try_cast_exprContext,
			*parser.Iff_exprContext, *parser.Trim_expressionContext:
			return true
		}
	}
	return false
}
