package entity

import (
	"errors"
	"strings"
)

type Address string

func NewAddress(s string) (Address, error) {
	if s == "" {
		return "", errors.New("empty address")
	}
	// basic check, extend with checksum validation if desired
	if !strings.HasPrefix(s, "0x") || len(s) != 42 {
		return "", errors.New("invalid ethereum address")
	}
	return Address(strings.ToLower(s)), nil
}
