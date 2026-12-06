//go:build darwin && vivapad_native_menu_test

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>
#include <stdlib.h>

static char *vivapad_main_menu_titles(void) {
    NSMenu *bar = [NSApp mainMenu];
    if (bar == nil) {
        return strdup("");
    }
    NSMutableArray<NSString *> *titles = [NSMutableArray array];
    for (NSMenuItem *item in [bar itemArray]) {
        NSString *title = item.submenu != nil ? item.submenu.title : item.title;
        if (title == nil) {
            title = @"";
        }
        [titles addObject:title];
    }
    NSString *joined = [titles componentsJoinedByString:@"|"];
    return strdup([joined UTF8String]);
}
*/
import "C"
import "unsafe"

func darwinMainMenuTitles() string {
	cstr := C.vivapad_main_menu_titles()
	defer C.free(unsafe.Pointer(cstr))
	return C.GoString(cstr)
}
