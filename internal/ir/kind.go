package ir

import (
	"math"
	"strconv"
	"strings"
	"time"
)

type BooleanStr = string

const (
	BooleanStrTrue  BooleanStr = "true"
	BooleanStrFalse BooleanStr = "false"
)

type Kind string

const (
	KindObject   Kind = "object"
	KindString   Kind = "string"
	KindInt      Kind = "int"
	KindFloat    Kind = "float64"
	KindBool     Kind = "bool"
	KindDuration Kind = "time.Duration"
	KindSlice    Kind = "slice"
	KindAny      Kind = "any"
)

const (
	kindIntBase = 10
	kindBitSize = 64
)

func InferScalarKind(raw string) Kind {
	s := strings.TrimSpace(raw)
	if s == "" {
		return KindString
	}

	if _, err := strconv.ParseInt(s, kindIntBase, kindBitSize); err == nil {
		return KindInt
	}

	if f, err := strconv.ParseFloat(s, kindBitSize);
		err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return KindFloat
	}

	if strings.EqualFold(s, BooleanStrTrue) ||
		strings.EqualFold(s, BooleanStrFalse) {
		return KindBool
	}

	if _, err := time.ParseDuration(s); err == nil {
		return KindDuration
	}

	return KindString
}

func UnifyKinds(a, b Kind) Kind {
	if a == b {
		return a
	}

	if (a == KindInt && b == KindFloat) ||
		(a == KindFloat && b == KindInt) {
		return KindFloat
	}

	if (a == KindDuration && b == KindString) ||
		(a == KindString && b == KindDuration) {
		return KindString
	}

	return KindAny
}