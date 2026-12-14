package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

// orso → Projects and Settings…, as src-tauri's install_menu adds them: no key equivalents (the web
// keybinding registry owns ⇧⌘O and ⌘, so they can be rebound), and a click dispatches the window
// event web/src/App.vue listens for. Wails' AppMenu role has no way to add items, so they are
// inserted into the native menu after Wails builds it.

static WKWebView *findWebView(NSView *v) {
	if ([v isKindOfClass:[WKWebView class]]) return (WKWebView *)v;
	for (NSView *s in v.subviews) {
		WKWebView *w = findWebView(s);
		if (w != nil) return w;
	}
	return nil;
}

@interface OrsoMenuTarget : NSObject
- (void)fire:(NSMenuItem *)item;
@end

@implementation OrsoMenuTarget
- (void)fire:(NSMenuItem *)item {
	NSWindow *w = NSApp.mainWindow ?: NSApp.windows.firstObject;
	WKWebView *web = findWebView(w.contentView);
	if (web == nil) return;
	NSString *js = [NSString stringWithFormat:@"window.dispatchEvent(new Event('%@'))", item.representedObject];
	[web evaluateJavaScript:js completionHandler:nil];
	[w makeKeyAndOrderFront:nil];
	[NSApp activateIgnoringOtherApps:YES];
}
@end

static const NSInteger kOrsoMenuTag = 0x0450; // marks our items so a second call adds nothing

static void installAppMenuItems(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		NSMenu *appMenu = [NSApp.mainMenu itemAtIndex:0].submenu;
		if (appMenu == nil || [appMenu itemWithTag:kOrsoMenuTag] != nil) return;
		static OrsoMenuTarget *target;
		if (target == nil) target = [OrsoMenuTarget new];
		// After "About orso" when there is one (Wails puts a separator after it), else first.
		NSInteger at = [appMenu.itemArray.firstObject.title hasPrefix:@"About"] ? 1 : 0;
		NSArray *items = @[@[@"Projects", @"orso:open-projects"], @[@"Settings…", @"orso:open-settings"]];
		for (NSArray *spec in items) {
			NSMenuItem *mi = [[NSMenuItem alloc] initWithTitle:spec[0] action:@selector(fire:) keyEquivalent:@""];
			mi.target = target;
			mi.representedObject = spec[1];
			mi.tag = kOrsoMenuTag;
			[appMenu insertItem:mi atIndex:at++];
		}
		if (at == 2) [appMenu insertItem:[NSMenuItem separatorItem] atIndex:at];
	});
}
*/
import "C"

func installAppMenuItems() { C.installAppMenuItems() }
