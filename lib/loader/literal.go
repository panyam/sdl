package loader

import (
	"log"
	"strconv"
	"strings"

	"github.com/panyam/sdl/lib/decl"
	"github.com/panyam/sdl/lib/value"
)

// LiteralValue returns a new value for what a literal stands for. A duration
// is a float number of seconds. The lexer has already rejected a number that
// doesn't parse.
func LiteralValue(l *decl.LiteralExpr) *value.Value {
	v := literalValue(l)
	return &v
}

func literalValue(l *decl.LiteralExpr) value.Value {
	switch l.Kind {
	case decl.IntLiteral:
		n, _ := strconv.ParseInt(l.Text, 10, 64)
		return value.IntValue(n)
	case decl.FloatLiteral:
		f, _ := strconv.ParseFloat(l.Text, 64)
		return value.FloatValue(f)
	case decl.BoolLiteral:
		v, _ := value.NewValue(value.BoolType, l.Text == "true")
		return v
	case decl.StringLiteral:
		v, _ := value.NewValue(value.StrType, l.Text)
		return v
	case decl.DurationLiteral:
		v, _ := value.NewValue(value.FloatType, durationSeconds(l.Text, l.Unit))
		return v
	}
	return value.Nil
}

// durationSeconds converts a duration literal to seconds. "min" and "hr"
// aren't converted, so 5min is 5 seconds, as the lexer computed it before
// #131 moved this here.
func durationSeconds(numText, unit string) (out float64) {
	numText = strings.TrimSpace(numText)
	if v, err := strconv.ParseInt(numText, 10, 64); err == nil {
		out = float64(v)
	} else if v, err := strconv.ParseFloat(numText, 64); err == nil {
		out = v
	} else {
		log.Println("Invalid duration: ", numText, unit)
	}

	switch unit {
	case "ms":
		out /= 1000.0
	case "us":
		out /= 1000000.0
	case "ns":
		out /= 1000000000.0
	}
	return
}
