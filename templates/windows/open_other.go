//go:build !windows

package main

import "errors"

func show(_ string) error { return errors.New("alleen voor de browserproef") }
