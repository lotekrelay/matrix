package matrix

import (
	"bytes"
	"cmp"
	"compress/zlib"
	"slices"
	"strconv"
	"sync"
	"time"
)

type kittyPlaceOptions struct {
	ImageID     uint32
	PlacementID uint32
	Cols        int
	Rows        int
	ZIndex      int32
	SrcX        int
	SrcY        int
	SrcW        int
	SrcH        int
}

type kittyPooledZlibEncoder struct {
	buf bytes.Buffer
	zw  *zlib.Writer
}

var kittyZlibPool = sync.Pool{
	New: func() any {
		enc := &kittyPooledZlibEncoder{}
		zw, _ := zlib.NewWriterLevel(&enc.buf, zlib.BestSpeed)
		enc.zw = zw
		return enc
	},
}

const (
	kittyChunkB64 = 4096
	kittyChunkRaw = kittyChunkB64 / 4 * 3
)

func kittyCompressPayload(raw []byte) (*kittyPooledZlibEncoder, []byte, bool) {
	zenc := kittyZlibPool.Get().(*kittyPooledZlibEncoder)
	zenc.buf.Reset()
	zenc.zw.Reset(&zenc.buf)
	_, wErr := zenc.zw.Write(raw)
	cErr := zenc.zw.Close()
	if wErr == nil && cErr == nil && zenc.buf.Len() < len(raw) {
		return zenc, zenc.buf.Bytes(), true
	}
	kittyReleaseZlib(zenc)
	return nil, raw, false
}

func kittyReleaseZlib(zenc *kittyPooledZlibEncoder) {
	if zenc != nil && zenc.buf.Cap() <= 2<<20 {
		kittyZlibPool.Put(zenc)
	}
}

func kittyAppendChunks(dst, header, payload []byte) []byte {
	for off := 0; ; off += kittyChunkRaw {
		end := min(off+kittyChunkRaw, len(payload))
		more := byte('0')
		if end < len(payload) {
			more = '1'
		}
		dst = append(dst, "\x1b_G"...)
		if off == 0 {
			dst = append(dst, header...)
			dst = append(dst, ",m="...)
		} else {
			dst = append(dst, "m="...)
		}
		dst = append(dst, more, ';')
		dst = appendBase64(dst, payload[off:end])
		dst = append(dst, "\x1b\\"...)
		if end >= len(payload) {
			return dst
		}
	}
}

var kittyRGB24Pool = sync.Pool{
	New: func() any {
		b := make([]byte, 0, 256*1024)
		return &b
	},
}

func kittyPackRGB24(pb *Framebuffer) (*[]byte, []byte) {
	nPix := pb.Width * pb.Height
	rgbLen := nPix * 3
	bp := kittyRGB24Pool.Get().(*[]byte)
	var dst []byte
	if cap(*bp) >= rgbLen {
		dst = (*bp)[:rgbLen]
	} else {
		dst = make([]byte, rgbLen)
		*bp = dst
	}
	src := pb.Pix[:nPix*4]
	si, di := 0, 0
	for limit := (nPix / 4) * 16; si < limit; si, di = si+16, di+12 {
		s := src[si : si+16 : si+16]
		d := dst[di : di+12 : di+12]
		d[0], d[1], d[2] = s[0], s[1], s[2]
		d[3], d[4], d[5] = s[4], s[5], s[6]
		d[6], d[7], d[8] = s[8], s[9], s[10]
		d[9], d[10], d[11] = s[12], s[13], s[14]
	}
	for ; si < len(src); si, di = si+4, di+3 {
		dst[di], dst[di+1], dst[di+2] = src[si], src[si+1], src[si+2]
	}
	return bp, dst
}

func kittyReleaseRGB24(bp *[]byte) {
	if bp != nil && cap(*bp) <= 4<<20 {
		*bp = (*bp)[:0]
		kittyRGB24Pool.Put(bp)
	}
}

func kittyAppendTransmit(dst []byte, pb *Framebuffer, id uint32, compress bool) []byte {
	return kittyAppendTransmitFormat(dst, pb, id, compress, false)
}

