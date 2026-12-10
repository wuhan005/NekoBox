// Copyright 2026 E99p1ant. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package i18n

import (
	"bufio"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadMessages(t *testing.T, lang string) map[string]string {
	t.Helper()
	f, err := localeFS.Open("locales/locale_" + lang + ".ini")
	require.NoError(t, err)
	defer func() { _ = f.Close() }()

	messages := map[string]string{}
	section := ""
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		switch {
		case line == "", strings.HasPrefix(line, ";"), strings.HasPrefix(line, "#"):
		case strings.HasPrefix(line, "["):
			section = strings.Trim(line, "[]")
		default:
			key, value, ok := strings.Cut(line, "=")
			require.True(t, ok, "invalid line %q", line)
			key = section + "::" + strings.TrimSpace(key)
			_, duplicated := messages[key]
			require.False(t, duplicated, "duplicated key %s in %s", key, lang)
			messages[key] = strings.TrimSpace(value)
		}
	}
	require.NoError(t, scanner.Err())
	return messages
}

var (
	verbRe = regexp.MustCompile(`%[-+# 0]*\d*(?:\.\d+)?[a-zA-Z]`)
	keyRe  = regexp.MustCompile(`^[a-z][a-z0-9_]*::[a-z][a-z0-9_]*$`)
)

func TestLocalesConsistent(t *testing.T) {
	zh := loadMessages(t, LangZhCN)
	for _, lang := range Languages {
		messages := loadMessages(t, lang.Name)
		for key, value := range zh {
			other, ok := messages[key]
			if !assert.True(t, ok, "missing in %s: %s", lang.Name, key) {
				continue
			}
			assert.NotEmpty(t, other, "empty translation in %s: %s", lang.Name, key)
			assert.Equal(t, verbRe.FindAllString(value, -1), verbRe.FindAllString(other, -1), "format verbs mismatch in %s: %s", lang.Name, key)
		}
		for key := range messages {
			assert.Contains(t, zh, key, "extra key in %s: %s", lang.Name, key)
		}
	}
}

func inspectLocaleSource(path string, src interface{}) (map[string]token.Position, []string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, nil, err
	}

	used := map[string]token.Position{}
	issues := map[string]bool{}
	normPath := strings.TrimPrefix(filepath.ToSlash(filepath.Clean(path)), "../../")

	literal := func(n ast.Node) string {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			text, _ := strconv.Unquote(lit.Value)
			return text
		}
		return ""
	}
	report := func(n ast.Node, text string) {
		if strings.ContainsFunc(text, unicode.IsLetter) {
			issues[fset.Position(n.Pos()).String()+": hardcoded UI text: "+strconv.Quote(text)] = true
		}
	}

	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Field:
			if n.Tag != nil {
				tag := reflect.StructTag(literal(n.Tag))
				if tag.Get("valid") != "" {
					if msg := tag.Get("msg"); msg != "" {
						if keyRe.MatchString(msg) {
							used[msg] = fset.Position(n.Tag.Pos())
						} else {
							report(n.Tag, msg)
						}
					} else if label := tag.Get("label"); label != "" {
						used[FieldLabelKey(label)] = fset.Position(n.Tag.Pos())
					} else {
						for _, name := range n.Names {
							used[FieldLabelKey(name.Name)] = fset.Position(name.Pos())
						}
					}
				}
				return false
			}
		case *ast.CallExpr:
			if fun, ok := n.Fun.(*ast.SelectorExpr); ok {
				switch fun.Sel.Name {
				case "Error":
					if pkg, isIdent := fun.X.(*ast.Ident); isIdent && pkg.Name == "http" {
						break
					}
					if len(n.Args) >= 2 {
						if arg := literal(n.Args[1]); arg != "" && !keyRe.MatchString(arg) {
							report(n.Args[1], arg)
						}
					}
				case "SuccessMessage":
					if len(n.Args) >= 1 {
						if arg := literal(n.Args[0]); arg != "" && !keyRe.MatchString(arg) {
							report(n.Args[0], arg)
						}
					}
				case "Tr", "Translate":
					if len(n.Args) >= 1 {
						if arg := literal(n.Args[0]); arg != "" && !keyRe.MatchString(arg) {
							report(n.Args[0], arg)
						}
					}
				}
			}
		case *ast.BasicLit:
			text := literal(n)
			if keyRe.MatchString(text) {
				used[text] = fset.Position(n.Pos())
			} else if normPath != "internal/i18n/i18n.go" && strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
				// Allow full-width comma normalization in harassment block words splitting.
				if normPath != "internal/route/mine.go" || text != "，" {
					report(n, text)
				}
			}
		}
		return true
	})

	out := make([]string, 0, len(issues))
	for issue := range issues {
		out = append(out, issue)
	}
	sort.Strings(out)
	return used, out, nil
}

func TestLocaleSourceAudit(t *testing.T) {
	zh := loadMessages(t, LangZhCN)
	used := map[string]bool{}
	err := filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" || d.Name() == "vendor" || d.Name() == "docs" || d.Name() == "web" || d.Name() == "e2e" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		keys, issues, err := inspectLocaleSource(path, nil)
		if err != nil {
			return err
		}
		for key, pos := range keys {
			used[key] = true
			assert.Contains(t, zh, key, "%s: undefined translation key", pos)
		}
		for _, issue := range issues {
			t.Error(issue)
		}
		return nil
	})
	require.NoError(t, err)

	var unused []string
	for key := range zh {
		if !used[key] {
			unused = append(unused, key)
		}
	}
	sort.Strings(unused)
	for _, key := range unused {
		t.Errorf("locales/locale_zh-CN.ini: unused translation key: %s", key)
	}
}
