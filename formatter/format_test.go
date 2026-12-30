
package formatter

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	antlr "github.com/antlr4-go/antlr/v4"
	"github.com/jorwoods/sqlfmt/parser"
)


func TestFormatSQL_NoRulesEnabled_PassThrough(t *testing.T) {
	       cfg := &Config{Rules: RulesConfig{
		       UppercaseKeywords: false,
		       AlignClauses: false,
		       StripQuotes: false,
		       FormatSelectList: false,
	       }}
       input := `select "id", "name" from users where age > 30`
       got := FormatSQLWithConfig(input, cfg)
       if got != input {
	       t.Errorf("expected input to pass through unchanged, got: %q", got)
       }
}

type formatTestCase struct {
	name     string
	input    string
	expected string
	rules    RulesConfig
}

// All test cases now expect keywords and function names to be uppercased and clause detection to be grammar-driven.
var testCases = []formatTestCase{
	       {
		       name: "require explicit AS for aliases",
		       input: `select id user_id, name as user_name from users u` ,
		       expected: "SELECT id AS user_id, name AS user_name FROM users AS u",
		       rules: RulesConfig{UppercaseKeywords: true, RequireExplicitAS: true},
	       },
	       {
		       name: "do not require explicit AS (default)",
		       input: `select id user_id, name as user_name from users u` ,
		       expected: "SELECT id user_id, name AS user_name FROM users u",
		       rules: RulesConfig{UppercaseKeywords: true, RequireExplicitAS: false},
	       },
	       {
		       name:     "require_explicit_as: window function's internal PARTITION BY/ORDER BY untouched, trailing alias gets AS",
		       input:    `select row_number() over (partition by x order by y desc) rn from t`,
		       expected: "select row_number() over (partition by x order by y desc) AS rn from t",
		       rules:    RulesConfig{RequireExplicitAS: true, OperatorSpacing: true},
	       },
	       {
		       name:     "require_explicit_as: JOIN...ON condition untouched",
		       input:    `select id from t join s on t.id = s.id where t.x is not null and t.y = 1`,
		       expected: "select id from t join s on t.id = s.id where t.x is not null and t.y = 1",
		       rules:    RulesConfig{RequireExplicitAS: true, OperatorSpacing: true},
	       },
	       {
		       name:     "require_explicit_as: CASE WHEN...END expression untouched internally, trailing alias gets AS",
		       input:    `select case when x is not null then 'a' else 'b' end status from t`,
		       expected: "select case when x is not null then 'a' else 'b' end AS status from t",
		       rules:    RulesConfig{RequireExplicitAS: true, OperatorSpacing: true},
	       },
	       {
		       name:     "require_explicit_as: scalar subquery in select list gets AS, clause state does not leak to the next item",
		       input:    `select id, (select x from y where cond) result, name zalias from t`,
		       expected: "select id, (select x from y where cond) AS result, name AS zalias from t",
		       rules:    RulesConfig{RequireExplicitAS: true, OperatorSpacing: true},
	       },
	       {
		       name:     "require_explicit_as: FROM subquery gets AS on its alias",
		       input:    `select id from (select id from t where active = true) s`,
		       expected: "select id from (select id from t where active = true) AS s",
		       rules:    RulesConfig{RequireExplicitAS: true, OperatorSpacing: true},
	       },
	       {
		       name:     "require_explicit_as: IN subquery in WHERE untouched",
		       input:    `select id from t where id in (select id from admins) and status = 'x'`,
		       expected: "select id from t where id in (select id from admins) and status = 'x'",
		       rules:    RulesConfig{RequireExplicitAS: true, OperatorSpacing: true},
	       },
	       {
		       name:     "require_explicit_as: LEFT JOIN qualifier does not double up AS on the preceding table alias",
		       input:    `select f.id from customer_flags f left join ranked_orders r on r.id = f.id`,
		       expected: "SELECT f.id\n  FROM customer_flags AS f\n  LEFT JOIN ranked_orders AS r\n    ON r.id = f.id",
		       rules:    RulesConfig{RequireExplicitAS: true, UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true, NewlineBeforeJoin: true, NewlineBeforeOn: true},
	       },
	       {
		       name:     "require_explicit_as: function call result gets AS",
		       input:    `select a, b, c, max(x) total from t`,
		       expected: "select a,\n       b,\n       c,\n       max(x) AS total\n  from t",
		       rules:    RulesConfig{RequireExplicitAS: true, OperatorSpacing: true, AlignClauses: true, FormatSelectList: true},
	       },
       {
	       name: "uppercase keywords only",
	       input: `select id, name from users`,
	       expected: "SELECT id, name FROM users",
	       rules: RulesConfig{UppercaseKeywords: true},
       },
       {
	       name: "align clauses only",
	       input: `select id, name from users where age > 30`,
	       expected: "select id, name\n  from users\n where age > 30",
	       rules: RulesConfig{AlignClauses: true, OperatorSpacing: true},
       },
       {
	       name: "strip quotes only",
	       input: `select "id", "name" from "CUSTOMERS"`,
	       expected: `select "id", "name" from CUSTOMERS`,
	       rules: RulesConfig{StripQuotes: true},
       },
       {
	       name: "format select list only",
	       input: `select id, name, age, email, country from users`,
	       expected: "select id,\n       name,\n       age,\n       email,\n       country\nfrom users",
	       rules: RulesConfig{FormatSelectList: true},
       },
	       {
		       name: "all rules enabled",
		       input: `select "id", "FULL_NAME", age from "users" where age > 30`,
		       expected: "SELECT \"id\", FULL_NAME, age\n  FROM \"users\"\n WHERE age > 30\n;",
		       rules: RulesConfig{
			       UppercaseKeywords: true,
			       AlignClauses:      true,
			       StripQuotes:       true,
			       FormatSelectList:  true,
			       RequireExplicitAS: true,
			       TrailingSemicolon: true,
			       OperatorSpacing:   true,
		       },
	       },
	       {
		       name: "trailing semicolon added when missing",
		       input: `select id from users`,
		       expected: "select id from users\n;",
		       rules: RulesConfig{TrailingSemicolon: true},
	       },
	       {
		       name: "trailing semicolon normalized to new line when present inline",
		       input: `select id from users;`,
		       expected: "select id from users\n;",
		       rules: RulesConfig{TrailingSemicolon: true},
	       },
	       {
		       name: "trailing semicolon with other rules",
		       input: `select id from users`,
		       expected: "SELECT id\n  FROM users\n;",
		       rules: RulesConfig{UppercaseKeywords: true, AlignClauses: true, TrailingSemicolon: true},
	       },
	       {
		       name: "normalize not equal rewrites <> to !=",
		       input: `select id from users where age <> 30`,
		       expected: "SELECT id FROM users WHERE age != 30",
		       rules: RulesConfig{UppercaseKeywords: true, NormalizeNotEqual: true, OperatorSpacing: true},
	       },
	       {
		       name: "normalize not equal leaves != unchanged",
		       input: `select id from users where age != 30`,
		       expected: "SELECT id FROM users WHERE age != 30",
		       rules: RulesConfig{UppercaseKeywords: true, NormalizeNotEqual: true, OperatorSpacing: true},
	       },
	       {
		       name: "operator_spacing true ensures spaces around operators",
		       input: `select id from users where age>=30`,
		       expected: "SELECT id FROM users WHERE age >= 30",
		       rules: RulesConfig{UppercaseKeywords: true, OperatorSpacing: true},
	       },
	       {
		       name: "operator_spacing false produces compact operators",
		       input: `select id from users where age = 30`,
		       expected: "SELECT id FROM users WHERE age=30",
		       rules: RulesConfig{UppercaseKeywords: true, OperatorSpacing: false},
	       },
	       {
		       name:     "unary minus: function argument stays attached, tokens_to_text path",
		       input:    `select dateadd('month', -6, current_date) from t`,
		       expected: "select dateadd('month', -6, current_date) from t",
		       rules:    RulesConfig{OperatorSpacing: true},
	       },
	       {
		       name:     "unary minus: after comparison operator, tokens_to_text path",
		       input:    `select id from t where x = -1`,
		       expected: "select id from t where x = -1",
		       rules:    RulesConfig{OperatorSpacing: true},
	       },
	       {
		       name:     "unary minus: start of select-list expression after a keyword, tokens_to_text path",
		       input:    `select -amount from t`,
		       expected: "select -amount from t",
		       rules:    RulesConfig{OperatorSpacing: true},
	       },
	       {
		       name:     "unary minus: after multiplication and modulo operators, tokens_to_text path",
		       input:    `select x * -1, x % -1 from t`,
		       expected: "select x * -1, x % -1 from t",
		       rules:    RulesConfig{OperatorSpacing: true},
	       },
	       {
		       name:     "binary minus unaffected by unary-sign fix, tokens_to_text path",
		       input:    `select a - b from t`,
		       expected: "select a - b from t",
		       rules:    RulesConfig{OperatorSpacing: true},
	       },
	       {
		       name:     "unary minus: function argument stays attached, align_clauses path",
		       input:    `select dateadd('month', -6, current_date) from t`,
		       expected: "select dateadd('month', -6, current_date)\n  from t",
		       rules:    RulesConfig{OperatorSpacing: true, AlignClauses: true},
	       },
	       {
		       name:     "unary minus: function argument stays attached, select-list item path",
		       input:    `select a, b, c, dateadd('month', -6, current_date) from t`,
		       expected: "select a,\n       b,\n       c,\n       dateadd('month', -6, current_date)\n  from t",
		       rules:    RulesConfig{OperatorSpacing: true, AlignClauses: true, FormatSelectList: true},
	       },
	       {
		       name:     "operator_spacing alone is not a no-op (rulesAllDisabled must account for it)",
		       input:    `select a-b, x=1 from t`,
		       expected: "select a - b, x = 1 from t",
		       rules: RulesConfig{OperatorSpacing: true},
	       },
	       {
		       name: "blank lines between statements with inline semicolons",
		       input: `select id from users; select name from products`,
		       expected: "SELECT id FROM users\n;\n\nSELECT name FROM products",
		       rules: RulesConfig{UppercaseKeywords: true, BlankLinesBetweenStatements: true},
	       },
	       {
		       name: "blank lines between statements with trailing semicolon rule",
		       input: `select id from users; select name from products`,
		       expected: "SELECT id FROM users\n;\n\nSELECT name FROM products\n;",
		       rules: RulesConfig{UppercaseKeywords: true, TrailingSemicolon: true, BlankLinesBetweenStatements: true},
	       },
	       {
		       name: "blank lines between statements single statement unchanged",
		       input: `select id from users`,
		       expected: "SELECT id FROM users",
		       rules: RulesConfig{UppercaseKeywords: true, BlankLinesBetweenStatements: true},
	       },
	       {
		       name: "strip trailing whitespace does not alter clean output",
		       input: "select id, name from users where age > 30",
		       expected: "SELECT id, name\n  FROM users\n WHERE age > 30",
		       rules: RulesConfig{UppercaseKeywords: true, AlignClauses: true, StripTrailingWhitespace: true, OperatorSpacing: true},
	       },
	       {
		       name: "newline_before_and_or: AND in WHERE (flat path)",
		       input: `select id from users where age > 30 and name = 'foo'`,
		       expected: "SELECT id FROM users WHERE age > 30\n   AND name = 'foo'",
		       rules: RulesConfig{UppercaseKeywords: true, NewlineBeforeAndOr: true, OperatorSpacing: true},
	       },
	       {
		       name: "newline_before_and_or: OR in WHERE (flat path)",
		       input: `select id from users where age > 30 or name = 'foo'`,
		       expected: "SELECT id FROM users WHERE age > 30\n    OR name = 'foo'",
		       rules: RulesConfig{UppercaseKeywords: true, NewlineBeforeAndOr: true, OperatorSpacing: true},
	       },
	       {
		       name: "newline_before_and_or: multiple conditions (flat path)",
		       input: `select id from users where a = 1 and b = 2 or c = 3`,
		       expected: "SELECT id FROM users WHERE a = 1\n   AND b = 2\n    OR c = 3",
		       rules: RulesConfig{UppercaseKeywords: true, NewlineBeforeAndOr: true, OperatorSpacing: true},
	       },
	       {
		       name: "newline_before_and_or disabled leaves AND OR inline",
		       input: `select id from users where age > 30 and name = 'foo'`,
		       expected: "SELECT id FROM users WHERE age > 30 AND name = 'foo'",
		       rules: RulesConfig{UppercaseKeywords: true, NewlineBeforeAndOr: false, OperatorSpacing: true},
	       },
	       {
		       name: "newline_before_and_or with align_clauses",
		       input: `select id from users where age > 30 and name = 'foo'`,
		       expected: "SELECT id\n  FROM users\n WHERE age > 30\n   AND name = 'foo'",
		       rules: RulesConfig{UppercaseKeywords: true, AlignClauses: true, NewlineBeforeAndOr: true, OperatorSpacing: true},
	       },
	       {
		       name: "newline_before_and_or with align_clauses multiple conditions",
		       input: `select id from users where a = 1 and b = 2 or c = 3`,
		       expected: "SELECT id\n  FROM users\n WHERE a = 1\n   AND b = 2\n    OR c = 3",
		       rules: RulesConfig{UppercaseKeywords: true, AlignClauses: true, NewlineBeforeAndOr: true, OperatorSpacing: true},
	       },
	       {
		       name: "uppercase_functions uppercases built-in aggregates",
		       input: `select count(*), sum(val), avg(val), max(val), min(val) from t`,
		       expected: `select COUNT(*), SUM(val), AVG(val), MAX(val), MIN(val) from t`,
		       rules: RulesConfig{UppercaseFunctions: true},
	       },
	       {
		       name: "uppercase_functions uppercases window and scalar functions",
		       input: `select coalesce(a, b), row_number() over (partition by x order by y) from t`,
		       expected: `select COALESCE(a, b), ROW_NUMBER() OVER (partition by x order by y) from t`,
		       rules: RulesConfig{UppercaseFunctions: true, OperatorSpacing: true},
	       },
	       {
		       name: "uppercase_functions with uppercase_keywords",
		       input: `select count(*) from users`,
		       expected: `SELECT COUNT(*) FROM users`,
		       rules: RulesConfig{UppercaseKeywords: true, UppercaseFunctions: true},
	       },
	       {
		       name: "newline_before_join bare JOIN, flat path",
		       input: `select id from users join orders on uid = oid`,
		       expected: "SELECT id FROM users\nJOIN orders ON uid = oid",
		       rules: RulesConfig{UppercaseKeywords: true, NewlineBeforeJoin: true, OperatorSpacing: true},
	       },
	       {
		       name: "newline_before_join INNER JOIN with align_clauses",
		       input: `select id from users inner join orders on uid = oid`,
		       expected: "SELECT id\n  FROM users\n  INNER JOIN orders ON uid = oid",
		       rules: RulesConfig{UppercaseKeywords: true, AlignClauses: true, NewlineBeforeJoin: true, OperatorSpacing: true},
	       },
	       {
		       name: "newline_before_join LEFT OUTER JOIN with align_clauses",
		       input: `select id from users left outer join orders on uid = oid`,
		       expected: "SELECT id\n  FROM users\n  LEFT OUTER JOIN orders ON uid = oid",
		       rules: RulesConfig{UppercaseKeywords: true, AlignClauses: true, NewlineBeforeJoin: true, OperatorSpacing: true},
	       },
	       {
		       name: "newline_before_join multiple joins with align_clauses",
		       input: `select id from a inner join b on a_id = b_id left join c on b_id = c_id where age > 30`,
		       expected: "SELECT id\n  FROM a\n  INNER JOIN b ON a_id = b_id\n  LEFT JOIN c ON b_id = c_id\n WHERE age > 30",
		       rules: RulesConfig{UppercaseKeywords: true, AlignClauses: true, NewlineBeforeJoin: true, OperatorSpacing: true},
	       },
	       {
		       name: "newline_before_on puts ON on its own line (flat path)",
		       input: `select id from users inner join orders on uid = oid`,
		       expected: "SELECT id FROM users\nINNER JOIN orders\n    ON uid = oid",
		       rules: RulesConfig{UppercaseKeywords: true, NewlineBeforeJoin: true, NewlineBeforeOn: true, OperatorSpacing: true},
	       },
	       {
		       name: "newline_before_on with align_clauses",
		       input: `select id from users inner join orders on uid = oid`,
		       expected: "SELECT id\n  FROM users\n  INNER JOIN orders\n    ON uid = oid",
		       rules: RulesConfig{UppercaseKeywords: true, AlignClauses: true, NewlineBeforeJoin: true, NewlineBeforeOn: true, OperatorSpacing: true},
	       },
	       {
		       name: "newline_before_on multiple joins",
		       input: `select id from a inner join b on a_id = b_id left join c on b_id = c_id`,
		       expected: "SELECT id\n  FROM a\n  INNER JOIN b\n    ON a_id = b_id\n  LEFT JOIN c\n    ON b_id = c_id",
		       rules: RulesConfig{UppercaseKeywords: true, AlignClauses: true, NewlineBeforeJoin: true, NewlineBeforeOn: true, OperatorSpacing: true},
	       },
	       {
		       name: "normalize_boolean uppercases true/false/null",
		       input: `select id from users where active = true and deleted = false and name != null`,
		       expected: `select id from users where active = TRUE and deleted = FALSE and name != NULL`,
		       rules: RulesConfig{NormalizeBoolean: true, OperatorSpacing: true},
	       },
	       {
		       name: "normalize_boolean with uppercase_keywords",
		       input: `select id from users where active = true`,
		       expected: `SELECT id FROM users WHERE active = TRUE`,
		       rules: RulesConfig{UppercaseKeywords: true, NormalizeBoolean: true, OperatorSpacing: true},
	       },
	{
		// CASE at col 7 ("SELECT " = 7), so WHEN/ELSE indent = 11, END indent = 7.
		name:     "indent_case_when: searched CASE, flat path",
		input:    `select case when a = 1 then 'x' else 'y' end from t`,
		expected: "SELECT CASE\n           WHEN a = 1 THEN 'x'\n           ELSE 'y'\n       END FROM t",
		rules:    RulesConfig{UppercaseKeywords: true, IndentCaseWhen: true, OperatorSpacing: true},
	},
	{
		// CASE at col 11 ("SELECT id, " = 11), WHEN/ELSE indent = 15, END indent = 11.
		name:     "indent_case_when: valued CASE with align_clauses",
		input:    `select id, case status when 1 then 'active' when 2 then 'inactive' else 'unknown' end from users`,
		expected: "SELECT id, CASE status\n               WHEN 1 THEN 'active'\n               WHEN 2 THEN 'inactive'\n               ELSE 'unknown'\n           END\n  FROM users",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, IndentCaseWhen: true, OperatorSpacing: true},
	},
	{
		name:     "indent_case_when: CASE in WHERE clause",
		input:    `select id from t where case a when 1 then true else false end = true`,
		expected: "SELECT id\n  FROM t\n WHERE CASE a\n           WHEN 1 THEN TRUE\n           ELSE FALSE\n       END = TRUE",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, NormalizeBoolean: true, IndentCaseWhen: true, OperatorSpacing: true},
	},
	{
		// Outer CASE at col 7; inner CASE at col 27 (after "           WHEN a = 1 THEN ").
		name:     "indent_case_when: nested CASE",
		input:    `select case when a = 1 then case when b = 2 then 'x' else 'y' end else 'z' end from t`,
		expected: "SELECT CASE\n           WHEN a = 1 THEN CASE\n                               WHEN b = 2 THEN 'x'\n                               ELSE 'y'\n                           END\n           ELSE 'z'\n       END FROM t",
		rules:    RulesConfig{UppercaseKeywords: true, IndentCaseWhen: true, OperatorSpacing: true},
	},
	{
		name:     "leading_comma: multi-column SELECT with format_select_list",
		input:    `select col_a, col_b, col_c, col_d from t`,
		expected: "SELECT col_a\n     , col_b\n     , col_c\n     , col_d\n  FROM t",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, FormatSelectList: true, LeadingComma: true, OperatorSpacing: true},
	},
	{
		name:     "leading_comma: single-line SELECT unchanged",
		input:    `select col_a, col_b from t`,
		expected: "SELECT col_a, col_b FROM t",
		rules:    RulesConfig{UppercaseKeywords: true, LeadingComma: true, OperatorSpacing: true},
	},
	{
		name:     "leading_comma: with trailing_semicolon",
		input:    `select col_a, col_b, col_c, col_d from t`,
		expected: "SELECT col_a\n     , col_b\n     , col_c\n     , col_d\n  FROM t\n;",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, FormatSelectList: true, LeadingComma: true, TrailingSemicolon: true, OperatorSpacing: true},
	},
	{
		name:     "normalize_null_comparison: = NULL becomes IS NULL",
		input:    `select id from users where name = null`,
		expected: `SELECT id FROM users WHERE name IS NULL`,
		rules:    RulesConfig{UppercaseKeywords: true, NormalizeNullComparison: true, OperatorSpacing: true},
	},
	{
		name:     "normalize_null_comparison: != NULL becomes IS NOT NULL",
		input:    `select id from users where name != null`,
		expected: `SELECT id FROM users WHERE name IS NOT NULL`,
		rules:    RulesConfig{UppercaseKeywords: true, NormalizeNullComparison: true, OperatorSpacing: true},
	},
	{
		name:     "normalize_null_comparison: <> NULL becomes IS NOT NULL",
		input:    `select id from users where name <> null`,
		expected: `SELECT id FROM users WHERE name IS NOT NULL`,
		rules:    RulesConfig{UppercaseKeywords: true, NormalizeNullComparison: true, OperatorSpacing: true},
	},
	{
		name:     "normalize_null_comparison: leaves IS NULL unchanged",
		input:    `select id from users where name is null`,
		expected: `SELECT id FROM users WHERE name IS NULL`,
		rules:    RulesConfig{UppercaseKeywords: true, NormalizeBoolean: true, NormalizeNullComparison: true, OperatorSpacing: true},
	},
	{
		name:     "normalize_null_comparison: leaves non-null comparisons unchanged",
		input:    `select id from users where age = 30`,
		expected: `SELECT id FROM users WHERE age = 30`,
		rules:    RulesConfig{UppercaseKeywords: true, NormalizeNullComparison: true, OperatorSpacing: true},
	},
	{
		name:     "trailing_newline: appended when missing",
		input:    `select id from users`,
		expected: "SELECT id FROM users\n",
		rules:    RulesConfig{UppercaseKeywords: true, TrailingNewline: true},
	},
	{
		name:     "trailing_newline: not doubled when already present",
		input:    "select id from users\n",
		expected: "SELECT id FROM users\n",
		rules:    RulesConfig{UppercaseKeywords: true, TrailingNewline: true},
	},
	{
		name:     "trailing_newline: works with trailing_semicolon",
		input:    `select id from users`,
		expected: "SELECT id FROM users\n;\n",
		rules:    RulesConfig{UppercaseKeywords: true, TrailingSemicolon: true, TrailingNewline: true},
	},
	{
		name:     "newline_before_limit: LIMIT on its own line (flat path)",
		input:    `select id from users limit 10`,
		expected: "SELECT id FROM users\nLIMIT 10",
		rules:    RulesConfig{UppercaseKeywords: true, NewlineBeforeLimit: true, OperatorSpacing: true},
	},
	{
		name:     "newline_before_limit: LIMIT and OFFSET on their own lines with align_clauses",
		input:    `select id from users order by id limit 10 offset 20`,
		expected: "SELECT id\n  FROM users\n ORDER BY id\n LIMIT 10\n OFFSET 20",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, NewlineBeforeLimit: true, OperatorSpacing: true},
	},
	{
		name:     "newline_before_limit: LIMIT with both align_clauses and format_select_list",
		input:    `select id, name, age, email from users order by name limit 10 offset 5`,
		expected: "SELECT id,\n       name,\n       age,\n       email\n  FROM users\n ORDER BY name\n LIMIT 10\n OFFSET 5",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, FormatSelectList: true, NewlineBeforeLimit: true, OperatorSpacing: true},
	},
	{
		name:     "newline_before_limit: LIMIT only, no OFFSET",
		input:    `select id from users where age > 30 limit 5`,
		expected: "SELECT id\n  FROM users\n WHERE age > 30\n LIMIT 5",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, NewlineBeforeLimit: true, OperatorSpacing: true},
	},
	{
		name:     "uppercase_keywords: ASC and DESC are uppercased",
		input:    `select id from users order by name desc, id asc`,
		expected: "SELECT id FROM users ORDER BY name DESC, id ASC",
		rules:    RulesConfig{UppercaseKeywords: true},
	},
	{
		name:     "set operations: UNION on its own line, uppercased",
		input:    `select id from t union select id from s union all select id from r`,
		expected: "SELECT id\n  FROM t\nUNION\nSELECT id\n  FROM s\nUNION ALL\nSELECT id\n  FROM r",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true},
	},
	{
		name:     "set operations: INTERSECT and EXCEPT",
		input:    `select a from x intersect select a from y except select a from z`,
		expected: "SELECT a\n  FROM x\nINTERSECT\nSELECT a\n  FROM y\nEXCEPT\nSELECT a\n  FROM z",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true},
	},
	{
		name:     "cte: WITH uppercased, AS followed by space before paren",
		input:    `with cte as (select id from users) select * from cte`,
		expected: "WITH cte AS (\n  SELECT id\n    FROM users\n)\nSELECT *\n  FROM cte",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true},
	},
	{
		name:     "normalize_order_direction: adds ASC to items without direction",
		input:    `select id from t order by name, created_at desc, id`,
		expected: "SELECT id\n  FROM t\n ORDER BY name ASC, created_at DESC, id ASC",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, NormalizeOrderDirection: true},
	},
	{
		name:     "normalize_order_direction: function call items get ASC",
		input:    `select id from t order by upper(name), id desc`,
		expected: "SELECT id\n  FROM t\n ORDER BY upper(name) ASC, id DESC",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, NormalizeOrderDirection: true},
	},
	{
		name:     "normalize_order_direction: already explicit stays unchanged",
		input:    `select id from t order by name asc, id desc`,
		expected: "SELECT id\n  FROM t\n ORDER BY name ASC, id DESC",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, NormalizeOrderDirection: true},
	},
	{
		name:     "normalize_order_direction: with LIMIT suffix preserved",
		input:    `select id from t order by name limit 5`,
		expected: "SELECT id\n  FROM t\n ORDER BY name ASC\n LIMIT 5",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, NormalizeOrderDirection: true, NewlineBeforeLimit: true},
	},
	{
		name:     "normalize_order_direction: window function's ORDER BY inside OVER() is left untouched",
		input:    `select row_number() over (order by x) as rn from t`,
		expected: "select row_number() over (order by x) as rn from t",
		rules:    RulesConfig{NormalizeOrderDirection: true, OperatorSpacing: true},
	},
	{
		name:     "normalize_order_direction: real ORDER BY normalized alongside an untouched nested window ORDER BY",
		input:    `select id, row_number() over (order by x) as rn from t order by id, name`,
		expected: "SELECT id, row_number() OVER (ORDER BY x) AS rn\n  FROM t\n ORDER BY id ASC, name ASC",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, NormalizeOrderDirection: true, OperatorSpacing: true},
	},
	{
		name:     "normalize_order_direction: subquery's own ORDER BY still normalized (statement scope)",
		input:    `select id from (select id from t order by name) s`,
		expected: "SELECT id\n  FROM (\n    SELECT id\n      FROM t\n     ORDER BY name ASC\n  ) s",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, NormalizeOrderDirection: true, OperatorSpacing: true},
	},
	{
		name:     "cte_formatting: closing paren on its own line",
		input:    `with cte as (select id from users where active = true) select * from cte`,
		expected: "WITH cte AS (\n  SELECT id\n    FROM users\n   WHERE active = TRUE\n)\n\nSELECT *\n  FROM cte",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, NormalizeBoolean: true, CTEFormatting: true, OperatorSpacing: true},
	},
	{
		name:     "cte_formatting: multiple CTEs",
		input:    `with a as (select id from t), b as (select id from s) select * from a join b on a.id = b.id`,
		expected: "WITH a AS (\n  SELECT id\n    FROM t\n)\n\n,b AS (\n  SELECT id\n    FROM s\n)\n\nSELECT *\n  FROM a\n  JOIN b\n    ON a.id = b.id",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, CTEFormatting: true, NewlineBeforeJoin: true, NewlineBeforeOn: true, OperatorSpacing: true},
	},
	{
		name:     "leading_comma_cte: comma moves to start of next CTE line",
		input:    `with a as (select id from t), b as (select name from s) select * from a, b`,
		expected: "WITH a AS (\n  SELECT id\n    FROM t\n)\n\n,b AS (\n  SELECT name\n    FROM s\n)\n\nSELECT *\n  FROM a, b",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, CTEFormatting: true, LeadingCommaCTE: true, OperatorSpacing: true},
	},
	       {
		       name: "newline_before_and_or: AND not injected outside WHERE (SELECT clause)",
		       input: `select id, case when a = 1 and b = 2 then 'y' else 'n' end from users where c = 3`,
		       expected: "SELECT id, CASE WHEN a = 1 AND b = 2 THEN 'y' ELSE 'n' END FROM users WHERE c = 3",
		       rules: RulesConfig{UppercaseKeywords: true, NewlineBeforeAndOr: true, OperatorSpacing: true},
	       },
	{
		name:     "remove_redundant_parens: simple WHERE condition",
		input:    `select id from users where (id = 1)`,
		expected: "SELECT id FROM users WHERE id = 1",
		rules:    RulesConfig{UppercaseKeywords: true, RemoveRedundantParens: true, OperatorSpacing: true},
	},
	{
		name:     "remove_redundant_parens: multiple AND conditions each wrapped",
		input:    `select id from users where (a = 1) and (b = 2)`,
		expected: "SELECT id FROM users WHERE a = 1 AND b = 2",
		rules:    RulesConfig{UppercaseKeywords: true, RemoveRedundantParens: true, OperatorSpacing: true},
	},
	{
		name:     "remove_redundant_parens: preserves function call parens",
		input:    `select count(id) from users where upper(name) = 'ALICE'`,
		expected: "SELECT count(id) FROM users WHERE upper(name) = 'ALICE'",
		rules:    RulesConfig{UppercaseKeywords: true, RemoveRedundantParens: true, OperatorSpacing: true},
	},
	{
		name:     "remove_redundant_parens: preserves subquery parens",
		input:    `select id from users where id in (select id from admins)`,
		expected: "SELECT id FROM users WHERE id IN (SELECT id FROM admins)",
		rules:    RulesConfig{UppercaseKeywords: true, RemoveRedundantParens: true, OperatorSpacing: true},
	},
	{
		name:     "uppercase IN keyword",
		input:    `select id from users where id in (1, 2, 3)`,
		expected: "SELECT id FROM users WHERE id IN (1, 2, 3)",
		rules:    RulesConfig{UppercaseKeywords: true},
	},
	{
		name:     "newline_before_set_op: UNION on its own line (flat path)",
		input:    `select id from t union select id from s`,
		expected: "SELECT id FROM t\nUNION\nSELECT id FROM s",
		rules:    RulesConfig{UppercaseKeywords: true, NewlineBeforeSetOp: true},
	},
	{
		name:     "newline_before_set_op: UNION ALL on its own line",
		input:    `select id from t union all select id from s`,
		expected: "SELECT id FROM t\nUNION ALL\nSELECT id FROM s",
		rules:    RulesConfig{UppercaseKeywords: true, NewlineBeforeSetOp: true},
	},
	{
		name:     "newline_before_set_op: disabled keeps UNION inline",
		input:    `select id from t union select id from s`,
		expected: "SELECT id FROM t UNION SELECT id FROM s",
		rules:    RulesConfig{UppercaseKeywords: true, NewlineBeforeSetOp: false},
	},
	{
		name:     "indent_subquery: FROM clause subquery",
		input:    `select * from (select id from users)`,
		expected: "SELECT * FROM (\n  SELECT id FROM users\n)",
		rules:    RulesConfig{UppercaseKeywords: true, IndentSubquery: true},
	},
	{
		name:     "indent_subquery: WHERE IN subquery",
		input:    `select id from users where id in (select id from admins)`,
		expected: "SELECT id FROM users WHERE id IN (\n  SELECT id FROM admins\n)",
		rules:    RulesConfig{UppercaseKeywords: true, IndentSubquery: true},
	},
	{
		name:     "indent_subquery: nested subqueries get extra indentation per level",
		input:    `select * from (select id from (select id from base) as t)`,
		expected: "SELECT * FROM (\n  SELECT id FROM (\n    SELECT id FROM base\n  ) AS t\n)",
		rules:    RulesConfig{UppercaseKeywords: true, IndentSubquery: true},
	},
	{
		name:     "indent_subquery: function call parens unchanged",
		input:    `select count(id) from users`,
		expected: "SELECT count(id) FROM users",
		rules:    RulesConfig{UppercaseKeywords: true, IndentSubquery: true},
	},
	{
		name:     "newline_before_group_by: places GROUP BY on its own line",
		input:    `select id, count(*) from users group by id`,
		expected: "SELECT id, count(*) FROM users\nGROUP BY id",
		rules:    RulesConfig{UppercaseKeywords: true, NewlineBeforeGroupBy: true},
	},
	{
		name:     "newline_before_group_by: no extra newline when already on new line",
		input:    "select id from t\ngroup by id",
		expected: "SELECT id FROM t\nGROUP BY id",
		rules:    RulesConfig{UppercaseKeywords: true, NewlineBeforeGroupBy: true},
	},
	{
		name:     "newline_before_order_by: places ORDER BY on its own line",
		input:    `select id from users order by id`,
		expected: "SELECT id FROM users\nORDER BY id",
		rules:    RulesConfig{UppercaseKeywords: true, NewlineBeforeOrderBy: true},
	},
	{
		name:     "newline_before_having: places HAVING on its own line",
		input:    `select id, count(*) from users group by id having count(*) > 1`,
		expected: "SELECT id, count(*) FROM users GROUP BY id\nHAVING count(*) > 1",
		rules:    RulesConfig{UppercaseKeywords: true, NewlineBeforeHaving: true, OperatorSpacing: true},
	},
	{
		name:     "inline_override: simple single-table query stays on one line",
		input:    "select id from t where x = 1 group by id having id > 1",
		expected: "SELECT id FROM t WHERE x = 1 GROUP BY id HAVING id > 1",
		rules:    RulesConfig{UppercaseKeywords: true, NewlineBeforeGroupBy: true, NewlineBeforeHaving: true, OperatorSpacing: true, InlineOverride: true},
	},
	{
		name:     "inline_override: query with JOIN is not inlined",
		input:    "select id from a join b on a_id = b_id group by id",
		expected: "SELECT id FROM a JOIN b ON a_id = b_id\nGROUP BY id",
		rules:    RulesConfig{UppercaseKeywords: true, NewlineBeforeGroupBy: true, OperatorSpacing: true, InlineOverride: true},
	},
	{
		name:     "inline_override: collapses simple subquery content for indent_subquery",
		input:    "select * from (select id from t where x = 1 group by id) as sub",
		expected: "SELECT * FROM (\n  SELECT id FROM t WHERE x = 1 GROUP BY id\n) AS sub",
		rules:    RulesConfig{UppercaseKeywords: true, NewlineBeforeGroupBy: true, IndentSubquery: true, OperatorSpacing: true, InlineOverride: true},
	},
	{
		name:  "inline_override: long query stays multi-line with aligned formatting",
		input: "select a, b, c, d, e, f, g, h, i from t where alpha = 1 and beta = 2 and gamma = 3 and delta = 4 and epsilon = 5 group by a, b, c, d, e, f, g, h, i",
		// collapsed would be ~150 chars, over the 120-char threshold
		expected: "SELECT a, b, c, d, e, f, g, h, i\n  FROM t\n WHERE alpha = 1\n   AND beta = 2\n   AND gamma = 3\n   AND delta = 4\n   AND epsilon = 5\n GROUP BY a, b, c, d, e, f, g, h, i",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, NewlineBeforeAndOr: true, OperatorSpacing: true, InlineOverride: true},
	},
	{
		name:     "newline_before_and_or: AND/OR in a JOIN's ON condition break under the ON",
		input:    `select o.id from orders o join customers c on o.cust_id = c.id and o.region = c.region left join regions r on r.id = c.region or r.id = 0 where o.total > 10 and c.vip = 1`,
		expected: "SELECT o.id\n  FROM orders AS o\n  JOIN customers AS c\n    ON o.cust_id = c.id\n   AND o.region = c.region\n  LEFT JOIN regions AS r\n    ON r.id = c.region\n    OR r.id = 0\n WHERE o.total > 10\n   AND c.vip = 1",
		rules:    joinRules,
	},
	{
		name:     "newline_before_and_or: AND/OR in a JOIN's ON condition break under the ON (aligned select list)",
		input:    `select o.id from orders o join customers c on o.cust_id = c.id and o.region = c.region where o.total > 10`,
		expected: "SELECT o.id\n  FROM orders AS o\n  JOIN customers AS c\n    ON o.cust_id = c.id\n   AND o.region = c.region\n WHERE o.total > 10",
		rules:    withSelectList(joinRules),
	},
	{
		name:     "newline_before_and_or: an ON condition in parentheses stays on one line",
		input:    `select a from t join u on (t.id = u.id and t.x = u.x)`,
		expected: "SELECT a\n  FROM t\n  JOIN u\n    ON (t.id = u.id AND t.x = u.x)",
		rules:    joinRules,
	},
	{
		name:     "newline_before_and_or: the AND of BETWEEN doesn't break in WHERE",
		input:    `select a from t where x between 1 and 2 and y = 3`,
		expected: "select a\n  from t\n where x between 1 and 2\n   and y = 3",
		rules:    RulesConfig{AlignClauses: true, OperatorSpacing: true, NewlineBeforeAndOr: true},
	},
	{
		name:     "newline_before_and_or: the AND of BETWEEN doesn't break in ON",
		input:    `select a from t join u on u.d between t.s and t.e and u.id = t.id`,
		expected: "select a\n  from t\n  join u\n    on u.d between t.s and t.e\n   and u.id = t.id",
		rules:    RulesConfig{AlignClauses: true, OperatorSpacing: true, NewlineBeforeJoin: true, NewlineBeforeOn: true, NewlineBeforeAndOr: true},
	},
	{
		name:     "newline_before_and_or: ON's ANDs stay inline when ON isn't on its own line",
		input:    `select a from t join u on t.id = u.id and t.x = u.x where b = 1 and c = 2`,
		expected: "select a\n  from t\n  join u on t.id = u.id and t.x = u.x\n where b = 1\n   and c = 2",
		rules:    RulesConfig{AlignClauses: true, OperatorSpacing: true, NewlineBeforeJoin: true, NewlineBeforeAndOr: true},
	},
	{
		name:     "newline_before_and_or: ON's ANDs break in the single-line renderer too",
		input:    `select a from t join u on t.id = u.id and t.x = u.x where b = 1 and c = 2`,
		expected: "select a from t\njoin u\n    on t.id = u.id\n   and t.x = u.x where b = 1\n   and c = 2",
		rules:    RulesConfig{OperatorSpacing: true, NewlineBeforeJoin: true, NewlineBeforeOn: true, NewlineBeforeAndOr: true},
	},
	{
		name:     "inline_override: each statement in a multi-statement file is inlined on its own",
		input:    "select a from t where x = 1; select b from u where y = 2",
		expected: "SELECT a FROM t WHERE x = 1\n;\nSELECT b FROM u WHERE y = 2",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true, InlineOverride: true},
	},
	{
		name:     "inline_override: inlined statements keep blank lines between them",
		input:    "select a from t where x = 1; select b from u where y = 2",
		expected: "SELECT a FROM t WHERE x = 1\n;\n\nSELECT b FROM u WHERE y = 2",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true, BlankLinesBetweenStatements: true, InlineOverride: true},
	},
	{
		name:     "inline_override: a JOIN in one statement doesn't stop the others from being inlined",
		input:    "select a from t; select a from t join u on t.id = u.id; select b from u",
		expected: "SELECT a FROM t\n;\nSELECT a\n  FROM t JOIN u ON t.id = u.id\n;\nSELECT b FROM u",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true, InlineOverride: true},
	},
	{
		name:     "inline_override: a long statement doesn't stop the others from being inlined",
		input:    "select a from t where x = 1; select a, b, c, d, e, f, g, h, i from t where alpha = 1 and beta = 2 and gamma = 3 and delta = 4 and epsilon = 5 group by a, b, c, d, e, f, g, h, i",
		expected: "SELECT a FROM t WHERE x = 1\n;\nSELECT a, b, c, d, e, f, g, h, i\n  FROM t\n WHERE alpha = 1\n   AND beta = 2\n   AND gamma = 3\n   AND delta = 4\n   AND epsilon = 5\n GROUP BY a, b, c, d, e, f, g, h, i",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, NewlineBeforeAndOr: true, OperatorSpacing: true, InlineOverride: true},
	},
	{
		name:     "inline_override: a FROM subquery is inlined without a space inside the parens",
		input:    "select a from (select b from t) s",
		expected: "SELECT a FROM (SELECT b FROM t) s",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true, InlineOverride: true},
	},
	{
		name:     "inline_override: an IN subquery is inlined without a space inside the parens",
		input:    "select * from t where id in (select id from u)",
		expected: "SELECT * FROM t WHERE id IN (SELECT id FROM u)",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true, InlineOverride: true},
	},
	{
		name:     "inline_override: the semicolon stays on its own line",
		input:    "select a from t where x = 1",
		expected: "SELECT a FROM t WHERE x = 1\n;",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true, TrailingSemicolon: true, InlineOverride: true},
	},
	{
		name:     "inline_override: whitespace inside a string literal is preserved",
		input:    "select 'a   b' from t where x = 1",
		expected: "SELECT 'a   b' FROM t WHERE x = 1",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true, InlineOverride: true},
	},
	{
		name:     "inline_override: a newline inside a string literal is preserved",
		input:    "select 'line1\nline2' from t where x = 1",
		expected: "SELECT 'line1\nline2' FROM t WHERE x = 1",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true, InlineOverride: true},
	},
	{
		name:     "inline_override: a CTE is not inlined",
		input:    "with a as (select id from t) select * from a",
		expected: "WITH a AS (\n  SELECT id\n    FROM t\n)\n\nSELECT *\n  FROM a",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true, CTEFormatting: true, InlineOverride: true},
	},
	{
		name:     "subquery: a FROM subquery is indented past its opening line, with the closing paren on its own line",
		input:    `select s.a from (select a, b from t where b > 1) s where s.a = 2`,
		expected: "SELECT s.a\n  FROM (\n    SELECT a, b\n      FROM t\n     WHERE b > 1\n  ) AS s\n WHERE s.a = 2",
		rules:    subqueryRules,
	},
	{
		name:     "subquery: an IN subquery is indented past its opening line",
		input:    `select * from t where id in (select id from u where u.x = 1) and y = 2`,
		expected: "SELECT *\n  FROM t\n WHERE id IN (\n   SELECT id\n     FROM u\n    WHERE u.x = 1\n ) AND y = 2",
		rules:    subqueryRules,
	},
	{
		name:     "subquery: a scalar subquery in the select list is indented",
		input:    `select a, (select max(b) from u where u.id = t.id) mb from t`,
		expected: "SELECT a, (\n  SELECT max(b)\n    FROM u\n   WHERE u.id = t.id\n) AS mb\n  FROM t",
		rules:    subqueryRules,
	},
	{
		name:     "subquery: nested subqueries are indented one level per subquery",
		input:    `select a from (select a from (select a from t where a > 0) i where a < 9) o`,
		expected: "SELECT a\n  FROM (\n    SELECT a\n      FROM (\n        SELECT a\n          FROM t\n         WHERE a > 0\n      ) AS i\n     WHERE a < 9\n  ) AS o",
		rules:    subqueryRules,
	},
	{
		name:     "subquery: a one-line subquery stays inline when indent_subquery is off",
		input:    `select a from (select b from t) s`,
		expected: "select a from (select b from t) s",
		rules:    RulesConfig{OperatorSpacing: true},
	},
	{
		name:     "subquery: parens and SELECT inside a string literal are untouched",
		input:    `select '(select x from y)' a from t where b > 1`,
		expected: "SELECT '(select x from y)' AS a\n  FROM t\n WHERE b > 1",
		rules:    subqueryRules,
	},
	{
		name:     "remove_redundant_parens: preserves precedence-changing parens",
		input:    `select id from users where (a = 1 or b = 2) and c = 3`,
		expected: "SELECT id FROM users WHERE (a = 1 OR b = 2) AND c = 3",
		rules:    RulesConfig{UppercaseKeywords: true, RemoveRedundantParens: true, OperatorSpacing: true},
	},
	{
		name:     "remove_redundant_parens: ON clause",
		input:    `select id from a join b on (a_id = b_id)`,
		expected: "SELECT id FROM a JOIN b ON a_id = b_id",
		rules:    RulesConfig{UppercaseKeywords: true, RemoveRedundantParens: true, OperatorSpacing: true},
	},
	{
		name:     "select_list_function_call: function call with alias not split across items",
		input:    `select customer_id, customer_name, customer_group, max(signup_date) signup_date from t`,
		expected: "SELECT customer_id,\n       customer_name,\n       customer_group,\n       max(signup_date) signup_date\n  FROM t",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, FormatSelectList: true, OperatorSpacing: true},
	},
	{
		name:     "format_select_list: function call with alias not split across items (select-list-only path)",
		input:    `select customer_id, customer_name, customer_group, max(signup_date) signup_date from t`,
		expected: "select customer_id,\n       customer_name,\n       customer_group,\n       max(signup_date) signup_date\nfrom t",
		rules:    RulesConfig{FormatSelectList: true, OperatorSpacing: true},
	},
	{
		name:     "select_list_function_call: qualified columns not split across items",
		input:    `select a.id, a.name, b.id, b.name from a join b on a.id = b.id`,
		expected: "SELECT a.id,\n       a.name,\n       b.id,\n       b.name\n  FROM a JOIN b ON a.id = b.id",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, FormatSelectList: true, OperatorSpacing: true},
	},
	{
		name:     "join_on: function calls in ON clause stay on one line",
		input:    `select id from t join s on coalesce(t.id, 0) = coalesce(s.id, 0)`,
		expected: "SELECT id FROM t JOIN s ON coalesce(t.id, 0) = coalesce(s.id, 0)",
		rules:    RulesConfig{UppercaseKeywords: true, OperatorSpacing: true},
	},
	{
		name:     "where: function calls in WHERE clause stay on one line",
		input:    `select id from t where round(amount, 2) > 10 and datediff('day', a, b) < 5`,
		expected: "SELECT id\n  FROM t\n WHERE round(amount, 2) > 10 AND datediff('day', a, b) < 5",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true},
	},
	{
		name:     "group_by: function calls in GROUP BY stay on one line",
		input:    `select id from t group by date_trunc('month', signup_date), coalesce(region, 'unknown')`,
		expected: "SELECT id\n  FROM t\n GROUP BY date_trunc('month', signup_date), coalesce(region, 'unknown')",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true},
	},
	{
		name:     "having: function calls in HAVING stay on one line",
		input:    `select id from t having sum(coalesce(amount, 0)) > 100`,
		expected: "SELECT id\n  FROM t\n HAVING sum(coalesce(amount, 0)) > 100",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true},
	},
	{
		name:     "order_by: function calls in ORDER BY stay on one line",
		input:    `select id from t order by upper(name), round(score, 1) desc`,
		expected: "SELECT id\n  FROM t\n ORDER BY upper(name), round(score, 1) DESC",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true},
	},
	{
		name:     "qualify: ORDER BY inside window OVER() clause is not a clause boundary",
		input:    `select id from t qualify row_number() over (partition by coalesce(a,b) order by c) = 1`,
		expected: "SELECT id\n  FROM t\n QUALIFY row_number() OVER (PARTITION BY coalesce(a, b) ORDER BY c) = 1",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true},
	},
	{
		name:     "format_select_list: window function with ORDER BY inside OVER() not split as separate items",
		input:    `select row_number() over (order by x), y, z, w from t`,
		expected: "select row_number() over (order by x),\n       y,\n       z,\n       w\nfrom t",
		rules:    RulesConfig{FormatSelectList: true, OperatorSpacing: true},
	},
	{
		name:     "tokens_to_text: ORDER BY inside OVER() does not trigger newline_before_order_by",
		input:    `select id, row_number() over (order by x) as rn from t order by id`,
		expected: "SELECT id, row_number() OVER (ORDER BY x) AS rn FROM t\nORDER BY id",
		rules:    RulesConfig{UppercaseKeywords: true, NewlineBeforeOrderBy: true, OperatorSpacing: true},
	},
	{
		name:     "nested scope: subquery's own WHERE still breaks while its window function's ORDER BY stays inline",
		input:    `select id from (select id, row_number() over (order by x) as rn from t where coalesce(a,b) = 1) s where s.rn = 1`,
		expected: "SELECT id\n  FROM (\n    SELECT id, row_number() OVER (ORDER BY x) AS rn\n      FROM t\n     WHERE coalesce(a, b) = 1\n  ) s\n WHERE s.rn = 1",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true},
	},
	{
		name:     "create_table_as: DDL keywords uppercased and body separated onto its own indented line",
		input:    `create or replace temporary table foo as select id from t`,
		expected: "CREATE OR REPLACE TEMPORARY TABLE foo AS\n  SELECT id\n    FROM t",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true},
	},
	{
		name:     "create_table_as: WITH cte body separated and indented under the DDL header",
		input:    `create table foo as with a as (select id from t) select * from a`,
		expected: "CREATE TABLE foo AS\n  WITH a AS (\n    SELECT id\n      FROM t\n  )\n\n  SELECT *\n    FROM a",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true, CTEFormatting: true},
	},
	{
		name:     "create_table_as: indentation stops at the trailing semicolon",
		input:    `create table foo as select id from t`,
		expected: "CREATE TABLE foo AS\n  SELECT id\n    FROM t\n;",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true, TrailingSemicolon: true},
	},
	{
		name:     "create_table_as: other statements in the same script are untouched",
		input:    `select id from other; create table foo as select id from t; select id from foo`,
		expected: "SELECT id\n  FROM other\n;\n\nCREATE TABLE foo AS\n  SELECT id\n    FROM t\n;\n\nSELECT id\n  FROM foo",
		rules:    RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true, BlankLinesBetweenStatements: true},
	},
	{
		name:     "require_explicit_as: :: cast is not an alias, trailing alias gets AS",
		input:    `select x::int y from t`,
		expected: "select x::int AS y from t",
		rules:    RulesConfig{RequireExplicitAS: true, OperatorSpacing: true},
	},
	{
		name:     "require_explicit_as: :: cast without alias untouched",
		input:    `select x::int from t`,
		expected: "select x::int from t",
		rules:    RulesConfig{RequireExplicitAS: true, OperatorSpacing: true},
	},
	{
		name:     "require_explicit_as: : semi-structured path is not an alias, trailing alias gets AS",
		input:    `select x:foo y from t`,
		expected: "select x:foo AS y from t",
		rules:    RulesConfig{RequireExplicitAS: true, OperatorSpacing: true},
	},
	{
		name:     "require_explicit_as: || concatenation is not an alias, trailing alias gets AS",
		input:    `select a || b full_name from t`,
		expected: "select a || b AS full_name from t",
		rules:    RulesConfig{RequireExplicitAS: true, OperatorSpacing: true},
	},
	{
		name:     "operator_spacing: object key colon and bind-variable colon are not merged into a :: cast",
		input:    `select {'k': :v} obj from t`,
		expected: "select { 'k': :v } obj from t",
		rules:    RulesConfig{OperatorSpacing: true},
	},
	{
		name:     "operator_spacing: object key colon and bind-variable colon are not merged into a :: cast (aligned)",
		input:    `select {'k': :v} obj from t`,
		expected: "select { 'k': :v } obj\n  from t",
		rules:    RulesConfig{OperatorSpacing: true, AlignClauses: true},
	},
	{
		name:     "operator_spacing: bind variable after a comparison operator keeps its leading space",
		input:    `select * from t where x = :v and y > :w`,
		expected: "select * from t where x = :v and y > :w",
		rules:    RulesConfig{OperatorSpacing: true},
	},
	{
		name:     "operator_spacing: bind variable after a comparison operator keeps its leading space (aligned)",
		input:    `select * from t where x = :v and y > :w`,
		expected: "select *\n  from t\n where x = :v and y > :w",
		rules:    RulesConfig{OperatorSpacing: true, AlignClauses: true},
	},
	{
		name:     "operator_spacing: cast of a bind variable stays tight",
		input:    `select :v :: int from t`,
		expected: "select :v::int from t",
		rules:    RulesConfig{OperatorSpacing: true},
	},
	{
		name:     "operator_spacing: subscripts are tight and array literals unpadded",
		input:    `select arr [ 0 ], v [ 'k' ], m[0] [1], f(x) [0], a[0]::int, [ 1, 2 ] from t where b = [1]`,
		expected: "select arr[0], v['k'], m[0][1], f(x)[0], a[0]::int, [1, 2] from t where b = [1]",
		rules:    RulesConfig{OperatorSpacing: true},
	},
	{
		name:     "operator_spacing: subscripts are tight and array literals unpadded (aligned)",
		input:    `select arr [ 0 ], v [ 'k' ], m[0] [1], f(x) [0], a[0]::int, [ 1, 2 ] from t where b = [1]`,
		expected: "select arr[0], v['k'], m[0][1], f(x)[0], a[0]::int, [1, 2]\n  from t\n where b = [1]",
		rules:    RulesConfig{OperatorSpacing: true, AlignClauses: true},
	},
	{
		name:     "comments: own-line comment before a statement passes through",
		input:    "-- leading comment\nselect a from t",
		expected: "-- leading comment\nselect a\n  from t",
		rules:    RulesConfig{OperatorSpacing: true, AlignClauses: true},
	},
	{
		name:     "comments: own-line comment passes through in the single-line renderer",
		input:    "-- leading comment\nselect a from t",
		expected: "-- leading comment\nselect a from t",
		rules:    RulesConfig{OperatorSpacing: true},
	},
	{
		name:     "comments: inline block comment stays before its token",
		input:    `select a, /* inline */ b from t`,
		expected: "select a, /* inline */ b from t",
		rules:    RulesConfig{OperatorSpacing: true},
	},
	{
		name:     "comments: inline block comment stays before its token in a vertical select list",
		input:    `select a, /* inline */ b, c, d from t`,
		expected: "SELECT a,\n       /* inline */ b,\n       c,\n       d\n  FROM t",
		rules:    RulesConfig{OperatorSpacing: true, AlignClauses: true, FormatSelectList: true, UppercaseKeywords: true},
	},
	{
		name:     "comments: own-line comment between select items is indented to the item",
		input:    "select a,\n  -- between items\n  b, c, d from t",
		expected: "SELECT a,\n       -- between items\n       b,\n       c,\n       d\n  FROM t",
		rules:    RulesConfig{OperatorSpacing: true, AlignClauses: true, FormatSelectList: true, UppercaseKeywords: true},
	},
	{
		name:     "comments: own-line comment breaks the line when its token is mid-line",
		input:    "select a,\n-- between\nb from t",
		expected: "select a,\n          -- between\n          b from t",
		rules:    RulesConfig{OperatorSpacing: true},
	},
	{
		name:     "comments: multi-line block comment passes through verbatim",
		input:    "/* header\n   second line */\nselect a from t",
		expected: "/* header\n   second line */\nselect a\n  from t",
		rules:    RulesConfig{OperatorSpacing: true, AlignClauses: true},
	},
	{
		name:     "comments: own-line comment between statements stays with the next statement",
		input:    "select a from t;\n-- next\nselect b from u",
		expected: "SELECT a\n  FROM t\n;\n\n-- next\nSELECT b\n  FROM u",
		rules:    RulesConfig{OperatorSpacing: true, AlignClauses: true, UppercaseKeywords: true, BlankLinesBetweenStatements: true},
	},
	{
		name:     "comments: comment at end of input passes through",
		input:    "select a from t;\n-- end",
		expected: "SELECT a\n  FROM t\n;\n-- end",
		rules:    RulesConfig{OperatorSpacing: true, AlignClauses: true, UppercaseKeywords: true},
	},
	{
		name:     "comments: keywords and semicolons inside a comment are untouched",
		input:    "-- select x; from y order by z\nselect a from t order by a",
		expected: "-- select x; from y order by z\nSELECT a\n  FROM t\n ORDER BY a ASC\n;",
		rules:    RulesConfig{OperatorSpacing: true, AlignClauses: true, FormatSelectList: true, UppercaseKeywords: true, TrailingSemicolon: true, NormalizeOrderDirection: true},
	},
	{
		name:     "identifier_case: upper recases bare identifiers, including keyword-named columns, but not quoted names",
		input:    `select My_Col, t.Col c2, range, "Quoted" q from Db.Sch.Tbl tx where Tx.Id = 1`,
		expected: `select MY_COL, T.COL C2, RANGE, "Quoted" Q from DB.SCH.TBL TX where TX.ID = 1`,
		rules:    RulesConfig{OperatorSpacing: true, IdentifierCase: "upper"},
	},
	{
		name:     "identifier_case: lower recases bare identifiers, including keyword-named columns, but not quoted names",
		input:    `select My_Col, t.Col c2, RANGE, "Quoted" q from Db.Sch.Tbl tx where Tx.Id = 1`,
		expected: `select my_col, t.col c2, range, "Quoted" q from db.sch.tbl tx where tx.id = 1`,
		rules:    RulesConfig{OperatorSpacing: true, IdentifierCase: "lower"},
	},
	{
		name:     "identifier_case: preserve leaves identifiers as written",
		input:    `select My_Col from Db.Sch.Tbl`,
		expected: `select My_Col from Db.Sch.Tbl`,
		rules:    RulesConfig{OperatorSpacing: true, IdentifierCase: "preserve"},
	},
	{
		name:     "identifier_case: function names are left to uppercase_functions, qualifiers are recased",
		input:    `select My_Udf(X), Sum(A) Total, Db.Sch.Fn(1) from T`,
		expected: `select My_Udf(x), Sum(a) total, db.sch.Fn(1) from t`,
		rules:    RulesConfig{OperatorSpacing: true, IdentifierCase: "lower"},
	},
	{
		name:     "identifier_case: DDL object and column names are recased",
		input:    `create table My_Tbl (Col_A int)`,
		expected: `create table MY_TBL(COL_A int)`,
		rules:    RulesConfig{OperatorSpacing: true, IdentifierCase: "upper"},
	},
	{
		name:     "identifier_case: procedure and function names in CALL and CREATE FUNCTION are left alone",
		input:    `call My_Proc(X); create function My_Fn(X int) returns int as 'X + 1'`,
		expected: "call My_Proc(x)\n;\ncreate function My_Fn(x int) returns int as 'X + 1'",
		rules:    RulesConfig{OperatorSpacing: true, IdentifierCase: "lower"},
	},
	{
		name:     "identifier_case: the PIVOT aggregate is a function name",
		input:    `select a from T pivot (Sum(Amt) for Mon in ('JAN')) P`,
		expected: `select a from t pivot (Sum(amt) for mon in ('JAN')) p`,
		rules:    RulesConfig{OperatorSpacing: true, IdentifierCase: "lower"},
	},
	{
		name:     "identifier_case: strings and literals are untouched",
		input:    `select 'Mixed Str', True, Null from T`,
		expected: `select 'Mixed Str', True, Null from t`,
		rules:    RulesConfig{OperatorSpacing: true, IdentifierCase: "lower"},
	},
	{
		name:     "identifier_case: combined with uppercase_keywords and uppercase_functions, identifiers follow identifier_case",
		input:    `select My_Udf(X) from T where X in (1)`,
		expected: `SELECT MY_UDF(x) FROM t WHERE x IN (1)`,
		rules:    RulesConfig{OperatorSpacing: true, UppercaseKeywords: true, UppercaseFunctions: true, IdentifierCase: "lower"},
	},
	{
		name:     "identifier_case: a statement the grammar can't parse is left as written, later ones are recased",
		input:    `select count(*) from T Tx Ty; select A from B`, // two aliases: invalid
		expected: "select count(*) from T Tx Ty\n;\nselect a from b",
		rules:    RulesConfig{OperatorSpacing: true, IdentifierCase: "lower"},
	},
	{
		name:     "operator_spacing: positional bind variables are spaced like any value",
		input:    `select * from t where a = ? and b in (?, ?)`,
		expected: "select * from t where a = ? and b in (?, ?)",
		rules:    RulesConfig{OperatorSpacing: true},
	},
	{
		name:     "operator_spacing: positional column references stay tight",
		input:    `select $1, t.$2 from t`,
		expected: "select $1, t.$2 from t",
		rules:    RulesConfig{OperatorSpacing: true},
	},
	{
		name:     "require_explicit_as: CTAS after another statement gets no AS between DDL keywords",
		input:    `select 1; create or replace temporary table foo as select id from t`,
		expected: "SELECT 1\n;\n\nCREATE OR REPLACE TEMPORARY TABLE foo AS\n  SELECT id\n    FROM t",
		rules:    RulesConfig{RequireExplicitAS: true, UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true, BlankLinesBetweenStatements: true},
	},
}

