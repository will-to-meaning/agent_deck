package visual

import "testing"

func TestStatusBandsCrossAndMerge(t *testing.T) {
	const width, center = 61, 30
	left, right := CrossingBands(width, CrossingPeriod/3)
	if left.Strength(16) <= left.Strength(44) || right.Strength(44) <= right.Strength(16) {
		t.Fatal("streams should approach from opposite ends")
	}
	left, right = CrossingBands(width, CrossingPeriod/2)
	if left.Strength(center) != 1 || right.Strength(center) != 1 {
		t.Fatal("streams should cross at the center")
	}
	left, right, flash := MergingBands(width, 18, 0)
	if left.Strength(0) != 1 || right.Strength(width-1) != 1 || flash != 0 {
		t.Fatal("merge should start at the two edges")
	}
	left, right, flash = MergingBands(width, 18, MergeArrival)
	if left.Strength(18) != 1 || right.Strength(18) != 1 || flash != 1 {
		t.Fatal("both bands should merge and flash at the target")
	}
	left, right, flash = MergingBands(width, 18, MergeDuration)
	if left.Strength(18) != 0 || right.Strength(18) != 0 || flash != 0 {
		t.Fatal("completion should settle without another pass")
	}
}