func kittyAppendTransmitFormat(dst []byte, pb *Framebuffer, id uint32, compress, opaque bool) []byte {
	if id == 0 || !pb.valid() {
		return dst
	}
	var rgbBuf *[]byte
	var raw []byte
	fmtPrefix := "a=t,f=32,s="
	if opaque {
		rgbBuf, raw = kittyPackRGB24(pb)
		fmtPrefix = "a=t,f=24,s="
	} else {
		raw = pb.Pix[:pb.Width*pb.Height*4]
	}
	compressed := false
	var zenc *kittyPooledZlibEncoder
	if compress {
		zenc, raw, compressed = kittyCompressPayload(raw)
	}

	var hdrBuf [96]byte
	hdr := append(hdrBuf[:0], fmtPrefix...)
	hdr = strconv.AppendInt(hdr, int64(pb.Width), 10)
	hdr = append(hdr, ",v="...)
	hdr = strconv.AppendInt(hdr, int64(pb.Height), 10)
	hdr = append(hdr, ",i="...)
	hdr = strconv.AppendUint(hdr, uint64(id), 10)
	if compressed {
		hdr = append(hdr, ",o=z"...)
	}
	hdr = append(hdr, ",q=1"...)

	dst = kittyAppendChunks(dst, hdr, raw)
	kittyReleaseZlib(zenc)
	kittyReleaseRGB24(rgbBuf)
	return dst
}

func kittyAppendPlace(dst []byte, opts kittyPlaceOptions) []byte {
	if opts.ImageID == 0 {
		return dst
	}
	dst = append(dst, "\x1b_Ga=p,i="...)
	dst = strconv.AppendUint(dst, uint64(opts.ImageID), 10)
	if opts.PlacementID > 0 {
		dst = append(dst, ",p="...)
		dst = strconv.AppendUint(dst, uint64(opts.PlacementID), 10)
	}
	if opts.SrcW > 0 && opts.SrcH > 0 {
		dst = append(dst, ",x="...)
		dst = strconv.AppendInt(dst, int64(opts.SrcX), 10)
		dst = append(dst, ",y="...)
		dst = strconv.AppendInt(dst, int64(opts.SrcY), 10)
		dst = append(dst, ",w="...)
		dst = strconv.AppendInt(dst, int64(opts.SrcW), 10)
		dst = append(dst, ",h="...)
		dst = strconv.AppendInt(dst, int64(opts.SrcH), 10)
	}
	if opts.Cols > 0 {
		dst = append(dst, ",c="...)
		dst = strconv.AppendInt(dst, int64(opts.Cols), 10)
	}
	if opts.Rows > 0 {
		dst = append(dst, ",r="...)
		dst = strconv.AppendInt(dst, int64(opts.Rows), 10)
	}
	if opts.ZIndex != 0 {
		dst = append(dst, ",z="...)
		dst = strconv.AppendInt(dst, int64(opts.ZIndex), 10)
	}
	dst = append(dst, ",C=1,q=1\x1b\\"...)
	return dst
}

func kittyAppendDeletePlacement(dst []byte, imageID, placementID uint32) []byte {
	if imageID == 0 || placementID == 0 {
		return dst
	}
	dst = append(dst, "\x1b_Ga=d,d=i,i="...)
	dst = strconv.AppendUint(dst, uint64(imageID), 10)
	dst = append(dst, ",p="...)
	dst = strconv.AppendUint(dst, uint64(placementID), 10)
	dst = append(dst, ",q=2\x1b\\"...)
	return dst
}

func kittyAppendDelete(dst []byte, id uint32) []byte {
	if id == 0 {
		return dst
	}
	dst = append(dst, "\x1b_Ga=d,d=I,i="...)
	dst = strconv.AppendUint(dst, uint64(id), 10)
	dst = append(dst, ",q=2\x1b\\"...)
	return dst
}

const (
	kittyImageIDBase uint32 = 0x4D580000
	kittyImageIDSpan uint32 = 1 << 24

	kittyDefaultStoreBudget   = 48 << 20
	kittyMaxStoreBudget       = 128 << 20
	kittyStoreMaxImages       = 4096
	kittyMaxImageDimension    = 10000
	kittyStreamingEvictThresh = 256 << 10

	kittyRejectWindow  = 3 * time.Second
	kittyRejectStrikes = 2
	kittyRejectTTL     = 60 * time.Second
	kittyStrikeDecay   = 30 * time.Second
	kittyIDQuarantine  = 2 * time.Second
	kittyQuarantineMax = 512
	kittyMaxRejects    = 256
)

