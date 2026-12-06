package server

import (
	"strings"
	"testing"
)

func TestPlain(t *testing.T) {
	got := plain(map[string]any{"translate": "commands.op.success", "with": []any{"Steve"}})
	if !strings.Contains(got, "Made Steve a server operator") {
		t.Fatal(got)
	}
}
