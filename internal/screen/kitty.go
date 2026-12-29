package screen

import (
	"cmp"
	"image"
	"slices"
	"sync/atomic"
	"time"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/gfx"
	"github.com/lotekrelay/matrix/style"
)

const (
	firstImageID uint32 = 0x4D580001 // "MX"-prefixed base ID to avoid colliding with other programs.
	imageIDs     uint32 = 1 << 24    // Number of allocatable image IDs.

	maxImageSide   = 10000     // Maximum image width or height accepted by Kitty, in pixels.
	storeBytes     = 48 << 20  // Maximum cached image bytes kept in the terminal.
	storeImages    = 4096      // Maximum cached images kept in the terminal.
	passingImage   = 256 << 10 // Size threshold above which single-frame images are deleted immediately.
	healInterval   = 250 * time.Millisecond
	rejectWindow   = 3 * time.Second  // Window after upload in which a terminal error blames that upload.
	rejectStrikes  = 2                // Upload errors needed to temporarily reject an image.
	rejectFor      = 60 * time.Second // Rejection cooldown duration.
	strikeMemory   = 30 * time.Second // Expiry window for a single upload error strike.
	maxRejects     = 256
	quarantine     = 2 * time.Second // Delay before reusing a deleted image ID so late errors are ignored.
	maxQuarantined = 512
)

// imageKey uniquely identifies an uploaded image by content hash and pixel dimensions.
type imageKey struct {
	hash uint64
	size image.Point
}

// storedImage tracks an image uploaded to the terminal.
type storedImage struct {
	number  uint32 // Offset from firstImageID.
	key     imageKey
	bytes   int
	places  []*placement // Active placements referencing this image.
	last    uint64       // Last frame number that used this image.
	sent    time.Time
	reused  bool // Used across more than one frame.
	lost    bool // Marked lost after invalidation; awaiting deletion.
	accused bool // Already counted a terminal error for this upload.
}

// placement tracks a single Kitty image placement on screen.
type placement struct {
	id     uint32
	image  *storedImage
	rect   style.Rect
	source image.Rectangle
	z      int32
	frame  uint64 // Last frame number that claimed this placement.
}

// numbers is a recycled ID allocator that always returns the lowest free ID.
type numbers struct {
	free []uint32 // Recycled IDs in descending order for O(1) pop of the minimum.
	high uint32   // Next never-allocated ID (high-water mark).
}

func (n *numbers) take() uint32 {
	if last := len(n.free) - 1; last >= 0 {
		id := n.free[last]
		n.free = n.free[:last]
		return id
	}
	n.high++
	return n.high - 1
}

func (n *numbers) give(id uint32) {
	at, _ := slices.BinarySearchFunc(n.free, id, func(a, b uint32) int { return cmp.Compare(b, a) })
	n.free = slices.Insert(n.free, at, id)
}

// quarantined holds a deleted image ID until late terminal errors can no longer arrive.
type quarantined struct {
	number uint32
	until  time.Time
}

// reject tracks upload failures and cooldown state for an image key.
type reject struct {
	strikes int
	last    time.Time // Time of the most recent strike.
	until   time.Time // Time when upload retries resume.
}

// kittyStore tracks Kitty graphics protocol state in the terminal. Image uploads
// and on-screen placements are managed separately so images upload once and can be
// moved or cropped with short placement commands.
type kittyStore struct {
	images     map[imageKey]*storedImage
	shown      []*placement // Active placements from the previous frame.
	next       []*placement // Placements matched or allocated for the current frame.
	wanted     []placement  // Target placements for the current frame.
	spare      []*placement // Free list of placement structs.
	puts       []*placement
	victims    []*storedImage
	lost       []*storedImage // Invalidated images pending terminal deletion.
	quarantine []quarantined
	numbers    numbers
	placeIDs   numbers
	sent       atomic.Uint32 // Mirror of numbers.high for concurrent HandOver.
	bytes      int
	frame      uint64
	moved      bool // True when screen/scroll state may have displaced existing placements.

	rejects map[imageKey]*reject
	broken  bool // True if a graphics error arrived since the last re-upload.
	healed  time.Time
}

// upload describes how to upload an image and reference its source region.
type upload struct {
	key    imageKey
	source image.Rectangle // Source crop passed to placement; empty means full uploaded image.
	crop   bool            // If true, crop and scale the source region before uploading.
}

