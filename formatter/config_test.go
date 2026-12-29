package formatter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	// Write a temporary config file
	configYAML := `rules:
  uppercase_keywords: false
  align_clauses: true
  strip_quotes: false
  format_select_list: true
`
	tmp := "test_sqlfmt.yaml"
	if err := os.WriteFile(tmp, []byte(configYAML), 0644); err != nil {
		t.Fatalf("failed to write temp config: %v", err)
	}
	defer os.Remove(tmp)

	// Change working dir to current for config search
	cwd, _ := os.Getwd()
	defer os.Chdir(cwd)
	os.Chdir(".")

	// Rename to match loader expectation
	os.Rename(tmp, "sqlfmt.yaml")
	defer os.Remove("sqlfmt.yaml")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if cfg == nil {
		t.Fatal("expected config, got nil")
	}
	if cfg.Rules.UppercaseKeywords {
		t.Error("expected UppercaseKeywords to be false")
	}
	if !cfg.Rules.AlignClauses {
		t.Error("expected AlignClauses to be true")
	}
	if cfg.Rules.StripQuotes {
		t.Error("expected StripQuotes to be false")
	}
	if !cfg.Rules.FormatSelectList {
		t.Error("expected FormatSelectList to be true")
	}
}

func TestFormatSQLWithConfig(t *testing.T) {
	cfg := &Config{
		Rules: RulesConfig{
			UppercaseKeywords: false,
			AlignClauses:      true,
			StripQuotes:       false,
			FormatSelectList:  true,
		},
	}
	input := `select "ID", "NAME" from "USERS" where "AGE" > 30`
	got := FormatSQLWithConfig(input, cfg)
	if strings.Contains(got, "SELECT") {
		t.Error("expected keywords to not be uppercased")
	}
	if strings.Contains(got, "\"") {
		// Quotes should remain
	} else {
		t.Error("expected quoted identifiers to remain")
	}
}


// chdir changes the working directory for the rest of the test.
func chdir(t *testing.T, dir string) {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(cwd) })
}

// writeFile writes content to path, creating parent directories.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Each test config sets one rule that is off by default, so which config
// was loaded can be told apart now that missing keys take their defaults.
const (
	projCfg   = "rules:\n  leading_comma: true\n"
	nestedCfg = "rules:\n  trailing_semicolon: true\n"
	cwdCfg    = "rules:\n  newline_before_limit: true\n"
	userCfg   = "rules:\n  newline_before_join: true\n"
)

// loaded reports which test config cfg came from.
func loaded(cfg *Config) string {
	switch {
	case cfg == nil:
		return "none"
	case cfg.Rules.LeadingComma:
		return "proj"
	case cfg.Rules.TrailingSemicolon:
		return "nested"
	case cfg.Rules.NewlineBeforeLimit:
		return "cwd"
	case cfg.Rules.NewlineBeforeJoin:
		return "user"
	}
	return "unknown"
}

// TestLoadConfigFor checks that the config applying to a SQL file is the
// nearest sqlfmt.yaml in the file's directory or its parents, wherever
// sqlfmt is run from, falling back to the working directory's search.
func TestLoadConfigFor(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string // relative to a temp root
		cwd   string
		path  string // the SQL file; relative paths are relative to cwd
		want  string
	}{
		{
			name:  "config next to the file is used when run from elsewhere",
			files: map[string]string{"proj/sqlfmt.yaml": projCfg, "proj/sql/q.sql": "select 1", "elsewhere/.keep": ""},
			cwd:   "elsewhere", path: "../proj/sql/q.sql", want: "proj",
		},
		{
			name:  "nearest config wins",
			files: map[string]string{"proj/sqlfmt.yaml": projCfg, "proj/sql/sqlfmt.yaml": nestedCfg, "proj/sql/q.sql": "select 1"},
			cwd:   ".", path: "proj/sql/q.sql", want: "nested",
		},
		{
			name:  "the file's config takes precedence over the working directory's",
			files: map[string]string{"proj/sqlfmt.yaml": projCfg, "proj/q.sql": "select 1", "work/sqlfmt.yaml": cwdCfg},
			cwd:   "work", path: "../proj/q.sql", want: "proj",
		},
		{
			name:  "falls back to the working directory when none is near the file",
			files: map[string]string{"loose/q.sql": "select 1", "work/sqlfmt.yaml": cwdCfg},
			cwd:   "work", path: "../loose/q.sql", want: "cwd",
		},
		{
			name:  "relative path from inside the project",
			files: map[string]string{"proj/sqlfmt.yaml": projCfg, "proj/sql/q.sql": "select 1"},
			cwd:   "proj", path: "sql/q.sql", want: "proj",
		},
		{
			name:  "no config anywhere",
			files: map[string]string{"loose/q.sql": "select 1"},
			cwd:   "loose", path: "q.sql", want: "none",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			isolateUserConfig(t)
			for rel, content := range tc.files {
				writeFile(t, filepath.Join(root, rel), content)
			}
			chdir(t, filepath.Join(root, tc.cwd))
			cfg, err := LoadConfigFor(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			if got := loaded(cfg); got != tc.want {
				t.Errorf("loaded the %s config, want %s", got, tc.want)
			}
		})
	}
}

