package formatter

import (
	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

// stageRefTerminators end a stage reference even when written against it,
// as in `@s/p(FILE_FORMAT => 'csv')` or `@s,` or `@s;`.
var stageRefTerminators = map[int]bool{
	parser.SnowflakeLexerLR_BRACKET: true,
	parser.SnowflakeLexerRR_BRACKET: true,
	parser.SnowflakeLexerCOMMA:      true,
	parser.SnowflakeLexerSEMI:       true,
}

// glueStageReferences keeps each stage reference -- @name, @db.sch.name,
// @~, @%table, with an optional /path/ -- exactly as written. Snowflake
// allows no whitespace inside one, but the lexer splits it into tokens
// (AT, ID, DOT, DIVIDE, ...) that the renderers would space like operators
// (`@ mystage / a.csv`), which isn't valid SQL (#42).
//
// A stage reference is an '@' and the tokens written directly against it,
// up to whitespace, a comment or a terminator. Its original input text --
// case included, since paths are case-sensitive and earlier rules may have
// recased a path part that lexes as a keyword, such as csv -- goes on the
// '@' token, and the tokens it absorbed are blanked (" "), which every
// renderer skips. Re-lexing the output gives the same tokens, so the guard
// needs no allowance. Runs after the other token rules.
func glueStageReferences(stream antlr.TokenStream) {
	for i := 0; i < stream.Size(); i++ {
		at := stream.Get(i)
		if at.GetTokenType() != parser.SnowflakeLexerAT || at.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		stop := at.GetStop()
		j := i + 1
		for ; j < stream.Size(); j++ {
			next := stream.Get(j)
			if next.GetTokenType() == antlr.TokenEOF || next.GetChannel() != antlr.TokenDefaultChannel ||
				next.GetStart() != stop+1 || stageRefTerminators[next.GetTokenType()] {
				break
			}
			stop = next.GetStop()
			next.(*antlr.CommonToken).SetText(" ")
		}
		if j == i+1 {
			continue
		}
		at.(*antlr.CommonToken).SetText(at.GetInputStream().GetTextFromInterval(antlr.NewInterval(at.GetStart(), stop)))
		i = j - 1
	}
}
