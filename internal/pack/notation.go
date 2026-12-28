package pack

import (
	"math"
	"strconv"
)

// DimString returns d in CSS notation, such as "40", "1fr" or "calc(100% - 4)".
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

// lengthNotation returns a length of cells and a percentage, as a sum where it has both.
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

// boundNotation returns a bound of a clamp(), which CSS calls none where it is open.
func boundNotation(d int64) string {
	if d == 0 {
		return "none"
	}
	return DimString(d)
}

// decimal returns v to four decimals at the most.
func decimal(v float64) string {
	v = math.Round(v*1e4) / 1e4
	if v == 0 { // Without the sign of a negative zero.
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}