// planUpload computes the upload strategy for img. Images exceeding maxImageSide
// in either dimension are cropped and scaled before upload.
func planUpload(img *Image) upload {
	size, from := img.Pixels.Rect.Size(), img.source()
	if max(size.X, size.Y) <= maxImageSide {
		plan := upload{key: imageKey{hash: img.Hash, size: size}}
		if from.Size() != size {
			plan.source = from
		}
		return plan
	}
	const prime = 1099511628211
	hash := img.Hash
	for _, v := range [...]int{from.Min.X, from.Min.Y, from.Max.X, from.Max.Y, size.X, size.Y} {
		hash = (hash ^ uint64(v)) * prime
	}
	part := image.Pt(min(from.Dx(), maxImageSide), min(from.Dy(), maxImageSide))
	return upload{key: imageKey{hash: hash, size: part}, crop: true}
}

// active reports whether any uploaded or pending-deletion images remain in the store.
func (k *kittyStore) active() bool {
	return len(k.images) > 0 || len(k.lost) > 0
}

// invalidate marks all uploaded images as lost so they are deleted and re-uploaded.
func (k *kittyStore) invalidate() {
	k.broken, k.moved = false, true
	from := len(k.lost)
	for _, img := range k.images {
		img.lost = true
		k.lost = append(k.lost, img)
	}
	slices.SortFunc(k.lost[from:], func(a, b *storedImage) int { return cmp.Compare(a.number, b.number) })
	clear(k.images)
	k.bytes = 0
}

// reset clears all image and placement state while preserving rejection history.
func (k *kittyStore) reset() {
	clear(k.images)
	clear(k.shown)
	clear(k.lost)
	k.shown, k.lost, k.quarantine = k.shown[:0], k.lost[:0], k.quarantine[:0]
	k.numbers, k.placeIDs = numbers{free: k.numbers.free[:0]}, numbers{free: k.placeIDs.free[:0]}
	k.sent.Store(0)
	k.bytes, k.broken = 0, false
}

// fail records a terminal graphics error for image id and reports whether id belongs
// to a currently tracked image.
func (k *kittyStore) fail(id uint32, now time.Time) bool {
	if id < firstImageID || id-firstImageID >= imageIDs {
		return false
	}
	var img *storedImage
	for _, candidate := range k.images {
		if candidate.number == id-firstImageID {
			img = candidate
			break
		}
	}
	if img == nil {
		return false
	}
	k.broken = true
	if img.accused || now.Sub(img.sent) > rejectWindow {
		return true
	}
	img.accused = true
	r := k.rejects[img.key]
	if r == nil {
		k.pruneRejects(now)
		if k.rejects == nil {
			k.rejects = make(map[imageKey]*reject)
		}
		r = new(reject)
		k.rejects[img.key] = r
	}
	if now.Sub(r.last) > strikeMemory {
		r.strikes = 0
	}
	r.strikes++
	r.last = now
	if r.strikes >= rejectStrikes {
		r.strikes, r.until = 0, now.Add(rejectFor)
	}
	return true
}

// expired reports whether both the rejection cooldown and any strike history have elapsed.
func (r *reject) expired(now time.Time) bool {
	return !now.Before(r.until) && (r.strikes == 0 || now.Sub(r.last) > strikeMemory)
}

// pruneRejects removes expired rejection entries, evicting the oldest entry if the
// map is still at capacity.
func (k *kittyStore) pruneRejects(now time.Time) {
	var oldest imageKey
	var since time.Time
	for key, r := range k.rejects {
		if r.expired(now) {
			delete(k.rejects, key)
		} else if since.IsZero() || r.last.Before(since) {
			oldest, since = key, r.last
		}
	}
	if len(k.rejects) >= maxRejects {
		delete(k.rejects, oldest)
	}
}

// rejected reports whether key is currently in its rejection cooldown window.
func (k *kittyStore) rejected(key imageKey, now time.Time) bool {
	r := k.rejects[key]
	return r != nil && now.Before(r.until)
}