func TestStripTrailingWhitespace(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{"line one   \nline two\t\nline three", "line one\nline two\nline three"},
		{"no trailing whitespace", "no trailing whitespace"},
		{"  leading spaces", "  leading spaces"},
		{"mixed   \n  indented   \nclean", "mixed\n  indented\nclean"},
	}
	for _, tc := range cases {
		got := stripTrailingWhitespace(tc.input)
		if got != tc.expected {
			t.Errorf("stripTrailingWhitespace(%q) = %q, want %q", tc.input, got, tc.expected)
		}
	}
}

func TestFormatSQL(t *testing.T) {
		       for _, tc := range testCases {
			       t.Run(tc.name, func(t *testing.T) {
				       cfg := &Config{Rules: tc.rules}
				       output := FormatSQLWithConfig(tc.input, cfg)
			       if !tc.rules.TrailingNewline {
				       output = strings.TrimSpace(output)
			       }
				       if output != tc.expected {
					       t.Errorf("unexpected format output\n--- got:\n%s\n--- want:\n%s", output, tc.expected)
				       }
			       })
		       }
}

// requireExplicitASCorpus is a broad sample of Snowflake syntax, each listing
// the implicit aliases it contains (each alias word must appear exactly once in
// the query). Every input must parse cleanly -- an unparseable statement is
// left untouched, so a case without aliases would pass vacuously. Enabling
// require_explicit_as must insert AS before exactly those aliases and change
// nothing else.
var requireExplicitASCorpus = []struct {
	input   string
	aliases []string
}{
	// IDENTIFIER(...) as a table source (#45; was in requireExplicitASUnparseable)
	{`select count(*) cnt from identifier('t') tx`, []string{"cnt", "tx"}},
	{`select count(*) cnt from identifier(:t) tx`, []string{"cnt", "tx"}},
	// plain columns and tables
	{`select a col_a, b as col_b from t`, []string{"col_a"}},
	{`select t.a ta from t`, []string{"ta"}},
	{`select t.* from t`, nil},
	{`select a from db.sch.t tx`, []string{"tx"}},
	{`select a ca, c cd from t1 e1 join t2 f2 on e1.id = f2.id`, []string{"ca", "cd", "e1", "f2"}},
	{`select a from t1 x1, t2 y2`, []string{"x1", "y2"}},
	{`select true tr, null nl, 'it''s' st, -1 neg from t`, []string{"tr", "nl", "st", "neg"}},
	{`select a from t where a = 1; select b cb from s`, []string{"cb"}},
	// functions, casts, operators
	{`select cast(x as int) ci from t`, []string{"ci"}},
	{`select try_cast(x as int) tc from t`, []string{"tc"}},
	{`select date_trunc('month', d) mo from t`, []string{"mo"}},
	{`select count(distinct x) n from t`, []string{"n"}},
	{`select iff(a > 0, 'pos', 'neg') lbl from t`, []string{"lbl"}},
	{`select a::varchar(10) vs from t`, []string{"vs"}},
	{`select current_timestamp ts from t`, []string{"ts"}},
	{`select a collate 'en-ci' col from t`, []string{"col"}},
	{`select current_date + interval '1 day' tomorrow from t`, []string{"tomorrow"}},
	{`select distinct a da from t`, []string{"da"}},
	{`select top 10 a from t`, nil},
	// windows and aggregates
	{`select count(*) over () cnt from t`, []string{"cnt"}},
	{`select listagg(a, ',') within group (order by a) la from t`, []string{"la"}},
	{`select first_value(a) ignore nulls over (order by b) fv from t`, []string{"fv"}},
	{`select a from t qualify row_number() over (partition by a order by b) = 1`, nil},
	// predicates
	{`select a from t where x between 1 and 2 and y is not null and z in (1, 2)`, nil},
	{`select a from t where exists (select 1 from s where s.id = t.id)`, nil},
	{`select a from t where a is distinct from b`, nil},
	// bind variables
	{`select {'k': :v} obj from t`, []string{"obj"}},
	{`select * from t tx where x = :v and y = ? and z = :1`, []string{"tx"}},
	{`select iff(:flag, 1, 0) fl, :p::int pi from t`, []string{"fl", "pi"}},
	{`update t set a = :a where id = ?`, nil},
	// window frames
	{`select sum(a) over (order by b rows between unbounded preceding and current row) running from t`, []string{"running"}},
	{`select avg(a) over (partition by c order by b rows between 2 preceding and 2 following) mavg from t tf`, []string{"mavg", "tf"}},
	{`select sum(a) over (order by b rows unbounded preceding) cum, count(*) over (order by ts range between interval '1 day' preceding and current row) per_day from t`, []string{"cum", "per_day"}},
	{`select range rg, preceding pr, unbounded ub from t`, []string{"rg", "pr", "ub"}},
	// subqueries and set operations
	{`select (select max(b) from s) mb, a from t`, []string{"mb"}},
	{`select a from (select a from t) sub`, []string{"sub"}},
	{`select a from t1 inner join (select a from t2) sq on t1.a = sq.a`, []string{"sq"}},
	{`select a from t union all select b from s`, nil},
	{`select a from t group by rollup (a) order by a nulls last limit 10 offset 5`, nil},
	// joins
	{`select a from t1 join t2 using (id)`, nil},
	{`select a from t1 natural join t2`, nil},
	{`select a from t1 cross join t2`, nil},
	{`select a from t1 left outer join t2 on t1.id = t2.id`, nil},
	{`select a from t1 left join t2 on t1.id = t2.id`, nil},
	{`select a from t1 right join t2 on t1.id = t2.id`, nil},
	{`select a from t1 lx left join t2 rx on lx.id = rx.id`, []string{"lx", "rx"}},
	{`select left(s, 2) l2, right(s, 1) r1 from t`, []string{"l2", "r1"}},
	// LEFT/RIGHT are only barred as FROM-clause table names/aliases, not columns
	{`select t.left lv, t.right rv from t`, []string{"lv", "rv"}},
	{`create table kw (left int, right int)`, nil},
	// table functions, sampling, pivots
	{`select f.value fval from t, lateral flatten(input => t.arr) f`, []string{"fval", "f"}},
	{`select seq4() sq4 from table(generator(rowcount => 10)) g`, []string{"sq4", "g"}},
	{`select a from t sample (10)`, nil},
	{`select a from t tablesample bernoulli (10)`, nil},
	{`select * exclude (b) from t`, nil},
	// DML and DDL
	{`insert into t2 (a) select a ia from t`, []string{"ia"}},
	{`update t set a = 1 where b = 2`, nil},
	{`create view v as select a va from t`, []string{"va"}},
	{`with c (x) as (select 1) select x from c`, nil},
	// object literals, arrays, subscripts
	{`select {'a': 1, 'b': x} obj from t`, []string{"obj"}},
	{`select {'k': [1, {'j': x}]} obj from t`, []string{"obj"}},
	{`select [1, 2] arr from t`, []string{"arr"}},
	{`select arr[0] first_item from t`, []string{"first_item"}},
	{`select v['k'] val from t`, []string{"val"}},
	{`select a[0]::int ai from t`, []string{"ai"}},
	{`select {'k': 1}, [1, 2], arr[0] from t`, nil},
	{`select {'k': v} obj from t`, []string{"obj"}},
	{`select 1; select x::int xi from t`, []string{"xi"}},
	// constructs added by the grammar upgrade
	{`select extract(year from d) yr, date_part(month from d) mo2 from t`, []string{"yr", "mo2"}},
	{`select a from t1 asof join t2 match_condition(t1.ts >= t2.ts) on t1.id = t2.id`, nil},
	{`select a from t1 left directed join t2 on t1.id = t2.id`, nil},
	{`select transform(arr, x -> x + 1) tr from t`, []string{"tr"}},
}

