package sim

import (
	"errors"
	"math"
)

var errWeakPivot = errors.New("pivot lost precision during elimination")

// Dense Gaussian elimination with partial pivoting on an augmented modified
// nodal analysis matrix. Row and column zero belong to the reference node.
func solve(a [][]float64, x []float64) error {
	n := len(a)
	// Use the unused ground column to estimate how much roundoff can
	// be amplified. Propagate row scales through both elimination and
	// back substitution: a weak pivot may depend on a strong contact
	// via a later row even if its own coefficients look harmless.
	for i := 1; i < n; i++ {
		scale := 0.0
		for _, v := range a[i][1:] {
			scale = max(scale, math.Abs(v))
		}
		a[i][0] = scale
	}
	for i := 1; i < n; i++ {
		p := i
		for j := i + 1; j < n; j++ {
			if math.Abs(a[j][i]) > math.Abs(a[p][i]) {
				p = j
			}
		}
		a[i], a[p] = a[p], a[i]
		pivot := a[i][i]
		if !finite(pivot) {
			return ErrNonFinite
		}
		if pivot == 0 {
			return errWeakPivot
		}
		for j := i + 1; j < n; j++ {
			if a[j][i] == 0 {
				continue
			}
			f := a[j][i] / pivot
			a[j][0] += math.Abs(f) * a[i][0]
			for k := i + 1; k <= n; k++ {
				a[j][k] -= f * a[i][k]
			}
		}
	}
	for i := n - 1; i > 0; i-- {
		v := a[i][n]
		scale := a[i][0]
		for j := i + 1; j < n; j++ {
			v -= a[i][j] * x[j]
			scale += math.Abs(a[i][j]) * a[j][0]
		}
		x[i] = v / a[i][i]
		a[i][0] = scale / math.Abs(a[i][i])
		// Losing seven decimal digits leaves little margin for the
		// 1e-8 relative Newton tolerance. Reassemble before retrying.
		if a[i][0] > 1e7*max(1, math.Abs(x[i])) {
			return errWeakPivot
		}
		if !finite(x[i]) {
			return ErrNonFinite
		}
	}
	return nil
}
