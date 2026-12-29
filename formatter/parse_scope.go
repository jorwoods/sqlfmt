package formatter

import (
	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

// forEachTrustedTree calls visit with each parse tree that can be trusted
// to describe tokens, and a function giving a tree token's index in tokens.
//
// When the whole input parsed cleanly (cleanParse), that's tree itself.
// Otherwise each ';'-separated statement is re-parsed on its own -- from its
// original input text, since earlier rules may have rewritten token text --
// and a statement that doesn't parse cleanly is skipped. An error-recovered
// tree can't be trusted to say what a token is, and re-parsing per
// statement keeps one unparseable statement from disabling a rule for the
// rest of a script, since error recovery can swallow everything after the
// error.
func forEachTrustedTree(tokens antlr.TokenStream, tree antlr.Tree, cleanParse bool, visit func(tree antlr.Tree, index func(antlr.Token) (int, bool))) {
	if cleanParse && tree != nil {
		visit(tree, func(tok antlr.Token) (int, bool) { return tok.GetTokenIndex(), true })
		return
	}
	// Map each token's start offset in the input to its index, so tokens
	// from a statement's own parse can be found in tokens.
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
				visitStatementTree(tokens, byOffset, stmtStart, prevDefaultTokenIndex(tokens, i), visit)
				stmtStart = -1
			}
			continue
		}
		if stmtStart == -1 {
			stmtStart = i
		}
	}
}

// visitStatementTree parses tokens[first..last] from their original input
// text and, if the statement parses cleanly, calls visit with its tree.
func visitStatementTree(tokens antlr.TokenStream, byOffset map[int]int, first, last int, visit func(tree antlr.Tree, index func(antlr.Token) (int, bool))) {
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
	visit(tree, func(tok antlr.Token) (int, bool) {
		idx, ok := byOffset[offset+tok.GetStart()]
		return idx, ok
	})
}

// syntaxErrorCounter counts the syntax errors a lexer or parser reports.
type syntaxErrorCounter struct {
	*antlr.DefaultErrorListener
	count int
}

func (c *syntaxErrorCounter) SyntaxError(antlr.Recognizer, interface{}, int, int, string, antlr.RecognitionException) {
	c.count++
}

// parseQuietly lexes and parses sql without printing syntax errors, returning
// the token stream, the parse tree and how many errors were reported. For
// passes that re-parse rendered output, whose errors lexAndParse has already
// reported on the input.
func parseQuietly(sql string) (antlr.TokenStream, antlr.Tree, int) {
	errs := &syntaxErrorCounter{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := parser.NewSnowflakeLexer(antlr.NewInputStream(sql))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	p := parser.NewSnowflakeParser(stream)
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	tree := p.Snowflake_file()
	stream.Fill()
	return stream, tree, errs.count
}
