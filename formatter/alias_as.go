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
// Statements the grammar can't parse are left untouched (see
// forEachTrustedTree): leaving an alias implicit is harmless where
// inserting a stray AS is not.
func requireExplicitAS(parsed *parsedSQL, cfg *Config) {
	if cfg == nil || !cfg.Rules.RequireExplicitAS {
		return
	}
	tokens := parsed.stream
	parsed.forEachTrustedTree(func(tree antlr.Tree, index func(antlr.Token) (int, bool)) {
		for _, alias := range implicitAliases(tree) {
			if idx, ok := index(alias); ok {
				suffixASBefore(tokens, idx)
			}
		}
	})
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
		case *parser.Table_as_aliasContext:
			if ctx.AS() == nil && ctx.Table_alias() != nil {
				aliases = append(aliases, ctx.Table_alias().GetStart())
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
