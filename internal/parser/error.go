package parser

import "errors"

var (
	ErrExpectedObjectRoot = errors.New("expected object root")
	ErrInvalidKey         = errors.New("key needs at least one letter or digit to become a Go name")
)