func isKittyStoreImageID(id uint32) bool {
	return id > kittyImageIDBase && id-kittyImageIDBase <= kittyImageIDSpan
}

type kittyImageKey struct {
	Hash uint64
	W, H int
}

type kittyStoredImage struct {
	id         uint32
	key        kittyImageKey
	size       int
	refs       int
	lastUse    uint64
	uploadedAt time.Time
	stale      bool
	struck     bool
	reused     bool
}

type kittySlotState struct {
	id    uint32
	img   *kittyStoredImage
	rect  Rect
	src   pixelRect
	z     int32
	frame uint64
}

type kittyPendingDelete struct {
	image, placement uint32
}

type kittyQueuedPut struct {
	x, y int
	opts kittyPlaceOptions
}

type kittyQuarantinedID struct {
	id    uint32
	until time.Time
}

type kittyRejectState struct {
	strikes       int
	lastStrike    time.Time
	poisonedUntil time.Time
}

type kittyUploadPlan struct {
	Key      kittyImageKey
	Src      pixelRect
	Resolved bool
}

func kittyPlanUpload(img *placement) kittyUploadPlan {
	pb := img.pixels
	if pb.Width <= kittyMaxImageDimension && pb.Height <= kittyMaxImageDimension {
		return kittyUploadPlan{
			Key: kittyImageKey{Hash: img.hash, W: pb.Width, H: pb.Height},
			Src: normalizeSourceRect(pb, img.src),
		}
	}
	vis := img.sourceRect()
	tw := min(vis.W, kittyMaxImageDimension)
	th := min(vis.H, kittyMaxImageDimension)
	h := fnv64Offset
	h = fnv64Mix(h, img.hash)
	h = fnv64Mix(h, uint64(uint32(pb.Width))<<32|uint64(uint32(pb.Height)))
	h = fnv64Mix(h, uint64(uint32(vis.X))<<32|uint64(uint32(vis.Y)))
	h = fnv64Mix(h, uint64(uint32(vis.W))<<32|uint64(uint32(vis.H)))
	h = fnv64Mix(h, uint64(uint32(tw))<<32|uint64(uint32(th)))
	h = fnv64Mix(h, 0x63726F70)
	return kittyUploadPlan{Key: kittyImageKey{Hash: h, W: tw, H: th}, Resolved: true}
}

func kittyValidPlacement(img *placement) bool {
	return img.protocol == GraphicsKitty && img.pixels.valid() && !img.rect.Empty()
}

type kittyStore struct {
	Move func(buf []byte, row, col int) []byte

	images     map[kittyImageKey]*kittyStoredImage
	slots      map[uint32]*kittySlotState
	order      []*kittySlotState
	scratch    []*kittySlotState
	puts       []kittyQueuedPut
	deletes    []kittyPendingDelete
	victims    []*kittyStoredImage
	stale      []*kittyStoredImage
	quarantine []kittyQuarantinedID
	freeIDs    []uint32
	highID     uint32
	bytes      int
	frame      uint64

	claimed     map[uint32]struct{}
	rejects     map[kittyImageKey]*kittyRejectState
	lossPending bool
}

func (k *kittyStore) init() {
	if k.images == nil {
		k.images = make(map[kittyImageKey]*kittyStoredImage, 64)
		k.slots = make(map[uint32]*kittySlotState, 64)
	}
}

func (k *kittyStore) active() bool {
	return len(k.order) > 0 || len(k.images) > 0 || len(k.stale) > 0
}

func (k *kittyStore) pending() bool {
	return len(k.order) > 0 || len(k.stale) > 0
}

func (k *kittyStore) rejectCount() int {
	return len(k.rejects)
}

func (k *kittyStore) allocID() uint32 {
	if n := len(k.freeIDs); n > 0 {
		id := k.freeIDs[n-1]
		k.freeIDs = k.freeIDs[:n-1]
		return id
	}
	k.highID++
	return k.highID
}

