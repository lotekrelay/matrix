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
	firstImageID uint32 = 0x4D580001 // The IDs from here on are unlikely to be those of another program.
	imageIDs     uint32 = 1 << 24    // How many of them there are.

	maxImageSide   = 10000     // Most pixels that an image can be wide or high in Kitty.
	storeBytes     = 48 << 20  // How much to keep in the terminal.
	storeImages    = 4096      // How many images to keep.
	passingImage   = 256 << 10 // From this size on, an image that was shown once is not kept.
	healInterval   = 250 * time.Millisecond
	rejectWindow   = 3 * time.Second  // An error so long after an image was sent is about sending it.
	rejectStrikes  = 2                // How many of them it takes to give up on the image.
	rejectFor      = 60 * time.Second // For how long.
	strikeMemory   = 30 * time.Second // How long a single one counts.
	maxRejects     = 256
	quarantine     = 2 * time.Second // How long late errors about a deleted image may come.
	maxQuarantined = 512
)

// imageKey tells the images in the terminal apart.
type imageKey struct {
	hash uint64
	size image.Point
}

// storedImage is an image that the terminal has.
type storedImage struct {
	number  uint32 // Its ID, from firstImageID on.
	key     imageKey
	bytes   int
	places  []*placement // Where it shows.
	last    uint64       // The last frame with it.
	sent    time.Time
	reused  bool // It was in more than one frame.
	lost    bool // The terminal may have lost it.
	accused bool // An error has already been counted against it.
}

// placement is an image where the terminal shows it.
type placement struct {
	id     uint32
	image  *storedImage
	rect   style.Rect
	source image.Rectangle
	z      int32
	frame  uint64 // The last frame with it.
}

// numbers gives out the lowest numbers that are not in use.
type numbers struct {
	free []uint32 // In descending order.
	high uint32   // How many have ever been in use at once.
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

// quarantined is a number that is not used again until late errors about its image have arrived.
type quarantined struct {
	number uint32
	until  time.Time
}

// reject is what is held against an image.
type reject struct {
	strikes int
	last    time.Time // When it got the last one.
	until   time.Time // When to try again.
}

// kittyStore is what the terminal has of images by the Kitty graphics protocol. Images and placements are apart: an
// image is sent once, and shown and moved with short commands.
type kittyStore struct {
	images     map[imageKey]*storedImage
	shown      []*placement // Those of the last frame.
	next       []*placement // Those of this one, one for each place.
	wanted     []placement  // What those of this one have to be.
	spare      []*placement // Memory for new ones.
	puts       []*placement
	victims    []*storedImage
	lost       []*storedImage // Images from before it was all lost, which are still to be deleted.
	quarantine []quarantined
	numbers    numbers
	placeIDs   numbers
	sent       atomic.Uint32 // As numbers.high, for HandOver.
	bytes      int
	frame      uint64
	moved      bool // Whether the placements may not be where they were.

	rejects map[imageKey]*reject
	broken  bool // Whether an error has come since the images were last sent again.
	healed  time.Time
}

// upload is how an image is sent.
type upload struct {
	key    imageKey
	source image.Rectangle // The part to show, or empty for all of it.
	crop   bool            // Whether only the part that shows is sent, scaled down to the size of the key.
}

// planUpload returns how to send img. One that is larger than the terminal takes is cut and scaled first.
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

// active reports whether the terminal has any images.
func (k *kittyStore) active() bool {
	return len(k.images) > 0 || len(k.lost) > 0
}

// invalidate takes all images for lost.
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

// reset forgets everything but the rejects.
func (k *kittyStore) reset() {
	clear(k.images)
	clear(k.shown)
	clear(k.lost)
	k.shown, k.lost, k.quarantine = k.shown[:0], k.lost[:0], k.quarantine[:0]
	k.numbers, k.placeIDs = numbers{free: k.numbers.free[:0]}, numbers{free: k.placeIDs.free[:0]}
	k.sent.Store(0)
	k.bytes, k.broken = 0, false
}

// fail takes in an error about the image with an ID. It reports whether that is one of those here.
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

// expired reports whether nothing is held against an image any more.
func (r *reject) expired(now time.Time) bool {
	return !now.Before(r.until) && (r.strikes == 0 || now.Sub(r.last) > strikeMemory)
}

// pruneRejects makes room for one more, by the oldest one if none has expired.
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

// rejected reports whether the terminal does not take an image.
func (k *kittyStore) rejected(key imageKey, now time.Time) bool {
	r := k.rejects[key]
	return r != nil && now.Before(r.until)
}

// drawKitty has the terminal show the places with the Kitty graphics protocol. What is new is shown before what is old
// is taken away, so that nothing flickers.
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
			w.at = style.Point{X: -1, Y: -1} // tmux may have moved the cursor of the outer terminal in between.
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

// nearness are the ways in which a placement can be used for another place of the same image, the best first.
var nearness = [...]func(have, want *placement) bool{
	func(have, want *placement) bool {
		return have.rect == want.rect && have.source == want.source && have.z == want.z
	},
	func(have, want *placement) bool { return have.rect == want.rect },
	func(*placement, *placement) bool { return true },
}

// placeKitty sends the images that the terminal does not have, and finds a placement for each place. One that shows the
// same image already is moved there. Those that are right as they are come first, so that of identical images in a row
// that scrolls only one has to move.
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
			w.touched(want.rect) { // Some terminals keep images in the cells, where text replaces them.
			k.puts = append(k.puts, have)
		}
		have.rect, have.source, have.z, have.frame = want.rect, want.source, want.z, k.frame
	}
	clear(k.wanted)
}

