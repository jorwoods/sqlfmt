package formatter

import (
	"strings"

	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

// applyIdentifierCase recases bare (unquoted) identifiers to upper or lower
// case, per identifier_case. Snowflake resolves unquoted identifiers
// case-insensitively, so this never changes meaning; quoted identifiers are
// case-sensitive and are never touched.
//
// An identifier is a token the grammar parses as id_ -- including keywords
// used as names, such as a column called range -- except an id_ naming a
// function or procedure (see isFunctionName), whose casing is left to
// uppercase_functions. Statements the grammar can't parse are left as
// written (see forEachTrustedTree).
func applyIdentifierCase(parsed *parsedSQL, mode string) {
	var recase func(string) string
	switch mode {
	case "upper":
		recase = strings.ToUpper
	case "lower":
		recase = strings.ToLower
	default:
		return
	}
	tokens := parsed.stream
	parsed.forEachTrustedTree(func(tree antlr.Tree, index func(antlr.Token) (int, bool)) {
		for _, ident := range bareIdentifiers(tree) {
			idx, ok := index(ident)
			if !ok {
				continue
			}
			tok := tokens.Get(idx).(*antlr.CommonToken)
			// require_explicit_as may already have suffixed " AS" onto the token
			text, asSuffix := strings.CutSuffix(tok.GetText(), " AS")
			text = recase(text)
			if asSuffix {
				text += " AS"
			}
			tok.SetText(text)
		}
	})
}

// bareIdentifiers returns the unquoted tokens the grammar parses as id_,
// other than function and procedure names.
func bareIdentifiers(tree antlr.Tree) []antlr.Token {
	var idents []antlr.Token
	var visit func(n antlr.Tree)
	visit = func(n antlr.Tree) {
		var name antlr.ParserRuleContext
		switch ctx := n.(type) {
		case *parser.Id_Context:
			if isFunctionName(ctx) {
				return
			}
			name = ctx
		case *parser.Table_aliasContext:
			name = ctx // a table alias is an id_ that can't be LEFT/RIGHT
		default:
			for i := 0; i < n.GetChildCount(); i++ {
				visit(n.GetChild(i))
			}
			return
		}
		switch tok := name.GetStart(); tok.GetTokenType() {
		case parser.SnowflakeLexerDOUBLE_QUOTE_ID, parser.SnowflakeLexerDOUBLE_QUOTE_BLANK:
		default:
			idents = append(idents, tok)
		}
	}
	visit(tree)
	return idents
}

// isFunctionName reports whether id names a function or procedure: a call
// (aggregate_function, function_call, CALL), a CREATE/ALTER FUNCTION or
// PROCEDURE, or the aggregate in PIVOT. For a qualified name only the last
// part is the function; the database and schema qualifiers are identifiers.
func isFunctionName(id *parser.Id_Context) bool {
	switch parent := id.GetParent().(type) {
	case *parser.Aggregate_functionContext, *parser.Alter_function_signatureContext, *parser.Alter_procedureContext:
		return true
	case *parser.Alter_functionContext:
		// alter_function_signature RENAME TO id_
		prev := previousSibling(parent, id)
		term, ok := prev.(antlr.TerminalNode)
		return ok && term.GetSymbol().GetTokenType() == parser.SnowflakeLexerTO
	case *parser.Pivot_unpivotContext:
		// PIVOT ( id_ ( id_ ) FOR ...: the first id_ is the aggregate
		return parent.PIVOT() != nil && parent.Id_(0) == id
	case *parser.Object_nameContext:
		switch parent.GetParent().(type) {
		case *parser.Function_callContext, *parser.CallContext, *parser.Create_functionContext,
			*parser.Create_procedureContext, *parser.Create_external_functionContext:
			ids := parent.AllId_()
			return len(ids) > 0 && ids[len(ids)-1] == id
		}
	}
	return false
}

// previousSibling returns the child of parent just before child, or nil.
func previousSibling(parent antlr.Tree, child antlr.Tree) antlr.Tree {
	for i := 1; i < parent.GetChildCount(); i++ {
		if parent.GetChild(i) == child {
			return parent.GetChild(i - 1)
		}
	}
	return nil
}
