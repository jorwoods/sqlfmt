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

// TestLoadConfigFor checks that the config applying to a SQL file is the
// nearest sqlfmt.yaml in the file's directory or its parents, wherever
// sqlfmt is run from, falling back to the working directory's search.
func TestLoadConfigFor(t *testing.T) {
	const projCfg = "rules:\n  uppercase_keywords: false\n  align_clauses: true\n"
	const nestedCfg = "rules:\n  uppercase_keywords: false\n  format_select_list: true\n"
	const cwdCfg = "rules:\n  uppercase_keywords: true\n"

	t.Run("config next to the file is used when run from elsewhere", func(t *testing.T) {
		root := t.TempDir()
		isolateUserConfig(t)
		writeFile(t, filepath.Join(root, "proj", "sqlfmt.yaml"), projCfg)
		writeFile(t, filepath.Join(root, "proj", "sql", "q.sql"), "select 1")
		os.MkdirAll(filepath.Join(root, "elsewhere"), 0o755)
		chdir(t, filepath.Join(root, "elsewhere"))
		cfg, err := LoadConfigFor(filepath.Join("..", "proj", "sql", "q.sql"))
		if err != nil {
			t.Fatal(err)
		}
		if cfg == nil || !cfg.Rules.AlignClauses || cfg.Rules.UppercaseKeywords {
			t.Errorf("expected proj/sqlfmt.yaml, got %+v", cfg)
		}
	})
	t.Run("nearest config wins", func(t *testing.T) {
		root := t.TempDir()
		isolateUserConfig(t)
		writeFile(t, filepath.Join(root, "proj", "sqlfmt.yaml"), projCfg)
		writeFile(t, filepath.Join(root, "proj", "sql", "sqlfmt.yaml"), nestedCfg)
		writeFile(t, filepath.Join(root, "proj", "sql", "q.sql"), "select 1")
		chdir(t, root)
		cfg, err := LoadConfigFor(filepath.Join(root, "proj", "sql", "q.sql"))
		if err != nil {
			t.Fatal(err)
		}
		if cfg == nil || !cfg.Rules.FormatSelectList || cfg.Rules.AlignClauses {
			t.Errorf("expected proj/sql/sqlfmt.yaml, got %+v", cfg)
		}
	})
	t.Run("the file's config takes precedence over the working directory's", func(t *testing.T) {
		root := t.TempDir()
		isolateUserConfig(t)
		writeFile(t, filepath.Join(root, "proj", "sqlfmt.yaml"), projCfg)
		writeFile(t, filepath.Join(root, "proj", "q.sql"), "select 1")
		writeFile(t, filepath.Join(root, "work", "sqlfmt.yaml"), cwdCfg)
		chdir(t, filepath.Join(root, "work"))
		cfg, err := LoadConfigFor(filepath.Join(root, "proj", "q.sql"))
		if err != nil {
			t.Fatal(err)
		}
		if cfg == nil || !cfg.Rules.AlignClauses || cfg.Rules.UppercaseKeywords {
			t.Errorf("expected proj/sqlfmt.yaml, got %+v", cfg)
		}
	})
	t.Run("falls back to the working directory when none is near the file", func(t *testing.T) {
		root := t.TempDir()
		isolateUserConfig(t)
		writeFile(t, filepath.Join(root, "loose", "q.sql"), "select 1")
		writeFile(t, filepath.Join(root, "work", "sqlfmt.yaml"), cwdCfg)
		chdir(t, filepath.Join(root, "work"))
		cfg, err := LoadConfigFor(filepath.Join(root, "loose", "q.sql"))
		if err != nil {
			t.Fatal(err)
		}
		if cfg == nil || !cfg.Rules.UppercaseKeywords {
			t.Errorf("expected work/sqlfmt.yaml, got %+v", cfg)
		}
	})
	t.Run("relative path from inside the project", func(t *testing.T) {
		root := t.TempDir()
		isolateUserConfig(t)
		writeFile(t, filepath.Join(root, "proj", "sqlfmt.yaml"), projCfg)
		writeFile(t, filepath.Join(root, "proj", "sql", "q.sql"), "select 1")
		chdir(t, filepath.Join(root, "proj"))
		cfg, err := LoadConfigFor(filepath.Join("sql", "q.sql"))
		if err != nil {
			t.Fatal(err)
		}
		if cfg == nil || !cfg.Rules.AlignClauses {
			t.Errorf("expected proj/sqlfmt.yaml, got %+v", cfg)
		}
	})
	t.Run("no config anywhere", func(t *testing.T) {
		root := t.TempDir()
		isolateUserConfig(t)
		writeFile(t, filepath.Join(root, "loose", "q.sql"), "select 1")
		chdir(t, filepath.Join(root, "loose"))
		cfg, err := LoadConfigFor(filepath.Join(root, "loose", "q.sql"))
		if err != nil {
			t.Fatal(err)
		}
		if cfg != nil {
			t.Errorf("expected no config, got %+v", cfg)
		}
	})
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
	const userCfg = "rules:\n  newline_before_join: true\n"
	const projCfg = "rules:\n  align_clauses: true\n"

	t.Run("used when there is no project config", func(t *testing.T) {
		root := t.TempDir()
		userDir := isolateUserConfig(t)
		writeFile(t, filepath.Join(userDir, "sqlfmt", "sqlfmt.yaml"), userCfg)
		writeFile(t, filepath.Join(root, "loose", "q.sql"), "select 1")
		chdir(t, filepath.Join(root, "loose"))
		cfg, err := LoadConfigFor(filepath.Join(root, "loose", "q.sql"))
		if err != nil {
			t.Fatal(err)
		}
		if cfg == nil || !cfg.Rules.NewlineBeforeJoin {
			t.Errorf("expected the user config, got %+v", cfg)
		}
	})
	t.Run("a project config near the file wins", func(t *testing.T) {
		root := t.TempDir()
		userDir := isolateUserConfig(t)
		writeFile(t, filepath.Join(userDir, "sqlfmt", "sqlfmt.yaml"), userCfg)
		writeFile(t, filepath.Join(root, "proj", "sqlfmt.yaml"), projCfg)
		writeFile(t, filepath.Join(root, "proj", "q.sql"), "select 1")
		chdir(t, root)
		cfg, err := LoadConfigFor(filepath.Join(root, "proj", "q.sql"))
		if err != nil {
			t.Fatal(err)
		}
		if cfg == nil || !cfg.Rules.AlignClauses || cfg.Rules.NewlineBeforeJoin {
			t.Errorf("expected proj/sqlfmt.yaml, got %+v", cfg)
		}
	})
	t.Run("a config above the working directory wins", func(t *testing.T) {
		root := t.TempDir()
		userDir := isolateUserConfig(t)
		writeFile(t, filepath.Join(userDir, "sqlfmt", "sqlfmt.yaml"), userCfg)
		writeFile(t, filepath.Join(root, "loose", "q.sql"), "select 1")
		writeFile(t, filepath.Join(root, "work", "sqlfmt.yaml"), projCfg)
		chdir(t, filepath.Join(root, "work"))
		cfg, err := LoadConfigFor(filepath.Join(root, "loose", "q.sql"))
		if err != nil {
			t.Fatal(err)
		}
		if cfg == nil || !cfg.Rules.AlignClauses || cfg.Rules.NewlineBeforeJoin {
			t.Errorf("expected work/sqlfmt.yaml, got %+v", cfg)
		}
	})
	t.Run("an invalid user config is an error", func(t *testing.T) {
		root := t.TempDir()
		userDir := isolateUserConfig(t)
		writeFile(t, filepath.Join(userDir, "sqlfmt", "sqlfmt.yaml"), "rules: [not, a, map]\n")
		writeFile(t, filepath.Join(root, "loose", "q.sql"), "select 1")
		chdir(t, filepath.Join(root, "loose"))
		if _, err := LoadConfigFor(filepath.Join(root, "loose", "q.sql")); err == nil {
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
	writeFile(t, filepath.Join(root, "custom.yaml"), "rules:\n  leading_comma: true\n")
	writeFile(t, filepath.Join(root, "sqlfmt.yaml"), "rules:\n  align_clauses: true\n")
	writeFile(t, filepath.Join(root, "bad.yaml"), "rules: [not, a, map]\n")
	chdir(t, root)

	cfg, err := LoadConfigFile(filepath.Join(root, "custom.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Rules.LeadingComma || cfg.Rules.AlignClauses {
		t.Errorf("expected custom.yaml only, got %+v", cfg)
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