func (k *kittyStore) releaseID(id uint32) {
	pos, _ := slices.BinarySearchFunc(k.freeIDs, id, func(a, b uint32) int { return cmp.Compare(b, a) })
	k.freeIDs = slices.Insert(k.freeIDs, pos, id)
}

func (k *kittyStore) reset() {
	clear(k.images)
	clear(k.slots)
	clear(k.order)
	k.order = k.order[:0]
	clear(k.scratch)
	k.scratch = k.scratch[:0]
	k.puts = k.puts[:0]
	clear(k.stale)
	k.stale = k.stale[:0]
	k.quarantine = k.quarantine[:0]
	k.deletes = k.deletes[:0]
	k.freeIDs = k.freeIDs[:0]
	k.highID = 0
	k.bytes = 0
	k.lossPending = false
}

func (k *kittyStore) invalidate() {
	k.lossPending = false
	if len(k.images) == 0 {
		return
	}
	n := len(k.stale)
	for _, im := range k.images {
		im.stale = true
		k.stale = append(k.stale, im)
	}
	slices.SortFunc(k.stale[n:], func(a, b *kittyStoredImage) int { return cmp.Compare(a.id, b.id) })
	clear(k.images)
	k.bytes = 0
}

func (k *kittyStore) reportError(termID uint32, now time.Time) bool {
	if !isKittyStoreImageID(termID) {
		return false
	}
	pool := termID - kittyImageIDBase
	var im *kittyStoredImage
	for _, cand := range k.images {
		if cand.id == pool {
			im = cand
			break
		}
	}
	if im == nil {
		return false
	}
	k.lossPending = true
	if !im.struck && now.Sub(im.uploadedAt) <= kittyRejectWindow {
		im.struck = true
		if k.rejects == nil {
			k.rejects = make(map[kittyImageKey]*kittyRejectState, 4)
		}
		r := k.rejects[im.key]
		if r == nil {
			if len(k.rejects) >= kittyMaxRejects {
				k.pruneRejects(now)
				if len(k.rejects) >= kittyMaxRejects {
					k.evictOldestRejects(len(k.rejects) - kittyMaxRejects + 1)
				}
			}
			r = &kittyRejectState{}
			k.rejects[im.key] = r
		}
		if now.Sub(r.lastStrike) > kittyStrikeDecay {
			r.strikes = 0
		}
		r.strikes++
		r.lastStrike = now
		if r.strikes >= kittyRejectStrikes {
			r.strikes = 0
			r.poisonedUntil = now.Add(kittyRejectTTL)
		}
	}
	return true
}

func (k *kittyStore) pruneRejects(now time.Time) {
	for key, r := range k.rejects {
		if !now.Before(r.poisonedUntil) && (r.strikes == 0 || now.Sub(r.lastStrike) > kittyStrikeDecay) {
			delete(k.rejects, key)
		}
	}
	if len(k.rejects) > kittyMaxRejects {
		k.evictOldestRejects(len(k.rejects) - kittyMaxRejects)
	}
}

func (k *kittyStore) evictOldestRejects(drop int) {
	if drop <= 0 || len(k.rejects) == 0 {
		return
	}
	if drop >= len(k.rejects) {
		clear(k.rejects)
		return
	}
	type rejectEntry struct {
		key kittyImageKey
		at  time.Time
	}
	entries := make([]rejectEntry, 0, len(k.rejects))
	for key, r := range k.rejects {
		at := r.lastStrike
		if r.poisonedUntil.After(at) {
			at = r.poisonedUntil
		}
		entries = append(entries, rejectEntry{key: key, at: at})
	}
	slices.SortFunc(entries, func(a, b rejectEntry) int {
		if c := a.at.Compare(b.at); c != 0 {
			return c
		}
		if c := cmp.Compare(a.key.Hash, b.key.Hash); c != 0 {
			return c
		}
		if c := cmp.Compare(a.key.W, b.key.W); c != 0 {
			return c
		}
		return cmp.Compare(a.key.H, b.key.H)
	})
	for _, e := range entries[:drop] {
		delete(k.rejects, e.key)
	}
}