// requireExplicitASUnparseable are statements the grammar can't parse (a
// table with two aliases is invalid SQL, so these never will).
// require_explicit_as must leave them untouched rather than guess at
// aliases from an error-recovered parse tree. When a case here is valid
// Snowflake the grammar later supports, move it to requireExplicitASCorpus
// (as IDENTIFIER(...) in FROM was, #45).
var requireExplicitASUnparseable = []string{
	`select count(*) cnt from t tx ty`,
	`select count(*) cnt from t tx ty where a = :t`,
}

// TestRequireExplicitAS_Corpus checks that enabling require_explicit_as only
// inserts AS before each real alias, comparing against the same input
// formatted with the rule off so the test is independent of spacing rules.
func TestRequireExplicitAS_Corpus(t *testing.T) {
	for _, tc := range requireExplicitASCorpus {
		t.Run(tc.input, func(t *testing.T) {
			if _, _, syntaxErrors := lexAndParse(tc.input); syntaxErrors > 0 {
				t.Fatalf("corpus input must parse cleanly, got %d syntax error(s); move it to requireExplicitASUnparseable", syntaxErrors)
			}
			want := FormatSQLWithConfig(tc.input, &Config{Rules: RulesConfig{OperatorSpacing: true}})
			for _, alias := range tc.aliases {
				re := regexp.MustCompile(`(^|\s)` + regexp.QuoteMeta(alias) + `($|[\s,;)])`)
				loc := re.FindStringSubmatchIndex(want)
				if loc == nil {
					t.Fatalf("alias %q not found in rule-off output %q", alias, want)
				}
				at := loc[3] // end of the leading-whitespace group
				want = want[:at] + "AS " + want[at:]
			}
			got := FormatSQLWithConfig(tc.input, &Config{Rules: RulesConfig{OperatorSpacing: true, RequireExplicitAS: true}})
			if got != want {
				t.Errorf("unexpected format output\n--- got:\n%s\n--- want:\n%s", got, want)
			}
		})
	}
}

