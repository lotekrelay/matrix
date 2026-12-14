//go:build darwin && !cgo

package matrix

func openNativeSurface(nativeOverlayConfig, func(string) string) (nativeSurface, error) {
	return nil, errNativeOverlayUnsupported
}
