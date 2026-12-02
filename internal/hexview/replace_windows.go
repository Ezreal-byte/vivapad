package hexview

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

type windowsRenameInfo struct {
	flags         uint32
	rootDirectory windows.Handle
	nameBytes     uint32
	name          [1]uint16
}

// replaceFile replaces target with draft even while other handles, such as the
// hex view's own Source, keep target open. os.Rename cannot do that on Windows
// and fails with "Access is denied". POSIX rename semantics let the old file be
// unlinked while its open handles stay valid. This mirrors the large-file saver.
func replaceFile(draft, target string) error {
	fail := func(err error) error { return &os.LinkError{Op: "replace", Old: draft, New: target, Err: err} }
	from, err := windows.FullPath(draft)
	if err != nil {
		return fail(err)
	}
	to, err := windows.FullPath(target)
	if err != nil {
		return fail(err)
	}
	fromName, err := windows.UTF16PtrFromString(extendedWindowsPath(from))
	if err != nil {
		return fail(err)
	}
	handle, err := windows.CreateFile(fromName, windows.DELETE|windows.SYNCHRONIZE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return fail(err)
	}
	defer windows.CloseHandle(handle)
	name, err := windows.UTF16FromString(extendedWindowsPath(to))
	if err != nil {
		return fail(err)
	}
	var layout windowsRenameInfo
	buffer := make([]byte, int(unsafe.Offsetof(layout.name))+len(name)*2)
	info := (*windowsRenameInfo)(unsafe.Pointer(&buffer[0]))
	info.flags = windows.FILE_RENAME_REPLACE_IF_EXISTS | windows.FILE_RENAME_POSIX_SEMANTICS
	info.nameBytes = uint32((len(name) - 1) * 2)
	copy(unsafe.Slice(&info.name[0], len(name)), name)
	if err := windows.SetFileInformationByHandle(handle, windows.FileRenameInfoEx, &buffer[0], uint32(len(buffer))); err != nil {
		return fail(err)
	}
	return nil
}
