package matrix

import (
	"encoding/base64"
	"slices"
)

const (
	defaultCellW = 10
	defaultCellH = 20
)

func cellPixels(caps Capabilities) (int, int) {
	cw, ch := caps.CellWidthPx, caps.CellHeightPx
	if cw <= 0 {
		cw = defaultCellW
	}
	if ch <= 0 {
		ch = defaultCellH
	}
	return cw, ch
}

func nextPlacementID(id uint32) uint32 {
	return sanitizePlacementID(id*1664525 + 1013904223)
}

func appendBase64(dst, src []byte) []byte {
	n := base64.StdEncoding.EncodedLen(len(src))
	dst = slices.Grow(dst, n)
	base64.StdEncoding.Encode(dst[len(dst):len(dst)+n], src)
	return dst[:len(dst)+n]
}

type pixelCache[K comparable, V interface{ byteSize() int }] struct {
	m          map[K]V
	bytes      int
	maxEntries int
	maxBytes   int
}

func (c *pixelCache[K, V]) put(k K, v V) {
	if k != k {
		return
	}
	size := v.byteSize()
	if size > c.maxBytes/4 {
		return
	}
	if old, ok := c.m[k]; ok {
		c.bytes -= old.byteSize()
		delete(c.m, k)
	}
	for len(c.m) > 0 && (len(c.m) >= c.maxEntries || c.bytes+size > c.maxBytes) {
		n := 0
		for key, old := range c.m {
			if n&1 == 0 {
				c.bytes -= old.byteSize()
				delete(c.m, key)
			}
			n++
		}
	}
	c.m[k] = v
	c.bytes += size
}
