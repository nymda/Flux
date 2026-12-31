package main

import (
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

func BenchmarkExampleStep(b *testing.B) {
	for _, i := range []int{0, 1, 2, 4, 5, 6, 7, 8, 9, 10} {
		board := example(i)
		b.Run(board.Title, func(b *testing.B) {
			s, err := board.build()
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := s.Step(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

type meter struct {
	*app
	start   time.Time
	stats   runtime.MemStats
	draws   int
	paints  int
	initial float64
}

func (m *meter) Draw(dst *screen) {
	last := m.lastPaint
	m.app.Draw(dst)
	if last != m.lastPaint {
		m.paints++
	}
	m.draws++
}

func (m *meter) Update() error {
	if m.draws >= 30 && m.start.IsZero() {
		runtime.ReadMemStats(&m.stats)
		m.start = time.Now()
		m.paints = 0
		m.initial = m.seconds
	}
	if !m.start.IsZero() && time.Since(m.start) >= 5*time.Second {
		var end runtime.MemStats
		runtime.ReadMemStats(&end)
		fmt.Printf("%d screen updates, %.0f simulated steps\n", m.paints, (m.seconds-m.initial)/dt)
		fmt.Printf("%d frames in %v, %.1f MiB allocated, %.1f MiB heap, %.1f MiB runtime, %d GC cycles\n",
			m.draws-30, time.Since(m.start), float64(end.TotalAlloc-m.stats.TotalAlloc)/(1<<20),
			float64(end.HeapAlloc)/(1<<20), float64(end.Sys)/(1<<20), end.NumGC-m.stats.NumGC)
		return ebiten.Termination
	}
	return m.app.Update()
}

func TestDesktopMeter(t *testing.T) {
	mode := os.Getenv("FLUX_METER")
	if mode == "" {
		t.Skip("opt-in desktop measurement")
	}
	ebiten.SetWindowSize(1360, 840)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	m := &meter{app: newApp()}
	if mode == "dc" {
		m.open(example(2))
	}
	m.running = mode != "paused"
	if err := runDesktop(m.app, m); err != nil {
		t.Fatal(err)
	}
	if m.fault != nil {
		t.Fatal(m.fault)
	}
}