// TestRequireExplicitAS_UnparseableDoesNotStopLaterStatements checks that a
// statement the grammar can't parse doesn't keep AS out of the next one.
func TestRequireExplicitAS_UnparseableDoesNotStopLaterStatements(t *testing.T) {
	input := `select count(*) cnt from t tx ty; select a ca from t`
	without := FormatSQLWithConfig(input, &Config{Rules: RulesConfig{OperatorSpacing: true}})
	want := strings.Replace(without, " ca ", " AS ca ", 1)
	got := FormatSQLWithConfig(input, &Config{Rules: RulesConfig{OperatorSpacing: true, RequireExplicitAS: true}})
	if want == without || got != want {
		t.Errorf("unexpected format output\n--- got:\n%s\n--- want:\n%s", got, want)
	}
}

// TestRequireExplicitAS_UnparseableUntouched checks that statements the
// grammar can't parse are left exactly as they'd be with the rule off.
func TestRequireExplicitAS_UnparseableUntouched(t *testing.T) {
	for _, input := range requireExplicitASUnparseable {
		t.Run(input, func(t *testing.T) {
			want := FormatSQLWithConfig(input, &Config{Rules: RulesConfig{OperatorSpacing: true}})
			got := FormatSQLWithConfig(input, &Config{Rules: RulesConfig{OperatorSpacing: true, RequireExplicitAS: true}})
			if got != want {
				t.Errorf("unexpected format output\n--- got:\n%s\n--- want:\n%s", got, want)
			}
		})
	}
}

