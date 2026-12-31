package main

import (
	"bytes"
	_ "embed"
	"image/color"
	"math"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

type screen = ebiten.Image
type ink = color.RGBA

func rgb(v uint32) ink { return ink{R: byte(v >> 16), G: byte(v >> 8), B: byte(v), A: 255} }

var (
	bg     = rgb(0x0e131d)
	panel  = rgb(0x161c28)
	bar    = rgb(0x1b2230)
	raised = rgb(0x222c3c)
	edge   = rgb(0x2b3546)
	border = rgb(0x39465b)
	white  = rgb(0xf0f4fc)
	soft   = rgb(0xc3ccdc)
	muted  = rgb(0x92a0b8)
	dim    = rgb(0x708199)
	mint   = rgb(0x55e6bd)
	teal   = rgb(0x246959)
	gold   = rgb(0xffbf69)
	blue   = rgb(0x8ba9ff)
	blueBg = rgb(0x223456)
	red    = rgb(0xff838e)
)

func font(name string, fallback []byte) *text.GoTextFaceSource {
	data, err := os.ReadFile(filepath.Join(os.Getenv("WINDIR"), "Fonts", name+".ttf"))
	if err != nil {
		data = fallback
	}
	src, err := text.NewGoTextFaceSource(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	return src
}

var regular = font("segoeui", goregular.TTF)
var bold = font("seguisb", gobold.TTF)
var mono = font("consola", gomono.TTF)

func label(dst *screen, s string, x, y, size int, c ink, face *text.GoTextFaceSource, align text.Align) {
	var o text.DrawOptions
	o.PrimaryAlign = align
	o.SecondaryAlign = text.AlignCenter
	o.GeoM.Translate(float64(x), float64(y))
	o.ColorScale.ScaleWithColor(c)
	text.Draw(dst, s, &text.GoTextFace{Source: face, Size: float64(size)}, &o)
}
func txt(dst *screen, s string, x, y, size int, c ink) {
	label(dst, s, x, y, size, c, regular, text.AlignStart)
}
func strong(dst *screen, s string, x, y, size int, c ink) {
	label(dst, s, x, y, size, c, bold, text.AlignStart)
}
func mid(dst *screen, s string, x, y, size int, c ink) {
	label(dst, s, x, y, size, c, bold, text.AlignCenter)
}
func number(dst *screen, s string, x, y, size int, c ink) {
	label(dst, s, x, y, size, c, mono, text.AlignEnd)
}
func fill(dst *screen, r rect, c ink) {
	vector.FillRect(dst, float32(r.x), float32(r.y), float32(r.w), float32(r.h), c, false)
}

//go:embed shape.kage
var shapeSource []byte
var shapeShader *ebiten.Shader

//go:embed wire.kage
var wireSource []byte
var wireShader *ebiten.Shader

func wireBands(dst *screen, x1, y1, x2, y2 float32, c ink, phase, volts float64) {
	if wireShader == nil {
		var err error
		wireShader, err = ebiten.NewShader(wireSource)
		if err != nil {
			panic(err)
		}
	}
	dx, dy := x2-x1, y2-y1
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length < 1 {
		return
	}
	dx, dy = dx/length, dy/length
	// Mix toward white, retaining a visible stripe even on 0 V returns.
	// Near-white wires need a contrasting shade instead.
	v := math.Abs(volts)
	strength := float32(.44 + .56*v/(v+1.6))
	tone := float32(1)
	if min(c.R, c.G, c.B) > 200 {
		tone = .42
	}
	shift := float32(math.Round(phase))
	var vs [4]ebiten.Vertex
	for i := range vs {
		x, y := float32(-2), float32(-2)
		if i&1 != 0 {
			x = length + 2
		}
		if i&2 != 0 {
			y = -y
		}
		vs[i] = ebiten.Vertex{
			DstX: x1 + dx*x - dy*y, DstY: y1 + dy*x + dx*y,
			SrcX: x, SrcY: y,
			ColorR: float32(c.R) / 255, ColorG: float32(c.G) / 255, ColorB: float32(c.B) / 255, ColorA: 1,
			Custom0: length, Custom1: (x - shift) / wirePeriod, Custom2: 1 - strength, Custom3: tone * strength,
		}
	}
	dst.DrawTrianglesShader32(vs[:], quadIndices, wireShader, nil)
}

var quadIndices = []uint32{0, 1, 2, 2, 1, 3}

// Each shape needs only four vertices, even for long paths or large radii.
// The shader computes edge coverage in local pixel coordinates.
func shape(dst *screen, x, y, halfW, halfH, r, outline, cos, sin float32, c ink) {
	if shapeShader == nil {
		var err error
		shapeShader, err = ebiten.NewShader(shapeSource)
		if err != nil {
			panic(err)
		}
	}
	margin := 1 + outline/2
	var vs [4]ebiten.Vertex
	for i := range vs {
		u, v := halfW+margin, halfH+margin
		if i&1 == 0 {
			u = -u
		}
		if i&2 == 0 {
			v = -v
		}
		vs[i] = ebiten.Vertex{
			DstX: x + cos*u - sin*v, DstY: y + sin*u + cos*v, SrcX: u, SrcY: v,
			ColorR: float32(c.R) / 255, ColorG: float32(c.G) / 255, ColorB: float32(c.B) / 255, ColorA: float32(c.A) / 255,
			Custom0: halfW, Custom1: halfH, Custom2: r, Custom3: outline,
		}
	}
	dst.DrawTrianglesShader32(vs[:], quadIndices, shapeShader, nil)
}
func segment(dst *screen, x1, y1, x2, y2, width float32, c ink) {
	dx, dy := x2-x1, y2-y1
	n := float32(math.Sqrt(float64(dx*dx + dy*dy)))
	if n == 0 {
		return
	}
	shape(dst, (x1+x2)/2, (y1+y2)/2, (n+width)/2, width/2, width/2, 0, dx/n, dy/n, c)
}
func disk(dst *screen, x, y, r, outline float32, c ink) {
	shape(dst, x, y, r, r, r, outline, 1, 0, c)
}
func box(dst *screen, r rect, radius int, c ink) {
	w, h := float32(r.w)/2, float32(r.h)/2
	shape(dst, float32(r.x)+w, float32(r.y)+h, w, h, float32(radius), 0, 1, 0, c)
}
func frame(dst *screen, r rect, radius int, c, outline ink) {
	box(dst, r, radius, outline)
	box(dst, rect{r.x + 1, r.y + 1, r.w - 2, r.h - 2}, radius-1, c)
}
func line(dst *screen, c ink, width float32, pts ...int) {
	for i := 2; i < len(pts); i += 2 {
		segment(dst, float32(pts[i-2]), float32(pts[i-1]), float32(pts[i]), float32(pts[i+1]), width, c)
	}
}
func circle(dst *screen, x, y, r int, c ink) {
	disk(dst, float32(x), float32(y), float32(r), 0, c)
}
func ring(dst *screen, x, y, r int, width float32, c ink) {
	disk(dst, float32(x), float32(y), float32(r), width, c)
}

// Icons are drawn in a local coordinate system centered at the origin.
func icon(dst *screen, name string, x, y int, c ink) {
	l := func(v ...int) {
		for i := 0; i < len(v); i += 2 {
			v[i] += x
			v[i+1] += y
		}
		line(dst, c, 1.75, v...)
	}
	switch name {
	case "wave":
		l(-10, 0, -5, 0, -2, -8, 2, 8, 5, 0, 10, 0)
	case "down":
		l(-4, -2, 0, 2, 4, -2)
	case "folder":
		l(-9, 6, -9, -7, -3, -7, 0, -4, 7, -4, 7, -1)
		l(-9, 6, -6, -1, 10, -1, 7, 6, -9, 6)
	case "search":
		ring(dst, x-2, y-2, 5, 1.6, c)
		l(2, 2, 6, 6)
	case "close":
		l(-4, -4, 4, 4)
		l(4, -4, -4, 4)
	case "save":
		l(-7, -8, 4, -8, 8, -4, 8, 8, -7, 8, -7, -8)
		l(-3, -8, -3, -2, 3, -2, 3, -8)
		l(-3, 8, -3, 3, 4, 3, 4, 8)
	case "reset", "rotate":
		var px, py float32
		for i := range 19 {
			sn, cs := math.Sincos(math.Pi * (-0.86 + 1.63*float64(i)/18))
			nx, ny := float32(x)+float32(7*cs), float32(y)+float32(7*sn)
			if i > 0 {
				segment(dst, px, py, nx, ny, 1.8, c)
			}
			px, py = nx, ny
		}
		l(-7, -8, -7, -2, -2, -2)
	case "pause":
		fill(dst, rect{x - 5, y - 6, 3, 12}, c)
		fill(dst, rect{x + 2, y - 6, 3, 12}, c)
	case "play", "step":
		l(-5, -6, 4, 0, -5, 6, -5, -6)
		if name == "step" {
			l(7, -6, 7, 6)
		}
	case "select":
		l(-7, -8, 7, -2, 1, 1, 6, 7, 3, 9, -2, 3, -5, 8, -7, -8)
	case "wire":
		l(-7, 5, -2, 5, -2, -5, 6, -5)
		circle(dst, x-7, y+5, 3, c)
		circle(dst, x+7, y-5, 3, c)
	case "pan":
		l(-5, -1, -5, -6, -3, -7, -2, -6, -2, 0, -2, -8, 0, -9, 1, -8, 1, -1, 1, -7, 3, -8, 4, -7, 4, 0, 4, -4, 6, -5, 7, -4, 7, 3, 4, 8, -3, 8, -9, 0, -8, -2, -5, 1)
	case "undo":
		l(-2, -7, -8, -2, -2, 3)
		l(-8, -2, 3, -2, 7, 0, 7, 4, 4, 7, 0, 7)
	case "redo":
		l(2, -7, 8, -2, 2, 3)
		l(8, -2, -3, -2, -7, 0, -7, 4, -4, 7, 0, 7)
	case "minus":
		l(-6, 0, 6, 0)
	case "plus":
		l(-6, 0, 6, 0)
		l(0, -6, 0, 6)
	case "fit":
		l(-7, -2, -7, -7, -2, -7)
		l(2, -7, 7, -7, 7, -2)
		l(-7, 2, -7, 7, -2, 7)
		l(2, 7, 7, 7, 7, 2)
	case "delete":
		l(-7, -5, 7, -5)
		l(-3, -5, -3, -8, 3, -8, 3, -5)
		l(-5, -5, -4, 8, 4, 8, 5, -5)
		l(-1, -1, -1, 4)
		l(2, -1, 2, 4)
	case "sliders":
		l(-8, -4, -4, -4)
		l(0, -4, 8, -4)
		ring(dst, x-2, y-4, 2, 1.6, c)
		l(-8, 4, 0, 4)
		l(4, 4, 8, 4)
		ring(dst, x+2, y+4, 2, 1.6, c)
	case "grid":
		for _, dx := range []int{-7, 2} {
			for _, dy := range []int{-7, 2} {
				l(dx, dy, dx+5, dy, dx+5, dy+5, dx, dy+5, dx, dy)
			}
		}
	case "pencil":
		l(-6, 6, -5, 2, 3, -6, 6, -3, -2, 5, -6, 6)
		l(1, -4, 4, -1)
	case "clock":
		ring(dst, x, y, 7, 1.5, c)
		l(0, -4, 0, 0, 3, 2)
	}
}
