package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>

extern void goOpenExternal(char *url);

// target=_blank links and window.open() never get a window of their own: they go to the
// browser, as src-tauri's on_new_window does. Wails' WKUIDelegate has no
// webView:createWebViewWithConfiguration:..., so WebKit drops them; add it to the delegate's class.
static WKWebView *orsoCreateWebView(id self, SEL _cmd, WKWebView *webView, WKWebViewConfiguration *config,
                                    WKNavigationAction *action, WKWindowFeatures *features) {
	NSURL *url = action.request.URL;
	if (url != nil) goOpenExternal((char *)url.absoluteString.UTF8String);
	return nil;
}

// A click on a link to another site opens it in the browser instead of replacing the app (src-tauri's
// EXTERNAL_LINKS, word for word).
static NSString *const kExternalLinks =
	@"document.addEventListener('click', (event) => {"
	 "  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;"
	 "  const a = event.target instanceof Element ? event.target.closest('a[href]') : null;"
	 "  if (!a || (a.target && a.target !== '_self')) return;"
	 "  let url;"
	 "  try { url = new URL(a.href, location.href); } catch { return; }"
	 "  if (!/^https?:$/.test(url.protocol) || url.origin === location.origin) return;"
	 "  if (['127.0.0.1', 'localhost', '[::1]'].includes(url.hostname)) return;"
	 "  event.preventDefault();"
	 "  window.open(url.href, '_blank');"
	 "}, true);";

static WKWebView *findWebViewIn(NSView *v) {
	if ([v isKindOfClass:[WKWebView class]]) return (WKWebView *)v;
	for (NSView *s in v.subviews) {
		WKWebView *w = findWebViewIn(s);
		if (w != nil) return w;
	}
	return nil;
}

static void installNewWindowHandling(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		static BOOL done = NO;
		if (done) return;
		NSWindow *w = NSApp.mainWindow ?: NSApp.windows.firstObject;
		WKWebView *web = findWebViewIn(w.contentView);
		if (web == nil || web.UIDelegate == nil) return;
		done = YES;
		SEL sel = @selector(webView:createWebViewWithConfiguration:forNavigationAction:windowFeatures:);
		class_addMethod([web.UIDelegate class], sel, (IMP)orsoCreateWebView, "@@:@@@@");
		// WebKit caches which methods a UI delegate has when it is set, so set it again to be seen.
		id<WKUIDelegate> delegate = web.UIDelegate;
		web.UIDelegate = nil;
		web.UIDelegate = delegate;
		// Added now, it runs on every later page load: the splash hands off to the daemon page next.
		WKUserScript *script = [[WKUserScript alloc] initWithSource:kExternalLinks
		                                              injectionTime:WKUserScriptInjectionTimeAtDocumentEnd
		                                           forMainFrameOnly:YES];
		[web.configuration.userContentController addUserScript:script];
	});
}
*/
import "C"

func installNewWindowHandling() { C.installNewWindowHandling() }
