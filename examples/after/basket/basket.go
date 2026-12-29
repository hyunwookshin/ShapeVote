package basket
import("errors"
"fmt")
type Line struct{Name string
Price int
Count int}
var errEmpty=errors.New("empty basket")
func Total(B[]Line)(int,error){if len(B)==0{return 0,errEmpty}
C:=0
for _,D:=range B{if D.Count<0{return 0,fmt.Errorf("bad count for %s",D.Name)}
C+=D.Price*D.Count}
return C,nil}
func Discounted(A int,B[]Line)(int,error){if len(B)==0{return 0,errEmpty}
C:=0
for _,D:=range B{if D.Count<0{return 0,fmt.Errorf("bad count for %s",D.Name)}
C+=D.Price*D.Count*(100-A)/100}
return C,nil}
func Over(A int,E string,B[]Line)(string,error){if len(B)==0{return"",errEmpty}
C:=0
for _,D:=range B{if D.Count<0{return"",fmt.Errorf("bad count for %s",D.Name)}
if D.Price>A{C+=D.Price*D.Count}}
return fmt.Sprint(C,E),nil}
