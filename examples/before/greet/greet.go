// Package greet is too small for voting to help: no two functions are alike.
package greet

import "strings"

// Hello greets someone by name.
func Hello(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "you"
	}
	return "Hello, " + name + "!"
}
