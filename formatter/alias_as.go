package formatter

import (
	"strings"

	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

func nextDefaultTokenIndex(tokens antlr.TokenStream, i int) int {
	for j := i + 1; j < tokens.Size(); j++ {
		tok := tokens.Get(j)
		if tok.GetChannel() == antlr.TokenDefaultChannel {
			return j
		}
	}
	return -1
}

func prevDefaultTokenIndex(tokens antlr.TokenStream, i int) int {
	for j := i - 1; j >= 0; j-- {
		tok := tokens.Get(j)
		if tok.GetChannel() == antlr.TokenDefaultChannel {
			return j
		}
	}
	return -1
}

// requireExplicitAS makes every implicit alias explicit by suffixing " AS"
// onto the token before it. Aliases come from the grammar, not from
// guessing at adjacent tokens: an alias is an `alias` node the grammar
// allows an optional AS in front of (as_alias, or an expr_alias_list entry
// in MATCH_RECOGNIZE ... MEASURES) that doesn't already have one.
//
// When the whole input parsed cleanly (cleanParse), tree is used directly.
// Otherwise each ';'-separated statement is re-parsed on its own, and one
// that doesn't parse cleanly is left untouched: an error-recovered parse
// tree can't be trusted to say what is an alias, and leaving an alias
// implicit is harmless where inserting a stray AS is not. Re-parsing per
// statement keeps one unparseable statement from disabling the rule for
// the rest of a script, since error recovery can swallow everything after
// the error.
func requireExplicitAS(tokens antlr.TokenStream, tree antlr.Tree, cleanParse bool, cfg *Config) {
	if cfg == nil || !cfg.Rules.RequireExplicitAS {
		return
	}
	if cleanParse && tree != nil {
		for _, alias := range implicitAliases(tree) {
			suffixASBefore(tokens, alias.GetTokenIndex())
		}
		return
	}
	// Map each token's start offset in the input to its index, so alias
	// tokens from a statement's own parse can be found in tokens.
	byOffset := map[int]int{}
	stmtStart := -1
	for i := 0; i < tokens.Size(); i++ {
		tok := tokens.Get(i)
		if tok.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		byOffset[tok.GetStart()] = i
		ttype := tok.GetTokenType()
		if ttype == parser.SnowflakeLexerSEMI || ttype == antlr.TokenEOF {
			if stmtStart != -1 {
				explicitASInStatement(tokens, byOffset, stmtStart, prevDefaultTokenIndex(tokens, i))
				stmtStart = -1
			}
			continue
		}
		if stmtStart == -1 {
			stmtStart = i
		}
	}
}

// explicitASInStatement parses tokens[first..last] -- from their original
// input text, since earlier rules may have rewritten token text -- and
// suffixes AS before each implicit alias, if the statement parses cleanly.
func explicitASInStatement(tokens antlr.TokenStream, byOffset map[int]int, first, last int) {
	startTok, stopTok := tokens.Get(first), tokens.Get(last)
	offset := startTok.GetStart()
	text := startTok.GetInputStream().GetTextFromInterval(antlr.NewInterval(offset, stopTok.GetStop()))

	errs := &syntaxErrorCounter{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := parser.NewSnowflakeLexer(antlr.NewInputStream(text))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := parser.NewSnowflakeParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	tree := p.Snowflake_file()
	if errs.count > 0 {
		return
	}
	for _, alias := range implicitAliases(tree) {
		if idx, ok := byOffset[offset+alias.GetStart()]; ok {
			suffixASBefore(tokens, idx)
		}
	}
}

// implicitAliases returns the first token of each alias in tree that the
// grammar allows an optional AS before but that doesn't have one.
func implicitAliases(tree antlr.Tree) []antlr.Token {
	var aliases []antlr.Token
	var visit func(n antlr.Tree)
	visit = func(n antlr.Tree) {
		switch ctx := n.(type) {
		case *parser.As_aliasContext:
			if ctx.AS() == nil && ctx.Alias() != nil {
				aliases = append(aliases, ctx.Alias().GetStart())
			}
		case *parser.Expr_alias_listContext:
			children := ctx.GetChildren()
			for i, child := range children {
				alias, ok := child.(*parser.AliasContext)
				if !ok || i == 0 {
					continue
				}
				if term, ok := children[i-1].(antlr.TerminalNode); ok && term.GetSymbol().GetTokenType() == parser.SnowflakeLexerAS {
					continue
				}
				aliases = append(aliases, alias.GetStart())
			}
		}
		for i := 0; i < n.GetChildCount(); i++ {
			visit(n.GetChild(i))
		}
	}
	visit(tree)
	return aliases
}

// syntaxErrorCounter counts the syntax errors a lexer or parser reports.
type syntaxErrorCounter struct {
	*antlr.DefaultErrorListener
	count int
}

func (c *syntaxErrorCounter) SyntaxError(antlr.Recognizer, interface{}, int, int, string, antlr.RecognitionException) {
	c.count++
}

// suffixASBefore suffixes " AS" onto the default-channel token preceding
// the token at aliasIdx, unless it already ends with one.
func suffixASBefore(tokens antlr.TokenStream, aliasIdx int) {
	prevIdx := prevDefaultTokenIndex(tokens, aliasIdx)
	if prevIdx == -1 {
		return
	}
	tok := tokens.Get(prevIdx)
	if strings.HasSuffix(tok.GetText(), " AS") {
		return
	}
	tok.(*antlr.CommonToken).SetText(tok.GetText() + " AS")
}
