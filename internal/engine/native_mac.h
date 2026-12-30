//go:build darwin && mac

#include <stdint.h>
#include <stdlib.h>

// Strings that come back were made with malloc and belong to the caller; NULL means nothing.
typedef struct { int32_t pid, parent; uint64_t bytes, nanos; char path[4096]; } nc_proc;

void nc_prepare(void);
int nc_procs(nc_proc **out);
int nc_memory(int64_t *total, int64_t *used);
void *nc_icon(const char *path, int side, int *length);
char *nc_bundle(const char *path);
char *nc_app_of(const char *bundle);
char *nc_apps_open(void);
int nc_ask_to_quit(int32_t pid);
char *nc_signer(const char *path);
char *nc_plist(const void *bytes, int length);
char *nc_name(const char *path);
char *nc_languages(void);
char *nc_trash(const char *path);
char *nc_evict(const char *path);
int nc_copy(const char *from, const char *to, uintptr_t handle);
