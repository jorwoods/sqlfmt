package formatter

import (
	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)

func rulesAllDisabled(rules RulesConfig) bool {
	return !rules.UppercaseKeywords &&
		!rules.AlignClauses &&
		!rules.StripQuotes &&
		!rules.FormatSelectList &&
		!rules.RequireExplicitAS &&
		!rules.TrailingSemicolon &&
		!rules.StripTrailingWhitespace &&
		!rules.NormalizeNotEqual &&
		!rules.OperatorSpacing &&
		!rules.BlankLinesBetweenStatements &&
		!rules.NewlineBeforeAndOr &&
		!rules.NormalizeBoolean &&
		!rules.UppercaseFunctions &&
		!rules.NewlineBeforeJoin &&
		!rules.NewlineBeforeOn &&
		!rules.IndentCaseWhen &&
		!rules.LeadingComma &&
		!rules.NormalizeNullComparison &&
		!rules.TrailingNewline &&
		!rules.NewlineBeforeLimit &&
		!rules.NormalizeOrderDirection &&
		!rules.CTEFormatting &&
		!rules.LeadingCommaCTE &&
		!rules.RemoveRedundantParens &&
		!rules.NewlineBeforeSetOp &&
		!rules.IndentSubquery &&
		!rules.NewlineBeforeGroupBy &&
		!rules.NewlineBeforeOrderBy &&
		!rules.NewlineBeforeHaving &&
		!rules.InlineOverride &&
		(rules.IdentifierCase == "" || rules.IdentifierCase == "preserve")
}

func effectiveRules(cfg *Config) RulesConfig {
	if cfg != nil {
		return cfg.Rules
	}
	return DefaultRules()
}

// lexAndParse returns the token stream, the parse tree, and how many
// syntax errors the lexer and parser reported.
func lexAndParse(input string) (antlr.TokenStream, antlr.Tree, int) {
	is := antlr.NewInputStream(input)
	lexer := parser.NewSnowflakeLexer(is)
	errs := &syntaxErrorCounter{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer.AddErrorListener(errs)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)

	p := parser.NewSnowflakeParser(stream)
	p.BuildParseTrees = true
	p.AddErrorListener(errs)
	tree := p.Snowflake_file()

	return stream, tree, errs.count
}

// tree and syntaxErrors are lexAndParse's parse of the whole input.
func applyTokenRules(stream antlr.TokenStream, tree antlr.Tree, syntaxErrors int, rules RulesConfig) {
	// Apply rules in the correct order for combined effects.
	if rules.UppercaseKeywords {
		uppercaseKeywords(stream, tree, syntaxErrors == 0)
	}
	if rules.StripQuotes {
		stripQuotesIfSafe(stream)
	}
	if rules.RequireExplicitAS {
		// Aliases are found from the parse tree; AS is inserted by mutating token text.
		requireExplicitAS(stream, tree, syntaxErrors == 0, &Config{Rules: rules})
	}
	if rules.NormalizeNotEqual {
		normalizeNotEqual(stream)
	}
	if rules.NormalizeBoolean {
		normalizeBooleans(stream)
	}
	if rules.NormalizeNullComparison {
		normalizeNullComparisons(stream)
	}
	if rules.UppercaseFunctions {
		uppercaseFunctions(stream)
	}
	// After uppercase_functions, whose "token before (" heuristic would
	// otherwise override the casing of names like the table in CREATE TABLE.
	applyIdentifierCase(stream, tree, syntaxErrors == 0, rules.IdentifierCase)
	if rules.RemoveRedundantParens {
		removeRedundantParens(stream)
	}
}

func render(stream antlr.TokenStream, rules RulesConfig) string {
	if rules.AlignClauses && rules.FormatSelectList {
		return rightAlignClausesWithConfig(stream, &Config{Rules: rules})
	}
	if rules.AlignClauses {
		return alignClausesOnly(stream, &Config{Rules: rules})
	}
	if rules.FormatSelectList {
		return formatSelectListOnly(stream, &Config{Rules: rules})
	}
	return tokensToText(stream, &Config{Rules: rules})
}

// FormatSQLWithConfig formats SQL using the provided config.
func FormatSQLWithConfig(input string, cfg *Config) string {
	rules := effectiveRules(cfg)
	if cfg != nil && rulesAllDisabled(rules) {
		return input
	}

	stream, tree, syntaxErrors := lexAndParse(input)
	applyTokenRules(stream, tree, syntaxErrors, rules)
	result := render(stream, rules)
	if rules.NormalizeOrderDirection {
		result = normalizeOrderDirectionExplicit(result)
	}
	if rules.CTEFormatting {
		result = formatCTEClosingParens(result)
	}
	if rules.LeadingCommaCTE {
		result = applyLeadingCommasCTE(result)
	}
	if rules.InlineOverride {
		result = inlineSimpleStatements(result, operatorSpacingEnabled(&Config{Rules: rules}))
	}
	// Always: a subquery the renderer broke across lines must be indented.
	// indent_subquery also breaks out subqueries that fit on one line.
	result = indentSubqueries(result, rules.IndentSubquery)
	if rules.IndentCaseWhen {
		result = formatCaseExpressions(result)
	}
	if rules.LeadingComma {
		result = applyLeadingCommas(result)
	}
	result = indentCreateTableAsBody(result)
	if rules.AlignClauses {
		result = formatStatementLayouts(result, rules.LeadingComma)
	}
	if rules.TrailingSemicolon {
		result = ensureTrailingSemicolon(result)
	}
	if rules.StripTrailingWhitespace {
		result = stripTrailingWhitespace(result)
	}
	if rules.BlankLinesBetweenStatements {
		result = blankLinesBetweenStatements(result)
	}
	// Last, so no pass that rewrites the rendered text can touch a comment.
	result = passThroughComments(input, result, rules)
	if rules.TrailingNewline {
		result = ensureTrailingNewline(result)
	}
	return result
}

// FormatSQL formats SQL using default rules (all enabled).
func FormatSQL(input string) string {
	return FormatSQLWithConfig(input, nil)
}