// TestStripQuotes_OnlyWhenSafe checks that strip_quotes removes quotes only
// when the bare name is the same identifier. Snowflake resolves an unquoted
// identifier as uppercase, so "USER_ID" and USER_ID are the same name, but a
// lowercase or mixed-case quoted name is case-sensitive, and names with
// spaces, symbols, escaped quotes, a leading digit, or that are keywords
// can't be written bare at all.
// https://docs.snowflake.com/en/sql-reference/identifiers-syntax
func TestStripQuotes_OnlyWhenSafe(t *testing.T) {
	for _, tc := range []struct{ quoted, want string }{
		{`"USER_ID"`, `USER_ID`},
		{`"_X1"`, `_X1`},
		{`"A$B"`, `A$B`},
		{`"user_id"`, `"user_id"`},
		{`"Mixed"`, `"Mixed"`},
		{`"1ABC"`, `"1ABC"`},
		{`"Display Name"`, `"Display Name"`},
		{`"A-B"`, `"A-B"`},
		{`"A@B"`, `"A@B"`},
		{`"a""b"`, `"a""b"`},
		{`"A""B"`, `"A""B"`},
		{`""""`, `""""`},
		{`"IT'S"`, `"IT'S"`},
		{`"ÉCOLE"`, `"ÉCOLE"`},
		{`"SELECT"`, `"SELECT"`},
		{`"FROM"`, `"FROM"`},
		// keyword-named identifiers stay quoted, even non-reserved ones Snowflake
		// would accept bare: the grammar can't say where each keyword is
		// allowed as a name, and keeping the quotes is always correct
		{`"RANGE"`, `"RANGE"`},
		{`"NAME"`, `"NAME"`},
		{`"USERS"`, `"USERS"`},
		{`"SCH"."My Tbl"."COL"`, `SCH."My Tbl".COL`},
	} {
		t.Run(tc.quoted, func(t *testing.T) {
			input := "select " + tc.quoted + " from t"
			want := "select " + tc.want + " from t"
			cfg := &Config{Rules: RulesConfig{StripQuotes: true}}
			if got := FormatSQLWithConfig(input, cfg); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
			// the guard accepts every strip the rule makes
			if got, err := Format(input, cfg); err != nil || got != want {
				t.Errorf("Format: got %q, %v; want %q", got, err, want)
			}
		})
	}
	t.Run("string literals are untouched", func(t *testing.T) {
		input := `select '"USER_ID"' from t`
		if got := FormatSQLWithConfig(input, &Config{Rules: RulesConfig{StripQuotes: true}}); got != input {
			t.Errorf("got %q, want %q", got, input)
		}
	})
}

// joinRules are the aligned-clause rules with the JOIN/ON/AND newline rules on.
var joinRules = RulesConfig{UppercaseKeywords: true, AlignClauses: true, OperatorSpacing: true, RequireExplicitAS: true, NewlineBeforeJoin: true, NewlineBeforeOn: true, NewlineBeforeAndOr: true}

func withSelectList(r RulesConfig) RulesConfig {
	r.FormatSelectList = true
	return r
}

// TestDefaultRules_JoinNewlinesOn checks that JOIN, ON and AND/OR break onto
// their own lines by default (#11).
func TestDefaultRules_JoinNewlinesOn(t *testing.T) {
	d := DefaultRules()
	if !d.NewlineBeforeJoin || !d.NewlineBeforeOn || !d.NewlineBeforeAndOr {
		t.Errorf("want newline_before_join, newline_before_on and newline_before_and_or on by default, got %+v", d)
	}
	got := FormatSQLWithConfig(`select a from t join u on t.id = u.id and t.x = u.x where b = 1 and c = 2`, nil)
	want := "SELECT a\n  FROM t\n  JOIN u\n    ON t.id = u.id\n   AND t.x = u.x\n WHERE b = 1\n   AND c = 2"
	if got != want {
		t.Errorf("formatting with no config\n--- got:\n%s\n--- want:\n%s", got, want)
	}
}

// subqueryRules are the default-config renderer rules, which break
// subqueries across lines.
var subqueryRules = RulesConfig{UppercaseKeywords: true, AlignClauses: true, FormatSelectList: true, OperatorSpacing: true, RequireExplicitAS: true}

// TestSubqueryIndentation_Idempotent checks that formatting already-formatted
// output changes nothing, so a subquery is never indented twice.
func TestSubqueryIndentation_Idempotent(t *testing.T) {
	for _, input := range []string{
		`select s.a from (select a, b from t where b > 1) s where s.a = 2`,
		`select * from t where id in (select id from u where u.x = 1) and y = 2`,
		`select a from (select a from (select a from t where a > 0) i where a < 9) o`,
		`with c as (select a from (select a from t where a > 0) i) select * from c`,
	} {
		t.Run(input, func(t *testing.T) {
			rules := subqueryRules
			rules.CTEFormatting = true
			cfg := &Config{Rules: rules}
			once := FormatSQLWithConfig(input, cfg)
			if twice := FormatSQLWithConfig(once, cfg); twice != once {
				t.Errorf("not idempotent\n--- once:\n%s\n--- twice:\n%s", once, twice)
			}
		})
	}
}

// guardRendererConfigs exercises each render path, since each one drops or
// keeps hidden-channel tokens (comments) in its own way.
var guardRendererConfigs = map[string]RulesConfig{
	"tokensToText":             {OperatorSpacing: true},
	"alignClausesOnly":         {OperatorSpacing: true, AlignClauses: true},
	"formatSelectListOnly":     {OperatorSpacing: true, FormatSelectList: true},
	"alignClausesAndSelectList": {OperatorSpacing: true, AlignClauses: true, FormatSelectList: true, UppercaseKeywords: true, RequireExplicitAS: true},
}

// TestFormat_RefusesUntokenizableInput checks that Format refuses input
// containing characters the lexer can't tokenize, rather than silently
// dropping them (as `?` once was), and names the character.
func TestFormat_RefusesUntokenizableInput(t *testing.T) {
	for _, tc := range []struct{ input, char string }{
		{"select a # b from t", "#"},
		{"select a \\ b from t", "\\"},
		{"select `a` from t", "`"},
	} {
		for name, rules := range guardRendererConfigs {
			t.Run(name+"/"+tc.input, func(t *testing.T) {
				out, err := Format(tc.input, &Config{Rules: rules})
				if err == nil {
					t.Fatalf("expected an error, got output %q", out)
				}
				if out != "" {
					t.Errorf("expected no output on error, got %q", out)
				}
				if !strings.Contains(err.Error(), tc.char) {
					t.Errorf("error %q doesn't name the character %q", err, tc.char)
				}
			})
		}
	}
}

// TestFormat_NeverLosesComments checks that every comment either survives
// formatting intact -- and on a line of its own when it's a line comment, so
// it can't comment out the SQL after it -- or Format refuses.
func TestFormat_NeverLosesComments(t *testing.T) {
	inputs := []string{
		"select a from t -- trailing comment",
		"-- leading comment\nselect a from t",
		"select a, /* inline */ b from t",
		"select a,\n  -- between items\n  b from t where x = 1 -- end",
		"select a // slash comment\nfrom t",
	}
	commentRe := regexp.MustCompile(`--[^\n]*|//[^\n]*|/\*[\s\S]*?\*/`)
	for _, input := range inputs {
		for name, rules := range guardRendererConfigs {
			t.Run(name+"/"+input, func(t *testing.T) {
				out, err := Format(input, &Config{Rules: rules})
				if err != nil {
					return // refusing is safe
				}
				for _, c := range commentRe.FindAllString(input, -1) {
					c = strings.TrimRight(c, " \t")
					i := strings.Index(out, c)
					if i == -1 {
						t.Fatalf("comment %q lost: %q", c, out)
					}
					if !strings.HasPrefix(c, "/*") {
						if rest := out[i+len(c):]; rest != "" && !strings.HasPrefix(rest, "\n") {
							t.Errorf("line comment %q not followed by a newline, so it comments out %q", c, rest)
						}
					}
				}
			})
		}
	}
}

// TestFormat_NoFalsePositives checks that Format accepts, and matches
// FormatSQLWithConfig on, every input the formatting tests treat as correct.
func TestFormat_NoFalsePositives(t *testing.T) {
	check := func(t *testing.T, input string, rules RulesConfig) {
		cfg := &Config{Rules: rules}
		out, err := Format(input, cfg)
		if err != nil {
			t.Fatalf("Format refused correct formatting: %v", err)
		}
		if want := FormatSQLWithConfig(input, cfg); out != want {
			t.Errorf("Format output differs from FormatSQLWithConfig\n--- got:\n%s\n--- want:\n%s", out, want)
		}
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) { check(t, tc.input, tc.rules) })
	}
	for _, tc := range requireExplicitASCorpus {
		t.Run("corpus/"+tc.input, func(t *testing.T) {
			check(t, tc.input, RulesConfig{OperatorSpacing: true, RequireExplicitAS: true})
		})
	}
}

// TestFormat_PassesThroughBlockAndOwnLineComments checks that Format accepts
// block comments and comments on their own line in every renderer, with
// each comment's text intact.
func TestFormat_PassesThroughBlockAndOwnLineComments(t *testing.T) {
	inputs := []string{
		"-- leading comment\nselect a from t",
		"select a, /* inline */ b from t",
		"select a,\n  -- between items\n  b from t where x = 1",
		"/* header\n   second line */\nselect a from t",
		"select a from t;\n-- next\nselect b from u;\n-- end",
		"select a\n// slash comment\nfrom t",
	}
	commentRe := regexp.MustCompile(`--[^\n]*|//[^\n]*|/\*[\s\S]*?\*/`)
	for _, input := range inputs {
		for name, rules := range guardRendererConfigs {
			t.Run(name+"/"+input, func(t *testing.T) {
				out, err := Format(input, &Config{Rules: rules})
				if err != nil {
					t.Fatalf("Format refused: %v", err)
				}
				for _, c := range commentRe.FindAllString(input, -1) {
					if !strings.Contains(out, c) {
						t.Errorf("comment %q not passed through verbatim: %q", c, out)
					}
				}
			})
		}
	}
}

// TestParse_LocalGrammarFixes checks that statements depending on each local
// grammar fix (listed in AGENTS.md, each proposed upstream) parse cleanly,
// along with fixes since merged upstream, kept as regression tests.
func TestParse_LocalGrammarFixes(t *testing.T) {
	for _, input := range []string{
		// table aliases exclude the words Snowflake bars as FROM-clause
		// aliases, which stay usable as columns and functions (upstream,
		// grammars-v4#5353)
		`select a from t left join u on t.id = u.id`,
		`select left, right, join, outer, left(s, 1), right(s, 2) from t`,
		`create table t (left int, right int, join int, outer int)`,
		// window frames (upstream, grammars-v4#5340)
		`select sum(a) over (order by b rows between unbounded preceding and current row) from t`,
		// bind variables (upstream, grammars-v4#5341)
		`select * from t where a = ? and b = :name and c = :1`,
		// a WITH clause inside parentheses (upstream, grammars-v4#5349)
		`select * from (with t as (select 1 a) select a from t) s`,
		`with a as (with b as (select 1 c) (select * from b) union (select * from b)) select * from a`,
		// IDENTIFIER(...) as a table source (local, #45)
		`select * from identifier($tbl) t join identifier('u') u on t.a = u.a`,
		// stage queries and file names in stage paths (local, #44)
		`select $1 from @mystage/data/2024/a.csv (pattern => '.*') t`,
		// dollar-quoted string constants as values (local, #37)
		`select $$it's$$ as s from t where b = $$x$$`,
		// no '@' in unquoted identifiers (upstream, grammars-v4#5342)
		`list@mystage`,
		`copy into t from@mystage`,
		`select "a@b" from t`,
	} {
		t.Run(input, func(t *testing.T) {
			if _, _, syntaxErrors := lexAndParse(input); syntaxErrors > 0 {
				t.Errorf("got %d syntax error(s)", syntaxErrors)
			}
		})
	}
}

// TestFormat_KeywordNamedColumns checks that a keyword used as a name --
// a column called join or order -- is formatted as a name, not as the clause
// the renderer would otherwise start there. It covers every keyword the
// grammar accepts as a column (generated from the lexer, not a hand-kept
// list) in several query shapes and configs; Format must not refuse.
func TestFormat_KeywordNamedColumns(t *testing.T) {
	all := DefaultRules()
	all.RequireExplicitAS, all.LeadingComma, all.IndentSubquery, all.IdentifierCase = true, true, true, "lower"
	configs := map[string]RulesConfig{
		"default":     DefaultRules(),
		"all":         all,
		"align only":  {AlignClauses: true},
		"select list": {FormatSelectList: true},
		"joins only":  {NewlineBeforeJoin: true},
	}
	shapes := []string{
		"select %s from t",
		"select %s",
		"select a, %s from t where %s = 1",
		"select t.%s from t",
		"select %s, count(*) from t group by %s",
		"select a from t where %s = 1 order by %s",
	}
	literals := parser.NewSnowflakeLexer(nil).LiteralNames
	words := 0
	for ttype := range keywordTokenTypes() {
		word := strings.ToLower(strings.Trim(literals[ttype], "'"))
		if _, _, syntaxErrors := parseWithMode("select "+word+" from t", false, false); syntaxErrors > 0 {
			continue // not usable as a column name
		}
		words++
		for _, shape := range shapes {
			input := strings.ReplaceAll(shape, "%s", word)
			for name, rules := range configs {
				if _, err := Format(input, &Config{Rules: rules}); err != nil {
					t.Errorf("%s: %q: %v", name, input, err)
				}
			}
		}
	}
	if words < 200 {
		t.Fatalf("only %d keywords usable as column names; the corpus is broken", words)
	}

	for _, tc := range []struct{ input, want string }{
		{"select join from t", "SELECT join\n  FROM t"},
		{"select a, join from t", "SELECT a, join\n  FROM t"}, // like `select a, b`
		{"select t.join from t", "SELECT t.join\n  FROM t"},
		{"select join", "SELECT join"},
		{"select order from t", "SELECT order\n  FROM t"},
		{"select order", "SELECT order"},
		{"select a from t join u on t.join = u.order", "SELECT a\n  FROM t\n  JOIN u\n    ON t.join = u.order"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := Format(tc.input, &Config{Rules: DefaultRules()})
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(got) != tc.want {
				t.Errorf("\n--- got:\n%s\n--- want:\n%s", strings.TrimSpace(got), tc.want)
			}
		})
	}
}

// TestParse_FromBarredAliasesRejected checks that the words Snowflake bars
// as FROM-clause table names/aliases (reserved keywords: "Cannot be used as
// table name or alias in a FROM clause") aren't parsed as table aliases.
// Accepting them made invalid SQL parse and let `t LEFT JOIN u` read as table
// t aliased LEFT (grammars-v4#5339).
func TestParse_FromBarredAliasesRejected(t *testing.T) {
	for _, input := range []string{
		`select * from t left`,
		`select * from t right`,
		`select * from t join`,
		`select * from t outer`,
		`select * from t as join`,
		`select * from t as outer`,
		`select * from (select 1 a) join`,
		`select * from table(flatten(input => parse_json('[1]'))) outer`,
	} {
		t.Run(input, func(t *testing.T) {
			_, _, syntaxErrors := parseWithMode(input, false, false)
			if syntaxErrors == 0 {
				t.Errorf("parsed without error; a FROM-barred keyword was taken as a table alias")
			}
		})
	}
}

// TestUppercaseKeywords_GrammarDriven checks that uppercase_keywords
// uppercases every token the grammar lexes as a keyword -- not a
// hand-maintained subset -- except keywords used as names (a column called
// range) and function names, whose casing is uppercase_functions'.
func TestUppercaseKeywords_GrammarDriven(t *testing.T) {
	rules := RulesConfig{UppercaseKeywords: true, OperatorSpacing: true}
	for _, tc := range []struct{ name, input, want string }{
		{"DDL keywords and data types",
			`alter table orders add column discount number(10,2) default 0 not null`,
			`ALTER TABLE orders ADD COLUMN discount NUMBER(10, 2) DEFAULT 0 NOT NULL`},
		{"DML keywords",
			`update orders set total = 1 where id = 2`,
			`UPDATE orders SET total = 1 WHERE id = 2`},
		{"predicates",
			`select a from t where b is null and c between 1 and 2 and d ilike 'x%' qualify e = 1`,
			`SELECT a FROM t WHERE b IS NULL AND c BETWEEN 1 AND 2 AND d ILIKE 'x%' QUALIFY e = 1`},
		{"keyword-named identifiers keep their case",
			`select range, name, location from users`,
			`SELECT range, name, location FROM users`},
		{"function names are left to uppercase_functions",
			`select sum(a), count(*), left(s, 1), coalesce(a, b), row_number() over (order by a), cast(a as int), iff(a > 0, 1, 0) from t`,
			`SELECT sum(a), count(*), left(s, 1), coalesce(a, b), row_number() OVER (ORDER BY a), cast(a AS INT), iff(a > 0, 1, 0) FROM t`},
		{"keywords followed by a paren are still keywords",
			`select a from t where b in (1, 2) and c in (select 1 from u)`,
			`SELECT a FROM t WHERE b IN (1, 2) AND c IN (SELECT 1 FROM u)`},
		{"PARTITION as a column name keeps its case; PARTITION BY is a keyword",
			`select partition from t qualify row_number() over (partition by partition order by a) = 1`,
			`SELECT partition FROM t QUALIFY row_number() OVER (PARTITION BY partition ORDER BY a) = 1`},
		{"typed literal",
			`select date '2020-01-01' d from t`,
			`SELECT DATE '2020-01-01' d FROM t`},
		{"strings and quoted identifiers are untouched",
			`select 'select', "from" from t`,
			`SELECT 'select', "from" FROM t`},
		{"a statement the grammar can't parse is left as written",
			`select count(*) from t tx ty; select a from t`,
			"select count(*) from t tx ty\n;\nSELECT a FROM t"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := FormatSQLWithConfig(tc.input, &Config{Rules: rules}); got != tc.want {
				t.Errorf("\n got: %s\nwant: %s", got, tc.want)
			}
		})
	}
}

