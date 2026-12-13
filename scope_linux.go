package matrix

import "golang.org/x/sys/unix"

const pinUrgent = true

func urgentOwner() uint64 { return uint64(unix.Gettid()) }
