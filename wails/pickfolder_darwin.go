package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>
#include <stdlib.h>

// Wails' OpenDirectoryDialog attaches a sheet to the main window, which this title-bar-less
// window ends at once as cancelled; a plain modal panel works. Called from HTTP goroutines,
// never the main thread, so the sync hop is safe. NULL when cancelled; free the result.
static char *pickFolder(void) {
	__block char *out = NULL;
	dispatch_sync(dispatch_get_main_queue(), ^{
		NSOpenPanel *panel = [NSOpenPanel openPanel];
		panel.title = @"Open project";
		panel.prompt = @"Open";
		panel.canChooseDirectories = YES;
		panel.canChooseFiles = NO;
		panel.allowsMultipleSelection = NO;
		panel.canCreateDirectories = NO;
		[NSApp activateIgnoringOtherApps:YES];
		if ([panel runModal] == NSModalResponseOK && panel.URL.path != nil) {
			out = strdup(panel.URL.path.fileSystemRepresentation);
		}
	});
	return out;
}
*/
import "C"

import "unsafe"

// pickFolder shows the native folder picker: the chosen folder, or "" when cancelled.
func pickFolder() (string, error) {
	p := C.pickFolder()
	if p == nil {
		return "", nil
	}
	defer C.free(unsafe.Pointer(p))
	return C.GoString(p), nil
}
