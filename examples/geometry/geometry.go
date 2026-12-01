// Package geometry is the Go behind examples/geometry/geometry.kg, an
// application's own extension (spec/13-bindings.md). Its types are the binding
// file's, written by hand as kogo emit writes a type declared in Kogo.
package geometry

import "github.com/Cloud-Limo/kogo/prelude/kogo"

type Turn string

const (
	Turn_Left     Turn = "Left"
	Turn_Right    Turn = "Right"
	Turn_Straight Turn = "Straight"
)

var Turn_entries = []Turn{Turn_Left, Turn_Right, Turn_Straight}

type Corner interface{}

type Point struct {
	_ struct{} `kogo:"Point"`
	X float64  `kogo:"x"`
	Y float64  `kogo:"y"`
}

type Origin struct {
	_ struct{} `kogo:"Origin,object"`
}

type Polygon struct {
	_       struct{}          `kogo:"Polygon"`
	Name    string            `kogo:"name"`
	Corners kogo.List[Corner] `kogo:"corners"`
}

func point(c Corner) Point {
	if p, ok := c.(Point); ok {
		return p
	}
	return Point{} // Origin
}

// Area is the area a polygon's corners enclose, by the shoelace rule.
func Area(polygon Polygon) float64 {
	sum, n := 0.0, len(polygon.Corners)
	for i := range n {
		a, b := point(polygon.Corners[i]), point(polygon.Corners[(i+1)%n])
		sum += a.X*b.Y - b.X*a.Y
	}
	if sum < 0 {
		sum = -sum
	}
	return sum / 2
}

// Bend is the way a path from a through b turns to reach c.
func Bend(a, b, c Point) Turn {
	switch cross := (b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X); {
	case cross > 0:
		return Turn_Left
	case cross < 0:
		return Turn_Right
	}
	return Turn_Straight
}
