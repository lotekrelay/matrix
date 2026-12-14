//go:build !linux && !windows && !darwin

package matrix

func openNativeSurface(nativeOverlayConfig, func(string) string) (nativeSurface, error) {
	return nil, errNativeOverlayUnsupported
}
