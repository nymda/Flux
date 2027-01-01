package main

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows' ordinary monotonic clock can advance in increments longer
// than a solver step. QPC measures elapsed time across CPU migrations.
var performanceCounter = windows.NewLazySystemDLL("kernel32.dll").NewProc("QueryPerformanceCounter")
var nanosPerCount = func() float64 {
	var hz int64
	windows.NewLazySystemDLL("kernel32.dll").NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&hz)))
	return float64(time.Second) / float64(hz)
}()

type stepClock struct{ ticks int64 }

func (c *stepClock) now() int64 {
	performanceCounter.Call(uintptr(unsafe.Pointer(&c.ticks)))
	return c.ticks
}

func (c *stepClock) since(start int64) time.Duration {
	return time.Duration(float64(c.now()-start)*nanosPerCount + .5)
}
