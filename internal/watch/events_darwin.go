//go:build darwin && cgo

package watch

/*
#cgo LDFLAGS: -framework CoreServices
#include <CoreServices/CoreServices.h>
#include <dispatch/dispatch.h>
#include <stdint.h>
#include <stdlib.h>

FSEventStreamRef startFileEvents(const char *root, uintptr_t handle, dispatch_queue_t *queue);
void stopFileEvents(FSEventStreamRef stream, dispatch_queue_t queue);
*/
import "C"

import (
	"runtime/cgo"
	"unsafe"
)

func watchFileEvents(root string) (<-chan struct{}, func()) {
	events := make(chan struct{}, 1)
	handle := cgo.NewHandle(events)
	path := C.CString(root)
	defer C.free(unsafe.Pointer(path))
	var queue C.dispatch_queue_t
	stream := C.startFileEvents(path, C.uintptr_t(handle), &queue)
	if stream == nil {
		handle.Delete()
		return nil, nil
	}
	return events, func() {
		C.stopFileEvents(stream, queue)
		handle.Delete()
	}
}

//export notifyFileEvent
func notifyFileEvent(handle C.uintptr_t) {
	events := cgo.Handle(handle).Value().(chan struct{})
	select {
	case events <- struct{}{}:
	default:
	}
}
