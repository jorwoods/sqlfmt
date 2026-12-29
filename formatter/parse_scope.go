package formatter

import (
	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

// parsedSQL is a script's tokens, parsed once, with the parse trees that can
// be trusted to describe them. Tree-driven rules read it rather than
// re-parsing.
type parsedSQL struct {
	stream       antlr.TokenStream
	trees        []trustedTree
	syntaxErrors int
}

// trustedTree is a parse tree and a function giving a tree token's index in
// the script's stream.
type trustedTree struct {
	tree  antlr.Tree
	index func(antlr.Token) (int, bool)
}

// forEachTrustedTree calls visit with each tree that can be trusted to
// describe the script's tokens: the whole script's tree when it parsed
// cleanly, otherwise the tree of each statement that parses cleanly on its
// own. An error-recovered tree can't be trusted to say what a token is, and
// using per-statement trees keeps one unparseable statement from disabling a
// rule for the rest of a script, since error recovery can swallow everything
// after the error.
func (p *parsedSQL) forEachTrustedTree(visit func(tree antlr.Tree, index func(antlr.Token) (int, bool))) {
	for _, t := range p.trees {
		visit(t.tree, t.index)
	}
}

// parseScript lexes and parses sql. With report, syntax errors are printed to
// stderr. Parsing is staged for speed, since full-context (LL) prediction
// can cost hundreds of milliseconds on one statement:
//
//  1. The whole script with SLL prediction; if that's clean, it's the tree.
//  2. Otherwise each ';'-separated statement on its own (SLL, then LL if
//     SLL fails), so only the statements that need LL pay for it.
//  3. If any statement fails on its own (a scripting block with ';' inside
//     it, or a real syntax error), the whole script with LL, which also
//     reports errors at their real positions. If that's clean, it's the tree;
//     otherwise the statements that parsed cleanly in step 2 are used.
func parseScript(sql string, report bool) *parsedSQL {
	stream, lexErrs := lexStream(sql, report)
	if lexErrs == 0 {
		if tree, ok := parseSLL(stream); ok {
			return &parsedSQL{stream: stream, trees: []trustedTree{{tree, streamIndex}}}
		}
	}

	var trees []trustedTree
	failed := lexErrs > 0
	forEachStatement(stream, func(offset int, text string, byOffset map[int]int) {
		_, tree, syntaxErrors := parseSnowflake(text, false)
		if syntaxErrors > 0 {
			failed = true
			return
		}
		trees = append(trees, trustedTree{tree, func(tok antlr.Token) (int, bool) {
			idx, ok := byOffset[offset+tok.GetStart()]
			return idx, ok
		}})
	})
	if !failed {
		return &parsedSQL{stream: stream, trees: trees}
	}

	stream.Seek(0)
	tree, syntaxErrors := parseLL(stream, report)
	if lexErrs == 0 && syntaxErrors == 0 {
		return &parsedSQL{stream: stream, trees: []trustedTree{{tree, streamIndex}}}
	}
	return &parsedSQL{stream: stream, trees: trees, syntaxErrors: lexErrs + syntaxErrors}
}

func streamIndex(tok antlr.Token) (int, bool) { return tok.GetTokenIndex(), true }

// forEachStatement calls f with each ';'-separated statement's start offset
// in the input, its original text (earlier rules may have rewritten token
// text), and a map from each token's start offset to its stream index.
func forEachStatement(stream antlr.TokenStream, f func(offset int, text string, byOffset map[int]int)) {
	byOffset := map[int]int{}
	first := -1
	for i := 0; i < stream.Size(); i++ {
		tok := stream.Get(i)
		if tok.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		ttype := tok.GetTokenType()
		if ttype != antlr.TokenEOF {
			byOffset[tok.GetStart()] = i
		}
		if ttype == parser.SnowflakeLexerSEMI || ttype == antlr.TokenEOF {
			if first != -1 {
				last := prevDefaultTokenIndex(stream, i)
				startTok, stopTok := stream.Get(first), stream.Get(last)
				offset := startTok.GetStart()
				f(offset, startTok.GetInputStream().GetTextFromInterval(antlr.NewInterval(offset, stopTok.GetStop())), byOffset)
				first = -1
			}
			continue
		}
		if first == -1 {
			first = i
		}
	}
}

// lexStream lexes sql into a fully fetched token stream, returning how many
// lexer errors were reported (and printed, with report).
func lexStream(sql string, report bool) (*antlr.CommonTokenStream, int) {
	errs := &syntaxErrorCounter{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := parser.NewSnowflakeLexer(antlr.NewInputStream(sql))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	if report {
		lexer.AddErrorListener(antlr.NewConsoleErrorListener())
	}
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()
	return stream, errs.count
}

// parseSLL parses stream with SLL prediction, silently; ok is false if it
// reported a syntax error.
func parseSLL(stream *antlr.CommonTokenStream) (antlr.Tree, bool) {
	errs := &syntaxErrorCounter{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	p := parser.NewSnowflakeParser(stream)
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	p.GetInterpreter().SetPredictionMode(antlr.PredictionModeSLL)
	tree := p.Snowflake_file()
	return tree, errs.count == 0
}

// parseLL parses stream with full LL prediction, returning how many syntax
// errors were reported (and printed, with report).
func parseLL(stream *antlr.CommonTokenStream, report bool) (antlr.Tree, int) {
	errs := &syntaxErrorCounter{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	p := parser.NewSnowflakeParser(stream)
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	if report {
		p.AddErrorListener(antlr.NewConsoleErrorListener())
	}
	tree := p.Snowflake_file()
	return tree, errs.count
}

// syntaxErrorCounter counts the syntax errors a lexer or parser reports.
type syntaxErrorCounter struct {
	*antlr.DefaultErrorListener
	count int
}

func (c *syntaxErrorCounter) SyntaxError(antlr.Recognizer, interface{}, int, int, string, antlr.RecognitionException) {
	c.count++
}

// parseSnowflake lexes and parses one statement (or any sql) silently, SLL
// first and LL only if SLL reports an error, returning the token stream, the
// tree and how many syntax errors the final parse reported.
// TestTwoStageParse_MatchesFullLL checks the two stages build the same trees
// as a full-LL parse.
func parseSnowflake(sql string, report bool) (antlr.TokenStream, antlr.Tree, int) {
	return parseWithMode(sql, report, true)
}

// parseWithMode is parseSnowflake, with the SLL stage optional so a test can
// compare against a full-LL parse.
func parseWithMode(sql string, report, sllFirst bool) (antlr.TokenStream, antlr.Tree, int) {
	stream, lexErrs := lexStream(sql, report)
	if sllFirst {
		if tree, ok := parseSLL(stream); ok {
			return stream, tree, lexErrs
		}
		stream.Seek(0)
	}
	tree, syntaxErrors := parseLL(stream, report)
	return stream, tree, lexErrs + syntaxErrors
}

// parseRendered returns a parse of output, the rendered form of input, built
// from in (input's parse) rather than by parsing output again: output's
// tokens are paired with input's through the guard's normalized token
// sequences (the same pairing Format checks and passThroughComments uses),
// and each of in's trees is given an index into output's stream through that
// pairing. Tokens the rules added or dropped (an inserted AS, a removed
// redundant paren) have no counterpart, so trees simply don't reach them. If
// the sequences don't pair up, output is parsed instead.
func parseRendered(input string, in *parsedSQL, output string, rules RulesConfig) *parsedSQL {
	outStream, lexErrs := lexStream(output, false)
	inItems, _, inErr := lexForGuard(input, rules)
	outItems, _, outErr := lexForGuard(output, rules)
	if inErr != nil || outErr != nil || lexErrs > 0 {
		return parseScript(output, false)
	}
	inNorm, outNorm := normalizeGuardTokens(inItems, rules), normalizeGuardTokens(outItems, rules)
	if len(inNorm) != len(outNorm) {
		return parseScript(output, false)
	}
	inByOffset, outByOffset := tokenIndexByOffset(in.stream), tokenIndexByOffset(outStream)
	inToOut := make(map[int]int, len(inNorm))
	for k := range inNorm {
		if inNorm[k].key != outNorm[k].key {
			return parseScript(output, false)
		}
		i, inOK := inByOffset[inNorm[k].start]
		o, outOK := outByOffset[outNorm[k].start]
		if inOK && outOK {
			inToOut[i] = o
		}
	}
	trees := make([]trustedTree, len(in.trees))
	for n, t := range in.trees {
		index := t.index
		trees[n] = trustedTree{t.tree, func(tok antlr.Token) (int, bool) {
			i, ok := index(tok)
			if !ok {
				return 0, false
			}
			o, ok := inToOut[i]
			return o, ok
		}}
	}
	return &parsedSQL{stream: outStream, trees: trees, syntaxErrors: in.syntaxErrors}
}

// tokenIndexByOffset maps each default-channel token's start offset to its
// index in stream.
func tokenIndexByOffset(stream antlr.TokenStream) map[int]int {
	m := map[int]int{}
	for i := 0; i < stream.Size(); i++ {
		if tok := stream.Get(i); tok.GetChannel() == antlr.TokenDefaultChannel && tok.GetTokenType() != antlr.TokenEOF {
			m[tok.GetStart()] = i
		}
	}
	return m
}
