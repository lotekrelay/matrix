//go:build darwin && cgo

package matrix

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework CoreGraphics -framework QuartzCore

#import <Cocoa/Cocoa.h>
#import <CoreGraphics/CoreGraphics.h>
#import <QuartzCore/QuartzCore.h>
#include <stdlib.h>

typedef struct {
	void *window;
	int termWinNum;
	int width;
	int height;
} MatrixMacOverlay;

static int matrixFindTerminalWindow(pid_t startPid, CGRect *outRect) {
	CFArrayRef list = CGWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly | kCGWindowListExcludeDesktopElements, kCGNullWindowID);
	if (!list) return 0;
	int found = 0;
	CFIndex count = CFArrayGetCount(list);
	for (CFIndex i = 0; i < count; i++) {
		NSDictionary *info = (NSDictionary *)CFArrayGetValueAtIndex(list, i);
		NSNumber *layer = info[(id)kCGWindowLayer];
		if (!layer || [layer intValue] != 0) continue;
		NSNumber *pidNum = info[(id)kCGWindowOwnerPID];
		NSNumber *winNum = info[(id)kCGWindowNumber];
		if (!pidNum || !winNum) continue;
		if ([pidNum intValue] == startPid) {
			CGRect bounds = CGRectZero;
			CGRectMakeWithDictionaryRepresentation((CFDictionaryRef)info[(id)kCGWindowBounds], &bounds);
			if (bounds.size.width > 100 && bounds.size.height > 80) {
				*outRect = bounds;
				found = [winNum intValue];
				break;
			}
		}
	}
	CFRelease(list);
	return found;
}

// Only creates a borderless click-through overlay anchored directly above the host
// terminal's CGWindowID. Returns NULL if the host terminal window cannot be found.
static MatrixMacOverlay *matrixMacCreateOverlay(int termPid) {
	__block MatrixMacOverlay *s = NULL;
	dispatch_sync(dispatch_get_main_queue(), ^{
		CGRect bounds = CGRectZero;
		int winNum = matrixFindTerminalWindow((pid_t)termPid, &bounds);
		if (winNum <= 0) return;

		[NSApplication sharedApplication];
		[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
		NSScreen *mainScreen = [NSScreen mainScreen];
		CGFloat screenH = mainScreen ? mainScreen.frame.size.height : 900;
		NSRect frame = NSMakeRect(bounds.origin.x, screenH - bounds.origin.y - bounds.size.height, bounds.size.width, bounds.size.height);
		NSWindow *win = [[NSWindow alloc] initWithContentRect:frame styleMask:NSWindowStyleMaskBorderless backing:NSBackingStoreBuffered defer:NO];
		[win setOpaque:NO];
		[win setBackgroundColor:[NSColor clearColor]];
		[win setIgnoresMouseEvents:YES];
		[[win contentView] setWantsLayer:YES];
		[win orderWindow:NSWindowAbove relativeTo:winNum];

		s = (MatrixMacOverlay *)calloc(1, sizeof(MatrixMacOverlay));
		s->window = (void *)win;
		s->termWinNum = winNum;
		s->width = (int)bounds.size.width;
		s->height = (int)bounds.size.height;
	});
	return s;
}

static void matrixMacPresent(MatrixMacOverlay *s, const unsigned char *rgba, int w, int h) {
	if (!s || !s->window || !rgba || w <= 0 || h <= 0) return;
	size_t n = (size_t)w * (size_t)h * 4;
	unsigned char *copyBuf = (unsigned char *)malloc(n);
	if (!copyBuf) return;
	memcpy(copyBuf, rgba, n);
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *win = (NSWindow *)s->window;
		CGColorSpaceRef cs = CGColorSpaceCreateDeviceRGB();
		CGDataProviderRef dp = CGDataProviderCreateWithData(NULL, copyBuf, n, (CGDataProviderReleaseDataCallback)free);
		CGImageRef img = CGImageCreate(w, h, 8, 32, w * 4, cs,
			kCGBitmapByteOrderDefault | kCGImageAlphaPremultipliedLast,
			dp, NULL, false, kCGRenderingIntentDefault);
		if (img) {
			[[[win contentView] layer] setContents:(id)img];
			CGImageRelease(img);
		}
		CGDataProviderRelease(dp);
		CGColorSpaceRelease(cs);
	});
}

static void matrixMacClose(MatrixMacOverlay *s) {
	if (!s) return;
	if (s->window) {
		void *wptr = s->window;
		s->window = NULL;
		dispatch_async(dispatch_get_main_queue(), ^{
			NSWindow *win = (NSWindow *)wptr;
			[win close];
		});
	}
	free(s);
}
*/
import "C"

import (
	"os"
	"sync"
	"sync/atomic"
	"unsafe"
)

type darwinOverlay struct {
	mu     sync.Mutex
	handle *C.MatrixMacOverlay
	width  int
	height int
	closed atomic.Bool
	events chan inputEvent
}

func openNativeSurface(_ nativeOverlayConfig, _ func(string) string) (nativeSurface, error) {
	handle := C.matrixMacCreateOverlay(C.int(os.Getppid()))
	if handle == nil {
		return nil, errNativeOverlayUnsupported
	}
	return &darwinOverlay{
		handle: handle,
		width:  int(handle.width),
		height: int(handle.height),
		events: make(chan inputEvent, 64),
	}, nil
}

func (ds *darwinOverlay) Present(fb *Framebuffer) error {
	if fb == nil || fb.Width <= 0 || fb.Height <= 0 || ds.closed.Load() {
		return nil
	}
	ds.mu.Lock()
	defer ds.mu.Unlock()
	if ds.handle == nil || len(fb.Pix) < fb.Width*fb.Height*4 {
		return nil
	}
	C.matrixMacPresent(ds.handle, (*C.uchar)(unsafe.Pointer(&fb.Pix[0])), C.int(fb.Width), C.int(fb.Height))
	return nil
}

func (ds *darwinOverlay) Resize(w, h int) error {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	if w > 0 && h > 0 {
		ds.width, ds.height = w, h
	}
	return nil
}

func (ds *darwinOverlay) Size() (int, int) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	return ds.width, ds.height
}
func (ds *darwinOverlay) Scale() int                { return 2 }
func (ds *darwinOverlay) Backend() string           { return "cocoa-overlay" }
func (ds *darwinOverlay) Events() <-chan inputEvent { return ds.events }

func (ds *darwinOverlay) Close() error {
	if ds.closed.Swap(true) {
		return nil
	}
	ds.mu.Lock()
	h := ds.handle
	ds.handle = nil
	ds.mu.Unlock()
	if h != nil {
		C.matrixMacClose(h)
	}
	return nil
}
