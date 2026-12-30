package formatter

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

type RulesConfig struct {
	UppercaseKeywords             bool `yaml:"uppercase_keywords"`
	AlignClauses                  bool `yaml:"align_clauses"`
	StripQuotes                   bool `yaml:"strip_quotes"`
	FormatSelectList              bool `yaml:"format_select_list"`
	RequireExplicitAS             bool `yaml:"require_explicit_as"`
	TrailingSemicolon             bool `yaml:"trailing_semicolon"`
	StripTrailingWhitespace       bool `yaml:"strip_trailing_whitespace"`
	NormalizeNotEqual             bool `yaml:"normalize_not_equal"`
	OperatorSpacing               bool `yaml:"operator_spacing"`
	BlankLinesBetweenStatements   bool `yaml:"blank_lines_between_statements"`
	NewlineBeforeAndOr            bool `yaml:"newline_before_and_or"`
	NormalizeBoolean              bool `yaml:"normalize_boolean"`
	UppercaseFunctions            bool `yaml:"uppercase_functions"`
	NewlineBeforeJoin             bool `yaml:"newline_before_join"`
	NewlineBeforeOn               bool `yaml:"newline_before_on"`
	IndentCaseWhen                bool `yaml:"indent_case_when"`
	LeadingComma                  bool `yaml:"leading_comma"`
	NormalizeNullComparison       bool `yaml:"normalize_null_comparison"`
	TrailingNewline               bool `yaml:"trailing_newline"`
	NewlineBeforeLimit            bool `yaml:"newline_before_limit"`
	NormalizeOrderDirection       bool `yaml:"normalize_order_direction"`
	CTEFormatting                 bool `yaml:"cte_formatting"`
	LeadingCommaCTE               bool `yaml:"leading_comma_cte"`
	RemoveRedundantParens         bool `yaml:"remove_redundant_parens"`
	NewlineBeforeSetOp            bool `yaml:"newline_before_set_op"`
	IndentSubquery                bool `yaml:"indent_subquery"`
	NewlineBeforeGroupBy          bool `yaml:"newline_before_group_by"`
	NewlineBeforeOrderBy          bool `yaml:"newline_before_order_by"`
	NewlineBeforeHaving           bool `yaml:"newline_before_having"`
	InlineOverride                bool `yaml:"inline_override"`
	AlignAliases                  bool `yaml:"align_aliases"`
	// IdentifierCase recases bare identifiers: "upper", "lower", or
	// "preserve" (also the default when empty).
	IdentifierCase                string `yaml:"identifier_case"`
}

// validate reports a rule value the formatter can't use.
func (r RulesConfig) validate() error {
	switch r.IdentifierCase {
	case "", "preserve", "upper", "lower":
		return nil
	}
	return fmt.Errorf("identifier_case: invalid value %q (want upper, lower or preserve)", r.IdentifierCase)
}

type Config struct {
	Rules RulesConfig `yaml:"rules"`
}

// DefaultRules returns the built-in rule settings: what formatting with no
// config uses, and the value of any rule a config file doesn't set.
func DefaultRules() RulesConfig {
	return RulesConfig{
		UppercaseKeywords:  true,
		AlignClauses:       true,
		StripQuotes:        true,
		FormatSelectList:   true,
		OperatorSpacing:    true,
		NewlineBeforeJoin:  true,
		NewlineBeforeOn:    true,
		NewlineBeforeAndOr: true,
	}
}

// LoadConfig searches for sqlfmt.yaml in the current or parent directories.
// It returns nil, nil if there is none.
func LoadConfig() (*Config, error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	return loadConfigFrom(dir)
}

// LoadConfigFor finds the sqlfmt.yaml that applies to the SQL file at path,
// trying in order:
//
//  1. the nearest sqlfmt.yaml in the file's directory or its parents, so a
//     project's config applies wherever sqlfmt is run from;
//  2. the nearest one in the current directory or its parents (LoadConfig);
//  3. the user config, sqlfmt/sqlfmt.yaml in os.UserConfigDir (for example
//     ~/.config/sqlfmt/sqlfmt.yaml on Linux).
//
// The first file found is used in full; files are never merged. It returns
// nil, nil if none is found.
func LoadConfigFor(path string) (*Config, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if cfg, err := loadConfigFrom(filepath.Dir(abs)); err != nil || cfg != nil {
		return cfg, err
	}
	if cfg, err := LoadConfig(); err != nil || cfg != nil {
		return cfg, err
	}
	userPath, ok := userConfigPath()
	if !ok {
		return nil, nil
	}
	if _, err := os.Stat(userPath); err != nil {
		return nil, nil
	}
	return readConfig(userPath)
}

// LoadConfigFile loads the config file at path, with no discovery. A missing
// or invalid file is an error.
func LoadConfigFile(path string) (*Config, error) {
	return readConfig(path)
}

// userConfigPath returns the user config file's path: sqlfmt/sqlfmt.yaml in
// os.UserConfigDir. ok is false if the user config directory is unknown.
func userConfigPath() (path string, ok bool) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", false
	}
	return filepath.Join(dir, "sqlfmt", "sqlfmt.yaml"), true
}

// loadConfigFrom loads the nearest sqlfmt.yaml in dir or its parents.
func loadConfigFrom(dir string) (*Config, error) {
	for {
		configPath := filepath.Join(dir, "sqlfmt.yaml")
		if _, err := os.Stat(configPath); err == nil {
			return readConfig(configPath)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return nil, nil // not found
}

// readConfig parses the config file at path. It decodes onto
// DefaultRules, so a rule the file doesn't set keeps its built-in default;
// an empty file is all defaults.
func readConfig(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg := Config{Rules: DefaultRules()}
	if err := yaml.NewDecoder(f).Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := cfg.Rules.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &cfg, nil
}
