package visual

import "time"

const (
	CrossingPeriod = 1650 * time.Millisecond
	MergeArrival   = 440 * time.Millisecond
	MergeDuration  = 720 * time.Millisecond
)

// CrossingBands gives two repeating light bands traveling in opposite directions.
func CrossingBands(width int, elapsed time.Duration) (left, right Band) {
	if width < 1 || elapsed < 0 {
		return Band{}, Band{}
	}
	sweep := Sweep{Duration: CrossingPeriod, Radius: max(3, float64(width)/7)}
	left = sweep.At(elapsed%CrossingPeriod, width)
	right = Band{center: float64(width-1) - left.center, radius: left.radius}
	return left, right
}

// MergingBands moves light from both edges to the target, then flashes there once.
func MergingBands(width, target int, elapsed time.Duration) (left, right Band, flash float64) {
	if width < 1 || elapsed < 0 || elapsed >= MergeDuration {
		return Band{}, Band{}, 0
	}
	target = min(max(target, 0), width-1)
	if elapsed >= MergeArrival {
		fade := float64(elapsed-MergeArrival) / float64(MergeDuration-MergeArrival)
		flashing := Band{center: float64(target), radius: max(3, float64(width)/9) * (1 - .5*fade)}
		return flashing, flashing, 1 - fade
	}
	p := EaseInOutCubic(float64(elapsed) / float64(MergeArrival))
	radius := max(2.5, float64(width)/9) * (1 - .5*p)
	end := float64(target)
	return Band{center: end * p, radius: radius},
		Band{center: float64(width-1)*(1-p) + end*p, radius: radius}, 0
}