// alterRules are the default-config renderer rules.
var alterRules = RulesConfig{UppercaseKeywords: true, AlignClauses: true, FormatSelectList: true, OperatorSpacing: true}

// TestAlterTableLayout checks #12's layout: the action after ALTER TABLE
// name goes on its own line, and each further column in an ADD, DROP or
// ALTER list is aligned under the first.
func TestAlterTableLayout(t *testing.T) {
	for _, tc := range []struct{ name, input, want string }{
		{"ADD several columns",
			`alter table orders add column discount number(10,2), note varchar(100) default 'n/a' not null`,
			"ALTER TABLE orders\n  ADD COLUMN discount NUMBER(10, 2),\n             note VARCHAR(100) DEFAULT 'n/a' NOT NULL"},
		{"ADD one column, no COLUMN keyword",
			`alter table orders add discount number(10,2)`,
			"ALTER TABLE orders\n  ADD discount NUMBER(10, 2)"},
		{"a comma inside a DEFAULT expression doesn't split",
			`alter table orders add column a int default coalesce(1, 2), b int`,
			"ALTER TABLE orders\n  ADD COLUMN a INT DEFAULT coalesce(1, 2),\n             b INT"},
		{"DROP several columns",
			`alter table orders drop column note, discount`,
			"ALTER TABLE orders\n  DROP COLUMN note,\n              discount"},
		{"ALTER COLUMN several clauses",
			`alter table orders alter column total set data type number(12,2), note drop not null`,
			"ALTER TABLE orders\n  ALTER COLUMN total SET DATA TYPE NUMBER(12, 2),\n               note DROP NOT NULL"},
		{"RENAME COLUMN",
			`alter table orders rename column note to remark`,
			"ALTER TABLE orders\n  RENAME COLUMN note TO remark"},
		{"RENAME TO",
			`alter table orders rename to orders_v2`,
			"ALTER TABLE orders\n  RENAME TO orders_v2"},
		{"IF EXISTS",
			`alter table if exists orders drop column note`,
			"ALTER TABLE IF EXISTS orders\n  DROP COLUMN note"},
		{"several statements",
			`alter table a add x int; alter table b drop column y`,
			"ALTER TABLE a\n  ADD x INT\n;\nALTER TABLE b\n  DROP COLUMN y"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{Rules: alterRules}
			got := FormatSQLWithConfig(tc.input, cfg)
			if got != tc.want {
				t.Errorf("\n--- got:\n%s\n--- want:\n%s", got, tc.want)
			}
			if again := FormatSQLWithConfig(got, cfg); again != got {
				t.Errorf("not idempotent\n--- once:\n%s\n--- twice:\n%s", got, again)
			}
		})
	}
	t.Run("align_clauses off leaves ALTER TABLE on one line", func(t *testing.T) {
		got := FormatSQLWithConfig(`alter table orders add column a int, b int`, &Config{Rules: RulesConfig{UppercaseKeywords: true, OperatorSpacing: true}})
		if want := "ALTER TABLE orders ADD COLUMN a INT, b INT"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

// TestUpdateSetLayout checks #13's layout: SET starts its own line,
// right-aligned with the other clauses, and each further assignment is
// aligned under the first.
func TestUpdateSetLayout(t *testing.T) {
	andOr := alterRules
	andOr.NewlineBeforeAndOr = true
	asRules := alterRules
	asRules.RequireExplicitAS = true
	for _, tc := range []struct {
		name, input, want string
		rules             RulesConfig
	}{
		{"several assignments and a WHERE",
			`update orders set total = total * 1.1, note = 'raised' where region = 'EU' and status = 'open'`,
			"UPDATE orders\n   SET total = total * 1.1,\n       note = 'raised'\n WHERE region = 'EU'\n   AND status = 'open'", andOr},
		{"one assignment",
			`update orders set total = 0`,
			"UPDATE orders\n   SET total = 0", alterRules},
		{"alias and FROM",
			`update orders o set total = s.total, note = 'x' from staging s where o.id = s.id`,
			"UPDATE orders AS o\n   SET total = s.total,\n       note = 'x'\n  FROM staging AS s\n WHERE o.id = s.id", asRules},
		{"a comma inside a function call doesn't split",
			`update t set a = coalesce(b, c), d = 1`,
			"UPDATE t\n   SET a = coalesce(b, c),\n       d = 1", alterRules},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{Rules: tc.rules}
			got := FormatSQLWithConfig(tc.input, cfg)
			if got != tc.want {
				t.Errorf("\n--- got:\n%s\n--- want:\n%s", got, tc.want)
			}
			if again := FormatSQLWithConfig(got, cfg); again != got {
				t.Errorf("not idempotent\n--- once:\n%s\n--- twice:\n%s", got, again)
			}
		})
	}
	t.Run("align_clauses off leaves UPDATE on one line", func(t *testing.T) {
		got := FormatSQLWithConfig(`update t set a = 1, b = 2`, &Config{Rules: RulesConfig{UppercaseKeywords: true, OperatorSpacing: true}})
		if want := "UPDATE t SET a = 1, b = 2"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

// TestLeadingComma_AlterAndUpdate checks that leading_comma also puts the
// comma first in ALTER TABLE column lists and UPDATE SET lists, two
// columns before the items, as it does for SELECT lists.
func TestLeadingComma_AlterAndUpdate(t *testing.T) {
	rules := alterRules
	rules.LeadingComma = true
	for _, tc := range []struct{ name, input, want string }{
		{"UPDATE SET",
			`update orders set total = total * 1.1, note = 'raised', updated = current_date`,
			"UPDATE orders\n   SET total = total * 1.1\n     , note = 'raised'\n     , updated = current_date"},
		{"ALTER TABLE ADD",
			`alter table orders add column a int, b int, c int`,
			"ALTER TABLE orders\n  ADD COLUMN a INT\n           , b INT\n           , c INT"},
		{"ALTER TABLE DROP",
			`alter table orders drop column note, discount`,
			"ALTER TABLE orders\n  DROP COLUMN note\n            , discount"},
		{"ALTER TABLE ALTER COLUMN",
			`alter table orders alter column total set data type number(12,2), note drop not null`,
			"ALTER TABLE orders\n  ALTER COLUMN total SET DATA TYPE NUMBER(12, 2)\n             , note DROP NOT NULL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{Rules: rules}
			got := FormatSQLWithConfig(tc.input, cfg)
			if got != tc.want {
				t.Errorf("\n--- got:\n%s\n--- want:\n%s", got, tc.want)
			}
			if again := FormatSQLWithConfig(got, cfg); again != got {
				t.Errorf("not idempotent\n--- once:\n%s\n--- twice:\n%s", got, again)
			}
		})
	}
}

// TestMergeLayout checks #47's MERGE layout under align_clauses: USING, ON,
// each WHEN branch, a branch's SET and an INSERT's VALUES start their own
// lines, right-aligned with the other clause keywords at column 6 (WHEN is
// a clause here, not CASE's), and SET's assignments are a list as in UPDATE.
// A branch's AND condition stays on its WHEN line; ON's ANDs break as a
// join's do.
func TestMergeLayout(t *testing.T) {
	andOr := alterRules
	andOr.NewlineBeforeAndOr = true
	leading := alterRules
	leading.LeadingComma = true
	for _, tc := range []struct {
		name, input, want string
		rules             RulesConfig
	}{
		{"update and insert branches",
			`merge into t using s on t.id = s.id when matched then update set t.a = s.a, t.b = s.b when not matched then insert (id, a) values (s.id, s.a)`,
			"MERGE INTO t\n USING s\n    ON t.id = s.id\n  WHEN MATCHED THEN UPDATE\n   SET t.a = s.a,\n       t.b = s.b\n  WHEN NOT MATCHED THEN INSERT (id, a)\nVALUES (s.id, s.a)", alterRules},
		{"branch conditions stay on the WHEN line; ON's ANDs break",
			`merge into t using s on t.id = s.id and t.k = s.k when matched and s.del = 1 and s.x is null then delete when matched then update set a = s.a when not matched and s.ok then insert values (s.id, s.a)`,
			"MERGE INTO t\n USING s\n    ON t.id = s.id\n   AND t.k = s.k\n  WHEN MATCHED AND s.del = 1 AND s.x IS NULL THEN DELETE\n  WHEN MATCHED THEN UPDATE\n   SET a = s.a\n  WHEN NOT MATCHED AND s.ok THEN INSERT\nVALUES (s.id, s.a)", andOr},
		{"target alias and a subquery source",
			`merge into t tgt using (select id, a from s where x = 1) src on tgt.id = src.id when matched then delete`,
			"MERGE INTO t tgt\n USING (\n   SELECT id, a\n     FROM s\n    WHERE x = 1\n ) src\n    ON tgt.id = src.id\n  WHEN MATCHED THEN DELETE", alterRules},
		{"a subquery in a branch condition stays on the WHEN line",
			`merge into t using s on t.id = s.id when matched and s.a not in (select a from blocked) then update set a = s.a`,
			"MERGE INTO t\n USING s\n    ON t.id = s.id\n  WHEN MATCHED AND s.a NOT IN (\n    SELECT a\n      FROM blocked\n  ) THEN UPDATE\n   SET a = s.a", DefaultRules()},
		{"leading_comma applies to SET's assignments",
			`merge into t using s on t.id = s.id when matched then update set a = s.a, b = s.b, c = s.c`,
			"MERGE INTO t\n USING s\n    ON t.id = s.id\n  WHEN MATCHED THEN UPDATE\n   SET a = s.a\n     , b = s.b\n     , c = s.c", leading},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{Rules: tc.rules}
			got := FormatSQLWithConfig(tc.input, cfg)
			if got != tc.want {
				t.Errorf("\n--- got:\n%s\n--- want:\n%s", got, tc.want)
			}
			if again := FormatSQLWithConfig(got, cfg); again != got {
				t.Errorf("not idempotent\n--- once:\n%s\n--- twice:\n%s", got, again)
			}
		})
	}
	t.Run("default config, through the guard", func(t *testing.T) {
		got, err := Format(`merge into t using s on t.id = s.id when matched then update set a = s.a when not matched then insert (id, a) values (s.id, s.a);`, &Config{Rules: DefaultRules()})
		want := "MERGE INTO t\n USING s\n    ON t.id = s.id\n  WHEN MATCHED THEN UPDATE\n   SET a = s.a\n  WHEN NOT MATCHED THEN INSERT (id, a)\nVALUES (s.id, s.a)\n;"
		if err != nil || got != want {
			t.Errorf("err %v\n--- got:\n%q\n--- want:\n%q", err, got, want)
		}
	})
	t.Run("align_clauses off leaves MERGE on one line", func(t *testing.T) {
		got := FormatSQLWithConfig(`merge into t using s on t.id = s.id when matched then delete`, &Config{Rules: RulesConfig{UppercaseKeywords: true, OperatorSpacing: true}})
		if want := "MERGE INTO t USING s ON t.id = s.id WHEN MATCHED THEN DELETE"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

// TestSelectList_EndsAtSubqueryClose is a regression test: a subquery's
// select list with no FROM (or other clause) after it ran on past the
// subquery's ')', so the renderer took the rest of the statement -- the
// alias, a JOIN ... USING, a MERGE's INSERT and VALUES lists -- as more
// select items. That broke those lists one item per line, and with a JOIN
// it reordered tokens, so Format refused the statement.
func TestSelectList_EndsAtSubqueryClose(t *testing.T) {
	for _, tc := range []struct {
		name, input, want string
		rules             RulesConfig
	}{
		{"JOIN ... USING after a FROM-less subquery",
			`select * from (select 1 a, 2 b) s join u using (x, y)`,
			"SELECT *\n  FROM (\n    SELECT 1 a, 2 b\n  ) s\n  JOIN u USING (x, y)", DefaultRules()},
		{"MERGE INSERT and VALUES after a FROM-less USING subquery",
			`merge into t using (select 1 a, 2 b) s on t.a = s.a when not matched then insert (a, b) values (s.a, coalesce(s.b, 0))`,
			"MERGE INTO t\n USING (\n   SELECT 1 a, 2 b\n ) s\n    ON t.a = s.a\n  WHEN NOT MATCHED THEN INSERT (a, b)\nVALUES (s.a, coalesce(s.b, 0))", DefaultRules()},
		{"a long FROM-less select list still breaks, and only it",
			`select * from (select 1 a, 2 b, 3 c, 4 d) s join u using (x, y)`,
			"SELECT *\n  FROM (\n    SELECT 1 a,\n           2 b,\n           3 c,\n           4 d\n  ) s\n  JOIN u USING (x, y)", DefaultRules()},
		{"later statements' long select lists still break",
			"select * from (select 1 a) s;\nselect geo, origin, returns, suspended from t;",
			"SELECT *\n  FROM (\n    SELECT 1 a\n  ) s\n;\nSELECT geo,\n       origin,\n       returns,\n       suspended\n  FROM t\n;", DefaultRules()},
		{"select-list-only rendering",
			`select * from (select 1 a, 2 b, 3 c, 4 d) s join u using (x, y)`,
			"SELECT *\nFROM (\n  SELECT 1 a,\n         2 b,\n         3 c,\n         4 d\n) s JOIN u USING (x, y)", RulesConfig{UppercaseKeywords: true, FormatSelectList: true, OperatorSpacing: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{Rules: tc.rules}
			got, err := Format(tc.input, cfg)
			if err != nil {
				t.Fatalf("Format refused: %v", err)
			}
			if got != tc.want {
				t.Errorf("\n--- got:\n%s\n--- want:\n%s", got, tc.want)
			}
			if again, _ := Format(got, cfg); again != got {
				t.Errorf("not idempotent\n--- once:\n%s\n--- twice:\n%s", got, again)
			}
		})
	}
}

// TestAlignAliases checks #46's align_aliases: in a vertical SELECT list,
// and separately among a FROM clause's table sources (FROM and each JOIN),
// the aliases line up in one column. An item much longer than the rest
// (relatively or absolutely) keeps one space and the others align without
// it; items that span lines take no part; lists kept on one line are left
// alone.
func TestAlignAliases(t *testing.T) {
	rules := DefaultRules()
	rules.RequireExplicitAS = true
	rules.AlignAliases = true
	leading := rules
	leading.LeadingComma = true
	noAS := rules
	noAS.RequireExplicitAS = false
	a48, b50, c55, d49 := strings.Repeat("a", 48), strings.Repeat("b", 50), strings.Repeat("c", 55), strings.Repeat("d", 49)
	for _, tc := range []struct {
		name, input, want string
		rules             RulesConfig
	}{
		{"SELECT list, and FROM / JOIN sources in their own column",
			`select customer_id as id, sum(total) as revenue, max(order_date) as last_order_date, count(*) as n from orders o left join customers c on c.id = o.cid group by 1`,
			"SELECT customer_id     AS id,\n       sum(total)      AS revenue,\n       max(order_date) AS last_order_date,\n       count(*)        AS n\n  FROM orders         AS o\n  LEFT JOIN customers AS c\n    ON c.id = o.cid\n GROUP BY 1", rules},
		{"a relatively long item keeps one space",
			`select a as x, bbb as y, coalesce(email, phone, 'none') as z, cc as w from t`,
			"SELECT a   AS x,\n       bbb AS y,\n       coalesce(email, phone, 'none') AS z,\n       cc  AS w\n  FROM t", rules},
		{"an item ending past column 60 keeps one space",
			"select " + a48 + " as x, " + b50 + " as y, " + c55 + " as z, " + d49 + " as w from t",
			"SELECT " + a48 + "   AS x,\n       " + b50 + " AS y,\n       " + c55 + " AS z,\n       " + d49 + "  AS w\n  FROM t", rules},
		{"items without an alias take no part",
			`select id, name as n, coalesce(a, b) as c, d from t`,
			"SELECT id,\n       name           AS n,\n       coalesce(a, b) AS c,\n       d\n  FROM t", rules},
		{"leading_comma",
			`select customer_id as id, sum(total) as revenue, max(order_date) as last_order_date, count(*) as n from orders`,
			"SELECT customer_id     AS id\n     , sum(total)      AS revenue\n     , max(order_date) AS last_order_date\n     , count(*)        AS n\n  FROM orders", leading},
		{"without AS, the alias itself lines up",
			`select a x, bbb as y, cc z, dddd w from t`,
			"SELECT a      x,\n       bbb AS y,\n       cc     z,\n       dddd   w\n  FROM t", noAS},
		{"a multi-line subquery source takes no part",
			`select a from (select a, b, c, d from v) s join users u on u.id = s.a join orders_archive oa on oa.id = s.a`,
			"SELECT a\n  FROM (\n    SELECT a,\n           b,\n           c,\n           d\n      FROM v\n  ) AS s\n  JOIN users          AS u\n    ON u.id = s.a\n  JOIN orders_archive AS oa\n    ON oa.id = s.a", rules},
		{"comments are measured; an item with a comment before its alias takes no part",
			"select a.id, -- the id\n  b.value as v, /* inline */ coalesce(b.other, 0) as other_value, d as dd, e /* why */ as ee from a",
			"SELECT a.id, -- the id\n       b.value                           AS v,\n       /* inline */ coalesce(b.other, 0) AS other_value,\n       d                                 AS dd,\n       e /* why */ AS ee\n  FROM a", noAS},
		{"lists kept on one line are left alone",
			`select a as x, bbb as y from t1 a, t2 bb`,
			"SELECT a AS x, bbb AS y\n  FROM t1 AS a, t2 AS bb", rules},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{Rules: tc.rules}
			got, err := Format(tc.input, cfg)
			if err != nil {
				t.Fatalf("Format refused: %v", err)
			}
			if got != tc.want {
				t.Errorf("\n--- got:\n%s\n--- want:\n%s", got, tc.want)
			}
			if again, _ := Format(got, cfg); again != got {
				t.Errorf("not idempotent\n--- once:\n%s\n--- twice:\n%s", got, again)
			}
		})
	}
	t.Run("off by default", func(t *testing.T) {
		off := DefaultRules()
		off.RequireExplicitAS = true
		got, err := Format(`select customer_id as id, sum(total) as revenue, max(order_date) as last_order_date, count(*) as n from orders`, &Config{Rules: off})
		want := "SELECT customer_id AS id,\n       sum(total) AS revenue,\n       max(order_date) AS last_order_date,\n       count(*) AS n\n  FROM orders"
		if err != nil || got != want {
			t.Errorf("err %v\n--- got:\n%s\n--- want:\n%s", err, got, want)
		}
	})
}

// TestComments_AroundUncomparedTokens is a regression test for #59: the
// guard leaves some tokens out of its comparison because a rule may add
// them (AS under require_explicit_as, ASC under normalize_order_direction),
// and comments were placed by the compared tokens only, so a comment next
// to such a token in the input moved to its other side.
func TestComments_AroundUncomparedTokens(t *testing.T) {
	asRules := alterRules
	asRules.RequireExplicitAS = true
	ascRules := RulesConfig{UppercaseKeywords: true, AlignClauses: true, NormalizeOrderDirection: true}
	for _, tc := range []struct {
		name, input, want string
		rules             RulesConfig
	}{
		{"block comment before AS",
			`select e /* why */ as ee from t`,
			"SELECT e /* why */ AS ee\n  FROM t", asRules},
		{"own-line comment before AS",
			"select e\n  -- why\n  as ee\nfrom t",
			"SELECT e\n         -- why\n         AS ee\n  FROM t", asRules},
		{"trailing line comment after AS",
			"select e as -- why\n  ee from t",
			"SELECT e AS -- why\n            ee\n  FROM t", asRules},
		{"block comment before a table alias's AS",
			`select a from orders /* src */ as o`,
			"SELECT a\n  FROM orders /* src */ AS o", asRules},
		{"block comment before ASC",
			`select a from t order by a /* c */ asc`,
			"SELECT a\n  FROM t\n ORDER BY a /* c */ ASC", ascRules},
		// An AS the rule inserts has no input position; the comment stays
		// next to the alias it preceded.
		{"inserted AS: the comment stays before the alias",
			`select e /* c */ ee from t`,
			"SELECT e AS /* c */ ee\n  FROM t", asRules},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{Rules: tc.rules}
			got, err := Format(tc.input, cfg)
			if err != nil {
				t.Fatalf("Format refused: %v", err)
			}
			if got != tc.want {
				t.Errorf("\n--- got:\n%s\n--- want:\n%s", got, tc.want)
			}
			if again, _ := Format(got, cfg); again != got {
				t.Errorf("not idempotent\n--- once:\n%s\n--- twice:\n%s", got, again)
			}
		})
	}
}

