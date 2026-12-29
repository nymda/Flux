package sim

import "math"

// A weak return path can disappear when its conductance is added to a
// switch or capacitor stamp. Preserve the low part of every sum, starting
// at assembly: refining a solution of an already rounded matrix cannot
// recover those currents. Used for weak pivots and stalled Newton solves.
type wide struct{ hi, lo float64 }

// twoSum returns the rounded sum and its exact rounding error.
func twoSum(a, b float64) wide {
	s := a + b
	v := s - a
	return wide{s, (a - (s - v)) + (b - v)}
}

func (a wide) add(b wide) wide {
	s := twoSum(a.hi, b.hi)
	return twoSum(s.hi, s.lo+(a.lo+b.lo))
}

func (a wide) subProduct(b, c wide) wide {
	p := b.hi * c.hi
	e := math.FMA(b.hi, c.hi, -p) + (b.hi*c.lo + b.lo*c.hi)
	return a.add(wide{-p, -e})
}

func (a wide) div(b wide) wide {
	q := a.hi / b.hi
	r := a.subProduct(wide{hi: q}, b)
	return twoSum(q, r.hi/b.hi)
}

func (c *Circuit) solveWide(shunt float64) error {
	n := len(c.matrix)
	if c.wide == nil {
		c.wide = make([][]wide, n)
		data := make([]wide, n*(n+1))
		for i := range c.wide {
			c.wide[i], data = data[:n+1], data[n+1:]
		}
	} else {
		for _, row := range c.wide {
			clear(row)
		}
	}
	c.s.wide = c.wide
	c.assemble(shunt)
	c.s.wide = nil
	a := c.wide
	for i := 1; i < n; i++ {
		p := i
		for j := i + 1; j < n; j++ {
			if math.Abs(a[j][i].hi) > math.Abs(a[p][i].hi) {
				p = j
			}
		}
		a[i], a[p] = a[p], a[i]
		pivot := a[i][i]
		if !finite(pivot.hi) {
			return ErrNonFinite
		}
		if pivot.hi == 0 {
			return ErrSingular
		}
		for j := i + 1; j < n; j++ {
			if a[j][i].hi == 0 {
				continue
			}
			f := a[j][i].div(pivot)
			for k := i + 1; k <= n; k++ {
				a[j][k] = a[j][k].subProduct(f, a[i][k])
			}
		}
	}
	// Keep the full solution in the RHS until all rows have been solved.
	for i := n - 1; i > 0; i-- {
		v := a[i][n]
		for j := i + 1; j < n; j++ {
			v = v.subProduct(a[i][j], a[j][n])
		}
		a[i][n] = v.div(a[i][i])
		if !finite(a[i][n].hi) {
			return ErrNonFinite
		}
		c.s.next[i] = a[i][n].hi
	}
	return nil
}