func (k *kittyStore) rejected(key kittyImageKey, now time.Time) bool {
	r := k.rejects[key]
	if r == nil {
		return false
	}
	if now.Before(r.poisonedUntil) {
		return true
	}
	if r.strikes == 0 || now.Sub(r.lastStrike) > kittyStrikeDecay {
		delete(k.rejects, key)
	}
	return false
}

func (k *kittyStore) encode(buf []byte, images []placement, budget int, now time.Time, touched func(Rect) bool) ([]byte, bool) {
	k.init()
	k.frame++
	emitted := false
	next := k.scratch[:0]
	puts := k.puts[:0]
	deletes := k.deletes[:0]
	claimedBuilt := false

	if len(k.quarantine) > 0 {
		kept := k.quarantine[:0]
		for _, q := range k.quarantine {
			if now.Before(q.until) {
				kept = append(kept, q)
			} else {
				k.releaseID(q.id)
			}
		}
		k.quarantine = kept
	}
	if len(k.rejects) > 0 {
		k.pruneRejects(now)
	}

	for i := range images {
		img := &images[i]
		if !kittyValidPlacement(img) {
			continue
		}
		pb := img.pixels
		plan := kittyPlanUpload(img)

		stored := k.images[plan.Key]
		if stored == nil {
			pixels := pb
			opaque := img.opaque
			if plan.Resolved {
				pixels = img.resolvePixels(plan.Key.W, plan.Key.H)
				if !pixels.valid() {
					continue
				}
				opaque = false
			}
			bpp := 4
			if opaque {
				bpp = 3
			}
			stored = &kittyStoredImage{id: k.allocID(), key: plan.Key, size: plan.Key.W * plan.Key.H * bpp, uploadedAt: now, lastUse: k.frame}
			k.images[plan.Key] = stored
			k.bytes += stored.size
			buf = kittyAppendTransmitFormat(buf, pixels, kittyImageIDBase+stored.id, true, opaque)
			emitted = true
		} else {
			if stored.lastUse != k.frame {
				stored.reused = true
				stored.lastUse = k.frame
			}
		}

		slotID := sanitizePlacementID(img.id)
		slot := k.slots[slotID]
		if slot != nil && slot.frame == k.frame {
			if !claimedBuilt {
				claimedBuilt = true
				if k.claimed == nil {
					k.claimed = make(map[uint32]struct{}, len(images))
				}
				clear(k.claimed)
				for j := range images {
					if kittyValidPlacement(&images[j]) {
						k.claimed[sanitizePlacementID(images[j].id)] = struct{}{}
					}
				}
			}
			for {
				slotID = nextPlacementID(slotID)
				if _, taken := k.claimed[slotID]; !taken {
					break
				}
			}
			k.claimed[slotID] = struct{}{}
			slot = k.slots[slotID]
		}

		put := false
		switch {
		case slot == nil:
			slot = &kittySlotState{id: slotID}
			k.slots[slotID] = slot
			put = true
		case slot.img != stored || slot.rect != img.rect || slot.z != img.zIndex || slot.src != plan.Src:
			put = true
		case touched != nil && touched(img.rect):
			put = true
		}

		if put {
			puts = append(puts, kittyQueuedPut{x: img.rect.X, y: img.rect.Y, opts: kittyPlaceOptions{
				ImageID:     kittyImageIDBase + stored.id,
				PlacementID: slot.id,
				Cols:        img.rect.W,
				Rows:        img.rect.H,
				ZIndex:      img.zIndex,
				SrcX:        plan.Src.X,
				SrcY:        plan.Src.Y,
				SrcW:        plan.Src.W,
				SrcH:        plan.Src.H,
			}})
		}
		if slot.img != stored {
			if slot.img != nil {
				if !slot.img.stale {
					deletes = append(deletes, kittyPendingDelete{image: slot.img.id, placement: slot.id})
				}
				slot.img.refs--
			}
			stored.refs++
			slot.img = stored
		}
		slot.rect, slot.src, slot.z, slot.frame = img.rect, plan.Src, img.zIndex, k.frame
		next = append(next, slot)
	}

	for i := range puts {
		if k.Move != nil {
			buf = k.Move(buf, puts[i].y+1, puts[i].x+1)
		} else {
			buf = appendCursorPos(buf, puts[i].y+1, puts[i].x+1)
		}
		buf = kittyAppendPlace(buf, puts[i].opts)
		emitted = true
	}
	k.puts = puts[:0]

	for _, slot := range k.order {
		if slot.frame == k.frame {
			continue
		}
		if !slot.img.stale {
			deletes = append(deletes, kittyPendingDelete{image: slot.img.id, placement: slot.id})
		}
		slot.img.refs--
		delete(k.slots, slot.id)
	}
	for _, del := range deletes {
		buf = kittyAppendDeletePlacement(buf, kittyImageIDBase+del.image, del.placement)
		emitted = true
	}

	// Immediately free single-frame large streaming rasters (such as 60fps Pixels animations)
	// once their last placement is replaced so dead historical frames don't accumulate up to 48MB
	// in the terminal emulator's texture store.
	if len(deletes) > 0 {
		victims := k.victims[:0]
		for _, im := range k.images {
			if im.refs == 0 && !im.stale && !im.reused && im.size >= kittyStreamingEvictThresh {
				victims = append(victims, im)
			}
		}
		if len(victims) > 1 {
			slices.SortFunc(victims, func(a, b *kittyStoredImage) int { return cmp.Compare(a.id, b.id) })
		}
		for _, im := range victims {
			buf = kittyAppendDelete(buf, kittyImageIDBase+im.id)
			emitted = true
			delete(k.images, im.key)
			k.bytes -= im.size
			k.releaseID(im.id)
		}
		clear(victims)
		k.victims = victims[:0]
	}

	if len(k.stale) > 0 {
		until := now.Add(kittyIDQuarantine)
		for _, im := range k.stale {
			buf = kittyAppendDelete(buf, kittyImageIDBase+im.id)
			k.quarantine = append(k.quarantine, kittyQuarantinedID{id: im.id, until: until})
		}
		if over := len(k.quarantine) - kittyQuarantineMax; over > 0 {
			for _, q := range k.quarantine[:over] {
				k.releaseID(q.id)
			}
			k.quarantine = append(k.quarantine[:0], k.quarantine[over:]...)
		}
		clear(k.stale)
		k.stale = k.stale[:0]
		emitted = true
	}

	clear(k.order)
	k.order, k.scratch = next, k.order[:0]
	k.deletes = deletes[:0]

	var evicted bool
	buf, evicted = k.evict(buf, budget)
	return buf, emitted || evicted
}