// isolateUserConfig points the user config directory at an empty temporary
// directory, so a real ~/.config/sqlfmt/sqlfmt.yaml can't affect the test,
// and returns that directory.
func isolateUserConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	return dir
}

// TestLoadConfigFor_UserConfig checks that the user config
// (<user config dir>/sqlfmt/sqlfmt.yaml) is used when no project config is
// found near the file or the working directory, and never overrides one.
func TestLoadConfigFor_UserConfig(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		cwd   string
		path  string
		want  string
	}{
		{
			name:  "used when there is no project config",
			files: map[string]string{"loose/q.sql": "select 1"},
			cwd:   "loose", path: "q.sql", want: "user",
		},
		{
			name:  "a project config near the file wins",
			files: map[string]string{"proj/sqlfmt.yaml": projCfg, "proj/q.sql": "select 1"},
			cwd:   ".", path: "proj/q.sql", want: "proj",
		},
		{
			name:  "a config above the working directory wins",
			files: map[string]string{"loose/q.sql": "select 1", "work/sqlfmt.yaml": cwdCfg},
			cwd:   "work", path: "../loose/q.sql", want: "cwd",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(isolateUserConfig(t), "sqlfmt", "sqlfmt.yaml"), userCfg)
			for rel, content := range tc.files {
				writeFile(t, filepath.Join(root, rel), content)
			}
			chdir(t, filepath.Join(root, tc.cwd))
			cfg, err := LoadConfigFor(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			if got := loaded(cfg); got != tc.want {
				t.Errorf("loaded the %s config, want %s", got, tc.want)
			}
		})
	}
	t.Run("an invalid user config is an error", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(isolateUserConfig(t), "sqlfmt", "sqlfmt.yaml"), "rules: [not, a, map]\n")
		writeFile(t, filepath.Join(root, "loose", "q.sql"), "select 1")
		chdir(t, filepath.Join(root, "loose"))
		if _, err := LoadConfigFor("q.sql"); err == nil {
			t.Error("expected an error for an invalid user config")
		}
	})
}

