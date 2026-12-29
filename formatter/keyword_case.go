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
func uppercaseKeywords(parsed *parsedSQL) {
	keywords := keywordTokenTypes()
	tokens := parsed.stream
	parsed.forEachTrustedTree(func(tree antlr.Tree, index func(antlr.Token) (int, bool)) {
		// parent is passed down rather than read from the token: in the Go
		// runtime a terminal's GetParent() is the embedded
		// *antlr.BaseParserRuleContext, not the concrete rule type.
		var visit func(n antlr.Tree, parent antlr.ParserRuleContext)
		visit = func(n antlr.Tree, parent antlr.ParserRuleContext) {
			switch n.(type) {
			case *parser.Id_Context, *parser.Table_aliasContext:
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

// retypeKeywordNames gives each keyword token the grammar parses as a name
// -- an id_ or table alias, such as a column called join or order -- the
// plain identifier type (ID), so the renderer, which works from token
// types, treats it as a name instead of starting the clause that keyword
// would (a JOIN, an ORDER BY). Only the type changes, never the text.
// Function names keep their type. Statements the grammar can't parse are
// left as lexed (see forEachTrustedTree).
func retypeKeywordNames(parsed *parsedSQL) {
	keywords := keywordTokenTypes()
	tokens := parsed.stream
	parsed.forEachTrustedTree(func(tree antlr.Tree, index func(antlr.Token) (int, bool)) {
		var visit func(n antlr.Tree)
		visit = func(n antlr.Tree) {
			switch ctx := n.(type) {
			case *parser.Id_Context:
				if !isFunctionName(ctx) {
					retypeName(tokens, ctx, keywords, index)
				}
				return
			case *parser.Table_aliasContext:
				retypeName(tokens, ctx, keywords, index)
				return
			}
			for i := 0; i < n.GetChildCount(); i++ {
				visit(n.GetChild(i))
			}
		}
		visit(tree)
	})
}

// retypeName retypes name's token to ID if name is a single keyword token.
// The Go runtime has no token type setter, so the stream's token is replaced
// with an otherwise identical one (text as rewritten by earlier rules,
// position, line, column, index).
func retypeName(tokens antlr.TokenStream, name antlr.ParserRuleContext, keywords map[int]bool, index func(antlr.Token) (int, bool)) {
	tok := name.GetStart()
	if tok != name.GetStop() || !keywords[tok.GetTokenType()] {
		return
	}
	idx, ok := index(tok)
	stream, isCommon := tokens.(*antlr.CommonTokenStream)
	if !ok || !isCommon {
		return
	}
	old := stream.Get(idx)
	retyped := antlr.CommonTokenFactoryDEFAULT.Create(old.GetSource(), parser.SnowflakeLexerID, old.GetText(),
		old.GetChannel(), old.GetStart(), old.GetStop(), old.GetLine(), old.GetColumn())
	retyped.SetTokenIndex(idx)
	stream.GetAllTokens()[idx] = retyped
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
