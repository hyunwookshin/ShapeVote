package greet
import"strings"
func Hello(A string)string{A=strings.TrimSpace(A)
if A==""{A="you"}
return"Hello, "+A+"!"}
