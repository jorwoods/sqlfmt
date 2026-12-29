package formatter

import (
	"sort"
	"strings"

	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

// statementLayoutEdits lays out the ALTER TABLE (#12) and UPDATE (#13)
// statements in sql, which the renderer leaves on one line:
//
//	ALTER TABLE orders                    UPDATE orders
//	  ADD COLUMN discount NUMBER(10, 2),     SET total = total * 1.1,
//	             note VARCHAR(100)               note = 'raised'
//	                                       WHERE ...
//
// In ALTER TABLE the action after the table name starts its own line,
// indented 2; in UPDATE, SET starts its own line, right-aligned with the
// other clauses. Each further item of an ADD, DROP or ALTER/MODIFY column
// list, or of SET's assignments, starts its own line aligned under the
// first -- or, with leadingComma, after a comma two columns before it, as
// SELECT lists do.
//
// Statements are found from the parse tree of sql itself, so list items
// come from the grammar (a comma inside coalesce(1, 2) doesn't split), and
// statements the grammar can't parse are left alone. Only whitespace
// between tokens changes, and the result is idempotent.
func statementLayoutEdits(sql string, parsed *parsedSQL, leadingComma bool) []whitespaceEdit {
	var edits []whitespaceEdit
	stream := parsed.stream
	parsed.forEachTrustedTree(func(tree antlr.Tree, index func(antlr.Token) (int, bool)) {
		var visit func(n antlr.Tree)
		visit = func(n antlr.Tree) {
			switch ctx := n.(type) {
			case *parser.Alter_tableContext:
				edits = append(edits, alterTableEdits(sql, stream, ctx, index, leadingComma)...)
				return
			case *parser.Update_statementContext:
				edits = append(edits, updateEdits(sql, stream, ctx, index, leadingComma)...)
				return
			}
			for i := 0; i < n.GetChildCount(); i++ {
				visit(n.GetChild(i))
			}
		}
		visit(tree)
	})
	return edits
}

// formatRendered applies the whitespace-only passes that need a parse of
// the rendered SQL -- ALTER TABLE / UPDATE layout (under align_clauses) and
// paren spacing. The parse reuses input's (in) through parseRendered rather
// than parsing sql again, since parsing dominates their cost. Their edits
// touch different gaps (before list items vs before '(').
func formatRendered(input string, in *parsedSQL, sql string, rules RulesConfig) string {
	parsed := parseRendered(input, in, sql, rules)
	var edits []whitespaceEdit
	if rules.AlignClauses {
		edits = append(edits, statementLayoutEdits(sql, parsed, rules.LeadingComma)...)
	}
	edits = append(edits, parenSpacingEdits(sql, parsed)...)
	return applyWhitespaceEdits(sql, parsed.stream, edits)
}

// whitespaceEdit replaces the whitespace before the token at index token
// in the stream with text.
type whitespaceEdit struct {
	token int
	text  string
}

// alterTableEdits returns the line breaks for one ALTER TABLE statement.
func alterTableEdits(sql string, stream antlr.TokenStream, alter *parser.Alter_tableContext, index func(antlr.Token) (int, bool), leadingComma bool) []whitespaceEdit {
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
	return append(edits, listEdits(sql, stream, index, actionIdx, actionIndent, items, leadingComma)...)
}

// updateEdits returns the line breaks for one UPDATE statement: SET on its
// own line, right-aligned with the other clauses, and its assignments --
// each starting at a column_name child -- as a list.
func updateEdits(sql string, stream antlr.TokenStream, update *parser.Update_statementContext, index func(antlr.Token) (int, bool), leadingComma bool) []whitespaceEdit {
	set := update.SET()
	if set == nil {
		return nil
	}
	setIdx, ok := index(set.GetSymbol())
	if !ok {
		return nil
	}
	setIndent := clauseWidth - len("SET")
	edits := []whitespaceEdit{{token: setIdx, text: "\n" + strings.Repeat(" ", setIndent)}}
	var items []antlr.ParserRuleContext
	for _, child := range update.GetChildren() {
		if name, ok := child.(*parser.Column_nameContext); ok {
			items = append(items, name)
		}
	}
	if len(items) < 2 {
		return edits
	}
	return append(edits, listEdits(sql, stream, index, setIdx, setIndent, items, leadingComma)...)
}

// clauseWidth is the column the right-aligned clause keywords end at
// ("SELECT", "  FROM", " WHERE", "   SET").
const clauseWidth = 6

// listEdits breaks items[1:] onto their own lines, aligned under items[0].
// The alignment column is headIndent (where the line holding the list's
// head token, at stream index headIdx, will start) plus the width of
// everything from the head to the first item. With leadingComma, each
// item's comma starts the line two columns before the alignment instead.
func listEdits(sql string, stream antlr.TokenStream, index func(antlr.Token) (int, bool), headIdx, headIndent int, items []antlr.ParserRuleContext, leadingComma bool) []whitespaceEdit {
	firstIdx, ok := index(alignToken(items[0]))
	if !ok {
		return nil
	}
	runes := []rune(sql)
	lead := strings.Join(strings.Fields(string(runes[stream.Get(headIdx).GetStart():stream.Get(firstIdx).GetStart()])), " ")
	col := headIndent + len([]rune(lead)) + 1
	var edits []whitespaceEdit
	for _, item := range items[1:] {
		idx, ok := index(item.GetStart())
		if !ok {
			continue
		}
		comma := prevDefaultTokenIndex(stream, idx)
		if leadingComma && comma != -1 && stream.Get(comma).GetTokenType() == parser.SnowflakeLexerCOMMA && col >= 2 {
			edits = append(edits,
				whitespaceEdit{token: comma, text: "\n" + strings.Repeat(" ", col-2)},
				whitespaceEdit{token: idx, text: " "})
			continue
		}
		edits = append(edits, whitespaceEdit{token: idx, text: "\n" + strings.Repeat(" ", col)})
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
