package formatter

import (
	"sort"
	"strings"

	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

// statementLayoutEdits lays out the ALTER TABLE (#12), UPDATE (#13) and
// MERGE (#47, see mergeEdits) statements in sql, which the renderer leaves
// on one line:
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
// between tokens changes, and the result is idempotent. merged reports
// whether a MERGE was laid out, since that can move a subquery's '(' line.
func statementLayoutEdits(sql string, parsed *parsedSQL, leadingComma, andOr bool) (edits []whitespaceEdit, merged bool) {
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
			case *parser.Merge_statementContext:
				edits = append(edits, mergeEdits(sql, stream, ctx, index, leadingComma, andOr)...)
				merged = true
				return
			}
			for i := 0; i < n.GetChildCount(); i++ {
				visit(n.GetChild(i))
			}
		}
		visit(tree)
	})
	return edits, merged
}

// formatRendered applies the whitespace-only passes that need a parse of
// the rendered SQL -- ALTER TABLE / UPDATE / MERGE layout (under
// align_clauses) and paren spacing. The parse reuses input's (in) through parseRendered rather
// than parsing sql again, since parsing dominates their cost. Their edits
// touch different gaps (before list items vs before '(').
func formatRendered(input string, in *parsedSQL, sql string, rules RulesConfig) string {
	parsed := parseRendered(input, in, sql, rules)
	var edits []whitespaceEdit
	merged := false
	if rules.AlignClauses {
		edits, merged = statementLayoutEdits(sql, parsed, rules.LeadingComma, rules.NewlineBeforeAndOr)
	}
	edits = append(edits, parenSpacingEdits(sql, parsed)...)
	sql = applyWhitespaceEdits(sql, parsed.stream, edits)
	if merged {
		// MERGE's USING moves to its own line, so a subquery source's
		// contents are re-indented from it.
		sql = indentSubqueries(sql, rules.IndentSubquery)
	}
	return sql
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

// mergeEdits returns the line breaks for one MERGE statement (#47):
//
//	MERGE INTO t
//	 USING s
//	    ON t.id = s.id
//	   AND t.k = s.k
//	  WHEN MATCHED AND s.del = 1 THEN DELETE
//	  WHEN MATCHED THEN UPDATE
//	   SET a = s.a,
//	       b = s.b
//	  WHEN NOT MATCHED THEN INSERT (id, a)
//	VALUES (s.id, s.a)
//
// USING, ON, each WHEN, SET and VALUES start their own lines, right-aligned
// with the other clause keywords; with andOr (newline_before_and_or), ON's
// top-level ANDs and ORs do too, as a join's do. SET's assignments are a list, as in UPDATE. A
// branch's condition (WHEN MATCHED AND ...) stays on its WHEN line: the
// renderer's breaks in it are joined back (see joinBranchCondition).
func mergeEdits(sql string, stream antlr.TokenStream, merge *parser.Merge_statementContext, index func(antlr.Token) (int, bool), leadingComma, andOr bool) []whitespaceEdit {
	var edits []whitespaceEdit
	clause := func(node antlr.TerminalNode, keyword string) (int, bool) {
		if node == nil {
			return 0, false
		}
		idx, ok := index(node.GetSymbol())
		if !ok {
			return 0, false
		}
		indent := clauseWidth - len(keyword)
		edits = append(edits, whitespaceEdit{token: idx, text: "\n" + strings.Repeat(" ", indent)})
		return idx, true
	}
	clause(merge.USING(), "USING")
	clause(merge.ON(), "ON")
	if on, ok := merge.Search_condition().(antlr.ParserRuleContext); ok && andOr && on != nil {
		for _, op := range topLevelBooleanOps(on) {
			clause(op, op.GetText())
		}
	}
	matches, ok := merge.Merge_matches().(*parser.Merge_matchesContext)
	if !ok || matches == nil {
		return edits
	}
	for _, cond := range matches.AllMerge_cond() {
		c := cond.(*parser.Merge_condContext)
		for _, when := range c.AllWHEN() {
			clause(when, "WHEN")
		}
		for _, search := range c.AllSearch_condition() {
			edits = append(edits, joinBranchCondition(sql, stream, search.(antlr.ParserRuleContext), index)...)
		}
		for _, action := range c.AllMerge_update_delete() {
			a := action.(*parser.Merge_update_deleteContext)
			setIdx, ok := clause(a.SET(), "SET")
			if !ok {
				continue
			}
			var items []antlr.ParserRuleContext
			for _, name := range a.AllColumn_name() {
				items = append(items, name)
			}
			if len(items) > 1 {
				edits = append(edits, listEdits(sql, stream, index, setIdx, clauseWidth-len("SET"), items, leadingComma)...)
			}
		}
		if insert, ok := c.Merge_insert().(*parser.Merge_insertContext); ok && insert != nil {
			clause(insert.VALUES(), "VALUES")
		}
	}
	return edits
}

// topLevelBooleanOps returns the AND and OR operators joining a condition's
// top-level terms, in order: not those inside parentheses, function calls
// or other expressions, nor a BETWEEN's AND.
func topLevelBooleanOps(cond antlr.Tree) []antlr.TerminalNode {
	var ops []antlr.TerminalNode
	var visit func(n antlr.Tree)
	visit = func(n antlr.Tree) {
		switch n.(type) {
		case *parser.Search_conditionContext, *parser.PredicateContext, *parser.ExprContext:
		default:
			return
		}
		children := n.(antlr.ParserRuleContext).GetChildren()
		if len(children) == 1 {
			visit(children[0])
			return
		}
		if len(children) != 3 {
			return
		}
		op, ok := children[1].(antlr.TerminalNode)
		if !ok {
			return
		}
		switch op.GetSymbol().GetTokenType() {
		case parser.SnowflakeLexerAND, parser.SnowflakeLexerOR:
			visit(children[0])
			ops = append(ops, op)
			visit(children[2])
		}
	}
	visit(cond)
	return ops
}

// joinBranchCondition returns edits putting a MERGE branch's condition --
// from the AND before it to the THEN after it -- back on its WHEN line:
// each line break between its tokens outside parentheses becomes a space. A
// subquery inside it keeps its lines (and is re-indented from the WHEN
// line), as do breaks inside other parentheses.
func joinBranchCondition(sql string, stream antlr.TokenStream, search antlr.ParserRuleContext, index func(antlr.Token) (int, bool)) []whitespaceEdit {
	first, ok := index(search.GetStart())
	if !ok {
		return nil
	}
	last, ok := index(search.GetStop())
	if !ok {
		return nil
	}
	from := prevDefaultTokenIndex(stream, first) // the AND
	to := nextDefaultTokenIndex(stream, last)    // the THEN
	if from == -1 || to == -1 {
		return nil
	}
	runes := []rune(sql)
	var edits []whitespaceEdit
	depth := 0
	for i := from; i <= to; i++ {
		tok := stream.Get(i)
		if tok.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		switch tok.GetTokenType() {
		case parser.SnowflakeLexerRR_BRACKET:
			depth--
			continue // a ')' keeps its line
		}
		if prev := prevDefaultTokenIndex(stream, i); depth == 0 && prev != -1 &&
			strings.Contains(string(runes[stream.Get(prev).GetStop()+1:tok.GetStart()]), "\n") {
			edits = append(edits, whitespaceEdit{token: i, text: " "})
		}
		if tok.GetTokenType() == parser.SnowflakeLexerLR_BRACKET {
			depth++
		}
	}
	return edits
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
