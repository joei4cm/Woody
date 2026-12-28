package workflow

import (
	"fmt"
	"math"
)

// Easing uses cubic Bézier handles in percent of time (X) and distance (Y).
// The zero value retains cosine interpolation on existing boards. Both
// handles stay in the unit square to prevent cropping, even when crossed.
type Easing struct {
	Bezier bool
	P1, P2 InsetPoint
}

func (e Easing) valid() bool {
	return e == (Easing{}) || e.Bezier && e.P1.valid() && e.P2.valid()
}

func (e Easing) summary() string {
	if !e.Bezier {
		return "cos"
	}
	return fmt.Sprintf("B(%d,%d · %d,%d)", e.P1.X, e.P1.Y, e.P2.X, e.P2.Y)
}

// Horner coefficients for endpoints 0,100.
func coefficients(a, b int) (int, int, int) { return 100 - 3*b + 3*a, 3*b - 6*a, 3 * a }
func cubic(a, b int, t float64) float64 {
	x, y, z := coefficients(a, b)
	return ((float64(x)*t+float64(y))*t + float64(z)) * t
}

// Fixed work even with vertical tangents. The FFmpeg expression below
// uses the identical subdivision count, polynomial and exact endpoints.
const curveIterations = 24

func (e Easing) Value(u float64) float64 {
	if u <= 0 {
		return 0
	}
	if u >= 1 {
		return 1
	}
	if !e.Bezier {
		return (1 - math.Cos(math.Pi*u)) / 2
	}
	if e.P1.X == e.P1.Y && e.P2.X == e.P2.Y {
		return u
	}
	lo, hi := 0., 1.
	for range curveIterations {
		t := (lo + hi) / 2
		if cubic(e.P1.X, e.P2.X, t) < 100*u {
			lo = t
		} else {
			hi = t
		}
	}
	return cubic(e.P1.Y, e.P2.Y, (lo+hi)/2) / 100
}

// All variable slots are initialized within each leg. The loop limit is
// constant and the expression contains no user-supplied strings.
func (e Easing) expression(u string) string {
	if !e.Bezier {
		return "(1-cos(PI*" + u + "))/2"
	}
	if e.P1.X == e.P1.Y && e.P2.X == e.P2.Y {
		return u
	}
	expr := func(a, b int) string {
		x, y, z := coefficients(a, b)
		return fmt.Sprintf("((%d*ld(4)%+d)*ld(4)%+d)*ld(4)", x, y, z)
	}
	return fmt.Sprintf("(st(0,%s);if(gt(ld(0),0)*lt(ld(0),1),"+
		"st(1,0);st(2,1);st(3,0);while(lt(ld(3),%d),st(4,(ld(1)+ld(2))/2);"+
		"if(lt(%s,100*ld(0)),st(1,ld(4)),st(2,ld(4)));st(3,ld(3)+1));"+
		"st(4,(ld(1)+ld(2))/2);%s/100,ld(0)))", u, curveIterations, expr(e.P1.X, e.P2.X), expr(e.P1.Y, e.P2.Y))
}
