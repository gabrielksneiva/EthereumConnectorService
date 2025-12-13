package entity

import "errors"

var (
	ErrNotFound     = errors.New("entity not found")
	ErrInvalidState = errors.New("invalid entity state")
)