// drawKitty updates Kitty graphics placements for the current frame. New placements
// are emitted before stale ones are deleted to avoid flicker.
func (w *Writer) drawKitty(now time.Time) {
	k := &w.kitty
	if k.images == nil {
		k.images = make(map[imageKey]*storedImage)
	}
	k.frame++
	k.endQuarantine(now)
	k.puts, k.next, k.wanted = k.puts[:0], k.next[:0], k.wanted[:0]
	start := len(w.out)

	if w.Graphics() == GraphicsKitty {
		w.placeKitty(now)
	}
	for _, p := range k.puts {
		if w.term.Tmux {
			w.at = style.Point{X: -1, Y: -1} // tmux may have moved the outer terminal cursor.
		}
		w.moveTo(p.rect.X, p.rect.Y, false)
		w.out = gfx.AppendKittyPlacement(w.out, gfx.KittyPlacement{
			Image: firstImageID + p.image.number, ID: p.id + 1,
			Cols: p.rect.W, Rows: p.rect.H, Source: p.source, Z: p.z,
		})
	}
	removed := false
	for _, p := range k.shown {
		if p.frame == k.frame {
			continue
		}
		if !p.image.lost {
			w.out = gfx.AppendKittyDeletePlacement(w.out, firstImageID+p.image.number, p.id+1)
			removed = true
		}
		p.image.places = slices.DeleteFunc(p.image.places, func(q *placement) bool { return q == p })
		k.placeIDs.give(p.id)
		k.spare = append(k.spare, p)
	}
	if removed {
		w.dropPassing()
	}
	for _, img := range k.lost {
		w.out = gfx.AppendKittyDelete(w.out, firstImageID+img.number)
		k.quarantine = append(k.quarantine, quarantined{number: img.number, until: now.Add(quarantine)})
	}
	clear(k.lost)
	k.lost = k.lost[:0]
	w.evict()

	clear(k.shown)
	k.shown, k.next = k.next, k.shown[:0]
	k.moved = false
	k.sent.Store(k.numbers.high)
	if w.term.Tmux && len(w.out) > start {
		w.out = gfx.WrapTmux(w.out, start)
		w.at = style.Point{X: -1, Y: -1}
	}
}

// nearness ranks candidate placement reuse predicates from exact match to any match.
var nearness = [...]func(have, want *placement) bool{
	func(have, want *placement) bool {
		return have.rect == want.rect && have.source == want.source && have.z == want.z
	},
	func(have, want *placement) bool { return have.rect == want.rect },
	func(*placement, *placement) bool { return true },
}

// placeKitty uploads missing images and matches target places to existing placements.
// Exact matches are claimed before partial matches so scrolling a row of identical
// images moves only the entering/leaving placement instead of shifting every one.
func (w *Writer) placeKitty(now time.Time) {
	k := &w.kitty
	for i := range w.places {
		p := &w.places[i]
		plan := planUpload(&p.Image)
		k.next = append(k.next, nil)
		k.wanted = append(k.wanted, placement{image: w.send(p, &plan, now), rect: p.Rect, source: plan.source, z: p.z})
	}
	for _, near := range nearness {
		for i, have := range k.next {
			if have == nil {
				k.next[i] = k.claim(&k.wanted[i], near)
			}
		}
	}
	for i := range k.wanted {
		have, want := k.next[i], &k.wanted[i]
		fresh := have == nil
		if fresh {
			have = k.newPlacement(want.image)
			k.next[i] = have
		}
		if fresh || k.moved || have.rect != want.rect || have.source != want.source || have.z != want.z ||
			w.touched(want.rect) { // Some terminals store Kitty images in cell slots that text overwrites.
			k.puts = append(k.puts, have)
		}
		have.rect, have.source, have.z, have.frame = want.rect, want.source, want.z, k.frame
	}
	clear(k.wanted)
}

// claim finds and marks an unclaimed placement of want.image satisfying near, or returns nil.
func (k *kittyStore) claim(want *placement, near func(have, want *placement) bool) *placement {
	for _, have := range want.image.places {
		if have.frame != k.frame && near(have, want) {
			have.frame = k.frame
			return have
		}
	}
	return nil
}

// send returns the storedImage for plan, uploading p's pixels if not already cached.
func (w *Writer) send(p *place, plan *upload, now time.Time) *storedImage {
	k := &w.kitty
	if img := k.images[plan.key]; img != nil {
		img.reused = img.reused || img.last != k.frame
		img.last = k.frame
		return img
	}
	pixels, depth := p.Pixels, 4
	if plan.crop {
		pixels = p.crop()
		if pixels.Rect.Size() != plan.key.size {
			scaled := graphics.NewFramebuffer(plan.key.size.X, plan.key.size.Y)
			scaled.DrawImage(&pixels.NRGBA, graphics.FitFill)
			pixels = scaled
		}
	} else if p.Opaque {
		depth = 3
	}
	img := &storedImage{number: k.numbers.take(), key: plan.key, sent: now, last: k.frame}
	img.bytes = plan.key.size.X * plan.key.size.Y * depth
	k.images[plan.key] = img
	k.bytes += img.bytes
	w.out = gfx.AppendKittyImage(w.out, pixels, firstImageID+img.number)
	return img
}

