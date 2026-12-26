//go:build !linux

package epd

import "errors"

// Panels need Linux's GPIO and SPI devices; elsewhere the program draws into files (dry-run).
var errNoHAT = errors.New("hardware displays are only supported on Linux")

func newHAT() (Bus, error)             { return nil, errNoHAT }
func newHAT12() (Bus12, error)         { return nil, errNoHAT }
func newHATIT8951() (it8951Bus, error) { return nil, errNoHAT }
