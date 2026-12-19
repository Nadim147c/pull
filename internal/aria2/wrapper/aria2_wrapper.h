/*
- C ABI over libaria2's C++ API, designed to be loaded with dlopen.
 *
- Conventions
-  - int32_t results: >= 0 success, < 0 error. No C++ exception escapes.
-  - Lists and structs cross the boundary as little-endian byte buffers:
-      u32/i32/u64/i64 : fixed width
-      str             : u32 length, then the bytes (no NUL)
-      string list     : u32 count, then count * str
-    Key/value options are a string list: k1, v1, k2, v2, ...
-  - Buffers returned through (out, out_len) must be freed with a2w_free().
-  - Nothing here is thread safe. The caller serializes all calls.
 */
#ifndef ARIA2_WRAPPER_H
#define ARIA2_WRAPPER_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

#define A2W_API __attribute__((visibility("default")))

/* Bump whenever a signature or buffer layout changes. */
#define A2W_ABI_VERSION 2

#define A2W_ERR_EXCEPTION (-1000)
#define A2W_ERR_NOT_FOUND (-1001)
#define A2W_ERR_INVALID (-1002)

typedef struct a2w_session a2w_session;

A2W_API int32_t a2w_abi_version(void);
A2W_API void a2w_free(void* p);

A2W_API int32_t a2w_library_init(void);
A2W_API int32_t a2w_library_deinit(void);

/* Signal handlers are always disabled: the Go runtime owns signals. */
A2W_API a2w_session* a2w_session_new(const uint8_t* opts, size_t opts_len,
                                     int32_t keep_running);
A2W_API int32_t a2w_session_final(a2w_session* s);
A2W_API int32_t a2w_run_once(a2w_session* s);
A2W_API int32_t a2w_shutdown(a2w_session* s, int32_t force);

/* Events are queued instead of calling back into the host.
- Returns 1 if an event was stored in (event, gid), 0 if the queue is empty. */
A2W_API int32_t a2w_next_event(a2w_session* s, int32_t* event, uint64_t* gid);

A2W_API int32_t a2w_add_uri(a2w_session* s, const uint8_t* uris,
                            size_t uris_len, const uint8_t* opts,
                            size_t opts_len, int32_t position, uint64_t* gid);
/* out: u32 count, count * u64 gid */
A2W_API int32_t a2w_add_metalink(a2w_session* s, const char* path,
                                 const uint8_t* opts, size_t opts_len,
                                 int32_t position, uint8_t** out,
                                 size_t* out_len);
A2W_API int32_t a2w_add_torrent(a2w_session* s, const char* path,
                                const uint8_t* seeds, size_t seeds_len,
                                const uint8_t* opts, size_t opts_len,
                                int32_t position, uint64_t* gid);

/* out: u32 count, count * u64 gid */
A2W_API int32_t a2w_get_active_download(a2w_session* s, uint8_t** out,
                                        size_t* out_len);
A2W_API int32_t a2w_remove_download(a2w_session* s, uint64_t gid,
                                    int32_t force);
A2W_API int32_t a2w_pause_download(a2w_session* s, uint64_t gid, int32_t force);
A2W_API int32_t a2w_unpause_download(a2w_session* s, uint64_t gid);
/* Returns the new position. */
A2W_API int32_t a2w_change_position(a2w_session* s, uint64_t gid, int32_t pos,
                                    int32_t how);

A2W_API int32_t a2w_change_option(a2w_session* s, uint64_t gid,
                                  const uint8_t* opts, size_t opts_len);
A2W_API int32_t a2w_change_global_option(a2w_session* s, const uint8_t* opts,
                                         size_t opts_len);
/* out: str */
A2W_API int32_t a2w_get_global_option(a2w_session* s, const char* name,
                                      uint8_t** out, size_t* out_len);
/* out: string list (k, v, ...) */
A2W_API int32_t a2w_get_global_options(a2w_session* s, uint8_t** out,
                                       size_t* out_len);
/* out: i32 downloadSpeed, uploadSpeed, numActive, numWaiting, numStopped */
A2W_API int32_t a2w_get_global_stat(a2w_session* s, uint8_t** out,
                                    size_t* out_len);

/* The following replace DownloadHandle. Each takes a snapshot and releases the
- handle before returning, so no handle lifetime leaks to the host. */

/* out: i32 status, i64 total, i64 completed, i64 uploaded, str bitfield,
-      i32 dlSpeed, i32 ulSpeed, str infoHash, i64 pieceLength, i32 numPieces,
-      i32 connections, i32 errorCode, u32 n, n * u64 followedBy,
-      u64 following, u64 belongsTo, str dir, i32 numFiles, str displayName */
A2W_API int32_t a2w_get_info(a2w_session* s, uint64_t gid, uint8_t** out,
                             size_t* out_len);
/* file: i32 index, str path, i64 length, i64 completed, i32 selected,
-       u32 n, n * (str uri, i32 status)
- out: u32 count, count * file */
A2W_API int32_t a2w_get_files(a2w_session* s, uint64_t gid, uint8_t** out,
                              size_t* out_len);
/* out: file. index is 1-based and bounds checked. */
A2W_API int32_t a2w_get_file(a2w_session* s, uint64_t gid, int32_t index,
                             uint8_t** out, size_t* out_len);
/* out: u32 tiers, tiers * string list, str comment, i64 creationDate,
-      i32 mode, str name */
A2W_API int32_t a2w_get_bt_meta_info(a2w_session* s, uint64_t gid,
                                     uint8_t** out, size_t* out_len);
/* out: str */
A2W_API int32_t a2w_get_option(a2w_session* s, uint64_t gid, const char* name,
                               uint8_t** out, size_t* out_len);
/* out: string list (k, v, ...) */
A2W_API int32_t a2w_get_options(a2w_session* s, uint64_t gid, uint8_t** out,
                                size_t* out_len);

#ifdef __cplusplus
}
#endif

#endif /* ARIA2_WRAPPER_H */