// TestTrailingLineComments checks that a line comment after code on the
// same line stays at the end of that code's line, verbatim, and that any
// code the renderer put after it on that line moves to the next line, so
// the comment can't comment it out.
func TestTrailingLineComments(t *testing.T) {
	andOr := alterRules
	andOr.NewlineBeforeAndOr = true
	blank := alterRules
	blank.BlankLinesBetweenStatements = true
	for _, tc := range []struct {
		name, input, want string
		rules             RulesConfig
	}{
		{"after an item in a vertical select list",
			"select a, -- note\n b, c, d from t",
			"SELECT a, -- note\n       b,\n       c,\n       d\n  FROM t", alterRules},
		{"after an item in a horizontal select list: the rest moves to the next line",
			"select a, -- note\n b from t",
			"SELECT a, -- note\n          b\n  FROM t", alterRules},
		{"at the end of a statement",
			"select a from t -- trailing comment",
			"SELECT a\n  FROM t -- trailing comment", alterRules},
		{"on a WHERE line",
			"select a from t where x = 1 -- end\nand y = 2",
			"SELECT a\n  FROM t\n WHERE x = 1 -- end\n   AND y = 2", andOr},
		{"after a semicolon",
			"select a from t; -- done\nselect b from u",
			"SELECT a\n  FROM t\n; -- done\n\nSELECT b\n  FROM u", blank},
		{"single-line renderer",
			"select a -- c\nfrom t",
			"select a -- c\n         from t", RulesConfig{OperatorSpacing: true}},
		{"before a leading comma: the comment goes after the comma",
			"select a -- c\n, b from t",
			"SELECT a, -- c\n          b\n  FROM t", alterRules},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{Rules: tc.rules}
			got := FormatSQLWithConfig(tc.input, cfg)
			if got != tc.want {
				t.Errorf("\n--- got:\n%s\n--- want:\n%s", got, tc.want)
			}
			if again := FormatSQLWithConfig(got, cfg); again != got {
				t.Errorf("not idempotent\n--- once:\n%s\n--- twice:\n%s", got, again)
			}
		})
	}
}

// TestFormat_PassesThroughTrailingLineComments checks that Format accepts
// trailing line comments in every renderer, each verbatim and followed by
// a newline.
func TestFormat_PassesThroughTrailingLineComments(t *testing.T) {
	inputs := []string{
		"select a from t -- trailing comment",
		"select a, -- between\n b from t where x = 1 -- end",
		"select a from t; -- done\nselect b from u",
		"select a // slash comment\nfrom t",
	}
	commentRe := regexp.MustCompile(`--[^\n]*|//[^\n]*`)
	for _, input := range inputs {
		for name, rules := range guardRendererConfigs {
			t.Run(name+"/"+input, func(t *testing.T) {
				out, err := Format(input, &Config{Rules: rules})
				if err != nil {
					t.Fatalf("Format refused: %v", err)
				}
				for _, c := range commentRe.FindAllString(input, -1) {
					i := strings.Index(out, c)
					if i == -1 {
						t.Fatalf("comment %q not passed through: %q", c, out)
					}
					if rest := out[i+len(c):]; rest != "" && !strings.HasPrefix(rest, "\n") {
						t.Errorf("comment %q not followed by a newline: %q", c, out)
					}
				}
			})
		}
	}
}

// TestSelectList_TrailingComma checks that a trailing comma in a SELECT list
// (`select a, b, from t`, which Snowflake allows) is kept, that a SELECT
// with no FROM isn't followed by a stray SELECT, and that text before the
// SELECT (CREATE VIEW ... AS) stays before it.
func TestSelectList_TrailingComma(t *testing.T) {
	selectOnly := RulesConfig{OperatorSpacing: true, FormatSelectList: true}
	for _, tc := range []struct {
		name, input, want string
		rules             RulesConfig
	}{
		{"short list before FROM", `select 1 as c, 2 as d, from t`, "SELECT 1 AS c, 2 AS d,\n  FROM t", alterRules},
		{"vertical list before FROM", `select a, b, c, d, from t`, "SELECT a,\n       b,\n       c,\n       d,\n  FROM t", alterRules},
		{"no FROM, trailing comma", `select 1 as c, 2 as d,`, "SELECT 1 AS c, 2 AS d,", alterRules},
		{"no FROM", `select 1 as c, 2 as d`, "SELECT 1 AS c, 2 AS d", alterRules},
		{"CREATE VIEW", `create view vc as select 1 as c, 2 as d,;`, "CREATE VIEW vc AS\nSELECT 1 AS c, 2 AS d,\n;", alterRules},
		{"CREATE VIEW, select-list-only renderer keeps the statement in order", `create view vc as select 1 as c, 2 as d,;`, "create view vc as\nselect 1 as c, 2 as d,\n;", selectOnly},
		{"select-list-only renderer keeps a trailing comma", `select a, b, c, d, from t`, "select a,\n       b,\n       c,\n       d,\nfrom t", selectOnly},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := FormatSQLWithConfig(tc.input, &Config{Rules: tc.rules}); got != tc.want {
				t.Errorf("\n--- got:\n%s\n--- want:\n%s", got, tc.want)
			}
		})
	}
	for _, input := range []string{
		`select 1 as c, 2 as d, from t`, `select a, b, c, d, from t`, `select 1 as c, 2 as d,`, `create view vc as select 1 as c, 2 as d,;`,
		// formatSelectListOnly used to emit a subquery's SELECT before the text preceding it
		`select a from (select b from t) s`, `select a, b, c, d from t where x in (select y from u)`,
	} {
		for name, rules := range guardRendererConfigs {
			t.Run("Format/"+name+"/"+input, func(t *testing.T) {
				if _, err := Format(input, &Config{Rules: rules}); err != nil {
					t.Errorf("Format refused: %v", err)
				}
			})
		}
	}
}

// TestGuard_StripQuotesOnlyAcceptsSafeStrips checks the guard itself: with
// strip_quotes on, a quoted identifier may match a bare one only when the
// strip is safe (isSafeBareIdentifier), so a regression that stripped
// "id" or "My Col" would be refused rather than written.
func TestGuard_StripQuotesOnlyAcceptsSafeStrips(t *testing.T) {
	strip := RulesConfig{StripQuotes: true}
	for _, tc := range []struct {
		name, input, output string
		rules               RulesConfig
		ok                  bool
	}{
		{"safe strip", `select "USER_ID" from t`, `select USER_ID from t`, strip, true},
		{"qualified safe strip", `select "SCH"."T".A from t`, `select SCH.T.A from t`, strip, true},
		{"quotes kept", `select "user_id" from t`, `select "user_id" from t`, strip, true},
		{"lowercase quoted name stripped", `select "id" from t`, `select id from t`, strip, false},
		{"mixed-case quoted name stripped", `select "Mixed" from t`, `select Mixed from t`, strip, false},
		{"name with a space stripped", `select "My Col" from t`, `select My Col from t`, strip, false},
		{"keyword stripped", `select "SELECT" from t`, `select SELECT from t`, strip, false},
		{"escaped quote stripped", `select "A""B" from t`, `select A""B from t`, strip, false},
		{"without strip_quotes a strip is refused", `select "USER_ID" from t`, `select USER_ID from t`, RulesConfig{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkFormatted(tc.input, tc.output, tc.rules)
			if tc.ok && err != nil {
				t.Errorf("refused a correct output: %v", err)
			}
			if !tc.ok && err == nil {
				t.Errorf("accepted %q -> %q", tc.input, tc.output)
			}
		})
	}
}

// TestParenSpacing checks the space before a '(' after a word: none when the
// word names what the parens belong to -- a function, data type, table
// function or identifier -- and one when it's a keyword introducing a
// parenthesized operand.
func TestParenSpacing(t *testing.T) {
	flat := RulesConfig{UppercaseKeywords: true, OperatorSpacing: true}
	for _, tc := range []struct {
		name, input, want string
		rules             RulesConfig
	}{
		{"EXISTS", `select a from t where exists (select 1 from u)`, "SELECT a FROM t WHERE EXISTS (SELECT 1 FROM u)", flat},
		{"PRIMARY KEY", `alter table t add constraint pk primary key (id)`, "ALTER TABLE t\n  ADD CONSTRAINT pk PRIMARY KEY (id)", alterRules},
		{"CLUSTER BY", `alter table t cluster by (a, b)`, "ALTER TABLE t\n  CLUSTER BY (a, b)", alterRules},
		{"USING", `select a from t join u using (id)`, "SELECT a FROM t JOIN u USING (id)", flat},
		{"VALUES, and a column list after a table name", `insert into t2 (a) values (1)`, "INSERT INTO t2(a) VALUES (1)", flat},
		{"SAMPLE", `select a from t sample (10)`, "SELECT a FROM t SAMPLE (10)", flat},
		{"functions, CAST and data types stay tight",
			`select sum(a), left(s, 1), cast(a as number(10,2)), my_udf(x), db.sch.fn(y) from t`,
			"SELECT sum(a), left(s, 1), cast(a AS NUMBER(10, 2)), my_udf(x), db.sch.fn(y) FROM t", flat},
		{"table functions stay tight; LATERAL before a subquery doesn't",
			`select * from table(flatten(input => x)) f, lateral split_to_table(t.v, '.') s, lateral (select 1) l`,
			"SELECT * FROM TABLE(flatten(input => x)) f, LATERAL SPLIT_TO_TABLE(t.v, '.') s, LATERAL (SELECT 1) l", flat},
		{"IDENTIFIER stays tight", `create temp stage identifier('MyStage')`, "CREATE TEMP STAGE IDENTIFIER('MyStage')", flat},
		// #48: time travel, change tracking and ASOF JOIN's MATCH_CONDITION
		// are clauses, so they keep the space like IN ( and OVER (, though
		// Snowflake's docs write them tight.
		{"AT and BEFORE keep the space", `select * from t at(offset => -60) join u before(statement => '8e5d0ca9') on t.id = u.id`,
			"SELECT * FROM t AT (OFFSET => -60) JOIN u BEFORE (STATEMENT => '8e5d0ca9') ON t.id = u.id", flat},
		{"CHANGES keeps the space", `select * from t changes(information => default) at(offset => -60)`,
			"SELECT * FROM t CHANGES (INFORMATION => DEFAULT) AT (OFFSET => -60)", flat},
		{"MATCH_CONDITION keeps the space", `select a from t1 asof join t2 match_condition(t1.ts >= t2.ts) on t1.id = t2.id`,
			"SELECT a FROM t1 ASOF JOIN t2 MATCH_CONDITION (t1.ts >= t2.ts) ON t1.id = t2.id", flat},
		{"functions stay tight in a statement after one that doesn't parse",
			`select count(*) from t tx ty; select left(s, 1), cast(a as int) from t`,
			"select count(*) from t tx ty\n;\nSELECT left(s, 1), cast(a AS INT) FROM t", flat},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{Rules: tc.rules}
			got := FormatSQLWithConfig(tc.input, cfg)
			if got != tc.want {
				t.Errorf("\n--- got:\n%s\n--- want:\n%s", got, tc.want)
			}
			if again := FormatSQLWithConfig(got, cfg); again != got {
				t.Errorf("not idempotent: %q", again)
			}
		})
	}
}

// benchmarkSQL is a 60-statement script mixing joins, window functions,
// CASE, subqueries and DML, for BenchmarkFormat.
var benchmarkSQL = func() string {
	var b strings.Builder
	for i := 0; i < 20; i++ {
		b.WriteString("-- report section\n")
		b.WriteString("select o.id, c.name, sum(o.total) over (partition by c.region order by o.order_date) running, case when o.total > 100 then 'big' else 'small' end size from orders o join customers c on o.cust_id = c.id and c.active = 1 where o.order_date between '2024-01-01' and '2024-12-31' and o.status in (select status from statuses where open = true) order by o.id;\n")
		b.WriteString("update orders set total = total * 1.1, note = 'raised' where region = 'EU' and status = 'open';\n")
		b.WriteString("alter table orders add column discount number(10,2), note varchar(100) default 'n/a';\n")
	}
	return b.String()
}()

// BenchmarkFormat measures Format, the CLI's entry point, with the default
// rules on a mixed script.
func BenchmarkFormat(b *testing.B) {
	cfg := &Config{Rules: DefaultRules()}
	cfg.Rules.RequireExplicitAS = true
	if _, err := Format(benchmarkSQL, cfg); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Format(benchmarkSQL, cfg)
	}
}

// treeShape serializes a parse tree by rule index and token text, so trees
// from two parses can be compared.
func treeShape(n antlr.Tree) string {
	var b strings.Builder
	var walk func(n antlr.Tree)
	walk = func(n antlr.Tree) {
		switch n := n.(type) {
		case antlr.TerminalNode:
			b.WriteString(" " + n.GetSymbol().GetText())
		case antlr.ParserRuleContext:
			b.WriteString(fmt.Sprintf(" (%d", n.GetRuleIndex()))
			for i := 0; i < n.GetChildCount(); i++ {
				walk(n.GetChild(i))
			}
			b.WriteString(")")
		}
	}
	walk(n)
	return b.String()
}

// TestTwoStageParse_MatchesFullLL checks that parsing with SLL first (and
// full LL only on an SLL error) builds exactly the trees, and reports the
// same errors, as a full-LL parse, across every input the tests use plus
// inputs whose parse depends on ambiguity resolution (the non-greedy table
// alias that makes `t LEFT JOIN u` a join).
func TestTwoStageParse_MatchesFullLL(t *testing.T) {
	inputs := []string{
		benchmarkSQL,
		`select a from t left join u on t.id = u.id`,
		`select a from t1 lx left join t2 rx on lx.id = rx.id`,
		`select left, right, left(s, 1) from t`,
		`create table kw (left int, right int)`,
		`select a col_a, t.b col_b, s.t.c col_c from s.t`,
		`select sum(a) over (order by b rows between unbounded preceding and current row) from t`,
		`select * from t where a = ? and b = :name and c = :1`,
		`list@mystage`,
	}
	for _, tc := range testCases {
		inputs = append(inputs, tc.input)
	}
	for _, tc := range requireExplicitASCorpus {
		inputs = append(inputs, tc.input)
	}
	inputs = append(inputs, requireExplicitASUnparseable...)
	for _, input := range inputs {
		_, twoStage, twoErrs := parseWithMode(input, false, true)
		_, fullLL, llErrs := parseWithMode(input, false, false)
		if twoErrs != llErrs {
			t.Errorf("%q: two-stage reported %d errors, full LL %d", input, twoErrs, llErrs)
			continue
		}
		if treeShape(twoStage) != treeShape(fullLL) {
			t.Errorf("%q: two-stage tree differs from full LL", input)
		}
	}
}

