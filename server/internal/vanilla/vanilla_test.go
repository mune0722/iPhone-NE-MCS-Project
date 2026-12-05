package vanilla

import "testing"

func TestData(t *testing.T) {
	if n := len(Registries["minecraft:item"]); n != 1658 {
		t.Fatalf("アイテム %d", n)
	}
	if len(Packets["play"]["clientbound"]) != 144 {
		t.Fatal("パケット数")
	}
	_ = Packet("play", "clientbound", "login")
	_ = Packet("configuration", "clientbound", "registry_data")
}
