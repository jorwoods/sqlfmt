# AGENTS.md

## Codebase Map

- **main.go**: CLI entry point. Runs `cmd.Execute()`.
- **cmd/root.go**: Cobra CLI setup. Handles file input/output and invokes the formatter.
- **formatter/**: Core formatting logic and configuration.
  - `format.go`, `rules.go`, `alias_as.go`: Formatting rules and orchestration (`alias_as.go` is `require_explicit_as`, driven by the parse tree).
  - `statement_layout.go`: ALTER TABLE (#12), UPDATE ... SET (#13) and MERGE (#47) layout under `align_clauses`, including `leading_comma` for their lists; finds statements and list items from the parse tree of the rendered output.
  - `paren_spacing.go`: Space before `(` after a word, from the parse tree of the rendered output (none for functions, data types, table functions and identifiers; one after other keywords). Shares one parse with `statement_layout.go` via `formatRendered`.
  - `keyword_case.go`: `uppercase_keywords`; keywords are token types whose lexer rule is a literal word (from the generated lexer's literal names), excluding `id_` names and function names. Also `retypeKeywordNames`, run after every token rule: a keyword the tree parses as a name (a column called `join`) gets the ID token type so the token-type-driven renderer treats it as a name.
  - `identifier_case.go`: The `identifier_case` rule; finds identifiers from the parse tree (`id_` nodes that aren't function names).
  - `parse_scope.go`: Parsing. `parseScript` parses once, staged for speed (whole script with SLL; else each statement SLL-then-LL; else whole script LL), into a `parsedSQL` whose `forEachTrustedTree` gives tree-driven rules the trees they can trust. `parseRendered` reuses the input's parse for the rendered output by pairing tokens, instead of parsing it again.
  - `comments.go`: Re-inserts every comment, verbatim, into the rendered output as the pipeline's last step (renderers emit no comments). A trailing line comment is anchored to the token before it and stays at the end of that token's line. A comment next to a token the guard doesn't compare (AS, ASC) stays on its side of it (#59).
  - `tree_render.go`: Prototype parse-tree renderer, not yet used by the formatting pipeline.
  - `alias_align.go`: `align_aliases` (#46): pads before each alias (or its AS) so a vertical SELECT list's aliases, and separately a FROM clause's table-source aliases, line up; long items are left out (thresholds are constants there). Runs as the pipeline's last width-changing pass (after comments are restored, so it measures lines as written), from a `parseRendered` of that output, and reads AS from the output's tokens since `require_explicit_as` may have inserted it.
  - `stage_ref.go`: `glueStageReferences`, run after the token rules: an `@` stage reference and the tokens written against it (`@db.sch.stg/path/`, `@~`, `@%t`) render as one unit, in the input's original text (#42).
  - `unary_sign.go`: `glueUnarySigns`, run last among the token rules: each unary sign the parse tree finds is joined to its operand's first token (taking its type), so `-60` renders as one value everywhere (#43). `joinsIntoComment` in `rules.go` keeps both token joiners from ever writing `--`, `/*` or `//`.
  - `guard.go`: `Format`, the checked entry point the CLI uses. It refuses (error, no output) when the input can't be fully tokenized, or when the re-tokenized output's tokens or comments differ from the input beyond what the enabled rules intend.
  - `subquery_indent.go`: Indents multi-line subqueries (contents 2 past the `(` line, `)` on its own line), always; `indent_subquery` also breaks out one-line ones. Token-based and idempotent.
  - `config.go`: Loads/parses `sqlfmt.yaml` config, defines rule toggles, and validates non-boolean rule values (`identifier_case`).
  - `config_test.go`, `format_test.go`: Unit tests for config, formatting and the guard. `zzz_tree_debug_test.go` prints `tree_render.go` output for inspection.
- **parser/**: ANTLR-generated Snowflake SQL grammar, lexer, and parser. Do not edit generated files directly.
  - Generated `.go`/`.interp`/`.tokens` files are gitignored; CI regenerates them from the `.g4` files with ANTLR 4.13.1. Fix grammar bugs in `SnowflakeParser.g4` / `SnowflakeLexer.g4`, then regenerate locally from `parser/` with `uvx --from antlr4-tools antlr4 -v 4.13.1 -Dlanguage=Go -o . SnowflakeLexer.g4 SnowflakeParser.g4` (installs a JRE under `~/.jre` on first run).
  - The `.g4` files are vendored from [antlr/grammars-v4 `sql/snowflake`](https://github.com/antlr/grammars-v4/tree/master/sql/snowflake) at commit `b71a3b59c`, plus local fixes, each proposed upstream; when an upgrade includes one, drop it from this list:
    - `order_item` is just `expr` (no separate `id_`/`num`, which made SLL fail on `ORDER BY t.a`) — [grammars-v4#5355](https://github.com/antlr/grammars-v4/pull/5355) (#36 step 1)
    - Expression precedence: in `expr`, IS / IN / LIKE / ILIKE / RLIKE / LIKE ANY and BETWEEN (moved from `predicate`) come right after comparison, ahead of NOT/AND/OR, and forms ending in a grouped or optional operand (IS NOT DISTINCT FROM, LIKE ... ESCAPE) are split so the operand is precedence-limited. Covered by `TestParse_ExpressionPrecedence` — [grammars-v4#5356](https://github.com/antlr/grammars-v4/pull/5356) (#36 step 2)
    - `object_ref` takes `object_name_or_identifier`, so `FROM IDENTIFIER('t')` / `IDENTIFIER($v)` / `IDENTIFIER(:v)` is a table source, and `IDENTIFIER()` accepts a session variable (`ID2`) — upstream PR to be drafted (#45)
    - Stage sources and paths: `object_ref` accepts `stage_location stage_query_options? table_as_alias?` (`FROM @stage[/path] (FILE_FORMAT => …, PATTERN => …) t`), and `stage_path` segments are `id_` / numbers / file-format names joined by dots (`/data/2024/a.csv`) — upstream PR to be drafted (#44)
    - Dollar-quoted strings: `string` and `literal` accept `DBL_DOLLAR`, and the now-redundant explicit `| DBL_DOLLAR` alternatives (function/procedure bodies, service spec, EXECUTE IMMEDIATE) are removed — upstream PR to be drafted (#37)
  - `TestParse_LocalGrammarFixes` in `format_test.go` has a statement for each local fix that only parses with it.
  - To upgrade: copy upstream's `.g4` files in, re-apply the local fixes (the diff between our `.g4` and upstream at the vendored commit), regenerate, and update this commit hash. Check `diff` against upstream shows only the listed fixes. If upstream changed a fix we also have (as with #5339), keep ours only if it's still needed, and say why in the list.
  - Upstreamed fixes (#5338 qualifier DOT, #5340 window frames, #5341 bind variables, #5342 no `@` in identifiers, #5349 CTE ambiguity, #5353 greedy table aliases) keep their statements in `TestParse_LocalGrammarFixes` as regression tests.
- **sqlfmt.yaml**: Example config for rule toggles (see README for all options).
- **.editorconfig**: Enforces spaces-only indentation and other style rules.
- **README.md**: Project overview, rule documentation, and contribution guide.
- **.github/copilot-instructions.md**: Agent-specific and contributor instructions.

## Directory Roles & Naming

- **formatter/**: All formatting logic, config, and tests. Naming is explicit: `*_test.go` for tests, `config.go` for config, `rules.go` for rule logic.
- **parser/**: Only grammar and generated parser/lexer for Snowflake SQL.
- **cmd/**: CLI wiring and argument handling.
- **.github/**: Agent and automation instructions.

## Configuration Wiring

- Rules are toggled in `sqlfmt.yaml` under the `rules:` key.
- `formatter/config.go` defines the `Config` struct and loads config, searching up the directory tree.
- All new rules must be added to `sqlfmt.yaml`, `formatter/config.go`, and documented in `README.md`.

## Test Locations

- All tests are in `formatter/format_test.go` and `formatter/config_test.go`.
- Tests cover config parsing, rule application, and edge cases.

## TDD Workflow Requirement

- **Always use test-driven development (TDD) when making changes.**
- **Write or update tests before implementing or refactoring code.**
- For every new feature, bugfix, or refactor, create or modify the relevant test(s) first, then implement the code to make the tests pass.
- Tests should clearly describe the expected behavior and edge cases before code changes are made.
- This applies to all rules, config, and user-facing features.


## Local Norms
- **Go import order**: Always keep import statements at the top of Go files, before any type, var, or function declarations.
- **Spaces only**: No tabs for indentation or alignment (enforced by `.editorconfig`).
- **Conventional Commits**: All commit messages must follow [Conventional Commits](https://www.conventionalcommits.org/) style.
- **Rule changes**: Every new formatting rule must have a config entry, code, tests, and documentation, including its default in `DefaultRules()` and the README rules table's Default column.
- **Config loader**: `--config` (`LoadConfigFile`) wins outright. Otherwise `LoadConfigFor` searches up the directory tree for `sqlfmt.yaml` from the SQL file's directory, then from the working directory, then tries the user config (`sqlfmt/sqlfmt.yaml` in `os.UserConfigDir`). Files are never merged; the first found is decoded onto `DefaultRules()`, so a rule it doesn't set takes its built-in default. Config tests must call `isolateUserConfig` so a real user config can't affect them.
- **User-facing features**: Must be documented in `README.md`.
- **Tests required**: All new features must have corresponding tests.
- **Grammar-driven**: No hand-maintained keyword lists; always use the grammar.
- **Never change tests to match broken code**: Always fix the code to pass the tests, not the other way around.
- **Token stream only:** All new formatting rules must operate directly on the token stream, not on an intermediate string representation. This ensures grammar-driven, robust, and future-proof formatting.
- **Document new rules**: Any new rules must also be documented in README.md
- **Bug fixes**: Whenever a bug is fixed, add a regression test to ensure it doesn't come back up.
- **Never silently change SQL**: A rule that adds, removes or replaces tokens (not just whitespace or case) must declare that change in `normalizeGuardTokens` in `guard.go`; otherwise `Format` will refuse its output. Never weaken the guard to make a refusal go away — fix the rule.
- **Keep the grammar SLL-friendly**: parsing is fast only when SLL prediction succeeds; a construct SLL can't decide (non-greedy subrules, ambiguous alternatives) sends every statement using it to full LL, hundreds of times slower. Grammar changes must keep `TestSLL_ParsesCommonStatements` and `TestTwoStageParse_MatchesFullLL` passing, and `BenchmarkFormat` shows the cost.
- **Broad coverage over one-off cases**: When bugs in a rule keep surfacing one at a time, write a broad corpus test of real Snowflake syntax for that rule (see `requireExplicitASCorpus` in `format_test.go`) before fixing, rather than adding cases only for the bug in hand.

## Self-correction

- If the code map above is discovered to be stale, update it immediately.
- If the user gives a correction about how work should be done in this repo, add it to "Local Norms" (or another clearly labeled section) so future sessions inherit it.