// TestSLL_ParsesCommonStatements guards parse speed: statements this common
// must parse with SLL prediction alone. A grammar construct SLL can't decide
// (a non-greedy alias, an ambiguous CTE) sends every statement using it to
// full LL, which costs hundreds of times more.
func TestSLL_ParsesCommonStatements(t *testing.T) {
	for _, input := range []string{
		`select a from orders o`,
		`select o.id from orders as o`,
		`select a from (select a from t) as s join u on s.a = u.a`,
		`select a from t1 x left join t2 y on x.id = y.id`,
		`with t as (select 1 a) select a from t`,
		`with t as (select a from x), u as (select a from t) select a from u`,
		`select * from (with t as (select 1 a) select a from t) s`,
		`update orders o set total = s.total from staging s where o.id = s.id`,
		`select a from t where x in (select y from u) and z = 1`,
		// order_item is just expr: listing id_ and num beside it made SLL
		// commit to a bare id_ before a qualified column's '.'
		`select a from t order by t.a`,
		`select o.id from orders o where o.status = 'open' order by o.id desc, 2`,
		`select a from t order by t.a + 1 nulls last`,
	} {
		t.Run(input, func(t *testing.T) {
			stream, _ := lexStream(input, false)
			if _, ok := parseSLL(stream); !ok {
				t.Errorf("SLL couldn't parse it; it falls back to full LL")
			}
		})
	}
}

// TestParse_ExpressionPrecedence checks how a WHERE condition splits at its
// top-level operator. Predicates (comparison, IS, IN, LIKE, RLIKE, BETWEEN)
// bind tighter than NOT, which binds tighter than AND, then OR -- standard
// SQL, and Snowflake's documented NOT > AND > OR. The grammar used to put
// IS/IN/LIKE/RLIKE below AND/OR, so `a = 1 and b is null` parsed as
// `(a = 1 and b) is null`.
func TestParse_ExpressionPrecedence(t *testing.T) {
	for _, tc := range []struct{ cond, want, skip string }{
		{"a = 1 and b is null", "a = 1 | and | b is null", ""},
		{"oldt.id is null or newt.id is null", "oldt.id is null | or | newt.id is null", ""},
		{"a in (1, 2) or b like 'x%'", "a in (1, 2) | or | b like 'x%'", ""},
		{"a is not distinct from b and c rlike 'x'", "a is not distinct from b | and | c rlike 'x'", ""},
		{"a not in (select c from u) and d ilike 'x'", "a not in (select c from u) | and | d ilike 'x'", ""},
		{"a like any ('a%', 'b%') and b = 1", "a like any ('a%', 'b%') | and | b = 1", ""},
		{"b like 'x%' and c = 1", "b like 'x%' | and | c = 1", ""},
		{"b not ilike 'x!%' escape '!' or c = 1", "b not ilike 'x!%' escape '!' | or | c = 1", ""},
		{"a like any ('a!%') escape '!' and b = 1", "a like any ('a!%') escape '!' | and | b = 1", ""},
		{"a is not distinct from b + 1 and c = 1", "a is not distinct from b + 1 | and | c = 1", ""},
		{"x between 1 and 2 and y = 3", "x between 1 and 2 | and | y = 3",
			// parses as `x between (1 and 2) and (y = 3)`: BETWEEN's middle
			// bound is a full expr, which can contain AND
			"BETWEEN's middle bound needs an expression level without AND/OR/NOT (issue #36, step 3)"},
		{"x not between 1 and 2 or y = 3", "x not between 1 and 2 | or | y = 3", ""},
		{"a + 1 between b and c * 2", "a + 1 | between | b | and | c * 2", ""},
		{"a = 1 or b = 2 and c = 3", "a = 1 | or | b = 2 and c = 3", ""},
		{"not a is null", "not | a is null", ""},
	} {
		t.Run(tc.cond, func(t *testing.T) {
			if tc.skip != "" {
				t.Skip(tc.skip)
			}
			input := "select 1 from t where " + tc.cond
			_, tree, syntaxErrors := parseWithMode(input, false, false)
			if syntaxErrors > 0 {
				t.Fatalf("%d syntax error(s)", syntaxErrors)
			}
			if got := topLevelSplit(input, tree); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// topLevelSplit finds the WHERE clause's condition, descends through nodes
// that only wrap a single child, and returns the source text of the first
// node with several children, child by child, joined with " | ".
func topLevelSplit(input string, tree antlr.Tree) string {
	var where *parser.Where_clauseContext
	var find func(n antlr.Tree)
	find = func(n antlr.Tree) {
		if w, ok := n.(*parser.Where_clauseContext); ok && where == nil {
			where = w
			return
		}
		for i := 0; i < n.GetChildCount(); i++ {
			find(n.GetChild(i))
		}
	}
	find(tree)
	if where == nil {
		return "no WHERE clause"
	}
	var node antlr.ParserRuleContext = where.Search_condition()
	for node.GetChildCount() == 1 {
		child, ok := node.GetChild(0).(antlr.ParserRuleContext)
		if !ok {
			break
		}
		node = child
	}
	runes := []rune(input)
	var parts []string
	for i := 0; i < node.GetChildCount(); i++ {
		switch c := node.GetChild(i).(type) {
		case antlr.TerminalNode:
			parts = append(parts, c.GetText())
		case antlr.ParserRuleContext:
			parts = append(parts, string(runes[c.GetStart().GetStart():c.GetStop().GetStop()+1]))
		}
	}
	return strings.Join(parts, " | ")
}

// TestFormat_StageReferences is a regression test for #42: a stage
// reference (@name, @db.sch.name/path/, @~, @%table) is one unit with no
// whitespace inside, but the lexer splits it into tokens (AT, ID, DOT,
// DIVIDE, ...) that the renderer spaced like operators -- `@ mystage / a.csv`
// -- which isn't valid SQL. Every stage reference must come out exactly as
// written, in statements that parse and ones that don't, under any config.
func TestFormat_StageReferences(t *testing.T) {
	all := DefaultRules()
	all.RequireExplicitAS, all.LeadingComma, all.IndentSubquery = true, true, true
	configs := map[string]RulesConfig{
		"default":     DefaultRules(),
		"all":         all,
		"align only":  {AlignClauses: true},
		"select list": {FormatSelectList: true},
		"operators":   {OperatorSpacing: true},
		"compact":     {UppercaseKeywords: true},
	}
	for _, tc := range []struct{ input, stage string }{
		{"list @mystage", "@mystage"},
		{"list @db.sch.stg/path/", "@db.sch.stg/path/"},
		{"list @~", "@~"},
		{"list @~/staged/", "@~/staged/"},
		{"list @%orders", "@%orders"},
		{`list @"My Stage"/x/`, `@"My Stage"/x/`},
		{"copy into t from @mystage/a.csv", "@mystage/a.csv"},
		{"copy into @mystage/out/ from t", "@mystage/out/"},
		{"remove @mystage pattern='.*'", "@mystage"},
		{"put file:///tmp/a.csv @mystage/in/", "@mystage/in/"},
		// stage queries (parse since #44)
		{"select $1, $2 from @mystage", "@mystage"},
		// doesn't parse (two aliases: invalid SQL): the token-only path
		{"select $1 from @mystage/dir/a.csv tx ty", "@mystage/dir/a.csv"},
		{"select $1 from @mystage/path (file_format => 'csv')", "@mystage/path"},
	} {
		for name, rules := range configs {
			t.Run(name+"/"+tc.input, func(t *testing.T) {
				got, err := Format(tc.input, &Config{Rules: rules})
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(got, tc.stage) {
					t.Errorf("stage reference %q not kept intact:\n%s", tc.stage, got)
				}
			})
		}
	}

	for _, tc := range []struct{ input, want string }{
		{"list @mystage", "LIST @mystage"},
		{"copy into t from @mystage/a/", "COPY INTO t\n  FROM @mystage/a/"},
		// a file name in a stage path (parses since #44)
		{"copy into t from @mystage/a.csv", "COPY INTO t\n  FROM @mystage/a.csv"},
		{"select a from t join u on t.a = u.a", "SELECT a\n  FROM t\n  JOIN u\n    ON t.a = u.a"}, // unaffected
	} {
		t.Run("exact/"+tc.input, func(t *testing.T) {
			got, err := Format(tc.input, &Config{Rules: DefaultRules()})
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(got) != tc.want {
				t.Errorf("\n--- got:\n%s\n--- want:\n%s", strings.TrimSpace(got), tc.want)
			}
		})
	}
}

// TestFormat_UnarySigns is a regression test for #43: a '+' or '-' sign
// stays attached to its operand wherever a value can appear -- after '=>',
// '->', '[', IS DISTINCT FROM, as well as the usual operators, commas and
// keywords -- under any config, and two tokens are never joined into a
// comment (`a - -1` must not become `a--1`).
func TestFormat_UnarySigns(t *testing.T) {
	all := DefaultRules()
	all.RequireExplicitAS, all.LeadingComma = true, true
	configs := map[string]RulesConfig{
		"default":     DefaultRules(),
		"all":         all,
		"operators":   {OperatorSpacing: true},
		"select list": {FormatSelectList: true}, // no operator spacing
		"align only":  {AlignClauses: true},
	}
	for _, tc := range []struct {
		input string
		signs []string // must appear in the output, ignoring case
	}{
		{"select f(a => -1) from t", []string{"=> -1"}},
		{"select * from t at (offset => -60)", []string{"=> -60"}},
		{"select * from t before (offset => -3600)", []string{"=> -3600"}},
		{"select x -> -x from t", []string{"-> -x"}},
		{"select arr[-1] from t", []string{"[-1]"}},
		{"select [-1, -2]", []string{"[-1, -2]"}},
		{"select a is distinct from -1 from t", []string{"from -1 from"}},
		{"select -1, a, -a.b from t", []string{"-1,", "-a.b"}},
		{"select a from t where a = -1 or a between -2 and -1", []string{"-1", "-2"}},
		{"select a from t where a in (-1, -2)", []string{"(-1, -2)"}},
		{"select case when a then -1 else -2 end from t", []string{"then -1", "else -2"}},
		{"select a * -1, a % -1 from t", []string{"* -1", "% -1"}},
		{"select dateadd(day, -1, current_date)", []string{", -1,"}},
		{"insert into t values (-1, -2)", []string{"(-1, -2)"}},
		{"update t set a = -1", []string{"-1"}},
		{"select a from t order by -a", []string{"by -a"}},
		{"select - - 1", []string{"- -1"}},
		// doesn't parse (two aliases: invalid SQL): the fallback heuristic applies
		{"select f(a => -1) from t tx ty", []string{"=> -1"}},
	} {
		for name, rules := range configs {
			t.Run(name+"/"+tc.input, func(t *testing.T) {
				got, err := Format(tc.input, &Config{Rules: rules})
				if err != nil {
					t.Fatal(err)
				}
				flat := strings.ToLower(strings.Join(strings.Fields(got), " "))
				for _, sign := range tc.signs {
					if !strings.Contains(flat, sign) {
						t.Errorf("want %q in:\n%s", sign, got)
					}
				}
			})
		}
	}
	// a sign after a binary '-' must never be joined into a line comment
	for name, rules := range configs {
		t.Run(name+"/comment hazard", func(t *testing.T) {
			got, err := Format("select a - -1, b / -1 from t", &Config{Rules: rules})
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(got, "--") || strings.Contains(got, "/*") || strings.Contains(got, "//") {
				t.Errorf("tokens joined into a comment:\n%s", got)
			}
		})
	}
	got, err := Format("select * from t at (offset => -60)", &Config{Rules: DefaultRules()})
	if want := "SELECT *\n  FROM t AT (OFFSET => -60)"; err != nil || strings.TrimSpace(got) != want {
		t.Errorf("got %q (%v), want %q", strings.TrimSpace(got), err, want)
	}
}

// TestFormat_IdentifierTableSource is a regression test for #45:
// IDENTIFIER(...) names a table wherever a table name can go, so a FROM or
// JOIN source written with it must parse -- otherwise the whole statement
// skips the parse-driven rules and is left as written.
func TestFormat_IdentifierTableSource(t *testing.T) {
	for _, input := range []string{
		`select * from identifier('my_table') t where a = 1`,
		`select * from identifier($tbl) as t`,
		`select * from identifier(:tbl)`,
		`select a from t join identifier('db.sch.u') u on t.id = u.id`,
		`select * from identifier('t') at (offset => -60)`,
		`select * from table(identifier('t'))`,
	} {
		t.Run(input, func(t *testing.T) {
			if _, _, syntaxErrors := parseWithMode(input, false, false); syntaxErrors > 0 {
				t.Errorf("%d syntax error(s)", syntaxErrors)
			}
		})
	}
	got, err := Format(`select * from identifier('my_table') t where a = 1`, &Config{Rules: DefaultRules()})
	if want := "SELECT *\n  FROM IDENTIFIER('my_table') t\n WHERE a = 1"; err != nil || strings.TrimSpace(got) != want {
		t.Errorf("got %q (%v), want %q", strings.TrimSpace(got), err, want)
	}
}

// TestParse_StageQueries is a regression test for #44: querying staged
// files directly (FROM @stage[/path] [(FILE_FORMAT => ..., PATTERN => ...)]
// [alias]) and stage paths with file names (a '.' in a segment) must parse,
// or the statement skips every parse-driven rule.
// https://docs.snowflake.com/en/user-guide/querying-stage
func TestParse_StageQueries(t *testing.T) {
	for _, input := range []string{
		`select $1, $2 from @mystage`,
		`select t.$1, t.$2 from @mystage t`,
		`select $1 from @mystage/path/ (file_format => 'myformat', pattern => '.*[.]csv') as t`,
		`select $1 from @db.sch.mystage/data/2024/ (pattern => '.*')`,
		`select $1, metadata$filename from @~/staged/`,
		`select $1 from @%orders`,
		`select $1:a::string from @mystage/a.json t join u on t.$1:id = u.id`,
		`copy into t from @mystage/a.csv`,
		`copy into t from @mystage/dir/data.json.gz`,
		`list @mystage/path/a.csv`,
		`list @mystage/data/2024/01/`,
		// options after a stage path still parse (a path part is any id_)
		`put file:///tmp/a.csv @s/dir/ parallel=4 auto_compress=true`, // PUT's options are order-fixed in the grammar
		`copy into t from @s/dir/ pattern='.*' file_format=(type=csv) on_error=continue`,
		`get @s/dir/ file:///tmp/ parallel=4`,
	} {
		t.Run(input, func(t *testing.T) {
			if _, _, syntaxErrors := parseWithMode(input, false, false); syntaxErrors > 0 {
				t.Errorf("%d syntax error(s)", syntaxErrors)
			}
		})
	}
	// parse-driven rules now apply: keywords are uppercased
	got, err := Format(`select $1 from @mystage (file_format => 'f') t where $1 = 'x'`, &Config{Rules: DefaultRules()})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"SELECT $1", "FILE_FORMAT => 'f'", "WHERE $1 = 'x'"} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in:\n%s", want, got)
		}
	}
}

// TestFallbackFixtures_DoNotParse keeps the statements other tests use to
// exercise the token-only (unparseable) path honest: if the grammar ever
// accepts one, those tests silently stop covering that path.
func TestFallbackFixtures_DoNotParse(t *testing.T) {
	for _, input := range []string{
		`select f(a => -1) from t tx ty`,
		`select $1 from @mystage/dir/a.csv tx ty`,
		`select count(*) from t tx ty`,
	} {
		if _, _, syntaxErrors := parseWithMode(input, false, false); syntaxErrors == 0 {
			t.Errorf("%q now parses; pick another fallback fixture", input)
		}
	}
}

// TestDollarQuotedStrings is a regression test for #37: a dollar-quoted
// string constant ($$...$$) is valid anywhere a string literal is, so it
// must parse in expressions and options, and its contents -- arbitrary
// text, often a function body -- must come out exactly as written.
// https://docs.snowflake.com/en/sql-reference/data-types-text#dollar-quoted-string-constants
func TestDollarQuotedStrings(t *testing.T) {
	for _, input := range []string{
		`select $$it's$$ as s from t`,
		`select a from t where b = $$x$$ and c like $$%y%$$`,
		`select concat($$a$$, 'b'), $$multi
line$$ from t`,
		`insert into t values ($$it's$$, 1)`,
		`create table t (a int) comment = $$it's a table$$`,
		`create function f() returns int language sql as $$ select 1 $$`,
		`create procedure p() returns int language sql as $$ begin return 1; end $$`,
		`execute immediate $$ select 1 $$`,
	} {
		t.Run(input, func(t *testing.T) {
			if _, _, syntaxErrors := parseWithMode(input, false, false); syntaxErrors > 0 {
				t.Errorf("%d syntax error(s)", syntaxErrors)
			}
			all := DefaultRules()
			all.IdentifierCase = "upper"
			got, err := Format(input, &Config{Rules: all})
			if err != nil {
				t.Fatal(err)
			}
			for _, quoted := range regexp.MustCompile(`(?s)\$\$.*?\$\$`).FindAllString(input, -1) {
				if !strings.Contains(got, quoted) {
					t.Errorf("dollar-quoted string %q not kept exactly:\n%s", quoted, got)
				}
			}
		})
	}
	got, err := Format(`select $$it's$$ s from t where b = $$x$$`, &Config{Rules: DefaultRules()})
	if want := "SELECT $$it's$$ s\n  FROM t\n WHERE b = $$x$$"; err != nil || strings.TrimSpace(got) != want {
		t.Errorf("got %q (%v), want %q", strings.TrimSpace(got), err, want)
	}

	// the guard compares a dollar-quoted string's contents exactly, as for
	// a quoted string: a rule that changed them must be refused
	for _, tc := range []struct{ input, output string }{
		{`select $$abc$$ from t`, `SELECT $$ABC$$ FROM t`},
		{`create function f() returns int language sql as $$ select 1 $$`, `CREATE FUNCTION f() RETURNS INT LANGUAGE SQL AS $$ SELECT 1 $$`},
	} {
		if err := checkFormatted(tc.input, tc.output, DefaultRules()); err == nil {
			t.Errorf("guard accepted a changed dollar-quoted string: %q -> %q", tc.input, tc.output)
		}
	}
}
