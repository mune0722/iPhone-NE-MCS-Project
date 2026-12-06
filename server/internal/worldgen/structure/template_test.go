package structure

import "testing"

// jar から取り出した全テンプレートが読めること(ブロック状態がすべて既知であること)。
func TestLoadAllTemplates(t *testing.T) {
	if _, err := LoadTemplate("village/plains/town_centers/plains_fountain_01"); err != nil {
		t.Fatal(err)
	}
	n := 0
	for name := range tplZip {
		tp, err := LoadTemplate(name)
		if err != nil {
			t.Errorf("%v", err)
			continue
		}
		if tp == nil || len(tp.Palettes) == 0 {
			t.Errorf("%s: 空", name)
		}
		n++
	}
	t.Logf("%d テンプレート", n)
}
