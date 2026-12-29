package shapes
import"math"
type Point struct{X,Y float64}
func Length(B[]Point)float64{C:=0.0
for D:=1;D<len(B);D++{E,F:=B[D].X-B[D-1].X,B[D].Y-B[D-1].Y
C+=math.Sqrt(E*E+F*F)}
return C}
func Longest(A float64,B[]Point)float64{C:=0.0
for D:=1;D<len(B);D++{E,F:=B[D].X-B[D-1].X,B[D].Y-B[D-1].Y
if G:=math.Sqrt(E*E+F*F);G>=A&&G>C{C=G}}
return C}
func Near(G Point,A float64,B[]Point)int{C:=0
for D:=0;D<len(B);D++{E,F:=B[D].X-G.X,B[D].Y-G.Y
if math.Sqrt(E*E+F*F)<=A{C++}}
return C}
