//go:build cgo

package main

/*
#include <stdlib.h>
#include <stdint.h>

typedef struct { void *ptr; size_t len; } cliproxy_buffer;
typedef struct {
    uint32_t abi_version;
    void *host_ctx;
    int (*call)(void *, const char *, const uint8_t *, size_t, cliproxy_buffer *);
    void (*free_buffer)(void *, size_t);
} cliproxy_host_api;
typedef struct {
    uint32_t abi_version;
    int (*call)(const char *, const uint8_t *, size_t, cliproxy_buffer *);
    void (*free_buffer)(void *, size_t);
    void (*shutdown)(void);
} cliproxy_plugin_api;

extern int cliproxyPluginCall(char *, uint8_t *, size_t, cliproxy_buffer *);
extern void cliproxyPluginFree(void *, size_t);
extern void cliproxyPluginShutdown(void);
static inline int call_go(const char *method, const uint8_t *data, size_t n, cliproxy_buffer *out) {
    return cliproxyPluginCall((char *)method, (uint8_t *)data, n, out);
}
static inline void fill_api(cliproxy_plugin_api *out) {
    out->abi_version = 1;
    out->call = call_go;
    out->free_buffer = cliproxyPluginFree;
    out->shutdown = cliproxyPluginShutdown;
}
*/
import "C"
import (
	"unsafe"

	"github.com/SinghimL/cpa-azure-translator/internal/plugin"
)

//export cliproxy_plugin_init
func cliproxy_plugin_init(host *C.cliproxy_host_api, out *C.cliproxy_plugin_api) C.int {
	if host == nil || host.abi_version != 1 || out == nil {
		return 1
	}
	C.fill_api(out)
	return 0
}

//export cliproxyPluginCall
func cliproxyPluginCall(method *C.char, data *C.uint8_t, n C.size_t, out *C.cliproxy_buffer) (rc C.int) {
	if method == nil || out == nil || (data == nil && n != 0) {
		return 1
	}
	out.ptr = nil
	out.len = 0
	defer func() {
		if recover() != nil {
			rc = 1
		}
	}()
	// ABI requests can contain two base64 copies of the body and host metadata.
	// Avoid copying oversized requests, including other models' router calls.
	name := C.GoString(method)
	var resp []byte
	if n > 8<<20 {
		resp = plugin.OversizeRPC(name)
	} else {
		resp = plugin.Dispatch(name, C.GoBytes(unsafe.Pointer(data), C.int(n)))
	}
	out.ptr = C.CBytes(resp)
	out.len = C.size_t(len(resp))
	return 0
}

//export cliproxyPluginFree
func cliproxyPluginFree(ptr unsafe.Pointer, n C.size_t) { C.free(ptr) }

//export cliproxyPluginShutdown
func cliproxyPluginShutdown() { plugin.Shutdown() }
