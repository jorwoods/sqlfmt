package formatter

import (
	"sort"
	"strings"

	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

// Thresholds for a "particularly long" item, which align_aliases leaves
// with one space before its alias so it doesn't push the others' aliases
// far to the right (#46).
const (
	// aliasMaxColumn: an item whose expression ends past this column.
	aliasMaxColumn = 60
	// An item more than aliasLongFactor times the median width of its list
	// and at least aliasLongMargin columns wider than it.
	aliasLongFactor = 2
	aliasLongMargin = 20
)

// aliasItem is one aliased item of a list whose alias may be aligned.
type aliasItem struct {
	pad     int  // stream index of the token the padding goes before: AS, or the alias
	hasAS   bool // the alias is written with AS
	start   int  // column the item starts at
	exprEnd int  // column just past the item's last token before the alias
}

// alignAliasesRendered applies align_aliases to sql, the rendered form of
// input (whose parse is in), as the last pass: from the final columns,
// comments included, since every earlier pass can change widths.
func alignAliasesRendered(input string, in *parsedSQL, sql string, rules RulesConfig) string {
	parsed := parseRendered(input, in, sql, rules)
	return applyWhitespaceEdits(sql, parsed.stream, aliasAlignEdits(sql, parsed))
}

// aliasAlignEdits returns the padding that lines up the aliases (#46) in
// each vertical SELECT list, and separately among each FROM clause's table
// sources (FROM and each JOIN), in sql, the rendered output. The alias
// itself lines up, so an alias written without AS lines up with the others'
// aliases, not their AS. Only items on one line take part; an item much
// longer than the others (see aliasMaxColumn) keeps one space and the rest
// align without it. A list kept on one line is left alone. Only whitespace
// changes, and the result is idempotent: padding comes after each item, so
// it doesn't move where any item ends.
func aliasAlignEdits(sql string, parsed *parsedSQL) []whitespaceEdit {
	var edits []whitespaceEdit
	stream := parsed.stream
	runes := []rune(sql)
	parsed.forEachTrustedTree(func(tree antlr.Tree, index func(antlr.Token) (int, bool)) {
		var visit func(n antlr.Tree)
		visit = func(n antlr.Tree) {
			switch ctx := n.(type) {
			case *parser.Select_listContext:
				edits = append(edits, alignAliases(selectListAliases(runes, stream, ctx, index))...)
			case *parser.From_clauseContext:
				edits = append(edits, alignAliases(tableSourceAliases(runes, stream, ctx, index))...)
			}
			for i := 0; i < n.GetChildCount(); i++ {
				visit(n.GetChild(i))
			}
		}
		visit(tree)
	})
	return edits
}

// selectListAliases returns the aliased items of a vertical select list (each
// item starting its own line), or nil.
func selectListAliases(runes []rune, stream antlr.TokenStream, list *parser.Select_listContext, index func(antlr.Token) (int, bool)) []aliasItem {
	var nodes []antlr.ParserRuleContext
	var aliases []antlr.ParserRuleContext
	for _, elem := range list.AllSelect_list_elem() {
		e := elem.(*parser.Select_list_elemContext)
		nodes = append(nodes, e)
		var alias antlr.ParserRuleContext
		if a, ok := e.As_alias().(*parser.As_aliasContext); ok && a != nil {
			alias = a.Alias()
		}
		aliases = append(aliases, alias)
	}
	return aliasItems(runes, stream, nodes, aliases, index)
}

// tableSourceAliases returns the aliased table sources of a FROM clause --
// the FROM's and each JOIN's, not those inside a subquery -- when each
// starts its own line, or nil.
func tableSourceAliases(runes []rune, stream antlr.TokenStream, from *parser.From_clauseContext, index func(antlr.Token) (int, bool)) []aliasItem {
	var nodes []antlr.ParserRuleContext
	var aliases []antlr.ParserRuleContext
	var visit func(n antlr.Tree)
	visit = func(n antlr.Tree) {
		switch ctx := n.(type) {
		case *parser.Object_refContext:
			nodes = append(nodes, ctx)
			var alias antlr.ParserRuleContext
			if a, ok := ctx.Table_as_alias().(*parser.Table_as_aliasContext); ok && a != nil {
				alias = a.Table_alias()
			}
			aliases = append(aliases, alias)
			return
		case *parser.SubqueryContext:
			return
		}
		for i := 0; i < n.GetChildCount(); i++ {
			visit(n.GetChild(i))
		}
	}
	visit(from)
	return aliasItems(runes, stream, nodes, aliases, index)
}

// aliasItems returns an aliasItem for each node with an alias (aliases[i]
// is nodes[i]'s alias name, or nil) that's on one line. It returns nil
// unless every node starts on a line of its own: a list kept on one line
// isn't aligned. Whether the alias has AS is read from sql's tokens, not
// the tree, since require_explicit_as may have inserted it (and the tree,
// the input's, has no node for an AS the input lacked).
func aliasItems(runes []rune, stream antlr.TokenStream, nodes, aliases []antlr.ParserRuleContext, index func(antlr.Token) (int, bool)) []aliasItem {
	lines := map[int]bool{}
	var items []aliasItem
	for i, node := range nodes {
		startIdx, ok := index(node.GetStart())
		if !ok {
			return nil
		}
		startTok := stream.Get(startIdx)
		if lines[startTok.GetLine()] {
			return nil
		}
		lines[startTok.GetLine()] = true
		if aliases[i] == nil {
			continue
		}
		padIdx, ok := index(aliases[i].GetStart())
		if !ok {
			continue
		}
		hasAS := false
		if prev := prevDefaultTokenIndex(stream, padIdx); prev > startIdx && stream.Get(prev).GetTokenType() == parser.SnowflakeLexerAS {
			padIdx, hasAS = prev, true
		}
		last := prevDefaultTokenIndex(stream, padIdx)
		if last == -1 || last < startIdx {
			continue
		}
		expr := runes[startTok.GetStart() : stream.Get(last).GetStop()+1]
		if strings.ContainsRune(string(expr), '\n') {
			continue // spans lines
		}
		if strings.TrimSpace(string(runes[stream.Get(last).GetStop()+1:stream.Get(padIdx).GetStart()])) != "" {
			continue // a comment before the alias
		}
		items = append(items, aliasItem{
			pad:     padIdx,
			hasAS:   hasAS,
			start:   startTok.GetColumn(),
			exprEnd: startTok.GetColumn() + len(expr),
		})
	}
	return items
}

// alignAliases returns the padding that puts items' aliases in one column,
// leaving out particularly long items, or nil if fewer than two remain.
func alignAliases(items []aliasItem) []whitespaceEdit {
	if len(items) < 2 {
		return nil
	}
	widths := make([]int, len(items))
	for i, item := range items {
		widths[i] = item.exprEnd - item.start
	}
	sorted := append([]int(nil), widths...)
	sort.Ints(sorted)
	n := len(sorted)
	median := float64(sorted[n/2])
	if n%2 == 0 {
		median = float64(sorted[n/2-1]+sorted[n/2]) / 2
	}
	var aligned []aliasItem
	for i, item := range items {
		w := float64(widths[i])
		long := item.exprEnd > aliasMaxColumn || (w > aliasLongFactor*median && w-median >= aliasLongMargin)
		if !long {
			aligned = append(aligned, item)
		}
	}
	if len(aligned) < 2 {
		return nil
	}
	column := 0 // where the aliases start
	for _, item := range aligned {
		column = max(column, item.exprEnd+1+asWidth(item))
	}
	edits := make([]whitespaceEdit, 0, len(aligned))
	for _, item := range aligned {
		edits = append(edits, whitespaceEdit{token: item.pad, text: strings.Repeat(" ", column-asWidth(item)-item.exprEnd)})
	}
	return edits
}

// asWidth is the width of an item's "AS " before its alias.
func asWidth(item aliasItem) int {
	if item.hasAS {
		return len("AS ")
	}
	return 0
}
