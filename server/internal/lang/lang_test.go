package lang

import "testing"

func TestFormat(t *testing.T) {
	if got := Format("death.attack.drown", "", []string{"Steve"}); got != "Steve drowned" {
		t.Fatal(got)
	}
	if got := Format("commands.time.set", "", []string{"1000"}); got != "Set the time to 1000" {
		t.Fatal(got)
	}
	if got := Format("no.such.key", "", nil); got != "no.such.key" {
		t.Fatal(got)
	}
}
