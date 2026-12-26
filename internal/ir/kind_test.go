package ir_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Peqchji/go-propgen/internal/ir"
)

func TestInferScalarKind(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected ir.Kind
	}{
		{"should infer positive integer", "8080", ir.KindInt},
		{"should infer negative integer", "-42", ir.KindInt},
		{"should infer zero as int not bool or duration", "0", ir.KindInt},
		{"should infer one as int not bool", "1", ir.KindInt},
		{"should infer float", "25.5", ir.KindFloat},
		{"should infer lowercase bool", "true", ir.KindBool},
		{"should infer uppercase bool", "FALSE", ir.KindBool},
		{"should infer seconds duration", "5s", ir.KindDuration},
		{"should infer milliseconds duration", "250ms", ir.KindDuration},
		{"should treat NaN as string not float", "NaN", ir.KindString},
		{"should treat Inf as string not float", "Inf", ir.KindString},
		{"should infer plain text as string", "localhost", ir.KindString},
		{"should infer empty input as string", "", ir.KindString},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ir.InferScalarKind(tc.input)
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestUnifyKinds(t *testing.T) {
	tests := []struct {
		name     string
		a        ir.Kind
		b        ir.Kind
		expected ir.Kind
	}{
		{"same kind stays unchanged", ir.KindInt, ir.KindInt, ir.KindInt},
		{"int and float widens to float", ir.KindInt, ir.KindFloat, ir.KindFloat},
		{"float and int widens to float", ir.KindFloat, ir.KindInt, ir.KindFloat},
		{"duration and string falls back to string", ir.KindDuration, ir.KindString, ir.KindString},
		{"string and duration falls back to string", ir.KindString, ir.KindDuration, ir.KindString},
		{"incompatible int and bool becomes any", ir.KindInt, ir.KindBool, ir.KindAny},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ir.UnifyKinds(tc.a, tc.b)
			assert.Equal(t, tc.expected, got)
		})
	}
}
