// Package shapes measures lists of points.
package shapes

import "math"

// Point is a position on a plane.
type Point struct{ X, Y float64 }

// Length returns the length of a path.
func Length(path []Point) float64 {
	length := 0.0
	for i := 1; i < len(path); i++ {
		dx, dy := path[i].X-path[i-1].X, path[i].Y-path[i-1].Y
		length += math.Sqrt(dx*dx + dy*dy)
	}
	return length
}

// Longest returns the longest step that is at least min long.
func Longest(min float64, points []Point) float64 {
	best := 0.0
	for k := 1; k < len(points); k++ {
		a, b := points[k].X-points[k-1].X, points[k].Y-points[k-1].Y
		if step := math.Sqrt(a*a + b*b); step >= min && step > best {
			best = step
		}
	}
	return best
}

// Near counts the points within a distance of a centre.
func Near(centre Point, distance float64, all []Point) int {
	count := 0
	for n := 0; n < len(all); n++ {
		x, y := all[n].X-centre.X, all[n].Y-centre.Y
		if math.Sqrt(x*x+y*y) <= distance {
			count++
		}
	}
	return count
}
