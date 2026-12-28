package engine

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var intBits = map[string]int{"int2": 16, "int4": 32, "int8": 64}
var number = regexp.MustCompile(`^[+-]?[0-9]+(\.[0-9]+)?$`)
var uuid = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)

// Reject lossy assignments before asking PostgreSQL to normalize the value.
func validateValue(c Column, v *string) {
	if v == nil {
		require(!c.NotNull, errConstraint)
		return
	}
	s := *v
	switch c.Type {
	case "int2", "int4", "int8":
		_, e := strconv.ParseInt(s, 10, intBits[c.Type])
		require(e == nil, errConstraint)
	case "varchar", "text":
		require(c.Type != "varchar" || c.TypeMod < 4 || utf8.RuneCountInString(s) <= int(c.TypeMod)-4, errConstraint)
	case "numeric":
		require(number.MatchString(s), errConstraint)
		if c.TypeMod >= 4 {
			m := int(c.TypeMod) - 4
			prec, scale := m>>16, m&2047
			require(scale <= prec, errUnsupported)
			before, after, _ := strings.Cut(strings.TrimLeft(s, "+-"), ".")
			require(len(strings.TrimRight(after, "0")) <= scale && len(strings.TrimLeft(before, "0")) <= prec-scale, errConstraint)
		}
	case "date":
		_, e := time.Parse(time.DateOnly, s)
		require(e == nil, errConstraint)
	case "timestamp", "timestamptz":
		layout := "2006-01-02T15:04:05"
		if c.Type == "timestamptz" {
			layout = time.RFC3339
		}
		_, e := time.Parse(layout, strings.Replace(s, " ", "T", 1))
		require(e == nil, errConstraint)
		if _, fraction, ok := strings.Cut(s, "."); ok {
			part := strings.FieldsFunc(fraction, func(r rune) bool { return r == 'Z' || r == '+' || r == '-' })
			precision := int(c.TypeMod)
			if precision < 0 {
				precision = 6
			}
			require(len(part) > 0 && len(part[0]) <= min(precision, 6), errConstraint)
		}
		require(!strings.Contains(s, ","), errConstraint)
	case "bool":
		require(s == "true" || s == "false", errConstraint)
	case "uuid":
		require(uuid.MatchString(s), errConstraint)
	default:
		allow(false)
	}
}
