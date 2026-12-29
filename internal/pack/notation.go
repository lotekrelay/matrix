package pack

import (
	"math"
	"strconv"
)

// DimString formats d in CSS-like notation, such as "40", "1fr", or "calc(100% - 4)".
func DimString(d int64) string {
	switch u := UnpackDim(d); u.Kind {
	case DimLength:
		return lengthNotation(u.Cells, u.Percent)
	case DimFr:
		return decimal(u.Weight) + "fr"
	case DimClamp:
		return "clamp(" + boundNotation(u.Lo) + ", " + DimString(u.Pref) + ", " + boundNotation(u.Hi) + ")"
	case DimMinMax:
		return "minmax(" + DimString(u.Lo) + ", " + DimString(u.Hi) + ")"
	case DimAutoFit:
		return "repeat(auto-fit, " + DimString(u.Pref) + ")"
	case DimAutoFill:
		return "repeat(auto-fill, " + DimString(u.Pref) + ")"
	}
	return "auto"
}

// lengthNotation formats a length combining cells and percentage, using calc() when both are non-zero.
func lengthNotation(cells int, percent float64) string {
	share := decimal(percent)
	switch {
	case share == "0":
		return strconv.Itoa(cells)
	case cells == 0:
		return share + "%"
	case cells < 0:
		return "calc(" + share + "% - " + strconv.Itoa(-cells) + ")"
	}
	return "calc(" + share + "% + " + strconv.Itoa(cells) + ")"
}

// boundNotation formats a clamp bound, returning "none" when unset.
func boundNotation(d int64) string {
	if d == 0 {
		return "none"
	}
	return DimString(d)
}

// decimal formats v rounded to at most four decimal places.
func decimal(v float64) string {
	v = math.Round(v*1e4) / 1e4
	if v == 0 { // Normalize -0 to "0".
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}
