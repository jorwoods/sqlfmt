package formatter

import (
	"strings"
	"unicode/utf8"

	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

var operatorSymbols = map[string]bool{
	"=": true, ">": true, ">=": true, "<": true, "<=": true,
	"!=": true, "+": true, "-": true, "/": true,
	// "*" excluded: doubles as SELECT * wildcard
}

var operatorTokenTypes = map[int]bool{
	parser.SnowflakeLexerEQ:     true,
	parser.SnowflakeLexerGT:     true,
	parser.SnowflakeLexerGE:     true,
	parser.SnowflakeLexerLT:     true,
	parser.SnowflakeLexerLE:     true,
	parser.SnowflakeLexerNE:     true,
	parser.SnowflakeLexerPLUS:   true,
	parser.SnowflakeLexerMINUS:  true,
	parser.SnowflakeLexerDIVIDE: true,
}

// unarySignContextTypes are operator token types after which a following
// '+' or '-' is a unary sign rather than binary addition/subtraction, e.g.
// the "-1" in "x * -1" or "x % -1". Kept separate from operatorTokenTypes,
// which omits STAR/MODULE so compact mode never strips the space out of
// "SELECT *" -- those tokens still precede a value position for unary-sign
// purposes.
var unarySignContextTypes = map[int]bool{
	parser.SnowflakeLexerEQ:     true,
	parser.SnowflakeLexerGT:     true,
	parser.SnowflakeLexerGE:     true,
	parser.SnowflakeLexerLT:     true,
	parser.SnowflakeLexerLE:     true,
	parser.SnowflakeLexerNE:     true,
	parser.SnowflakeLexerPLUS:   true,
	parser.SnowflakeLexerMINUS:  true,
	parser.SnowflakeLexerDIVIDE: true,
	parser.SnowflakeLexerSTAR:   true,
	parser.SnowflakeLexerMODULE: true,
	parser.SnowflakeLexerCOLON:  true,
	parser.SnowflakeLexerSELECT: true,
	parser.SnowflakeLexerWHERE:  true,
	parser.SnowflakeLexerAND:    true,
	parser.SnowflakeLexerOR:     true,
	parser.SnowflakeLexerON:     true,
	parser.SnowflakeLexerHAVING: true,
	parser.SnowflakeLexerWHEN:   true,
	parser.SnowflakeLexerTHEN:   true,
	parser.SnowflakeLexerELSE:   true,
	parser.SnowflakeLexerNOT:    true,
	parser.SnowflakeLexerIN:       true,
	parser.SnowflakeLexerLIKE:     true,
	parser.SnowflakeLexerBETWEEN:  true,
	parser.SnowflakeLexerCASE:     true,
	parser.SnowflakeLexerQUALIFY:  true,
	parser.SnowflakeLexerBY:       true,
	parser.SnowflakeLexerDISTINCT: true,
	parser.SnowflakeLexerIS:       true,
}

// isUnarySignPositionType reports whether ttype is a '+' or '-' token
// appearing where a value is expected (start of an item, right after '('
// or ',', right after another operator, or right after a keyword like
// SELECT/WHERE/AND/WHEN/BY) rather than as binary addition/subtraction.
// Mirrors isUnarySignPosition but works off token types, for the
// token-type-based render path (tokensToText).
func isUnarySignPositionType(ttype int, prevText string, prevTtype int) bool {
	if ttype != parser.SnowflakeLexerPLUS && ttype != parser.SnowflakeLexerMINUS {
		return false
	}
	return isValuePositionType(prevText, prevTtype)
}

// isValuePositionType reports whether the token after prev is where a value
// is expected rather than following an operand. Mirrors isValuePosition but
// works off token types, for tokensToText.
func isValuePositionType(prevText string, prevTtype int) bool {
	return prevText == "" || prevText == "(" || prevText == "," || unarySignContextTypes[prevTtype]
}

var joinQualifierTypes = map[int]bool{
	parser.SnowflakeLexerINNER:   true,
	parser.SnowflakeLexerLEFT:    true,
	parser.SnowflakeLexerRIGHT:   true,
	parser.SnowflakeLexerFULL:    true,
	parser.SnowflakeLexerCROSS:   true,
	parser.SnowflakeLexerNATURAL: true,
}

var wherelikeClauseTypes = map[int]bool{
	parser.SnowflakeLexerWHERE:   true,
	parser.SnowflakeLexerHAVING:  true,
	parser.SnowflakeLexerQUALIFY: true,
}

var booleanOpTokens = map[int]bool{
	parser.SnowflakeLexerAND: true,
	parser.SnowflakeLexerOR:  true,
}

// booleanOpIndent right-aligns AND/OR to the same 6-char column as SELECT.
var booleanOpIndent = map[int]string{
	parser.SnowflakeLexerAND: "   ",  // 3 spaces + "AND" = 6 chars
	parser.SnowflakeLexerOR:  "    ", // 4 spaces + "OR"  = 6 chars
}

func operatorSpacingEnabled(cfg *Config) bool {
	if cfg == nil {
		return true
	}
	return cfg.Rules.OperatorSpacing
}

// Clause keyword token types from the generated lexer
var clauseTokenTypes = map[int]bool{
	parser.SnowflakeLexerSELECT:    true,
	parser.SnowflakeLexerFROM:      true,
	parser.SnowflakeLexerWHERE:     true,
	parser.SnowflakeLexerGROUP:     true,
	parser.SnowflakeLexerHAVING:    true,
	parser.SnowflakeLexerORDER:     true,
	parser.SnowflakeLexerQUALIFY:   true,
	parser.SnowflakeLexerUNION:     true,
	parser.SnowflakeLexerINTERSECT: true,
	parser.SnowflakeLexerEXCEPT:    true,
}

// setOperationTypes is the subset of clauseTokenTypes that are set operators.
// Used to force a newline before them in the flat rendering path.
var setOperationTypes = map[int]bool{
	parser.SnowflakeLexerUNION:     true,
	parser.SnowflakeLexerINTERSECT: true,
	parser.SnowflakeLexerEXCEPT:    true,
}

func isKeyword(token antlr.Token) bool {
	if clauseTokenTypes[token.GetTokenType()] {
		return true
	}
	ttype := token.GetTokenType()
	switch ttype {
	case parser.SnowflakeLexerAS,
		parser.SnowflakeLexerAND,
		parser.SnowflakeLexerOR,
		parser.SnowflakeLexerIN,
		parser.SnowflakeLexerCASE,
		parser.SnowflakeLexerWHEN,
		parser.SnowflakeLexerTHEN,
		parser.SnowflakeLexerELSE,
		parser.SnowflakeLexerEND,
		parser.SnowflakeLexerJOIN,
		parser.SnowflakeLexerINNER,
		parser.SnowflakeLexerLEFT,
		parser.SnowflakeLexerRIGHT,
		parser.SnowflakeLexerFULL,
		parser.SnowflakeLexerCROSS,
		parser.SnowflakeLexerOUTER,
		parser.SnowflakeLexerNATURAL,
		parser.SnowflakeLexerON,
		parser.SnowflakeLexerIS,
		parser.SnowflakeLexerNOT,
		parser.SnowflakeLexerBY,
		parser.SnowflakeLexerLIMIT,
		parser.SnowflakeLexerOFFSET,
		parser.SnowflakeLexerASC,
		parser.SnowflakeLexerDESC,
		parser.SnowflakeLexerDISTINCT,
		parser.SnowflakeLexerUNION,
		parser.SnowflakeLexerINTERSECT,
		parser.SnowflakeLexerEXCEPT,
		parser.SnowflakeLexerALL,
		parser.SnowflakeLexerWITH,
		parser.SnowflakeLexerCREATE,
		parser.SnowflakeLexerREPLACE,
		parser.SnowflakeLexerTABLE,
		parser.SnowflakeLexerTEMPORARY,
		parser.SnowflakeLexerTEMP,
		parser.SnowflakeLexerTRANSIENT,
		parser.SnowflakeLexerIF,
		parser.SnowflakeLexerEXISTS,
		parser.SnowflakeLexerOVER:
		return true
	}
	return false
}

func uppercaseKeywords(tokens antlr.TokenStream) {
	       for i := 0; i < tokens.Size(); i++ {
		       tok := tokens.Get(i)
		       if isKeyword(tok) {
			       tok.(*antlr.CommonToken).SetText(strings.ToUpper(tok.GetText()))
		       }
	       }
}

// stripQuotesIfSafe removes the quotes from a quoted identifier only when
// the bare name is the same identifier (see isSafeBareIdentifier).
func stripQuotesIfSafe(tokens antlr.TokenStream) {
	for i := 0; i < tokens.Size(); i++ {
		tok := tokens.Get(i)
		if tok.GetTokenType() != parser.SnowflakeLexerDOUBLE_QUOTE_ID {
			continue
		}
		text := tok.GetText()
		if inner := text[1 : len(text)-1]; isSafeBareIdentifier(inner) {
			tok.(*antlr.CommonToken).SetText(inner)
		}
	}
}

// isSafeBareIdentifier reports whether name, the inside of a quoted
// identifier, means the same thing written without quotes. Snowflake
// resolves an unquoted identifier as uppercase, while a quoted one is
// case-sensitive and may hold characters a bare name can't
// (https://docs.snowflake.com/en/sql-reference/identifiers-syntax). So name
// must already be uppercase and must lex, on its own, as a single plain
// identifier -- which also keeps keywords such as "SELECT" quoted.
func isSafeBareIdentifier(name string) bool {
	if name == "" || name != strings.ToUpper(name) {
		return false
	}
	// The vendored lexer's ID rule also accepts '@', which Snowflake only
	// allows in quoted identifiers (fix proposed in antlr/grammars-v4#5342).
	if strings.ContainsRune(name, '@') {
		return false
	}
	errs := &syntaxErrorCounter{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := parser.NewSnowflakeLexer(antlr.NewInputStream(name))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	tok := lexer.NextToken()
	return errs.count == 0 &&
		tok.GetTokenType() == parser.SnowflakeLexerID &&
		tok.GetText() == name &&
		lexer.NextToken().GetTokenType() == antlr.TokenEOF
}

// rightAlignClausesWithConfig aligns both clauses and SELECT lists (for both rules enabled)
func rightAlignClausesWithConfig(tokens antlr.TokenStream, cfg *Config) string {
	return alignClausesAndSelectList(tokens, cfg)
}

// alignClausesOnly aligns only the clauses, leaves select list formatting flat
func alignClausesOnly(tokens antlr.TokenStream, cfg *Config) string {
	var out []string
	var line []string
	var currentIndent string
	currentClause := 0
	newlineAndOr := cfg != nil && cfg.Rules.NewlineBeforeAndOr
	newlineOn := cfg != nil && cfg.Rules.NewlineBeforeOn
	newlineLimit := cfg != nil && cfg.Rules.NewlineBeforeLimit
	inJoin := false
	inOn := false // inside an ON condition broken onto its own line
	betweenAnds := scanBetweenAnds(tokens)
	joinStarts := map[int]bool{}
	if cfg != nil && cfg.Rules.NewlineBeforeJoin {
		joinStarts = scanJoinStarts(tokens)
	}
	statementParens := scanStatementParens(tokens)
	createTableBreaks := scanCreateTableAsBreaks(tokens)
	var scopeStack []bool
	clauseIndent := map[int]string{
		parser.SnowflakeLexerSELECT:  "",
		parser.SnowflakeLexerFROM:    "  ",
		parser.SnowflakeLexerWHERE:   " ",
		parser.SnowflakeLexerGROUP:   " ",
		parser.SnowflakeLexerHAVING:  " ",
		parser.SnowflakeLexerORDER:   " ",
		parser.SnowflakeLexerQUALIFY: " ",
	}
	flushLine := func() {
		if len(line) > 0 {
			joined := joinTokens(line, operatorSpacingEnabled(cfg))
			if currentIndent != "" {
				joined = currentIndent + joined
			}
			out = append(out, joined)
			line = nil
		}
	}
	for i := 0; i < tokens.Size(); i++ {
		tok := tokens.Get(i)
		if tok.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		text := tok.GetText()
		ttype := tok.GetTokenType()
		if strings.ToUpper(text) == "<EOF>" {
			break
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		if ttype == parser.SnowflakeLexerLR_BRACKET {
			scopeStack = append(scopeStack, statementParens[i])
		} else if ttype == parser.SnowflakeLexerRR_BRACKET {
			if len(scopeStack) > 0 {
				scopeStack = scopeStack[:len(scopeStack)-1]
			}
		}
		atStatementLevel := len(scopeStack) == 0 || scopeStack[len(scopeStack)-1]
		if createTableBreaks[i] {
			// The query body of a CREATE ... TABLE ... AS starts on its own
			// line. Doesn't `continue` -- the token itself (SELECT or WITH)
			// still needs its normal handling below.
			flushLine()
			currentIndent = ""
		}
		if clauseTokenTypes[ttype] && atStatementLevel {
			flushLine()
			currentClause = ttype
			currentIndent = clauseIndent[ttype]
			inJoin, inOn = false, false
			line = []string{text}
			continue
		}
		if ttype == parser.SnowflakeLexerSEMI {
			flushLine()
			out = append(out, ";")
			currentIndent = ""
			currentClause = 0
			inJoin, inOn = false, false
			continue
		}
		if newlineAndOr && booleanOpTokens[ttype] && !betweenAnds[i] && (wherelikeClauseTypes[currentClause] || inOn) && atStatementLevel {
			flushLine()
			currentIndent = booleanOpIndent[ttype]
			line = []string{text}
			continue
		}
		if joinStarts[i] && atStatementLevel {
			flushLine()
			currentIndent = "  "
			inJoin, inOn = true, false
			line = []string{text}
			continue
		}
		if newlineOn && inJoin && ttype == parser.SnowflakeLexerON && atStatementLevel {
			inOn = true
			flushLine()
			currentIndent = "    "
			line = []string{text}
			continue
		}
		if newlineLimit && (ttype == parser.SnowflakeLexerLIMIT || ttype == parser.SnowflakeLexerOFFSET) && atStatementLevel {
			flushLine()
			currentIndent = " "
			line = []string{text}
			continue
		}
		if text == "," && len(line) > 0 {
			line[len(line)-1] += ","
			continue
		}
		line = append(line, text)
	}
	flushLine()
	return strings.Join(out, "\n")
}

// formatSelectListOnly formats only the SELECT list (if >3 items), leaves clauses unaligned
func formatSelectListOnly(tokens antlr.TokenStream, cfg *Config) string {
	// If only select list formatting is enabled, do not align clauses, just format select list if >3 items
	// Always use the mutated token stream for output, so uppercasing and quote stripping are reflected
	var out []string
	var selectIdents []string
	var itemTokens []string
	var itemParenDepth int
	var inSelect bool
	var selectWord string
	var afterSelect []string
	selectIndent := ""
	itemIndent := "       "
	flushItem := func() {
		if len(itemTokens) > 0 {
			selectIdents = append(selectIdents, joinTokens(itemTokens, operatorSpacingEnabled(cfg)))
			itemTokens = nil
		}
	}
	for i := 0; i < tokens.Size(); i++ {
		tok := tokens.Get(i)
		if tok.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		text := tok.GetText()
		ttype := tok.GetTokenType()
		if strings.ToUpper(text) == "<EOF>" {
			break
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		if ttype == parser.SnowflakeLexerSEMI {
			flushItem()
			if inSelect {
				if len(selectIdents) > 3 {
					for j, ident := range selectIdents {
						comma := ","
						if j == len(selectIdents)-1 {
							comma = ""
						}
						if j == 0 {
							out = append(out, selectIndent+joinTokens([]string{selectWord, ident + comma}, operatorSpacingEnabled(cfg)))
						} else {
							out = append(out, itemIndent+ident+comma)
						}
					}
				} else if len(selectIdents) > 0 {
					out = append(out, selectIndent+selectWord+" "+strings.Join(selectIdents, ", "))
				}
				selectIdents = nil
				inSelect = false
			} else if len(afterSelect) > 0 {
				if !(len(afterSelect) == 1 && strings.ToUpper(afterSelect[0]) == "SELECT") {
					out = append(out, joinTokens(afterSelect, operatorSpacingEnabled(cfg)))
				}
				afterSelect = nil
			}
			out = append(out, ";")
			continue
		}
		if ttype == parser.SnowflakeLexerSELECT {
			inSelect = true
			selectWord = text
			continue
		}
		if inSelect {
			if ttype == parser.SnowflakeLexerLR_BRACKET {
				itemParenDepth++
				itemTokens = append(itemTokens, text)
				continue
			}
			if ttype == parser.SnowflakeLexerRR_BRACKET {
				itemParenDepth--
				itemTokens = append(itemTokens, text)
				continue
			}
			if text == "," && itemParenDepth == 0 {
				flushItem()
				continue
			}
			if clauseTokenTypes[ttype] && ttype != parser.SnowflakeLexerSELECT && itemParenDepth == 0 {
				// End of select list
				flushItem()
				if len(selectIdents) > 3 {
					for j, ident := range selectIdents {
						comma := ","
						if j == len(selectIdents)-1 {
							comma = ""
						}
						if j == 0 {
							out = append(out, selectIndent+joinTokens([]string{selectWord, ident + comma}, operatorSpacingEnabled(cfg)))
						} else {
							out = append(out, itemIndent+ident+comma)
						}
					}
				   } else if len(selectIdents) > 0 {
					   // Join identifiers with commas for single-line SELECT
					   out = append(out, selectIndent+selectWord+" "+strings.Join(selectIdents, ", "))
				   }
				selectIdents = nil
				inSelect = false
				afterSelect = append(afterSelect, text)
				continue
			}
			itemTokens = append(itemTokens, text)
			continue
		}
		if !inSelect {
			afterSelect = append(afterSelect, text)
		}
	}
	flushItem()
	if inSelect && len(selectIdents) > 0 {
		if len(selectIdents) > 3 {
			for j, ident := range selectIdents {
				comma := ","
				if j == len(selectIdents)-1 {
					comma = ""
				}
				if j == 0 {
					out = append(out, selectIndent+joinTokens([]string{selectWord, ident + comma}, operatorSpacingEnabled(cfg)))
				} else {
					out = append(out, itemIndent+ident+comma)
				}
			}
		   } else {
			   // Join identifiers with commas for single-line SELECT
			   out = append(out, selectIndent+selectWord+" "+strings.Join(selectIdents, ", "))
		   }
	}
	   if len(afterSelect) > 0 {
		   // Only add the clause line if it is not SELECT (to avoid duplicate SELECT)
		   if !(len(afterSelect) == 1 && strings.ToUpper(afterSelect[0]) == "SELECT") {
			   out = append(out, joinTokens(afterSelect, operatorSpacingEnabled(cfg)))
		   }
	   }
	return strings.Join(out, "\n")
}

// alignClausesAndSelectList applies both clause alignment and select list formatting
func alignClausesAndSelectList(tokens antlr.TokenStream, cfg *Config) string {
	var out []string
	var line []string
	var currentIndent string
	currentClause := 0
	newlineAndOr := cfg != nil && cfg.Rules.NewlineBeforeAndOr
	newlineOn := cfg != nil && cfg.Rules.NewlineBeforeOn
	newlineLimit := cfg != nil && cfg.Rules.NewlineBeforeLimit
	inJoin := false
	inOn := false // inside an ON condition broken onto its own line
	betweenAnds := scanBetweenAnds(tokens)
	joinStarts := map[int]bool{}
	if cfg != nil && cfg.Rules.NewlineBeforeJoin {
		joinStarts = scanJoinStarts(tokens)
	}
	statementParens := scanStatementParens(tokens)
	createTableBreaks := scanCreateTableAsBreaks(tokens)
	var scopeStack []bool
	clauseIndent := map[int]string{
		parser.SnowflakeLexerSELECT:  "",
		parser.SnowflakeLexerFROM:    "  ",
		parser.SnowflakeLexerWHERE:   " ",
		parser.SnowflakeLexerGROUP:   " ",
		parser.SnowflakeLexerHAVING:  " ",
		parser.SnowflakeLexerORDER:   " ",
		parser.SnowflakeLexerQUALIFY: " ",
	}
	var inSelect bool
	var selectIdents []string
	var itemTokens []string
	var itemParenDepth int
	var lastClauseText string
	selectIndent := ""
	itemIndent := "       "
	flushItem := func() {
		if len(itemTokens) > 0 {
			selectIdents = append(selectIdents, joinTokens(itemTokens, operatorSpacingEnabled(cfg)))
			itemTokens = nil
		}
	}
	for i := 0; i < tokens.Size(); i++ {
		tok := tokens.Get(i)
		if tok.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		text := tok.GetText()
		ttype := tok.GetTokenType()
		if strings.ToUpper(text) == "<EOF>" {
			break
		}
		if strings.TrimSpace(text) == "" {
			continue
		}
		if ttype == parser.SnowflakeLexerLR_BRACKET {
			scopeStack = append(scopeStack, statementParens[i])
		} else if ttype == parser.SnowflakeLexerRR_BRACKET {
			if len(scopeStack) > 0 {
				scopeStack = scopeStack[:len(scopeStack)-1]
			}
		}
		atStatementLevel := len(scopeStack) == 0 || scopeStack[len(scopeStack)-1]
		if createTableBreaks[i] {
			// The query body of a CREATE ... TABLE ... AS starts on its own
			// line. Doesn't `continue` -- the token itself (SELECT or WITH)
			// still needs its normal handling below. At this point in the
			// DDL header, selectIdents/inSelect are still at their zero
			// value, so only the accumulated "line" needs flushing.
			if len(line) > 0 {
				joined := joinTokens(line, operatorSpacingEnabled(cfg))
				if currentIndent != "" {
					joined = currentIndent + joined
				}
				out = append(out, joined)
				line = nil
			}
			currentIndent = ""
		}
		if ttype == parser.SnowflakeLexerSEMI {
			flushItem()
			if inSelect && len(selectIdents) > 0 {
				selectWord := lastClauseText
				if selectWord == "" {
					selectWord = "SELECT"
				}
				if len(selectIdents) > 3 {
					for j, ident := range selectIdents {
						comma := ","
						if j == len(selectIdents)-1 {
							comma = ""
						}
						if j == 0 {
							out = append(out, selectIndent+joinTokens([]string{selectWord, ident + comma}, operatorSpacingEnabled(cfg)))
						} else {
							out = append(out, itemIndent+ident+comma)
						}
					}
				} else {
					out = append(out, selectIndent+selectWord+" "+strings.Join(selectIdents, ", "))
				}
				selectIdents = nil
				inSelect = false
			}
			if len(line) > 0 {
				if !(currentIndent == clauseIndent[parser.SnowflakeLexerSELECT] && len(line) == 1 && strings.ToUpper(line[0]) == "SELECT") {
					joined := joinTokens(line, operatorSpacingEnabled(cfg))
					if currentIndent != "" {
						joined = currentIndent + joined
					}
					out = append(out, joined)
				}
				line = nil
			}
			out = append(out, ";")
			currentIndent = ""
			currentClause = 0
			inJoin, inOn = false, false
			continue
		}
		if clauseTokenTypes[ttype] && atStatementLevel {
			flushItem()
			if inSelect && len(selectIdents) > 0 {
				selectWord := lastClauseText
				if selectWord == "" {
					selectWord = "SELECT"
				}
				if len(selectIdents) > 3 {
					for j, ident := range selectIdents {
						comma := ","
						if j == len(selectIdents)-1 {
							comma = ""
						}
						if j == 0 {
							out = append(out, selectIndent+joinTokens([]string{selectWord, ident + comma}, operatorSpacingEnabled(cfg)))
						} else {
							out = append(out, itemIndent+ident+comma)
						}
					}
				   } else if len(selectIdents) > 0 {
					   // Join identifiers with commas for single-line SELECT
					   out = append(out, selectIndent+selectWord+" "+strings.Join(selectIdents, ", "))
				   }
				selectIdents = nil
				inSelect = false
			}
			   if len(line) > 0 {
				   // Only add the clause line if it is not SELECT (to avoid duplicate SELECT)
				   if !(currentIndent == clauseIndent[parser.SnowflakeLexerSELECT] && len(line) == 1 && strings.ToUpper(line[0]) == "SELECT") {
					   joined := joinTokens(line, operatorSpacingEnabled(cfg))
					   if currentIndent != "" {
						   joined = currentIndent + joined
					   }
					   out = append(out, joined)
				   }
				   line = nil
			   }
			   currentClause = ttype
			   currentIndent = clauseIndent[ttype]
			   inJoin, inOn = false, false
			   line = []string{text}
			   if ttype == parser.SnowflakeLexerSELECT {
				   inSelect = true
				   lastClauseText = text
			   }
			   continue
		}
		if newlineAndOr && booleanOpTokens[ttype] && !betweenAnds[i] && (wherelikeClauseTypes[currentClause] || inOn) && atStatementLevel {
			if len(line) > 0 {
				joined := joinTokens(line, operatorSpacingEnabled(cfg))
				if currentIndent != "" {
					joined = currentIndent + joined
				}
				out = append(out, joined)
				line = nil
			}
			currentIndent = booleanOpIndent[ttype]
			line = []string{text}
			continue
		}
		if joinStarts[i] && atStatementLevel {
			if len(line) > 0 {
				joined := joinTokens(line, operatorSpacingEnabled(cfg))
				if currentIndent != "" {
					joined = currentIndent + joined
				}
				out = append(out, joined)
				line = nil
			}
			currentIndent = "  "
			inJoin, inOn = true, false
			line = []string{text}
			continue
		}
		if newlineOn && inJoin && ttype == parser.SnowflakeLexerON && atStatementLevel {
			inOn = true
			if len(line) > 0 {
				joined := joinTokens(line, operatorSpacingEnabled(cfg))
				if currentIndent != "" {
					joined = currentIndent + joined
				}
				out = append(out, joined)
				line = nil
			}
			currentIndent = "    "
			line = []string{text}
			continue
		}
		if newlineLimit && (ttype == parser.SnowflakeLexerLIMIT || ttype == parser.SnowflakeLexerOFFSET) && atStatementLevel {
			if len(line) > 0 {
				joined := joinTokens(line, operatorSpacingEnabled(cfg))
				if currentIndent != "" {
					joined = currentIndent + joined
				}
				out = append(out, joined)
				line = nil
			}
			currentIndent = " "
			inJoin, inOn = false, false
			line = []string{text}
			continue
		}
		if inSelect {
			if ttype == parser.SnowflakeLexerLR_BRACKET {
				itemParenDepth++
				itemTokens = append(itemTokens, text)
				continue
			}
			if ttype == parser.SnowflakeLexerRR_BRACKET {
				itemParenDepth--
				itemTokens = append(itemTokens, text)
				continue
			}
			if text == "," && itemParenDepth == 0 {
				flushItem()
				continue
			}
			itemTokens = append(itemTokens, text)
			continue
		}
		if text == "," && len(line) > 0 {
			line[len(line)-1] += ","
			continue
		}
		line = append(line, text)
	}
	flushItem()
	if inSelect && len(selectIdents) > 0 {
		selectWord := lastClauseText
		if selectWord == "" {
			selectWord = "SELECT"
		}
		if len(selectIdents) > 3 {
			for j, ident := range selectIdents {
				comma := ","
				if j == len(selectIdents)-1 {
					comma = ""
				}
				if j == 0 {
					out = append(out, selectIndent+joinTokens([]string{selectWord, ident + comma}, operatorSpacingEnabled(cfg)))
				} else {
					out = append(out, itemIndent+ident+comma)
				}
			}
		   } else if len(selectIdents) > 0 {
			   // Join identifiers with commas for single-line SELECT
			   out = append(out, selectIndent+selectWord+" "+strings.Join(selectIdents, ", "))
		   }
		selectIdents = nil
		inSelect = false
	}
	if len(line) > 0 {
		joined := joinTokens(line, operatorSpacingEnabled(cfg))
		if currentIndent != "" {
			joined = currentIndent + joined
		}
		out = append(out, joined)
	}
	return strings.Join(out, "\n")
}

// joinTokens joins tokens with a single space, but avoids spaces before commas and after opening parens.
// When operatorSpacing is false, spaces around arithmetic and comparison operators are also suppressed.
func joinTokens(tokens []string, operatorSpacing bool) string {
	var out strings.Builder
	prev := ""
	prevIsUnarySign := false
	for _, text := range tokens {
		if prev != "" {
			if text == "," || text == ";" || strings.HasPrefix(text, ")") {
				// no space before ) or ),  or );
			} else if prev == "(" {
				// no space
			} else if text == "." || prev == "." {
				// no space around qualifier dot, e.g. a.id
			} else if isPathOrCastOperator(text) {
				// tight after an operand (v:foo, x::int); spaced where a
				// value is expected, as a bind-variable prefix (x = :v), so
				// two adjacent ':' tokens never merge into a '::' cast
				if isValuePosition(prev) {
					out.WriteString(" ")
				}
			} else if isPathOrCastOperator(prev) {
				// no space after a path/cast operator or bind-variable prefix
			} else if prev == "[" || strings.HasPrefix(text, "]") {
				// no padding inside brackets, e.g. [1, 2], arr[0] (the prefix
				// check also covers "] AS" and a glued "],")
			} else if text == "[" {
				// a subscript is tight to its operand (arr[0]); an array
				// literal is spaced like any value (select [1, 2])
				if isValuePosition(prev) {
					out.WriteString(" ")
				}
			} else if prevIsUnarySign {
				// no space after a unary sign, e.g. -6
			} else if text == "(" && isFunctionCallParen(prev) {
				// no space before ( after function name
			} else if !operatorSpacing && (operatorSymbols[text] || operatorSymbols[prev]) {
				// compact mode: no space around operators
			} else {
				out.WriteString(" ")
			}
		}
		out.WriteString(text)
		prevIsUnarySign = isUnarySignPosition(text, prev)
		prev = text
	}
	return out.String()
}

// isPathOrCastOperator reports whether text is Snowflake's ':' semi-structured
// path operator or '::' cast operator, both written without surrounding spaces.
func isPathOrCastOperator(text string) bool {
	return text == ":" || text == "::"
}

// isUnarySignPosition reports whether text is a '+' or '-' token appearing
// where a value is expected (start of an item, right after '(' or ',', or
// right after another operator) rather than as binary addition/subtraction.
// unarySignContextSymbols are operator token texts after which a following
// '+' or '-' is a unary sign rather than binary addition/subtraction, e.g.
// the "-1" in "x * -1" or "x % -1". This is deliberately its own set rather
// than reusing operatorSymbols: operatorSymbols excludes "*" so that compact
// mode never strips the space out of "SELECT *", but "*" still precedes a
// value position for unary-sign purposes.
var unarySignContextSymbols = map[string]bool{
	"=": true, ">": true, ">=": true, "<": true, "<=": true,
	"!=": true, "+": true, "-": true, "/": true, "*": true, "%": true,
	":": true,
}

// unarySignContextKeywords are keyword texts after which a following '+' or
// '-' is a unary sign rather than binary addition/subtraction, e.g. the
// "-amount" in "select -amount" or "order by -amount". Token-type
// information isn't available in joinTokens (it works off plain token
// text), so this is matched case-insensitively against the raw text.
var unarySignContextKeywords = map[string]bool{
	"select": true, "where": true, "and": true, "or": true, "on": true,
	"having": true, "when": true, "then": true, "else": true, "not": true,
	"in": true, "like": true, "between": true, "case": true, "qualify": true,
	"by": true, "distinct": true, "is": true,
}

func isUnarySignPosition(text, prev string) bool {
	if text != "+" && text != "-" {
		return false
	}
	return isValuePosition(prev)
}

// isValuePosition reports whether the token after prev is where a value is
// expected (start of an item, after '(' or ',', after an operator or a
// keyword like SELECT/WHERE) rather than following an operand.
func isValuePosition(prev string) bool {
	// A trailing comma may be glued onto the previous token's text (e.g.
	// alignClausesOnly appends "," directly onto the prior line element
	// instead of keeping it as its own array entry).
	if prev == "" || prev == "(" || strings.HasSuffix(prev, ",") || unarySignContextSymbols[prev] {
		return true
	}
	return unarySignContextKeywords[strings.ToLower(prev)]
}
// rightAlignClauses uses all rules enabled (for legacy calls)
func rightAlignClauses(tokens antlr.TokenStream) string {
	return rightAlignClausesWithConfig(tokens, nil)
}

func tokensToText(tokens antlr.TokenStream, cfg *Config) string {
	operatorSpacing := operatorSpacingEnabled(cfg)
	newlineAndOr := cfg != nil && cfg.Rules.NewlineBeforeAndOr
	newlineOn := cfg != nil && cfg.Rules.NewlineBeforeOn
	newlineLimit := cfg != nil && cfg.Rules.NewlineBeforeLimit
	newlineSetOp := cfg != nil && cfg.Rules.NewlineBeforeSetOp
	newlineGroupBy := cfg != nil && cfg.Rules.NewlineBeforeGroupBy
	newlineOrderBy := cfg != nil && cfg.Rules.NewlineBeforeOrderBy
	newlineHaving := cfg != nil && cfg.Rules.NewlineBeforeHaving
	joinStarts := map[int]bool{}
	if cfg != nil && cfg.Rules.NewlineBeforeJoin {
		joinStarts = scanJoinStarts(tokens)
	}
	statementParens := scanStatementParens(tokens)
	createTableBreaks := scanCreateTableAsBreaks(tokens)
	var scopeStack []bool
	currentClause := 0
	inJoin := false
	inOn := false // inside an ON condition broken onto its own line
	betweenAnds := scanBetweenAnds(tokens)
	afterSetOp := false
	var out strings.Builder
	prev := ""
	prevTtype := -1
	prevIsUnarySign := false
	for i := 0; i < tokens.Size(); i++ {
		tok := tokens.Get(i)
		text := strings.TrimSpace(tok.GetText())
		ttype := tok.GetTokenType()
		if strings.ToUpper(text) == "<EOF>" || text == "" {
			continue
		}
		if ttype == parser.SnowflakeLexerLR_BRACKET {
			scopeStack = append(scopeStack, statementParens[i])
		} else if ttype == parser.SnowflakeLexerRR_BRACKET {
			if len(scopeStack) > 0 {
				scopeStack = scopeStack[:len(scopeStack)-1]
			}
		}
		atStatementLevel := len(scopeStack) == 0 || scopeStack[len(scopeStack)-1]
		if clauseTokenTypes[ttype] && atStatementLevel {
			currentClause = ttype
			inJoin, inOn = false, false
		}
		// Semicolons always go on their own line.
		if text == ";" {
			if prev != "" {
				out.WriteString("\n")
			}
			out.WriteString(";")
			if hasMoreNonEOFTokens(tokens, i) {
				out.WriteString("\n")
			}
			prev = "\n"
			prevTtype = ttype
			currentClause = 0
			inJoin, inOn = false, false
			afterSetOp = false
			continue
		}
		// The query body of a CREATE ... TABLE ... AS starts on its own line,
		// separate from the DDL header.
		if createTableBreaks[i] {
			if prev != "" && prev != "\n" {
				out.WriteString("\n")
			}
			prev = "\n"
		}
		// Set operations (UNION / INTERSECT / EXCEPT) on their own line when enabled.
		if newlineSetOp && setOperationTypes[ttype] && atStatementLevel {
			if prev != "" && prev != "\n" {
				out.WriteString("\n")
			}
			prev = "\n"
			afterSetOp = true
		}
		// The SELECT that follows a set-op also starts on its own line.
		if newlineSetOp && afterSetOp && ttype == parser.SnowflakeLexerSELECT && atStatementLevel {
			if prev != "" && prev != "\n" {
				out.WriteString("\n")
			}
			prev = "\n"
			afterSetOp = false
		}
		// JOIN clause on its own line.
		if joinStarts[i] && atStatementLevel {
			if prev != "" && prev != "\n" {
				out.WriteString("\n")
			}
			prev = "\n"
			inJoin, inOn = true, false
		}
		// LIMIT / OFFSET on their own line.
		if newlineLimit && (ttype == parser.SnowflakeLexerLIMIT || ttype == parser.SnowflakeLexerOFFSET) && atStatementLevel {
			if prev != "" && prev != "\n" {
				out.WriteString("\n")
			}
			prev = "\n"
		}
		// GROUP BY, ORDER BY, HAVING on their own lines when respective rules are enabled.
		if newlineGroupBy && ttype == parser.SnowflakeLexerGROUP && atStatementLevel {
			if prev != "" && prev != "\n" {
				out.WriteString("\n")
			}
			prev = "\n"
		}
		if newlineOrderBy && ttype == parser.SnowflakeLexerORDER && atStatementLevel {
			if prev != "" && prev != "\n" {
				out.WriteString("\n")
			}
			prev = "\n"
		}
		if newlineHaving && ttype == parser.SnowflakeLexerHAVING && atStatementLevel {
			if prev != "" && prev != "\n" {
				out.WriteString("\n")
			}
			prev = "\n"
		}
		// ON on its own line inside a JOIN clause.
		if newlineOn && inJoin && ttype == parser.SnowflakeLexerON && atStatementLevel {
			inOn = true
			if prev != "" && prev != "\n" {
				out.WriteString("\n")
			}
			out.WriteString("    " + text) // 4 spaces + "ON" = 6 chars, aligning with AND/OR/WHERE
			prev = text
			prevTtype = ttype
			continue
		}
		// AND/OR on their own line inside WHERE/HAVING/QUALIFY, or an ON on its own line.
		if newlineAndOr && booleanOpTokens[ttype] && !betweenAnds[i] && (wherelikeClauseTypes[currentClause] || inOn) && atStatementLevel {
			if prev != "" {
				out.WriteString("\n")
			}
			out.WriteString(booleanOpIndent[ttype] + text)
			prev = text
			prevTtype = ttype
			continue
		}
		if prev != "" {
			if text == "," || strings.HasPrefix(text, ")") {
				// no space (the ')' prefix check also covers a ')' token
				// whose text got " AS" suffixed onto it by require_explicit_as)
			} else if prev == "(" || prev == "\n" {
				// no space
			} else if text == "." || prev == "." {
				// no space around qualifier dot, e.g. a.id
			} else if isPathOrCastOperator(text) {
				// see joinTokens: tight after an operand, spaced as a
				// bind-variable prefix
				if isValuePositionType(prev, prevTtype) {
					out.WriteString(" ")
				}
			} else if isPathOrCastOperator(prev) {
				// no space after a path/cast operator or bind-variable prefix
			} else if prev == "[" || strings.HasPrefix(text, "]") {
				// no padding inside brackets, e.g. [1, 2], arr[0] (the prefix
				// check also covers "] AS" and a glued "],")
			} else if text == "[" {
				// see joinTokens: tight as a subscript, spaced as a literal
				if isValuePositionType(prev, prevTtype) {
					out.WriteString(" ")
				}
			} else if prevIsUnarySign {
				// no space after a unary sign, e.g. -6
			} else if text == "(" && isFunctionCallParen(prev) {
				// no space before ( after function name
			} else if !operatorSpacing && (operatorTokenTypes[ttype] || operatorTokenTypes[prevTtype]) {
				// compact mode
			} else {
				out.WriteString(" ")
			}
		}
		out.WriteString(text)
		prevIsUnarySign = isUnarySignPositionType(ttype, prev, prevTtype)
		prev = text
		prevTtype = ttype
	}
	return out.String()
}

func isPunctuation(s string) bool {
       return s == "," || s == "." || s == "(" || s == ")" || s == ";"
}

func isWordChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

// spaceBeforeParenKeywords lists SQL keywords that precede ( but are not function calls.
var spaceBeforeParenKeywords = func() map[string]bool {
	words := []string{
		"over", "in", "from", "select", "not", "on", "join", "as",
		"where", "and", "or", "having",
	}
	m := make(map[string]bool, len(words)*2)
	for _, w := range words {
		m[w] = true
		m[strings.ToUpper(w)] = true
	}
	return m
}()

func isFunctionCallParen(prev string) bool {
	return len(prev) > 0 && isWordChar(prev[len(prev)-1]) && !spaceBeforeParenKeywords[prev]
}

// normalizeNullComparisons rewrites = NULL to IS NULL and != / <> NULL to IS NOT NULL.
// Comparing with = or != against NULL is always incorrect SQL (always returns UNKNOWN),
// so this rewrite produces the semantically intended form.
func normalizeNullComparisons(tokens antlr.TokenStream) {
	eqOrNeq := map[int]bool{
		parser.SnowflakeLexerEQ:   true,
		parser.SnowflakeLexerNE:   true,
		parser.SnowflakeLexerLTGT: true,
	}
	size := tokens.Size()
	for i := 0; i < size; i++ {
		tok := tokens.Get(i)
		if tok.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		if !eqOrNeq[tok.GetTokenType()] {
			continue
		}
		for j := i + 1; j < size; j++ {
			next := tokens.Get(j)
			if next.GetChannel() != antlr.TokenDefaultChannel {
				continue
			}
			if next.GetTokenType() == parser.SnowflakeLexerNULL_ {
				if tok.GetTokenType() == parser.SnowflakeLexerEQ {
					tok.(*antlr.CommonToken).SetText("IS")
				} else {
					tok.(*antlr.CommonToken).SetText("IS NOT")
				}
				next.(*antlr.CommonToken).SetText("NULL")
			}
			break
		}
	}
}

// removeRedundantParens blanks out parentheses that wrap a simple expression
// (no subquery, no top-level AND/OR/NOT) in a boolean context (after WHERE,
// AND, OR, ON, HAVING, SELECT, or COMMA).  Parens whose matching ) is
// immediately followed by an arithmetic operator are preserved to avoid
// changing precedence.
func removeRedundantParens(tokens antlr.TokenStream) {
	arithmeticOps := map[int]bool{
		parser.SnowflakeLexerSTAR:   true,
		parser.SnowflakeLexerDIVIDE: true,
		parser.SnowflakeLexerMODULE: true,
		parser.SnowflakeLexerPLUS:   true,
		parser.SnowflakeLexerMINUS:  true,
	}
	booleanContext := map[int]bool{
		parser.SnowflakeLexerWHERE:  true,
		parser.SnowflakeLexerAND:    true,
		parser.SnowflakeLexerOR:     true,
		parser.SnowflakeLexerON:     true,
		parser.SnowflakeLexerHAVING: true,
		parser.SnowflakeLexerCOMMA:  true,
		parser.SnowflakeLexerSELECT: true,
	}
	topLevelBoolOps := map[int]bool{
		parser.SnowflakeLexerAND: true,
		parser.SnowflakeLexerOR:  true,
		parser.SnowflakeLexerNOT: true,
	}

	size := tokens.Size()
	for i := 0; i < size; i++ {
		tok := tokens.Get(i)
		if tok.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		if tok.GetTokenType() != parser.SnowflakeLexerLR_BRACKET {
			continue
		}

		// Find the matching closing paren.
		depth := 1
		j := i + 1
		for j < size && depth > 0 {
			t := tokens.Get(j)
			if t.GetChannel() == antlr.TokenDefaultChannel {
				tt := t.GetTokenType()
				if tt == parser.SnowflakeLexerLR_BRACKET {
					depth++
				} else if tt == parser.SnowflakeLexerRR_BRACKET {
					depth--
				}
			}
			if depth > 0 {
				j++
			}
		}
		if depth != 0 {
			continue
		}
		rparenIdx := j

		// Only remove in boolean/list contexts; this also filters out function calls.
		prevIdx := prevDefaultTokenIndex(tokens, i)
		if prevIdx < 0 || !booleanContext[tokens.Get(prevIdx).GetTokenType()] {
			continue
		}

		// Scan interior for a subquery or top-level boolean operator.
		unsafe := false
		innerDepth := 0
		for k := i + 1; k < rparenIdx; k++ {
			t := tokens.Get(k)
			if t.GetChannel() != antlr.TokenDefaultChannel {
				continue
			}
			tt := t.GetTokenType()
			if tt == parser.SnowflakeLexerLR_BRACKET {
				innerDepth++
				continue
			}
			if tt == parser.SnowflakeLexerRR_BRACKET {
				innerDepth--
				continue
			}
			if innerDepth > 0 {
				continue
			}
			if tt == parser.SnowflakeLexerSELECT || topLevelBoolOps[tt] {
				unsafe = true
				break
			}
		}
		if unsafe {
			continue
		}

		// Preserve parens needed for arithmetic precedence: (a+b)*c.
		nextIdx := nextDefaultTokenIndex(tokens, rparenIdx)
		if nextIdx >= 0 && arithmeticOps[tokens.Get(nextIdx).GetTokenType()] {
			continue
		}

		tokens.Get(i).(*antlr.CommonToken).SetText(" ")
		tokens.Get(rparenIdx).(*antlr.CommonToken).SetText(" ")
	}
}

func normalizeNotEqual(tokens antlr.TokenStream) {
	for i := 0; i < tokens.Size(); i++ {
		tok := tokens.Get(i)
		if tok.GetTokenType() == parser.SnowflakeLexerLTGT {
			tok.(*antlr.CommonToken).SetText("!=")
		}
	}
}

var booleanLiteralTypes = map[int]bool{
	parser.SnowflakeLexerTRUE:  true,
	parser.SnowflakeLexerFALSE: true,
	parser.SnowflakeLexerNULL_: true,
}

func normalizeBooleans(tokens antlr.TokenStream) {
	for i := 0; i < tokens.Size(); i++ {
		tok := tokens.Get(i)
		if booleanLiteralTypes[tok.GetTokenType()] {
			tok.(*antlr.CommonToken).SetText(strings.ToUpper(tok.GetText()))
		}
	}
}

// scanJoinStarts returns a set of stream indices where a JOIN clause begins.
// For qualified joins (LEFT JOIN, INNER JOIN, etc.) the index points to the
// qualifier; for bare JOIN it points to the JOIN token itself.
// scanBetweenAnds returns the stream indices of AND tokens that belong to a
// BETWEEN (`x BETWEEN 1 AND 2`), which must not be broken onto a new line
// like an AND joining two conditions: the first AND after each BETWEEN at
// the same parenthesis depth.
func scanBetweenAnds(tokens antlr.TokenStream) map[int]bool {
	ands := map[int]bool{}
	depth := 0
	var pending []int // paren depths of BETWEENs still waiting for their AND
	for i := 0; i < tokens.Size(); i++ {
		tok := tokens.Get(i)
		if tok.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		switch tok.GetTokenType() {
		case parser.SnowflakeLexerLR_BRACKET:
			depth++
		case parser.SnowflakeLexerRR_BRACKET:
			depth--
		case parser.SnowflakeLexerBETWEEN:
			pending = append(pending, depth)
		case parser.SnowflakeLexerAND:
			if n := len(pending); n > 0 && pending[n-1] == depth {
				ands[i] = true
				pending = pending[:n-1]
			}
		}
	}
	return ands
}

func scanJoinStarts(tokens antlr.TokenStream) map[int]bool {
	starts := map[int]bool{}
	for i := 0; i < tokens.Size(); i++ {
		tok := tokens.Get(i)
		if tok.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		if tok.GetTokenType() != parser.SnowflakeLexerJOIN {
			continue
		}
		startIdx := i
		for j := i - 1; j >= 0; j-- {
			prev := tokens.Get(j)
			if prev.GetChannel() != antlr.TokenDefaultChannel {
				continue
			}
			pt := prev.GetTokenType()
			if pt == parser.SnowflakeLexerOUTER || joinQualifierTypes[pt] {
				startIdx = j
			} else {
				break
			}
		}
		starts[startIdx] = true
	}
	return starts
}

// scanStatementParens identifies, by token index, which '(' tokens open a
// nested SELECT statement (a subquery or CTE body) as opposed to a plain
// expression grouping (function call args, window OVER(...), IN (...) value
// lists, arithmetic grouping). A '(' opens a statement scope iff the next
// default-channel token is SELECT. Clause keywords encountered inside a
// non-statement paren (e.g. ORDER BY inside OVER(...)) are not real clause
// boundaries and must not trigger clause formatting.
func scanStatementParens(tokens antlr.TokenStream) map[int]bool {
	isStatement := map[int]bool{}
	for i := 0; i < tokens.Size(); i++ {
		tok := tokens.Get(i)
		if tok.GetChannel() != antlr.TokenDefaultChannel || tok.GetTokenType() != parser.SnowflakeLexerLR_BRACKET {
			continue
		}
		for j := i + 1; j < tokens.Size(); j++ {
			next := tokens.Get(j)
			if next.GetChannel() != antlr.TokenDefaultChannel {
				continue
			}
			isStatement[i] = next.GetTokenType() == parser.SnowflakeLexerSELECT
			break
		}
	}
	return isStatement
}

// scanCreateTableAsBreaks identifies, by token index, where a newline must
// be forced to separate a CREATE [OR REPLACE] [TEMPORARY|TRANSIENT] TABLE
// ... AS header from the SELECT/WITH query body that follows it. CREATE and
// TABLE aren't clauseTokenTypes, so without this the DDL prefix and the
// query merge onto one line -- and even where SELECT already gets its own
// line via the normal clause machinery, a WITH-led CTE body doesn't (WITH
// isn't a clauseTokenType either). Returns the index of the token
// immediately after the DDL "AS", which is where the query body starts.
func scanCreateTableAsBreaks(tokens antlr.TokenStream) map[int]bool {
	breaks := map[int]bool{}
	atStatementStart := true
	inCreateTable := false
	sawTable := false
	for i := 0; i < tokens.Size(); i++ {
		tok := tokens.Get(i)
		if tok.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		text := tok.GetText()
		ttype := tok.GetTokenType()
		if strings.EqualFold(text, "<EOF>") {
			break
		}
		if ttype == parser.SnowflakeLexerSEMI {
			atStatementStart = true
			inCreateTable = false
			sawTable = false
			continue
		}
		if atStatementStart {
			inCreateTable = ttype == parser.SnowflakeLexerCREATE
			atStatementStart = false
		}
		if !inCreateTable {
			continue
		}
		if ttype == parser.SnowflakeLexerTABLE {
			sawTable = true
			continue
		}
		if sawTable && ttype == parser.SnowflakeLexerAS {
			if nextIdx := nextDefaultTokenIndex(tokens, i); nextIdx != -1 {
				breaks[nextIdx] = true
			}
			inCreateTable = false
			sawTable = false
		}
	}
	return breaks
}

func uppercaseFunctions(tokens antlr.TokenStream) {
	for i := 0; i < tokens.Size()-1; i++ {
		tok := tokens.Get(i)
		if tok.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		for j := i + 1; j < tokens.Size(); j++ {
			next := tokens.Get(j)
			if next.GetChannel() != antlr.TokenDefaultChannel {
				continue
			}
			if next.GetTokenType() == parser.SnowflakeLexerLR_BRACKET {
				tok.(*antlr.CommonToken).SetText(strings.ToUpper(tok.GetText()))
			}
			break
		}
	}
}

// blankLinesBetweenStatements inserts a blank line after lines that are exactly ";".
// All renderers guarantee semicolons appear on their own line, so an exact match is safe
// and avoids false positives from semicolons inside string literals.
func blankLinesBetweenStatements(sql string) string {
	lines := strings.Split(sql, "\n")
	var out []string
	for i, line := range lines {
		out = append(out, line)
		if strings.TrimSpace(line) == ";" && i < len(lines)-1 && strings.TrimSpace(lines[i+1]) != "" {
			out = append(out, "")
		}
	}
	return strings.Join(out, "\n")
}

// formatCaseExpressions reformats CASE expressions so that WHEN, ELSE, and END
// each start on their own line, indented 4 spaces past the column of the CASE keyword.
// END aligns with CASE. Nested CASEs are handled via a stack.
// The function operates on an already-rendered SQL string and respects string literals
// and quoted identifiers to avoid misidentifying keywords inside them.
func formatCaseExpressions(sql string) string {
	type frame struct{ caseCol int }
	var stack []frame

	var out strings.Builder
	col := 0      // columns written since last newline
	pending := "" // whitespace buffered between words

	flushPending := func() {
		if pending == "" {
			return
		}
		out.WriteString(pending)
		if idx := strings.LastIndex(pending, "\n"); idx >= 0 {
			col = len(pending) - idx - 1
		} else {
			col += len(pending)
		}
		pending = ""
	}

	writeDirect := func(s string) {
		out.WriteString(s)
		if idx := strings.LastIndex(s, "\n"); idx >= 0 {
			col = len(s) - idx - 1
		} else {
			col += len(s)
		}
	}

	i := 0
	for i < len(sql) {
		ch := sql[i]

		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			j := i
			for j < len(sql) && (sql[j] == ' ' || sql[j] == '\t' || sql[j] == '\n' || sql[j] == '\r') {
				j++
			}
			pending += sql[i:j]
			i = j
			continue
		}

		// Single-quoted string literal: copy verbatim, handle '' escapes.
		if ch == '\'' {
			flushPending()
			j := i + 1
			for j < len(sql) {
				if sql[j] == '\'' {
					j++
					if j < len(sql) && sql[j] == '\'' {
						j++ // escaped ''
						continue
					}
					break
				}
				j++
			}
			writeDirect(sql[i:j])
			i = j
			continue
		}

		// Double-quoted identifier: copy verbatim.
		if ch == '"' {
			flushPending()
			j := i + 1
			for j < len(sql) && sql[j] != '"' {
				j++
			}
			if j < len(sql) {
				j++
			}
			writeDirect(sql[i:j])
			i = j
			continue
		}

		// Word token (keyword or identifier).
		if isWordChar(ch) {
			j := i
			for j < len(sql) && isWordChar(sql[j]) {
				j++
			}
			word := sql[i:j]
			upper := strings.ToUpper(word)

			switch upper {
			case "CASE":
				flushPending()
				caseStartCol := col
				writeDirect(word)
				stack = append(stack, frame{caseCol: caseStartCol})
			case "WHEN":
				if len(stack) > 0 {
					f := stack[len(stack)-1]
					pending = ""
					writeDirect("\n" + strings.Repeat(" ", f.caseCol+4))
				} else {
					flushPending()
				}
				writeDirect(word)
			case "ELSE":
				if len(stack) > 0 {
					f := stack[len(stack)-1]
					pending = ""
					writeDirect("\n" + strings.Repeat(" ", f.caseCol+4))
				} else {
					flushPending()
				}
				writeDirect(word)
			case "END":
				if len(stack) > 0 {
					f := stack[len(stack)-1]
					pending = ""
					writeDirect("\n" + strings.Repeat(" ", f.caseCol))
					stack = stack[:len(stack)-1]
				} else {
					flushPending()
				}
				writeDirect(word)
			default:
				flushPending()
				writeDirect(word)
			}
			i = j
			continue
		}

		// Operators, punctuation, numbers.
		flushPending()
		writeDirect(string(ch))
		i++
	}
	flushPending()
	return out.String()
}

func hasMoreNonEOFTokens(tokens antlr.TokenStream, from int) bool {
	for j := from + 1; j < tokens.Size(); j++ {
		text := strings.TrimSpace(tokens.Get(j).GetText())
		if text != "" && !strings.EqualFold(text, "<EOF>") {
			return true
		}
	}
	return false
}

// normalizeOrderDirectionExplicit adds explicit ASC to every ORDER BY item that has
// no direction keyword. Works on both aligned (ORDER BY on its own line) and flat
// (inline) output. Must run before formatCaseExpressions.
// normalizeOrderDirectionExplicit finds real, top-level ORDER BY clauses and
// appends explicit ASC to any item missing a direction. It must not touch an
// "ORDER BY" that appears inside a window function's OVER(...) or any other
// plain expression grouping -- only a nested SELECT statement (subquery or
// CTE body) reopens a fresh scope in which a nested ORDER BY is itself real.
// A '(' is classified as opening a statement scope using the same heuristic
// as scanStatementParens/indentSubqueries: immediately followed by SELECT.
func normalizeOrderDirectionExplicit(sql string) string {
	var out strings.Builder
	var scopeStack []bool // true = statement-opening paren, false = expression grouping
	i := 0
	for i < len(sql) {
		ch := sql[i]

		if ch == '\'' {
			j := skipStringLiteral(sql, i)
			out.WriteString(sql[i:j])
			i = j
			continue
		}

		if ch == '(' {
			scopeStack = append(scopeStack, isStatementOpenParen(sql, i))
			out.WriteByte(ch)
			i++
			continue
		}
		if ch == ')' {
			if len(scopeStack) > 0 {
				scopeStack = scopeStack[:len(scopeStack)-1]
			}
			out.WriteByte(ch)
			i++
			continue
		}

		atStatementLevel := len(scopeStack) == 0 || scopeStack[len(scopeStack)-1]
		if atStatementLevel && matchesKeywordCI(sql, i, "ORDER BY ") {
			out.WriteString(sql[i : i+len("ORDER BY ")])
			i += len("ORDER BY ")

			// Scan forward for the end of this ORDER BY's item list: end of
			// line, or a ')' that isn't matched by a '(' opened within the
			// item list itself (i.e. it closes the scope ORDER BY lives in).
			localDepth := 0
			end := i
			for end < len(sql) {
				c := sql[end]
				if c == '\n' {
					break
				}
				if c == '\'' {
					end = skipStringLiteral(sql, end)
					continue
				}
				if c == '(' {
					localDepth++
					end++
					continue
				}
				if c == ')' {
					if localDepth == 0 {
						break
					}
					localDepth--
					end++
					continue
				}
				end++
			}

			// Locate any inline terminator (LIMIT/OFFSET) so we don't consume it.
			itemStr, suffix := splitOrderBySuffix(sql[i:end])
			items := splitAtTopLevelCommas(itemStr)
			for j, item := range items {
				items[j] = ensureExplicitOrderDirection(item)
			}
			out.WriteString(strings.Join(items, ", "))
			out.WriteString(suffix)
			i = end
			continue
		}

		out.WriteByte(ch)
		i++
	}
	return out.String()
}

// skipStringLiteral returns the index just past the single-quoted string
// literal starting at sql[i] (i must point at the opening quote), handling
// '' as an escaped quote within the literal.
func skipStringLiteral(sql string, i int) int {
	j := i + 1
	for j < len(sql) {
		if sql[j] == '\'' {
			j++
			if j < len(sql) && sql[j] == '\'' {
				j++
				continue
			}
			break
		}
		j++
	}
	return j
}

// matchesKeywordCI reports whether sql[i:] starts with kw (case-insensitive)
// at a word boundary, i.e. not preceded by an identifier character.
func matchesKeywordCI(sql string, i int, kw string) bool {
	if i+len(kw) > len(sql) {
		return false
	}
	if !strings.EqualFold(sql[i:i+len(kw)], kw) {
		return false
	}
	return i == 0 || !isWordChar(sql[i-1])
}

// isStatementOpenParen reports whether the '(' at index openIdx in sql opens
// a nested SELECT statement (subquery or CTE body) as opposed to a plain
// expression grouping (function call args, OVER(...), IN (...) value lists).
// Mirrors scanStatementParens's token-based classification for use on
// already-rendered text.
func isStatementOpenParen(sql string, openIdx int) bool {
	j := openIdx + 1
	for j < len(sql) && (sql[j] == ' ' || sql[j] == '\t' || sql[j] == '\n' || sql[j] == '\r') {
		j++
	}
	return j+6 <= len(sql) &&
		strings.EqualFold(sql[j:j+6], "SELECT") &&
		(j+6 >= len(sql) || !isWordChar(sql[j+6]))
}

// splitOrderBySuffix splits an ORDER BY remainder into the item list and any
// trailing clause/LIMIT/OFFSET that follows (e.g. " LIMIT 10").
func splitOrderBySuffix(s string) (items, suffix string) {
	upper := strings.ToUpper(s)
	for _, kw := range []string{" LIMIT ", " LIMIT\t", " OFFSET ", " OFFSET\t"} {
		if idx := strings.Index(upper, kw); idx >= 0 {
			return strings.TrimRight(s[:idx], " \t"), s[idx:]
		}
	}
	for _, kw := range []string{" LIMIT", " OFFSET"} {
		if strings.HasSuffix(upper, kw) {
			idx := len(s) - len(kw)
			return strings.TrimRight(s[:idx], " \t"), s[idx:]
		}
	}
	return s, ""
}

// splitAtTopLevelCommas splits s by commas that are not inside parentheses or
// string literals.
func splitAtTopLevelCommas(s string) []string {
	var items []string
	depth := 0
	inStr := false
	start := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inStr {
			if ch == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					i++ // escaped ''
				} else {
					inStr = false
				}
			}
			continue
		}
		switch ch {
		case '\'':
			inStr = true
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				items = append(items, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	items = append(items, strings.TrimSpace(s[start:]))
	return items
}

// ensureExplicitOrderDirection appends ASC to an ORDER BY item if it has no
// explicit direction. Items already ending in ASC, DESC, FIRST, or LAST are
// returned unchanged (FIRST/LAST covers NULLS FIRST / NULLS LAST).
func ensureExplicitOrderDirection(item string) string {
	trimmed := strings.TrimSpace(item)
	lastSpace := strings.LastIndex(trimmed, " ")
	var lastWord string
	if lastSpace >= 0 {
		lastWord = trimmed[lastSpace+1:]
	} else {
		lastWord = trimmed
	}
	switch strings.ToUpper(lastWord) {
	case "ASC", "DESC", "FIRST", "LAST":
		return item
	}
	return item + " ASC"
}

// formatCTEClosingParens ensures each CTE subquery's closing ) sits on its own
// line, indents the body 4 spaces, and adds a blank line after each CTE closer.
// It detects CTE subqueries by the pattern <word> AS (, tracks paren depth, and
// emits a newline+indent before the ) that brings depth back to zero.
func formatCTEClosingParens(sql string) string {
	const cteIndent = "  "
	var out strings.Builder
	pending := ""
	seenAS := false
	inCTE := false
	cteDepth := 0

	flushPending := func() {
		if pending != "" {
			out.WriteString(pending)
			pending = ""
		}
	}

	i := 0
	for i < len(sql) {
		ch := sql[i]

		// Whitespace — buffer it so we can discard before a `)` closer.
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			j := i
			for j < len(sql) && (sql[j] == ' ' || sql[j] == '\t' || sql[j] == '\n' || sql[j] == '\r') {
				j++
			}
			ws := sql[i:j]
			if inCTE && strings.Contains(ws, "\n") {
				// Inject cteIndent after each newline so CTE body lines are indented.
				var sb strings.Builder
				parts := strings.Split(ws, "\n")
				for k, part := range parts {
					if k > 0 {
						sb.WriteByte('\n')
						sb.WriteString(cteIndent)
					}
					sb.WriteString(part)
				}
				pending += sb.String()
			} else {
				pending += ws
			}
			i = j
			continue
		}

		// Single-quoted string literal — copy verbatim.
		if ch == '\'' {
			flushPending()
			seenAS = false
			j := i + 1
			for j < len(sql) {
				if sql[j] == '\'' {
					j++
					if j < len(sql) && sql[j] == '\'' {
						j++
						continue
					}
					break
				}
				j++
			}
			out.WriteString(sql[i:j])
			i = j
			continue
		}

		// Double-quoted identifier — copy verbatim.
		if ch == '"' {
			flushPending()
			seenAS = false
			j := i + 1
			for j < len(sql) && sql[j] != '"' {
				j++
			}
			if j < len(sql) {
				j++
			}
			out.WriteString(sql[i:j])
			i = j
			continue
		}

		// Opening paren.
		if ch == '(' {
			if seenAS && !inCTE {
				inCTE = true
				cteDepth = 1
			} else if inCTE {
				cteDepth++
			}
			seenAS = false
			flushPending()
			out.WriteByte('(')
			i++
			continue
		}

		// Closing paren.
		if ch == ')' {
			if inCTE {
				cteDepth--
				if cteDepth == 0 {
					pending = "" // discard trailing whitespace before closer
					out.WriteString("\n)\n\n")
					inCTE = false
					seenAS = false
					i++
					// Skip any whitespace immediately following the CTE closer so
					// we don't double-emit the newline that was already there.
					for i < len(sql) && (sql[i] == ' ' || sql[i] == '\t' || sql[i] == '\n' || sql[i] == '\r') {
						i++
					}
					// If a CTE separator comma follows, emit it directly and skip
					// the whitespace after it too, so the next CTE name hugs the
					// comma (e.g. ",b AS (" rather than ", b AS (").
					if i < len(sql) && sql[i] == ',' {
						out.WriteByte(',')
						i++
						for i < len(sql) && (sql[i] == ' ' || sql[i] == '\t' || sql[i] == '\n' || sql[i] == '\r') {
							i++
						}
					}
					continue
				}
			}
			seenAS = false
			flushPending()
			out.WriteByte(')')
			i++
			continue
		}

		// Word token.
		if isWordChar(ch) {
			j := i
			for j < len(sql) && isWordChar(sql[j]) {
				j++
			}
			word := sql[i:j]
			seenAS = strings.ToUpper(word) == "AS"
			flushPending()
			out.WriteString(word)
			i = j
			continue
		}

		// Everything else.
		seenAS = false
		flushPending()
		out.WriteByte(ch)
		i++
	}
	flushPending()
	return out.String()
}

// applyLeadingCommasCTE moves the comma that separates CTE definitions to the
// start of the next line. It only fires on lines produced by formatCTEClosingParens
// that begin with ")," — the CTE closing paren immediately followed by the separator.
func applyLeadingCommasCTE(sql string) string {
	lines := strings.Split(sql, "\n")
	var out []string
	for _, line := range lines {
		if strings.HasPrefix(line, "),") {
			out = append(out, ")")
			out = append(out, ","+line[2:])
		} else {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// applyLeadingCommas moves trailing commas to the start of the following line.
// It only fires when a comma ends a line and the next line is indented by at least 2
// spaces (i.e. it is a continuation item, not a new clause). The comma is placed 2
// columns before the item so that column names stay aligned with the first item.
func applyLeadingCommas(sql string) string {
	lines := strings.Split(sql, "\n")
	for i := 0; i < len(lines)-1; i++ {
		trimmed := strings.TrimRight(lines[i], " \t")
		if !strings.HasSuffix(trimmed, ",") {
			continue
		}
		nextLine := lines[i+1]
		nextIndent := 0
		for nextIndent < len(nextLine) && nextLine[nextIndent] == ' ' {
			nextIndent++
		}
		if nextIndent < 2 {
			continue
		}
		lines[i] = trimmed[:len(trimmed)-1]
		lines[i+1] = strings.Repeat(" ", nextIndent-2) + ", " + nextLine[nextIndent:]
	}
	return strings.Join(lines, "\n")
}

func stripTrailingWhitespace(sql string) string {
	lines := strings.Split(sql, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	return strings.Join(lines, "\n")
}

func ensureTrailingNewline(sql string) string {
	if strings.HasSuffix(sql, "\n") {
		return sql
	}
	return sql + "\n"
}

const inlineMaxLength = 120

// inlineSimpleStatements puts each simple statement in sql back on one line:
// one with no JOIN, not a CTE, and no line comment (which would swallow the
// code after it), whose single-line form is at most inlineMaxLength
// characters. Statements are found by their ';' tokens, so each is judged on
// its own. Only the whitespace between tokens changes -- a line break becomes
// a space or nothing, by joinTokens' spacing rules -- so string literals and
// the ';' line are untouched. Running before indentSubqueries ensures simple
// subquery content is already on one line when the subquery formatter
// picks it up.
func inlineSimpleStatements(sql string, operatorSpacing bool) string {
	errs := &syntaxErrorCounter{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := parser.NewSnowflakeLexer(antlr.NewInputStream(sql))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	var statements [][]antlr.Token
	var current []antlr.Token
	for tok := lexer.NextToken(); tok.GetTokenType() != antlr.TokenEOF; tok = lexer.NextToken() {
		if tok.GetTokenType() == parser.SnowflakeLexerSEMI {
			statements = append(statements, current)
			current = nil
			continue
		}
		current = append(current, tok)
	}
	statements = append(statements, current)
	if errs.count > 0 {
		return sql
	}

	type replacement struct {
		start, stop int // rune offsets, stop inclusive
		text        string
	}
	var replacements []replacement
	for _, stmt := range statements {
		stmt = trimWhitespaceTokens(stmt)
		if len(stmt) == 0 {
			continue
		}
		if text, ok := inlineStatement(stmt, operatorSpacing); ok {
			replacements = append(replacements, replacement{stmt[0].GetStart(), stmt[len(stmt)-1].GetStop(), text})
		}
	}
	runes := []rune(sql)
	for i := len(replacements) - 1; i >= 0; i-- {
		r := replacements[i]
		runes = append(runes[:r.start], append([]rune(r.text), runes[r.stop+1:]...)...)
	}
	return string(runes)
}

// inlineStatement returns stmt (its tokens, with no leading or trailing
// whitespace) on one line, if it's simple enough and spans several lines.
func inlineStatement(stmt []antlr.Token, operatorSpacing bool) (string, bool) {
	if stmt[0].GetTokenType() == parser.SnowflakeLexerWITH {
		return "", false
	}
	var b strings.Builder
	changed := false
	for k, tok := range stmt {
		switch tok.GetTokenType() {
		case parser.SnowflakeLexerJOIN, parser.SnowflakeLexerLINE_COMMENT, parser.SnowflakeLexerLINE_COMMENT_2:
			return "", false
		}
		text := tok.GetText()
		if isWhitespaceToken(tok) && strings.ContainsAny(text, "\r\n") {
			// trimmed, so a whitespace token always has neighbours
			prev, next := stmt[k-1].GetText(), stmt[k+1].GetText()
			if joinTokens([]string{prev, next}, operatorSpacing) != prev+next {
				b.WriteString(" ")
			}
			changed = true
			continue
		}
		b.WriteString(text)
	}
	if !changed || utf8.RuneCountInString(b.String()) > inlineMaxLength {
		return "", false
	}
	return b.String(), true
}

// isWhitespaceToken reports whether tok is hidden-channel whitespace (not a
// comment).
func isWhitespaceToken(tok antlr.Token) bool {
	return tok.GetChannel() != antlr.TokenDefaultChannel && strings.TrimSpace(tok.GetText()) == ""
}

// trimWhitespaceTokens drops whitespace tokens from both ends of tokens.
func trimWhitespaceTokens(tokens []antlr.Token) []antlr.Token {
	for len(tokens) > 0 && isWhitespaceToken(tokens[0]) {
		tokens = tokens[1:]
	}
	for len(tokens) > 0 && isWhitespaceToken(tokens[len(tokens)-1]) {
		tokens = tokens[:len(tokens)-1]
	}
	return tokens
}

// extractBalancedContent returns the text between the '(' at openIdx and its
// matching ')', the index of that ')', and whether it succeeded.
func extractBalancedContent(sql string, openIdx int) (content string, closeIdx int, ok bool) {
	depth := 1
	i := openIdx + 1
	for i < len(sql) {
		c := sql[i]
		switch c {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return sql[openIdx+1 : i], i, true
			}
		case '\'':
			i++
			for i < len(sql) {
				if sql[i] == '\'' {
					i++
					if i < len(sql) && sql[i] == '\'' {
						i++ // escaped ''
						continue
					}
					break
				}
				i++
			}
			continue
		}
		i++
	}
	return "", openIdx, false
}

// indentSubqueries reformats inline (SELECT ...) subqueries to multi-line with
// 2-space indentation per nesting level. The function is applied recursively so
// that nested subqueries each receive 2 additional spaces relative to their
// containing subquery.
func indentSubqueries(sql string) string {
	var out strings.Builder
	i := 0
	for i < len(sql) {
		ch := sql[i]

		if ch == '\'' {
			out.WriteByte(ch)
			i++
			for i < len(sql) {
				c := sql[i]
				out.WriteByte(c)
				i++
				if c == '\'' {
					if i < len(sql) && sql[i] == '\'' {
						out.WriteByte(sql[i])
						i++ // escaped ''
						continue
					}
					break
				}
			}
			continue
		}

		if ch == '(' {
			if isStatementOpenParen(sql, i) {
				content, endIdx, ok := extractBalancedContent(sql, i)
				if ok && !strings.Contains(content, "\n") {
					// Recursively apply to inner content so nested subqueries
					// are formatted first with relative indentation.
					processed := indentSubqueries(strings.TrimSpace(content))
					// Indent every line of the processed content by 2 spaces.
					lines := strings.Split(processed, "\n")
					for k, line := range lines {
						if len(line) > 0 {
							lines[k] = "  " + line
						}
					}
					out.WriteString("(\n")
					out.WriteString(strings.Join(lines, "\n"))
					out.WriteString("\n)")
					i = endIdx + 1
					continue
				}
			}
		}

		out.WriteByte(ch)
		i++
	}
	return out.String()
}

// isCreateTableAsHeaderLine reports whether line is a fully-rendered
// "CREATE [OR REPLACE] [TEMPORARY|TRANSIENT] TABLE ... AS" DDL header line.
// The render-level fix (scanCreateTableAsBreaks) guarantees this "AS" is the
// last thing on its line, immediately before the query body begins on the
// following line, so a simple prefix/suffix/contains check on the whole
// line is reliable here.
func isCreateTableAsHeaderLine(line string) bool {
	upper := strings.ToUpper(strings.TrimSpace(line))
	return strings.HasPrefix(upper, "CREATE ") &&
		strings.Contains(upper, " TABLE ") &&
		strings.HasSuffix(upper, " AS")
}

// indentCreateTableAsBody indents the query body of a CREATE ... TABLE ...
// AS statement by 2 spaces, so it reads as nested under the DDL header
// rather than sitting at the same column. Indentation stops at the
// statement's closing ";" (left unindented, matching how a semicolon
// already renders on its own line) or at end of string if there is no
// trailing semicolon. A blank line within the body (e.g. the separator
// CTEFormatting inserts after a CTE's closing paren) is left blank rather
// than indented, but doesn't end the body -- it's a stylistic separator
// within the statement, not a statement boundary.
func indentCreateTableAsBody(sql string) string {
	lines := strings.Split(sql, "\n")
	for i := 0; i < len(lines); i++ {
		if !isCreateTableAsHeaderLine(lines[i]) {
			continue
		}
		for i++; i < len(lines); i++ {
			trimmed := strings.TrimSpace(lines[i])
			if trimmed == ";" {
				break
			}
			if trimmed == "" {
				continue
			}
			lines[i] = "  " + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}

func ensureTrailingSemicolon(sql string) string {
	trimmed := strings.TrimRight(sql, " \t\n\r")
	trimmed = strings.TrimRight(trimmed, ";")
	trimmed = strings.TrimRight(trimmed, " \t\n\r")
	return trimmed + "\n;"
}
