package matrix

import "testing"

func TestStreamOneWakeUntilCommit(t *testing.T) {
	var slot streamSlot[int]
	wakes := 0
	notify := func() { wakes++ }
	for i := range 100000 {
		slot.publish(i, notify)
	}
	if slot.value != 99999 || wakes != 1 {
		t.Fatalf("drained to %d with %d wakes", slot.value, wakes)
	}
	// The source closes just after the component reads its snapshot.
	revision := slot.revision
	slot.publish(100000, notify)
	slot.acknowledge(revision, notify)
	if !slot.pending || wakes != 2 || slot.value != 100000 {
		t.Fatalf("lost final wake, value %d, pending %v, wakes %d", slot.value, slot.pending, wakes)
	}
	slot.acknowledge(slot.revision, notify)
	if slot.pending || wakes != 2 {
		t.Fatalf("last commit left pending %v with %d wakes", slot.pending, wakes)
	}
}
