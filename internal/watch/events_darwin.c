//go:build darwin && cgo

#include <CoreServices/CoreServices.h>
#include <dispatch/dispatch.h>
#include <stdint.h>
#include "_cgo_export.h"

static void fileEvents(ConstFSEventStreamRef stream, void *info, size_t count,
                       void *paths, const FSEventStreamEventFlags *flags,
                       const FSEventStreamEventId *eventIDs) {
    if (count != 0) {
        notifyFileEvent((uintptr_t)info);
    }
}

static void drainQueue(void *unused) {}

FSEventStreamRef startFileEvents(const char *root, uintptr_t handle, dispatch_queue_t *queue) {
    CFStringRef path = CFStringCreateWithFileSystemRepresentation(NULL, root);
    if (path == NULL) {
        return NULL;
    }
    const void *values[] = {path};
    CFArrayRef paths = CFArrayCreate(NULL, values, 1, &kCFTypeArrayCallBacks);
    CFRelease(path);
    if (paths == NULL) {
        return NULL;
    }
    FSEventStreamContext context = {0, (void *)handle, NULL, NULL, NULL};
    FSEventStreamRef stream = FSEventStreamCreate(
        NULL, fileEvents, &context, paths, kFSEventStreamEventIdSinceNow, 0.5,
        kFSEventStreamCreateFlagFileEvents | kFSEventStreamCreateFlagWatchRoot |
        kFSEventStreamCreateFlagIgnoreSelf);
    CFRelease(paths);
    if (stream == NULL) {
        return NULL;
    }
    *queue = dispatch_queue_create("com.gorecode.goregraph.fs-events", DISPATCH_QUEUE_SERIAL);
    FSEventStreamSetDispatchQueue(stream, *queue);
    if (!FSEventStreamStart(stream)) {
        FSEventStreamInvalidate(stream);
        dispatch_sync_f(*queue, NULL, drainQueue);
        FSEventStreamRelease(stream);
        dispatch_release(*queue);
        return NULL;
    }
    return stream;
}

void stopFileEvents(FSEventStreamRef stream, dispatch_queue_t queue) {
    FSEventStreamStop(stream);
    FSEventStreamInvalidate(stream);
    // Wait for any callback already in flight before Go deletes its handle.
    dispatch_sync_f(queue, NULL, drainQueue);
    FSEventStreamRelease(stream);
    dispatch_release(queue);
}
