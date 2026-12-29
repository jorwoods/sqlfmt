package formatter

import (
	"sort"
	"strings"

	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

// formatAlterTable lays out each ALTER TABLE statement in sql (#12): the
// action after the table name starts its own line, indented 2, and each
// further item of an ADD, DROP or ALTER/MODIFY column list starts its own
// line, aligned under the first item:
//
//	ALTER TABLE orders
//	  ADD COLUMN discount NUMBER(10, 2),
//	             note VARCHAR(100)
//
// Statements are found from the parse tree of sql itself, so the list items
// come from the grammar (a comma inside DEFAULT coalesce(1, 2) doesn't
// split), and statements the grammar can't parse are left alone. Only
// whitespace between tokens changes, and the result is idempotent.
func formatAlterTable(sql string) string {
	stream, tree, syntaxErrors := parseQuietly(sql)
	var edits []whitespaceEdit
	forEachTrustedTree(stream, tree, syntaxErrors == 0, func(tree antlr.Tree, index func(antlr.Token) (int, bool)) {
		var visit func(n antlr.Tree)
		visit = func(n antlr.Tree) {
			if alter, ok := n.(*parser.Alter_tableContext); ok {
				edits = append(edits, alterTableEdits(sql, stream, alter, index)...)
				return
			}
			for i := 0; i < n.GetChildCount(); i++ {
				visit(n.GetChild(i))
			}
		}
		visit(tree)
	})
	return applyWhitespaceEdits(sql, stream, edits)
}

// whitespaceEdit replaces the whitespace before the token at index token
// in the stream with text.
type whitespaceEdit struct {
	token int
	text  string
}

// alterTableEdits returns the line breaks for one ALTER TABLE statement.
func alterTableEdits(sql string, stream antlr.TokenStream, alter *parser.Alter_tableContext, index func(antlr.Token) (int, bool)) []whitespaceEdit {
	children := alter.GetChildren()
	var action antlr.Tree
	for i, child := range children {
		if _, ok := child.(*parser.Object_nameContext); ok && i+1 < len(children) {
			action = children[i+1]
			break
		}
	}
	if action == nil {
		return nil
	}
	actionIdx, ok := index(firstToken(action))
	if !ok {
		return nil
	}
	const actionIndent = 2
	edits := []whitespaceEdit{{token: actionIdx, text: "\n" + strings.Repeat(" ", actionIndent)}}

	items := columnListItems(action)
	if len(items) < 2 {
		return edits
	}
	firstIdx, ok := index(alignToken(items[0]))
	if !ok {
		return edits
	}
	// align under the first item: the action's indent plus the width of
	// everything between the action's first token and the first item
	runes := []rune(sql)
	lead := strings.Join(strings.Fields(string(runes[stream.Get(actionIdx).GetStart():stream.Get(firstIdx).GetStart()])), " ")
	col := actionIndent + len([]rune(lead)) + 1
	for _, item := range items[1:] {
		if idx, ok := index(item.GetStart()); ok {
			edits = append(edits, whitespaceEdit{token: idx, text: "\n" + strings.Repeat(" ", col)})
		}
	}
	return edits
}

// columnListItems returns the items of an ADD, DROP or ALTER/MODIFY column
// list, or nil for any other ALTER TABLE action.
func columnListItems(action antlr.Tree) []antlr.ParserRuleContext {
	tca, ok := action.(*parser.Table_column_actionContext)
	if !ok {
		return nil
	}
	var items []antlr.ParserRuleContext
	for _, decl := range tca.AllFull_col_decl() {
		items = append(items, decl)
	}
	for _, clause := range tca.AllAlter_column_clause() {
		items = append(items, clause)
	}
	if list, ok := tca.Column_list().(*parser.Column_listContext); ok && list != nil {
		for _, name := range list.AllColumn_name() {
			items = append(items, name)
		}
	}
	return items
}

// alignToken returns the token later list items align under: the item's
// first token, except that an alter_column_clause's optional COLUMN keyword
// belongs to its first clause (ALTER COLUMN total ..., note ...), so it
// aligns under the column name.
func alignToken(item antlr.ParserRuleContext) antlr.Token {
	if clause, ok := item.(*parser.Alter_column_clauseContext); ok && clause.Column_name() != nil {
		return clause.Column_name().GetStart()
	}
	return item.GetStart()
}

// firstToken returns the first token of a parse tree node.
func firstToken(n antlr.Tree) antlr.Token {
	switch n := n.(type) {
	case antlr.TerminalNode:
		return n.GetSymbol()
	case antlr.ParserRuleContext:
		return n.GetStart()
	}
	return nil
}

// applyWhitespaceEdits applies edits to sql, whose tokens are stream. An
// edit is skipped unless only whitespace separates its token from the
// previous default-channel token.
func applyWhitespaceEdits(sql string, stream antlr.TokenStream, edits []whitespaceEdit) string {
	sort.Slice(edits, func(i, j int) bool { return edits[i].token > edits[j].token })
	runes := []rune(sql)
	for _, e := range edits {
		prev := prevDefaultTokenIndex(stream, e.token)
		if prev == -1 {
			continue
		}
		from, to := stream.Get(prev).GetStop()+1, stream.Get(e.token).GetStart()
		if strings.TrimSpace(string(runes[from:to])) != "" {
			continue
		}
		runes = append(runes[:from], append([]rune(e.text), runes[to:]...)...)
	}
	return string(runes)
}