func (k *kittyStore) evict(buf []byte, budget int) ([]byte, bool) {
	if budget <= 0 {
		budget = kittyDefaultStoreBudget
	}
	budget = min(budget, kittyMaxStoreBudget)
	if k.bytes <= budget && len(k.images) <= kittyStoreMaxImages {
		return buf, false
	}
	victims := k.victims[:0]
	for _, im := range k.images {
		if im.refs == 0 {
			victims = append(victims, im)
		}
	}
	slices.SortFunc(victims, func(a, b *kittyStoredImage) int {
		if c := cmp.Compare(a.lastUse, b.lastUse); c != 0 {
			return c
		}
		return cmp.Compare(a.id, b.id)
	})
	byteTarget := budget - budget/8
	countTarget := kittyStoreMaxImages - kittyStoreMaxImages/8
	emitted := false
	for _, im := range victims {
		if k.bytes <= byteTarget && len(k.images) <= countTarget {
			break
		}
		buf = kittyAppendDelete(buf, kittyImageIDBase+im.id)
		emitted = true
		delete(k.images, im.key)
		k.bytes -= im.size
		k.releaseID(im.id)
	}
	clear(victims)
	k.victims = victims[:0]
	return buf, emitted
}

func (k *kittyStore) free(buf []byte) []byte {
	ids := make([]uint32, 0, len(k.images)+len(k.stale))
	for _, im := range k.images {
		ids = append(ids, im.id)
	}
	for _, im := range k.stale {
		ids = append(ids, im.id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		buf = kittyAppendDelete(buf, kittyImageIDBase+id)
	}
	k.reset()
	return buf
}
