//go:build !windows

package main

import "time"

type stepClock struct{}

func (stepClock) now() time.Time                      { return time.Now() }
func (stepClock) since(start time.Time) time.Duration { return time.Since(start) }
