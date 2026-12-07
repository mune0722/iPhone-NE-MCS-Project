package mob

var dyeNames = []string{"white", "orange", "magenta", "light_blue", "yellow", "lime", "pink", "gray", "light_gray", "cyan", "purple", "blue", "brown", "green", "red", "black"}

// DyeID は DyeColor.getId(名前から 0〜15)。
func DyeID(name string) int {
	for i, n := range dyeNames {
		if n == name {
			return i
		}
	}
	return 0
}
