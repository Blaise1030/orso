package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

// Centre the traffic lights on the app's tab row (centred 22pt down; its tabs start at x=86) with a
// 16pt inset, as src-tauri does with traffic_light_position. AppKit re-lays the title bar on resize, so redo it then.
static const CGFloat kTopBar = 44;
static const CGFloat kInset = 16;

static void placeTrafficLights(NSWindow *w) {
	NSButton *close = [w standardWindowButton:NSWindowCloseButton];
	NSView *titlebar = close.superview.superview;
	if (titlebar == nil) return;
	NSRect f = titlebar.frame;
	f.size.height = kTopBar;
	f.origin.y = NSHeight(w.frame) - kTopBar;
	titlebar.frame = f;
	NSButton *mini = [w standardWindowButton:NSWindowMiniaturizeButton];
	CGFloat step = NSMinX(mini.frame) - NSMinX(close.frame); // keep AppKit's spacing between buttons
	NSArray *kinds = @[@(NSWindowCloseButton), @(NSWindowMiniaturizeButton), @(NSWindowZoomButton)];
	for (NSUInteger i = 0; i < kinds.count; i++) {
		NSButton *b = [w standardWindowButton:(NSWindowButton)[kinds[i] integerValue]];
		[b setFrameOrigin:NSMakePoint(kInset + i * step, (kTopBar - NSHeight(b.frame)) / 2)];
	}
}

static void centerTrafficLights(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *w = NSApp.mainWindow ?: NSApp.windows.firstObject;
		if (w == nil) return;
		static BOOL observing = NO;
		if (!observing) {
			observing = YES;
			for (NSNotificationName n in @[NSWindowDidResizeNotification, NSWindowDidExitFullScreenNotification]) {
				[[NSNotificationCenter defaultCenter] addObserverForName:n object:w queue:nil usingBlock:^(NSNotification *_) {
					placeTrafficLights(w);
				}];
			}
		}
		placeTrafficLights(w);
	});
}
*/
import "C"

func centerTrafficLights() { C.centerTrafficLights() }
