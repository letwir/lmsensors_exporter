package lmsensorsexporter

import (
	"math"
	"strings"
	"testing"
)

func TestComputeExpressions(t *testing.T) {
	for _, tt := range []struct {
		text        string
		input, want float64
	}{
		{"@", 1.25, 1.25},
		{"@ * 6.6", 1.2, 7.92},
		{"2 + @ * 3 - 4 / 2", 1.5, 4.5},
		{"(@ + 2) * -3", 1.5, -10.5},
		{"--@", 1.25, 1.25},
		{"10 - 3 - 2", 0, 5},
		{"12 / 3 / 2", 0, 2},
		{".5 + 1.25e-1 + 2E+1", 0, 20.625},
		{"^@", 1, math.E},
		{"`@", math.E, 1},
		{"^`(@ + 1)", 2, 3},
		{"-^0 + `1", 0, -1},
	} {
		t.Run(tt.text, func(t *testing.T) {
			expr := compileCompute(tt.text)
			got, err := expr.evaluate(tt.input)
			if err != nil || math.Abs(got-tt.want) > 1e-12 {
				t.Fatalf("evaluate = %g, %v; want %g", got, err, tt.want)
			}
		})
	}
}

func TestComputeInvalid(t *testing.T) {
	for _, text := range []string{"", " ", "@ *", "(@", "@)", "()", "@ @", "2@", "@ ^ 2", "pow(@,2)", "1..2", ".", "1e", "1e+", "NaN", "Inf", "1e999", "@;1", "[1]", "@, @"} {
		t.Run(text, func(t *testing.T) {
			expr := compileCompute(text)
			if expr.err == nil {
				t.Fatalf("accepted invalid expression %q", text)
			}
			if _, err := expr.evaluate(1); err == nil {
				t.Fatal("invalid expression evaluated successfully")
			}
		})
	}
	for _, text := range []string{"@ / 0", "`0", "`(-1)", "^1000", "1e308 * 1e308", "(1 / 0) * 0"} {
		t.Run(text, func(t *testing.T) {
			expr := compileCompute(text)
			if expr.err != nil {
				t.Fatal(expr.err)
			}
			if _, err := expr.evaluate(1); err == nil {
				t.Fatal("nonfinite result accepted")
			}
		})
	}
	for _, input := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := compileCompute("@").evaluate(input); err == nil {
			t.Fatal("nonfinite input accepted")
		}
	}
}

func TestComputeBounds(t *testing.T) {
	for _, text := range []string{
		strings.Repeat(" ", maxComputeBytes) + "@",
		strings.Repeat("(", maxComputeDepth+1) + "@" + strings.Repeat(")", maxComputeDepth+1),
		strings.Repeat("-", maxComputeDepth+2) + "@",
		"@" + strings.Repeat("+1", maxComputeOps),
	} {
		if expr := compileCompute(text); expr.err == nil {
			t.Fatalf("unbounded expression accepted (bytes=%d)", len(text))
		}
	}
	if _, err := compileCompute(strings.Repeat("(", maxComputeDepth) + "@" + strings.Repeat(")", maxComputeDepth)).evaluate(2); err != nil {
		t.Fatalf("boundary nesting rejected: %v", err)
	}
}

func FuzzCompute(f *testing.F) {
	for _, text := range []string{"@", "@ * 6.6", "^`(@ + 1)", "(1 / 0) * 0", strings.Repeat("-", 40)} {
		f.Add(text, 1.25)
	}
	f.Fuzz(func(t *testing.T, text string, input float64) {
		value, err := compileCompute(text).evaluate(input)
		if err == nil && !finite(value) {
			t.Fatal("nonfinite success")
		}
	})
}
