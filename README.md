# sqlfmt

A future-proof SQL formatter for Snowflake SQL, driven by ANTLR grammar.

## Overview

**sqlfmt** is a command-line tool and Go library for formatting SQL code written for the Snowflake data platform. It uses a parser and lexer generated from the official Snowflake SQL grammar (ANTLR), ensuring that all keyword, function, and clause logic is always in sync with the grammar—no hand-maintained keyword lists or brittle regexes.

- **Grammar-driven:** All keyword and function detection is based on the generated parser/lexer, not custom slices or maps.
- **Consistent formatting:** Uppercases keywords and function names, aligns clauses, and formats SELECT lists for readability.
- **Spaces only:** All output uses spaces for alignment and indentation (never tabs). See `.editorconfig` for enforcement.
- **Robust and maintainable:** Changes to the grammar are automatically reflected in formatting logic, making the tool future-proof.

## Formatting Rules and Config

You can enable or disable individual formatting rules via `sqlfmt.yaml`. sqlfmt uses the first config it finds, in this order:

1. `--config <path>` (`-c`), if given. No search is done, and a missing or invalid file is an error.
2. The nearest `sqlfmt.yaml` in the SQL file's directory or its parents, so a project's config applies wherever sqlfmt is run from.
3. The nearest `sqlfmt.yaml` in the current directory or its parents.
4. Your user config, `sqlfmt/sqlfmt.yaml` in your user config directory: `~/.config/sqlfmt/sqlfmt.yaml` on Linux (or `$XDG_CONFIG_HOME/sqlfmt/sqlfmt.yaml`), `~/Library/Application Support/sqlfmt/sqlfmt.yaml` on macOS, and `%AppData%\sqlfmt\sqlfmt.yaml` on Windows.
5. Built-in defaults.

Configs are never merged with each other: the first file found is used, and any rule it doesn't set takes its built-in default (the **Default** column below). Set a rule to `false` to turn off one that defaults to on. An empty `sqlfmt.yaml` means all defaults:

| Rule                           | Config Key                         | Default | Description                                                          |
|--------------------------------|------------------------------------|---------|----------------------------------------------------------------------|
| Uppercase Keywords             | `uppercase_keywords`               | `true`  | Uppercase every SQL keyword, as defined by the grammar. A keyword used as a name (a column called `range`) keeps its case, function names are left to `uppercase_functions`, and statements the grammar can't parse are left as written |
| Uppercase Functions            | `uppercase_functions`              | `false` | Uppercase all SQL built-in function names                            |
| Align Clauses                  | `align_clauses`                    | `true`  | Align major SQL clauses for readability. In ALTER TABLE, the action after the table name goes on its own line, and each further column of an ADD, DROP or ALTER COLUMN list is aligned under the first. In UPDATE, SET goes on its own line, right-aligned with the other clauses, and each further assignment is aligned under the first. In MERGE, USING, ON, each WHEN branch, a branch's SET and an INSERT's VALUES go on their own lines, right-aligned the same way; SET's assignments are aligned as in UPDATE, and a branch's condition (`WHEN MATCHED AND ...`) stays on its WHEN line |
| Strip Quotes                   | `strip_quotes`                     | `true`  | Remove quotes from an identifier only when the bare name is the same identifier: already uppercase (Snowflake resolves bare names as uppercase, so `"USER_ID"` is `USER_ID`), and a single plain identifier — no spaces, symbols, escaped quotes or leading digit, and not a keyword. `"user_id"`, `"Display Name"` and `"SELECT"` stay quoted |
| Format SELECT List             | `format_select_list`               | `true`  | Format long SELECT lists vertically and aligned                      |
| Require Explicit AS            | `require_explicit_as`              | `false` | Require all column and table aliases to use the AS keyword. Aliases are found from the grammar; a statement the grammar can't parse is left unchanged |
| Strip Trailing Whitespace      | `strip_trailing_whitespace`        | `false` | Remove trailing spaces and tabs from each line of output             |
| Trailing Semicolon             | `trailing_semicolon`               | `false` | End the output with a single `;` on its own line, replacing any trailing semicolons |
| Normalize Not Equal            | `normalize_not_equal`              | `false` | Rewrite `<>` to `!=`                                                 |
| Normalize Boolean              | `normalize_boolean`                | `false` | Normalize boolean literals to a consistent case (e.g. `TRUE`/`FALSE`) |
| Operator Spacing               | `operator_spacing`                 | `true`  | Ensure spaces around operators; `false` enables compact mode (`a=b`). Path/cast operators and subscripts are always tight (`v:k`, `x::int`, `arr[0]`) |
| Blank Lines Between Statements | `blank_lines_between_statements`   | `false` | Insert a blank line between SQL statements                           |
| Newline Before AND/OR          | `newline_before_and_or`            | `true`  | Place AND/OR at the start of a new line in WHERE/HAVING/QUALIFY clauses, and in a JOIN's ON condition when the ON is on its own line. AND/OR inside parentheses, and the AND of `BETWEEN ... AND`, stay inline |
| Newline Before JOIN            | `newline_before_join`              | `true`  | Place each JOIN clause on a new line                                 |
| Newline Before ON              | `newline_before_on`                | `true`  | Place the ON condition of a JOIN on a new line                       |
| Indent CASE WHEN               | `indent_case_when`                 | `false` | Place WHEN, ELSE, and END each on their own indented line in CASE expressions |
| Leading Comma                  | `leading_comma`                    | `false` | Place commas at the start of each item line rather than the end of the previous line, in SELECT lists, ALTER TABLE column lists and UPDATE and MERGE SET lists |
| Normalize NULL Comparison      | `normalize_null_comparison`        | `false` | Rewrite `= NULL` to `IS NULL` and `!= NULL` / `<> NULL` to `IS NOT NULL`            |
| Trailing Newline               | `trailing_newline`                 | `false` | Ensure the output ends with exactly one newline character                            |
| Newline Before LIMIT/OFFSET    | `newline_before_limit`             | `false` | Place LIMIT and OFFSET each on their own line                                        |
| Normalize Order Direction      | `normalize_order_direction`        | `false` | Add explicit `ASC` to every ORDER BY item that has no direction keyword (requires `align_clauses`) |
| CTE Formatting                 | `cte_formatting`                   | `false` | Indent CTE body 2 spaces, place closing `)` on its own line, and add a blank line between CTEs |
| Leading Comma CTE              | `leading_comma_cte`                | `false` | Move the CTE separator comma to the start of the next CTE's line (no-op when `cte_formatting` is enabled) |
| Remove Redundant Parentheses   | `remove_redundant_parens`          | `false` | Remove unnecessary parentheses around simple expressions in WHERE, AND, OR, ON, and HAVING clauses |
| Newline Before Set Operation   | `newline_before_set_op`            | `false` | Place UNION, INTERSECT, and EXCEPT each on their own line                                          |
| Indent Subquery                | `indent_subquery`                  | `false` | Also break subqueries that fit on one line onto their own lines. A subquery that spans several lines is always indented, whether or not this is on: its contents go 2 spaces past the line its `(` is on, and the `)` starts its own line at that line's indentation |
| Newline Before GROUP BY        | `newline_before_group_by`          | `false` | Place GROUP BY on its own line                                                                     |
| Newline Before ORDER BY        | `newline_before_order_by`          | `false` | Place ORDER BY on its own line                                                                     |
| Newline Before HAVING          | `newline_before_having`            | `false` | Place HAVING on its own line                                                                       |
| Inline Override                | `inline_override`                  | `false` | Keep simple single-table statements on one line even when other newline rules are enabled; queries with JOINs, CTEs, line comments, or a collapsed length over 120 characters are left multi-line. Each statement is judged on its own, and only whitespace between tokens changes, so string literals are untouched |
| Align Aliases                  | `align_aliases`                    | `false` | Line up the aliases of a vertical SELECT list in one column, and separately those of a FROM clause's table sources (FROM and each JOIN). The alias itself lines up, with or without `AS`. Only items on one line take part, and a particularly long item (ending past column 60, or more than twice the list's median width and 20 columns wider) keeps one space while the rest align. Lists kept on one line are left alone |
| Identifier Case                | `identifier_case`                  | `preserve` | Recase unquoted identifiers: `upper`, `lower`, or `preserve` (default). Snowflake resolves unquoted identifiers case-insensitively, so this never changes meaning. Quoted identifiers (`"MyCol"`) are case-sensitive and never recased, and function names are left to `uppercase_functions`. Statements the grammar can't parse are left as written |

