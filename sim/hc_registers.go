package sim

func (h *HC) store(mask int, v bool) {
	if v {
		h.state |= mask
	} else {
		h.state &^= mask
	}
}

func (h *HC) sequential() {
	switch h.pkg.Part {
	case "74HC74", "74HC112":
		// Preset and clear are asynchronous. With both asserted the
		// normally complementary pins are both high.
		jk := h.pkg.Part == "74HC112"
		for i := range 2 {
			clr, pre, clk, d, q, nq := 1, 4, 3, 2, 5, 6
			if i == 1 {
				clr, pre, clk, d, q, nq = 13, 10, 11, 12, 9, 8
			}
			k := 0
			if jk {
				if i == 0 {
					clr, clk, d, k = 15, 1, 3, 2
				} else {
					clr, clk, d, k, nq = 14, 13, 11, 12, 7
				}
			}
			mask := 1 << i
			switch {
			case !h.bit(clr):
				h.store(mask, false)
			case !h.bit(pre):
				h.store(mask, true)
			case jk && h.fall(clk):
				h.store(mask, h.state&mask == 0 && h.bit(d) || h.state&mask != 0 && !h.bit(k))
			case !jk && h.rise(clk):
				h.store(mask, h.bit(d))
			}
			h.out(q, !h.bit(pre) || h.state&mask != 0)
			h.out(nq, h.state&mask == 0)
		}
	case "74HC160", "74HC161", "74HC162", "74HC163":
		limit := 15
		if h.pkg.Part == "74HC160" || h.pkg.Part == "74HC162" {
			limit = 9
		}
		async := h.pkg.Part == "74HC160" || h.pkg.Part == "74HC161"
		switch {
		case !h.bit(1) && (async || h.rise(2)):
			h.state = 0
		case h.rise(2):
			if !h.bit(9) {
				h.state = h.read(3, 4, 5, 6)
			} else if h.bit(7) && h.bit(10) {
				h.state = (h.state + 1) % (limit + 1)
			}
		}
		h.write(h.state, 14, 13, 12, 11)
		h.out(15, h.bit(10) && h.state == limit)
	case "74HC164":
		if !h.bit(9) {
			h.state = 0
		} else if h.rise(8) {
			h.state = h.state << 1 & 255
			h.store(1, h.bit(1) && h.bit(2))
		}
		h.write(h.state, 3, 4, 5, 6, 10, 11, 12, 13)
	case "74HC165":
		if !h.bit(1) {
			h.state = h.read(11, 12, 13, 14, 3, 4, 5, 6)
		} else if (h.bit(2) || h.bit(15)) && h.prev&((1<<2)|(1<<15)) == 0 {
			// CLK and INH are ORed before the edge detector.
			h.state = h.state<<1&255 | h.read(10)
		}
		h.out(9, h.state&128 != 0)
		h.out(7, h.state&128 == 0)
	case "74HC174", "74HC175":
		if !h.bit(1) {
			h.state = 0
		} else if h.rise(9) {
			if h.pkg.Part == "74HC174" {
				h.state = h.read(3, 4, 6, 11, 13, 14)
			} else {
				h.state = h.read(4, 5, 12, 13)
			}
		}
		if h.pkg.Part == "74HC174" {
			h.write(h.state, 2, 5, 7, 10, 12, 15)
		} else {
			h.write(h.state, 2, 7, 10, 15)
			h.write(^h.state, 3, 6, 11, 14)
		}
	case "74HC192", "74HC193":
		limit := 15
		if h.pkg.Part == "74HC192" {
			limit = 9
		}
		switch {
		case h.bit(14):
			h.state = 0
		case !h.bit(11):
			h.state = h.read(15, 1, 10, 9)
		case h.rise(5) && h.bit(4):
			h.state = (h.state + 1) % (limit + 1)
		case h.rise(4) && h.bit(5):
			h.state = (h.state + limit) % (limit + 1)
		}
		h.out(12, h.bit(5) || h.state != limit)
		h.out(13, h.bit(4) || h.state != 0)
		h.write(h.state, 3, 2, 6, 7)
	case "74HC194":
		if !h.bit(1) {
			h.state = 0
		} else if h.rise(11) {
			switch h.read(9, 10) {
			case 1:
				h.state = h.state<<1&15 | h.read(2)
			case 2:
				h.state = h.state>>1 | h.read(7)<<3
			case 3:
				h.state = h.read(3, 4, 5, 6)
			}
		}
		h.write(h.state, 15, 14, 13, 12)
	case "74HC259":
		if !h.bit(15) {
			h.state = 0
		}
		if !h.bit(14) {
			h.store(1<<h.read(1, 2, 3), h.bit(13))
		}
		h.write(h.state, 4, 5, 6, 7, 9, 10, 11, 12)
	case "74HC273", "74HC373", "74HC374", "74HC573", "74HC574":
		reset := h.pkg.Part == "74HC273"
		transparent := h.pkg.Part == "74HC373" || h.pkg.Part == "74HC573"
		inline := h.pkg.Part == "74HC573" || h.pkg.Part == "74HC574"
		if reset && !h.bit(1) {
			h.state = 0
		} else if h.rise(11) || transparent && h.bit(11) {
			if inline {
				h.state = h.read(2, 3, 4, 5, 6, 7, 8, 9)
			} else {
				h.state = h.read(3, 4, 7, 8, 13, 14, 17, 18)
			}
		}
		if reset || !h.bit(1) {
			if inline {
				h.write(h.state, 19, 18, 17, 16, 15, 14, 13, 12)
			} else {
				h.write(h.state, 2, 5, 6, 9, 12, 15, 16, 19)
			}
		}
	case "74HC393":
		if h.bit(2) {
			h.state = 0
		} else if h.fall(1) {
			h.state = (h.state + 1) & 15
		}
		if h.bit(12) {
			h.latch = 0
		} else if h.fall(13) {
			h.latch = (h.latch + 1) & 15
		}
		h.write(h.state, 3, 4, 5, 6)
		h.write(h.latch, 11, 10, 9, 8)
	case "74HC595":
		// Separate clocks: simultaneous edges latch the old shift word.
		if h.rise(12) {
			h.latch = h.state
		}
		if !h.bit(10) {
			h.state = 0
		} else if h.rise(11) {
			h.state = h.state<<1&255 | h.read(14)
		}
		if !h.bit(13) {
			h.write(h.latch, 15, 1, 2, 3, 4, 5, 6, 7)
		}
		h.out(9, h.state&128 != 0)
	case "74HC4017":
		if h.bit(15) {
			h.state = 0
		} else if h.bit(14) && !h.bit(13) && (h.rise(14) || h.fall(13)) {
			h.state = (h.state + 1) % 10
		}
		h.write(1<<h.state, 3, 2, 4, 7, 10, 1, 5, 6, 9, 11)
		h.out(12, h.state < 5)
	case "74HC4040":
		if h.bit(11) {
			h.state = 0
		} else if h.fall(10) {
			h.state = (h.state + 1) & 4095
		}
		h.write(h.state, 9, 7, 6, 5, 3, 2, 4, 13, 12, 14, 15, 1)
	}
}
