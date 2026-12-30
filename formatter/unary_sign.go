package formatter

import (
	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

// unaryOperandBlockers are operand start tokens a sign is not joined to: a
// bracket, which the renderers track by type (`-(a + b)` keeps its own
// spacing).
var unaryOperandBlockers = map[int]bool{
	parser.SnowflakeLexerLR_BRACKET: true,
	parser.SnowflakeLexerLSB:        true,
	parser.SnowflakeLexerLCB:        true,
}

// glueUnarySigns joins each unary sign the parse tree finds -- the '+' or
// '-' of an `op = (PLUS | MINUS) expr` alternative -- to its operand's first
// token, so `-60` renders as one value in every renderer and config,
// whatever precedes it (`=> -60`, `[-1]`, `THEN -1`), instead of being
// spaced like a binary operator (#43). The joined token takes the operand's
// type, so a renderer treats it as a value, not an operator; the operand's
// own token is blanked (" "), which every renderer skips. Re-lexing the
// output gives the same tokens, so the guard needs no allowance.
//
// A sign isn't joined when its operand starts with a bracket, another sign
// or any '-', '/' or '*' (joining could start a comment), or when a comment
// sits between them. Statements the grammar can't parse keep the renderers'
// heuristic. Runs after retypeKeywordNames, so a keyword used as a name
// (`-order`) is already an ID.
func glueUnarySigns(parsed *parsedSQL) {
	stream, ok := parsed.stream.(*antlr.CommonTokenStream)
	if !ok {
		return
	}
	parsed.forEachTrustedTree(func(tree antlr.Tree, index func(antlr.Token) (int, bool)) {
		var visit func(n antlr.Tree)
		visit = func(n antlr.Tree) {
			if ctx, ok := n.(*parser.ExprContext); ok && ctx.GetChildCount() == 2 {
				if sign, ok := ctx.GetChild(0).(antlr.TerminalNode); ok {
					switch sign.GetSymbol().GetTokenType() {
					case parser.SnowflakeLexerPLUS, parser.SnowflakeLexerMINUS:
						if operand, ok := ctx.GetChild(1).(antlr.ParserRuleContext); ok {
							joinSign(stream, sign.GetSymbol(), operand.GetStart(), index)
						}
					}
				}
			}
			for i := 0; i < n.GetChildCount(); i++ {
				visit(n.GetChild(i))
			}
		}
		visit(tree)
	})
}

func joinSign(stream *antlr.CommonTokenStream, signTok, operandTok antlr.Token, index func(antlr.Token) (int, bool)) {
	si, ok1 := index(signTok)
	oi, ok2 := index(operandTok)
	if !ok1 || !ok2 || oi <= si {
		return
	}
	for k := si + 1; k < oi; k++ {
		if !isWhitespaceToken(stream.Get(k)) {
			return // a comment, or a token already joined into another
		}
	}
	sign, operand := stream.Get(si), stream.Get(oi)
	text := operand.GetText()
	if unaryOperandBlockers[operand.GetTokenType()] || text == "" || text == " " {
		return
	}
	switch text[0] {
	case '-', '+', '/', '*':
		return
	}
	joined := antlr.CommonTokenFactoryDEFAULT.Create(sign.GetSource(), operand.GetTokenType(), sign.GetText()+text,
		sign.GetChannel(), sign.GetStart(), operand.GetStop(), sign.GetLine(), sign.GetColumn())
	joined.SetTokenIndex(si)
	stream.GetAllTokens()[si] = joined
	operand.(*antlr.CommonToken).SetText(" ")
}