Example `sqlfmt.yaml`:

```yaml
rules:
  uppercase_keywords: true
  uppercase_functions: true
  align_clauses: true
  strip_quotes: true
  format_select_list: true
  require_explicit_as: false
  strip_trailing_whitespace: true
  normalize_not_equal: true
  normalize_boolean: true
  operator_spacing: true
  blank_lines_between_statements: true
  newline_before_and_or: true
  newline_before_join: true
  newline_before_on: true
  indent_case_when: true
  leading_comma: false
  normalize_null_comparison: true
  trailing_newline: true
  newline_before_limit: true
  normalize_order_direction: true
  cte_formatting: true
  leading_comma_cte: false
  remove_redundant_parens: false
  newline_before_set_op: false
  indent_subquery: false
  newline_before_group_by: false
  newline_before_order_by: false
  newline_before_having: false
  inline_override: false
  align_aliases: false
  identifier_case: preserve
```

## Features

- Uppercases all SQL keywords and built-in function names.
- Aligns major SQL clauses (SELECT, FROM, WHERE, etc.) for readability.
- Formats long SELECT lists vertically, with consistent indentation.
- Strips quotes from identifiers when safe.
- Spaces parentheses from the grammar: a function, data type, table function or table name hugs its `(` (`sum(a)`, `NUMBER(10, 2)`, `TABLE(FLATTEN(...))`, `t(a INT)`), and a keyword is followed by a space (`EXISTS (`, `VALUES (`, `PRIMARY KEY (`, `CLUSTER BY (`).
- Designed for Snowflake SQL, but extensible to other dialects with grammar changes.

## Usage

### As a CLI

```
go run main.go input.sql > output.sql
```

Or build and install:

```
go build -o sqlfmt
./sqlfmt input.sql > output.sql
```

### Safety: sqlfmt never silently changes your SQL

Before printing anything, sqlfmt re-tokenizes its output and checks it against the input: every token and comment must still be there, changed only in the ways the enabled rules are meant to change them (casing, an inserted `AS`, `<>` to `!=`, and so on). If the check fails, sqlfmt prints nothing to stdout, prints the reason and its location to stderr, and exits with status 1:

```
$ ./sqlfmt report.sql
report.sql: refusing to format: comment "-- daily report" at line 1:1 would be dropped
```

It also refuses input containing characters the lexer can't tokenize (such as a stray `#`), since those would otherwise be dropped.

**Comments pass through unmodified.** A comment on its own line stays on its own line, indented to the code that follows it. A block comment beside code stays just before the token it preceded. A line comment after code (`select a, -- note`) stays at the end of that code's line; if the formatter puts more code on that line, the code moves to the next line, so the comment can never comment it out. Because nothing is written on failure, `./sqlfmt f.sql > f.tmp && mv f.tmp f.sql` can't replace a file with altered SQL.

### As a Library

Use `Format`, which applies the same safety check and returns an error instead of altered SQL:

```go
import "github.com/jorwoods/sqlfmt/formatter"

cfg, err := formatter.LoadConfig()
if err != nil {
    // handle
}
formatted, err := formatter.Format(rawSQL, cfg)
if err != nil {
    // sqlfmt refused: err says what would have changed, and where
}
```

`FormatSQL` and `FormatSQLWithConfig` format without the check.

## Development

- The formatter logic is in `formatter/rules.go` and `formatter/format.go`.
- The grammar and generated parser/lexer are in the `parser/` directory.
- All formatting rules are driven by the generated grammar—no custom keyword or function lists.
- Tests are in `formatter/format_test.go` and `formatter/config_test.go`.
- Code style is enforced by `.editorconfig` (spaces only).
- **When adding a new rule:**
  - Add a config entry in `sqlfmt.yaml` and `formatter/config.go`.
  - Document the rule in this README.
  - Add or update tests.
  - Use a [Conventional Commits](https://www.conventionalcommits.org/) style commit message.

## License

MIT License. See [LICENSE](LICENSE) for details.