// claim returns a placement that is near what is wanted and that this frame has no use for yet, or nil.
func (k *kittyStore) claim(want *placement, near func(have, want *placement) bool) *placement {
	for _, have := range want.image.places {
		if have.frame != k.frame && near(have, want) {
			have.frame = k.frame
			return have
		}
	}
	return nil
}

// send returns the image of p in the terminal, and sends it if it is not there yet.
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

// newPlacement returns a placement of img that does not show yet.
func (k *kittyStore) newPlacement(img *storedImage) *placement {
	p := new(placement)
	if last := len(k.spare) - 1; last >= 0 {
		p, k.spare = k.spare[last], k.spare[:last]
	}
	*p = placement{id: k.placeIDs.take(), image: img}
	img.places = append(img.places, p)
	return p
}

// endQuarantine gives numbers free that have waited long enough.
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

// dropPassing deletes large images that were shown in a single frame and no longer are. The frames of an animation
// would otherwise fill the memory of the terminal.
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

// evict deletes the images that have not been shown for the longest time, if there are too many.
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
		if k.bytes <= storeBytes*7/8 && len(k.images) <= storeImages*7/8 { // So that it is not needed every frame.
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

// GraphicsError takes in an error that the terminal has replied to a command of the Kitty graphics protocol with, by
// the ID of the image. It reports whether images are missing, and how long to wait before encoding the next frame, also
// if nothing has changed, which sends them again. An image that the terminal keeps rejecting is drawn with cells for a
// while. Other replies need not be passed on.
func (w *Writer) GraphicsError(id uint32) (wait time.Duration, missing bool) {
	now := w.now()
	if !w.kitty.fail(id, now) {
		return 0, false
	}
	return max(w.kitty.healed.Add(healInterval).Sub(now), 0), true
}

// Rejects reports whether img is one that the terminal does not take, so that something else can be drawn in its place.
func (w *Writer) Rejects(img *Image) bool {
	if len(w.kitty.rejects) == 0 || !hasPixels(img.Pixels) {
		return false
	}
	return w.kitty.rejected(planUpload(img).key, w.now())
}

// heal has the images sent again if some are missing, but not too often.
func (w *Writer) heal(now time.Time) {
	if w.kitty.broken && now.Sub(w.kitty.healed) >= healInterval {
		w.kitty.invalidate()
		w.kitty.healed = now
	}
}
