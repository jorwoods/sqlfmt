package formatter

import (
	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

// parenSpacingEdits sets the space between a word and a '(' that follows it
// on the same line, from the parse tree rather than the renderer's text
// heuristic:
//
//   - no space when the word names what the parens belong to: a function
//     (sum(, left(, CAST(), a data type (NUMBER(10, 2)), or an identifier
//     (a table's column list, t(a INT));
//   - one space when the word is a keyword introducing a parenthesized
//     operand: IN (, EXISTS (, OVER (, VALUES (, PRIMARY KEY (,
//     CLUSTER BY (.
//
// Statements the grammar can't parse keep the renderer's spacing. Only the
// whitespace between the two tokens changes, never across a line break.
func parenSpacingEdits(sql string, parsed *parsedSQL) []whitespaceEdit {
	var edits []whitespaceEdit
	stream := parsed.stream
	parsed.forEachTrustedTree(func(tree antlr.Tree, index func(antlr.Token) (int, bool)) {
		// each token's concrete parent; in the Go runtime a terminal's
		// GetParent() is the embedded *antlr.BaseParserRuleContext
		// and its token in this tree, which is a different object from the
		// stream's when the tree comes from a per-statement parse
		parents := map[int]antlr.ParserRuleContext{}
		treeTokens := map[int]antlr.Token{}
		var visit func(n antlr.Tree, parent antlr.ParserRuleContext)
		visit = func(n antlr.Tree, parent antlr.ParserRuleContext) {
			if term, ok := n.(antlr.TerminalNode); ok {
				if idx, ok := index(term.GetSymbol()); ok {
					parents[idx] = parent
					treeTokens[idx] = term.GetSymbol()
				}
				return
			}
			ctx, _ := n.(antlr.ParserRuleContext)
			for i := 0; i < n.GetChildCount(); i++ {
				visit(n.GetChild(i), ctx)
			}
		}
		visit(tree, nil)
		for idx := range parents {
			if stream.Get(idx).GetTokenType() != parser.SnowflakeLexerLR_BRACKET {
				continue
			}
			prev := prevDefaultTokenIndex(stream, idx)
			if prev == -1 {
				continue
			}
			space, ok := spaceBeforeParen(stream, prev, treeTokens[prev], parents[prev])
			if !ok {
				continue
			}
			text := ""
			if space {
				text = " "
			}
			edits = append(edits, whitespaceEdit{token: idx, text: text})
		}
	})
	return sameLineEdits(sql, stream, edits)
}

// spaceBeforeParen decides the spacing between the word at stream index
// prev -- tok in the tree, a child of parent -- and the '(' after it. ok is
// false when prev isn't a word, so the renderer's spacing stands.
func spaceBeforeParen(stream antlr.TokenStream, prev int, tok antlr.Token, parent antlr.ParserRuleContext) (space, ok bool) {
	if tok == nil {
		return false, false
	}
	switch tok.GetTokenType() {
	case parser.SnowflakeLexerID, parser.SnowflakeLexerID2, parser.SnowflakeLexerDOUBLE_QUOTE_ID:
		return false, true
	}
	if !keywordTokenTypes()[tok.GetTokenType()] || parent == nil {
		return false, false
	}
	for node := antlr.Tree(parent); node != nil; node = node.GetParent() {
		switch node.(type) {
		case *parser.Id_Context, *parser.Table_aliasContext:
			return false, true // a keyword used as a name
		case *parser.Data_typeContext:
			return false, true
		}
	}
	if isFunctionNameToken(tok, parent, stream, prev) || startsTableFunction(tok, parent) {
		return false, true
	}
	return true, true
}

// startsTableFunction reports whether tok, a child of parent, starts one of
// the function-like constructs the grammar gives its own rule rather than
// function_call: FLATTEN(, SPLIT_TO_TABLE(, IDENTIFIER(, and the TABLE(
// wrapper around a table function (FROM TABLE(FLATTEN(...))).
func startsTableFunction(tok antlr.Token, parent antlr.ParserRuleContext) bool {
	for node := antlr.Tree(parent); node != nil; node = node.GetParent() {
		ctx, ok := node.(antlr.ParserRuleContext)
		if !ok || ctx.GetStart() != tok {
			return false
		}
		switch ctx.(type) {
		case *parser.Flatten_tableContext, *parser.Splited_tableContext, *parser.Id_fnContext, *parser.Object_name_or_identifierContext:
			return true
		case *parser.Object_refContext:
			return tok.GetTokenType() == parser.SnowflakeLexerTABLE
		}
	}
	return false
}

// sameLineEdits keeps the edits whose whitespace holds no line break and
// would actually change.
func sameLineEdits(sql string, stream antlr.TokenStream, edits []whitespaceEdit) []whitespaceEdit {
	runes := []rune(sql)
	var sameLine []whitespaceEdit
	for _, e := range edits {
		prev := prevDefaultTokenIndex(stream, e.token)
		if prev == -1 {
			continue
		}
		gap := string(runes[stream.Get(prev).GetStop()+1 : stream.Get(e.token).GetStart()])
		if containsLineBreak(gap) || gap == e.text {
			continue
		}
		sameLine = append(sameLine, e)
	}
	return sameLine
}

func containsLineBreak(s string) bool {
	for _, r := range s {
		if r == '\n' || r == '\r' {
			return true
		}
	}
	return false
}