// newPlacement allocates a fresh placement ID bound to img.
func (k *kittyStore) newPlacement(img *storedImage) *placement {
	p := new(placement)
	if last := len(k.spare) - 1; last >= 0 {
		p, k.spare = k.spare[last], k.spare[:last]
	}
	*p = placement{id: k.placeIDs.take(), image: img}
	img.places = append(img.places, p)
	return p
}

// endQuarantine returns expired or overflow quarantined image IDs to the free pool.
func (k *kittyStore) endQuarantine(now time.Time) {
	done := max(len(k.quarantine)-maxQuarantined, 0)
	for done < len(k.quarantine) && !now.Before(k.quarantine[done].until) {
		done++
	}
	for _, q := range k.quarantine[:done] {
		k.numbers.give(q.number)
	}
	k.quarantine = slices.Delete(k.quarantine, 0, done)
}

// dropPassing immediately deletes unplaced large images used for only one frame so
// video or animation frames do not exhaust terminal memory.
func (w *Writer) dropPassing() {
	k := &w.kitty
	k.victims = k.victims[:0]
	for _, img := range k.images {
		if len(img.places) == 0 && !img.reused && img.bytes >= passingImage {
			k.victims = append(k.victims, img)
		}
	}
	slices.SortFunc(k.victims, func(a, b *storedImage) int { return cmp.Compare(a.number, b.number) })
	for _, img := range k.victims {
		w.dropImage(img)
	}
	clear(k.victims)
}

// evict deletes least-recently-used unplaced images when cache limits are exceeded.
func (w *Writer) evict() {
	k := &w.kitty
	if k.bytes <= storeBytes && len(k.images) <= storeImages {
		return
	}
	k.victims = k.victims[:0]
	for _, img := range k.images {
		if len(img.places) == 0 {
			k.victims = append(k.victims, img)
		}
	}
	slices.SortFunc(k.victims, func(a, b *storedImage) int {
		return cmp.Or(cmp.Compare(a.last, b.last), cmp.Compare(a.number, b.number))
	})
	for _, img := range k.victims {
		if k.bytes <= storeBytes*7/8 && len(k.images) <= storeImages*7/8 { // Leave 1/8 headroom to avoid evicting every frame.
			break
		}
		w.dropImage(img)
	}
	clear(k.victims)
}

func (w *Writer) dropImage(img *storedImage) {
	k := &w.kitty
	delete(k.images, img.key)
	k.bytes -= img.bytes
	k.numbers.give(img.number)
	w.out = gfx.AppendKittyDelete(w.out, firstImageID+img.number)
}

// freeKitty deletes all images from the terminal.
func (w *Writer) freeKitty() {
	k := &w.kitty
	k.victims = append(k.victims[:0], k.lost...)
	for _, img := range k.images {
		k.victims = append(k.victims, img)
	}
	slices.SortFunc(k.victims, func(a, b *storedImage) int { return cmp.Compare(a.number, b.number) })
	start := len(w.out)
	for _, img := range k.victims {
		w.out = gfx.AppendKittyDelete(w.out, firstImageID+img.number)
	}
	clear(k.victims)
	if w.term.Tmux && len(w.out) > start {
		w.out = gfx.WrapTmux(w.out, start)
	}
	k.reset()
}

// GraphicsError reports a Kitty graphics protocol error reply for image id.
// If id matches a tracked image, it returns missing == true and the delay wait
// before the caller should re-encode a frame to re-upload missing images (even if
// nothing has changed). Images that repeatedly fail upload are temporarily rendered
// with cells instead. Non-error replies do not need to be passed here.
func (w *Writer) GraphicsError(id uint32) (wait time.Duration, missing bool) {
	now := w.now()
	if !w.kitty.fail(id, now) {
		return 0, false
	}
	return max(w.kitty.healed.Add(healInterval).Sub(now), 0), true
}

// Rejects reports whether img is currently rejected by the terminal after repeated
// Kitty upload errors.
func (w *Writer) Rejects(img *Image) bool {
	if len(w.kitty.rejects) == 0 || !hasPixels(img.Pixels) {
		return false
	}
	return w.kitty.rejected(planUpload(img).key, w.now())
}

// heal invalidates Kitty image state after an error once healInterval has elapsed.
func (w *Writer) heal(now time.Time) {
	if w.kitty.broken && now.Sub(w.kitty.healed) >= healInterval {
		w.kitty.invalidate()
		w.kitty.healed = now
	}
}
