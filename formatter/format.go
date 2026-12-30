package formatter

import (
	antlr "github.com/antlr4-go/antlr/v4"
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
		!rules.AlignAliases &&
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
// Syntax errors are printed to stderr.
func lexAndParse(input string) (antlr.TokenStream, *parsedSQL, int) {
	p := parseScript(input, true)
	return p.stream, p, p.syntaxErrors
}

// parsed is lexAndParse's parse of the whole input.
func applyTokenRules(parsed *parsedSQL, rules RulesConfig) {
	stream := parsed.stream
	// Apply rules in the correct order for combined effects.
	if rules.UppercaseKeywords {
		uppercaseKeywords(parsed)
	}
	if rules.StripQuotes {
		stripQuotesIfSafe(stream)
	}
	if rules.RequireExplicitAS {
		// Aliases are found from the parse tree; AS is inserted by mutating token text.
		requireExplicitAS(parsed, &Config{Rules: rules})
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
	applyIdentifierCase(parsed, rules.IdentifierCase)
	if rules.RemoveRedundantParens {
		removeRedundantParens(stream)
	}
	// Always: a stage reference is one unit, written as in the input.
	glueStageReferences(stream)
	// Always, and last, since the rules above read keyword types: a keyword
	// used as a name must render as a name.
	retypeKeywordNames(parsed)
	// After retypeKeywordNames: a sign takes its operand's (final) type.
	glueUnarySigns(parsed)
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

	stream, parsed, _ := lexAndParse(input)
	applyTokenRules(parsed, rules)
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
	result = formatRendered(input, parsed, result, rules)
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
	if rules.AlignAliases {
		// After comments, so alignment measures the lines as written.
		result = alignAliasesRendered(input, parsed, result, rules)
	}
	if rules.TrailingNewline {
		result = ensureTrailingNewline(result)
	}
	return result
}

// FormatSQL formats SQL using default rules (all enabled).
func FormatSQL(input string) string {
	return FormatSQLWithConfig(input, nil)
}
