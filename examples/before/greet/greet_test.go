package greet

import "testing"

func Test(t *testing.T) {
	if s := Hello(" Ada ") + Hello(""); s != "Hello, Ada!Hello, you!" {
		t.Error(s)
	}
}
