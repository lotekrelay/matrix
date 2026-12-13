//go:build !linux && !windows

package matrix

const pinUrgent = false

func urgentOwner() uint64 { return currentGoroutineID() }
