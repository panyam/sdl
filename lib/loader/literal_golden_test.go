package loader

import (
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/value"
)

// TestLiteralValues pins the Value every literal in the examples builds:
// ints, floats, bools, strings and durations, with their positions (#131).
func TestLiteralValues(t *testing.T) {
	files, _ := filepath.Glob("../../examples/*/*.sdl")
	top, _ := filepath.Glob("../../examples/*.sdl")
	files = append(files, top...)
	files = append(files, "../stdlib/common.sdl")
	sort.Strings(files)
	var b strings.Builder
	for _, file := range files {
		abs, _ := filepath.Abs(file)
		fd := parseOnly(t, abs)
		var lines []string
		seen := map[*decl.LiteralExpr]bool{}
		walkLiterals(reflect.ValueOf(fd), map[uintptr]bool{}, func(l *decl.LiteralExpr) {
			if seen[l] {
				return
			}
			seen[l] = true
			lines = append(lines, fmt.Sprintf("%d:%d %s", l.Pos().Line, l.Pos().Col, fmtValue(literalValueForTest(l))))
		})
		sort.Strings(lines)
		rel, _ := filepath.Rel("../..", file)
		fmt.Fprintf(&b, "== %s\n%s\n", rel, strings.Join(lines, "\n"))
	}
	checkSnapshot(t, filepath.Join("testdata", "literals.txt"), b.String())
}

func walkLiterals(v reflect.Value, seen map[uintptr]bool, visit func(*decl.LiteralExpr)) {
	switch v.Kind() {
	case reflect.Ptr:
		if v.IsNil() || seen[v.Pointer()] {
			return
		}
		seen[v.Pointer()] = true
		if l, ok := v.Interface().(*decl.LiteralExpr); ok {
			visit(l)
			return
		}
		walkLiterals(v.Elem(), seen, visit)
	case reflect.Interface:
		if !v.IsNil() {
			walkLiterals(v.Elem(), seen, visit)
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).Name == "ParentFileDecl" {
				continue
			}
			walkLiterals(v.Field(i), seen, visit)
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			walkLiterals(v.Index(i), seen, visit)
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			walkLiterals(v.MapIndex(k), seen, visit)
		}
	}
}

func fmtValue(v value.Value) string { return v.String() }

func literalValueForTest(l *decl.LiteralExpr) value.Value { return *LiteralValue(l) }

// The duration values the lexer test checked before #131 moved conversion
// here. 5min stays 5: "min" and "hr" aren't converted (see durationSeconds).
func TestDurationSeconds(t *testing.T) {
	for _, c := range []struct {
		text, unit string
		want       float64
	}{
		{"10", "ms", 0.01}, {"5", "s", 5}, {"100", "us", 0.0001}, {"20", "ns", 2e-08},
		{"1.5", "s", 1.5}, {"10.5", "ms", 0.0105}, {"5", "min", 5},
	} {
		v := LiteralValue(&decl.LiteralExpr{Kind: decl.DurationLiteral, Text: c.text, Unit: c.unit})
		if got, err := v.GetFloat(); err != nil || got != c.want {
			t.Errorf("%s%s = %v (%v), want %v", c.text, c.unit, got, err, c.want)
		}
	}
}