// TestLoadConfigFile checks that an explicit config path (--config) loads
// exactly that file, with no discovery, and that a missing or invalid file
// is an error rather than a silent fallback.
func TestLoadConfigFile(t *testing.T) {
	root := t.TempDir()
	isolateUserConfig(t)
	writeFile(t, filepath.Join(root, "custom.yaml"), projCfg)
	writeFile(t, filepath.Join(root, "sqlfmt.yaml"), cwdCfg)
	writeFile(t, filepath.Join(root, "bad.yaml"), "rules: [not, a, map]\n")
	chdir(t, root)

	cfg, err := LoadConfigFile(filepath.Join(root, "custom.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if got := loaded(cfg); got != "proj" {
		t.Errorf("loaded the %s config, want custom.yaml", got)
	}
	if _, err := LoadConfigFile("custom.yaml"); err != nil {
		t.Errorf("relative path: %v", err)
	}
	if _, err := LoadConfigFile(filepath.Join(root, "missing.yaml")); err == nil {
		t.Error("expected an error for a missing config file")
	}
	if _, err := LoadConfigFile(filepath.Join(root, "bad.yaml")); err == nil {
		t.Error("expected an error for an invalid config file")
	}
}

// TestConfig_MissingKeysUseDefaults checks that a rule a config file doesn't
// set takes its built-in default, while one it sets -- even to false --
// keeps the file's value.
func TestConfig_MissingKeysUseDefaults(t *testing.T) {
	for _, tc := range []struct {
		name, yaml string
		want       func(r *RulesConfig) // applied to DefaultRules()
	}{
		{"one rule set", "rules:\n  leading_comma: true\n", func(r *RulesConfig) { r.LeadingComma = true }},
		{"explicit false overrides a default", "rules:\n  uppercase_keywords: false\n", func(r *RulesConfig) { r.UppercaseKeywords = false }},
		{"empty file", "", func(r *RulesConfig) {}},
		{"comment-only file", "# nothing yet\n", func(r *RulesConfig) {}},
		{"empty rules", "rules:\n", func(r *RulesConfig) {}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "sqlfmt.yaml")
			writeFile(t, path, tc.yaml)
			cfg, err := LoadConfigFile(path)
			if err != nil {
				t.Fatal(err)
			}
			want := DefaultRules()
			tc.want(&want)
			if cfg.Rules != want {
				t.Errorf("got  %+v\nwant %+v", cfg.Rules, want)
			}
		})
	}
}

// TestDefaultRules_MatchFormattingWithoutConfig checks that DefaultRules is
// what formatting with no config at all uses.
func TestDefaultRules_MatchFormattingWithoutConfig(t *testing.T) {
	input := `select "ID", name from users u where age>30 order by name`
	if got, want := FormatSQLWithConfig(input, nil), FormatSQLWithConfig(input, &Config{Rules: DefaultRules()}); got != want {
		t.Errorf("nil config gave %q, DefaultRules gave %q", got, want)
	}
}

// writeConfig writes yaml as sqlfmt.yaml in the working directory for
// LoadConfig to find, removing it when the test ends.
func writeConfig(t *testing.T, yaml string) {
	t.Helper()
	if err := os.WriteFile("sqlfmt.yaml", []byte(yaml), 0644); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}
	t.Cleanup(func() { os.Remove("sqlfmt.yaml") })
}

func TestLoadConfig_IdentifierCase(t *testing.T) {
	for _, value := range []string{"upper", "lower", "preserve"} {
		t.Run(value, func(t *testing.T) {
			writeConfig(t, "rules:\n  identifier_case: "+value+"\n")
			cfg, err := LoadConfig()
			if err != nil {
				t.Fatalf("LoadConfig failed: %v", err)
			}
			if cfg.Rules.IdentifierCase != value {
				t.Errorf("IdentifierCase = %q, want %q", cfg.Rules.IdentifierCase, value)
			}
		})
	}
	t.Run("absent defaults to preserve", func(t *testing.T) {
		writeConfig(t, "rules:\n  uppercase_keywords: true\n")
		cfg, err := LoadConfig()
		if err != nil {
			t.Fatalf("LoadConfig failed: %v", err)
		}
		if got := cfg.Rules.IdentifierCase; got != "" && got != "preserve" {
			t.Errorf("IdentifierCase = %q, want preserve", got)
		}
		if out := FormatSQLWithConfig("select My_Col from T", cfg); !strings.Contains(out, "My_Col") || !strings.Contains(out, "T") {
			t.Errorf("identifiers recased with identifier_case absent: %q", out)
		}
	})
	t.Run("invalid value is an error", func(t *testing.T) {
		writeConfig(t, "rules:\n  identifier_case: camel\n")
		_, err := LoadConfig()
		if err == nil {
			t.Fatal("expected an error for identifier_case: camel")
		}
		for _, want := range []string{"identifier_case", "camel", "upper", "lower", "preserve"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q doesn't mention %q", err, want)
			}
		}
	})
}
