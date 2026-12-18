//go:build !ios && !android

package main

import "woody/internal/companion"

func setupPush(*companion.Model) {}
