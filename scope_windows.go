package matrix

import "golang.org/x/sys/windows"

const pinUrgent = true

func urgentOwner() uint64 { return uint64(windows.GetCurrentThreadId()) }
