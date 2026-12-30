//go:build darwin && mac

#import <AppKit/AppKit.h>
#import <Security/Security.h>
#include <copyfile.h>
#include <errno.h>
#include <libproc.h>
#include <mach/mach.h>
#include <mach/mach_time.h>
#include <sys/resource.h>
#include <sys/sysctl.h>
#include "native_mac.h"

extern int ncCopyStep(uintptr_t handle, int64_t done);

static char *copied(NSString *s) { return s.UTF8String ? strdup(s.UTF8String) : NULL; }
static NSString *text(const char *s) { return s ? [NSString stringWithUTF8String:s] : nil; }
static NSString *orEmpty(id s) { return [s isKindOfClass:NSString.class] ? s : @""; }
static char *json(id v) {
	NSData *d = [NSJSONSerialization dataWithJSONObject:v options:0 error:nil];
	return d ? copied([[[NSString alloc] initWithData:d encoding:NSUTF8StringEncoding] autorelease]) : NULL;
}

// Nothing this program does may bring a file back from iCloud: looking at a folder must not fill the disk.
void nc_prepare(void) {
	setiopolicy_np(IOPOL_TYPE_VFS_MATERIALIZE_DATALESS_FILES, IOPOL_SCOPE_PROCESS, IOPOL_MATERIALIZE_DATALESS_FILES_OFF);
}

int nc_procs(nc_proc **out) {
	*out = NULL;
	int room = proc_listallpids(NULL, 0) + 64;
	if (room <= 64) return 0;
	pid_t *pids = calloc(room, sizeof(pid_t));
	int n = proc_listallpids(pids, room * sizeof(pid_t)), kept = 0;
	nc_proc *l = calloc(n > 0 ? n : 1, sizeof(nc_proc));
	mach_timebase_info_data_t base;
	mach_timebase_info(&base);
	for (int i = 0; i < n; i++) {
		nc_proc *p = &l[kept];
		struct rusage_info_v4 use;
		struct proc_bsdinfo info;
		if (pids[i] <= 1 || proc_pidpath(pids[i], p->path, sizeof p->path) <= 0) continue;
		// only processes of this user answer; the others are none of our business
		if (proc_pid_rusage(pids[i], RUSAGE_INFO_V4, (rusage_info_t *)&use) != 0) continue;
		p->pid = pids[i];
		if (proc_pidinfo(pids[i], PROC_PIDTBSDINFO, 0, &info, sizeof info) == sizeof info) p->parent = info.pbi_ppid;
		p->bytes = use.ri_phys_footprint;
		p->nanos = (use.ri_user_time + use.ri_system_time) * base.numer / base.denom;
		kept++;
	}
	free(pids);
	*out = l;
	return kept;
}

int nc_memory(int64_t *total, int64_t *used) {
	size_t len = sizeof *total;
	if (sysctlbyname("hw.memsize", total, &len, NULL, 0) != 0) return -1;
	vm_statistics64_data_t v;
	mach_msg_type_number_t n = HOST_VM_INFO64_COUNT;
	if (host_statistics64(mach_host_self(), HOST_VM_INFO64, (host_info64_t)&v, &n) != KERN_SUCCESS) return -1;
	*used = ((int64_t)v.internal_page_count - v.purgeable_count + v.wire_count + v.compressor_page_count) * (int64_t)vm_kernel_page_size;
	return 0;
}

void *nc_icon(const char *path, int side, int *length) {
	@autoreleasepool {
		NSImage *im = [NSWorkspace.sharedWorkspace iconForFile:text(path)];
		if (!im) return NULL;
		NSBitmapImageRep *r = [[[NSBitmapImageRep alloc] initWithBitmapDataPlanes:NULL pixelsWide:side pixelsHigh:side bitsPerSample:8 samplesPerPixel:4 hasAlpha:YES isPlanar:NO colorSpaceName:NSDeviceRGBColorSpace bytesPerRow:0 bitsPerPixel:0] autorelease];
		[NSGraphicsContext saveGraphicsState];
		NSGraphicsContext.currentContext = [NSGraphicsContext graphicsContextWithBitmapImageRep:r];
		[im drawInRect:NSMakeRect(0, 0, side, side) fromRect:NSZeroRect operation:NSCompositingOperationCopy fraction:1];
		[NSGraphicsContext restoreGraphicsState];
		NSData *d = [r representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
		if (!d.length) return NULL;
		void *b = malloc(d.length);
		memcpy(b, d.bytes, d.length);
		*length = (int)d.length;
		return b;
	}
}

char *nc_bundle(const char *path) {
	@autoreleasepool {
		// read the file itself: NSBundle remembers the first answer for as long as the program runs
		NSString *p = text(path);
		NSDictionary *d = [NSDictionary dictionaryWithContentsOfFile:[p stringByAppendingPathComponent:@"Contents/Info.plist"]];
		NSString *exe = orEmpty(d[@"CFBundleExecutable"]);
		return json(@{
			@"id": orEmpty(d[@"CFBundleIdentifier"]),
			@"version": orEmpty(d[@"CFBundleShortVersionString"] ?: d[@"CFBundleVersion"]),
			@"name": [orEmpty([NSFileManager.defaultManager displayNameAtPath:p]) stringByReplacingOccurrencesOfString:@".app" withString:@""],
			@"exe": exe.length ? [[p stringByAppendingPathComponent:@"Contents/MacOS"] stringByAppendingPathComponent:exe] : @"",
		});
	}
}

char *nc_app_of(const char *bundle) {
	@autoreleasepool { return copied([NSWorkspace.sharedWorkspace URLForApplicationWithBundleIdentifier:text(bundle)].path); }
}

char *nc_apps_open(void) {
	@autoreleasepool {
		NSMutableArray *l = [NSMutableArray array];
		for (NSRunningApplication *a in NSWorkspace.sharedWorkspace.runningApplications)
			[l addObject:@{@"pid": @(a.processIdentifier), @"id": orEmpty(a.bundleIdentifier), @"path": orEmpty(a.bundleURL.path), @"name": orEmpty(a.localizedName), @"window": @(a.activationPolicy == NSApplicationActivationPolicyRegular)}];
		return json(l);
	}
}

// 1: asked, 0: this is no app with a face
int nc_ask_to_quit(int32_t pid) {
	@autoreleasepool { return [[NSRunningApplication runningApplicationWithProcessIdentifier:pid] terminate] ? 1 : 0; }
}

char *nc_signer(const char *path) {
	@autoreleasepool {
		SecStaticCodeRef code = NULL;
		CFDictionaryRef info = NULL;
		NSString *name = nil;
		if (SecStaticCodeCreateWithPath((CFURLRef)[NSURL fileURLWithPath:text(path)], kSecCSDefaultFlags, &code) != errSecSuccess) return NULL;
		if (SecCodeCopySigningInformation(code, kSecCSSigningInformation, &info) == errSecSuccess) {
			NSArray *chain = ((NSDictionary *)info)[(id)kSecCodeInfoCertificates];
			CFStringRef s = NULL;
			if (chain.count && SecCertificateCopyCommonName((SecCertificateRef)chain[0], &s) == errSecSuccess) name = [(NSString *)s autorelease];
		}
		if (info) CFRelease(info);
		CFRelease(code);
		return copied(name);
	}
}

static id plain(id v) {
	if ([v isKindOfClass:NSDictionary.class]) {
		NSMutableDictionary *d = [NSMutableDictionary dictionary];
		for (id k in v) d[[k description]] = plain(v[k]);
		return d;
	}
	if ([v isKindOfClass:NSArray.class]) {
		NSMutableArray *a = [NSMutableArray array];
		for (id x in v) [a addObject:plain(x)];
		return a;
	}
	if ([v isKindOfClass:NSDate.class]) return @((int64_t)[v timeIntervalSince1970]);
	if ([v isKindOfClass:NSNumber.class] && !isfinite([v doubleValue])) return @0;
	return [v isKindOfClass:NSString.class] || [v isKindOfClass:NSNumber.class] ? v : @"";
}

char *nc_plist(const void *bytes, int length) {
	@autoreleasepool {
		id v = [NSPropertyListSerialization propertyListWithData:[NSData dataWithBytes:bytes length:length] options:0 format:NULL error:nil];
		return [v isKindOfClass:NSDictionary.class] ? json(plain(v)) : NULL;
	}
}

char *nc_name(const char *path) {
	@autoreleasepool { return copied([NSFileManager.defaultManager displayNameAtPath:text(path)]); }
}

// The languages of the system, then the keyboards.
char *nc_languages(void) {
	@autoreleasepool {
		NSMutableArray *l = [NSMutableArray arrayWithArray:NSLocale.preferredLanguages];
		for (id k in [[NSUserDefaults.standardUserDefaults persistentDomainForName:@"com.apple.HIToolbox"] objectForKey:@"AppleEnabledInputSources"])
			if ([k isKindOfClass:NSDictionary.class]) [l addObject:orEmpty(k[@"KeyboardLayout Name"])];
		return copied([l componentsJoinedByString:@"\n"]);
	}
}

// NULL when it worked, otherwise what went wrong.
char *nc_trash(const char *path) {
	@autoreleasepool {
		NSError *e = nil;
		if ([NSFileManager.defaultManager trashItemAtURL:[NSURL fileURLWithPath:text(path)] resultingItemURL:nil error:&e]) return NULL;
		return copied(e.localizedDescription ?: @"the Trash refused it");
	}
}

char *nc_evict(const char *path) {
	@autoreleasepool {
		NSError *e = nil;
		if ([NSFileManager.defaultManager evictUbiquitousItemAtURL:[NSURL fileURLWithPath:text(path)] error:&e]) return NULL;
		return copied(e.localizedDescription ?: @"iCloud refused it");
	}
}

static int copyStep(int what, int stage, copyfile_state_t s, const char *from, const char *to, void *handle) {
	off_t done = 0;
	if (what == COPYFILE_COPY_DATA && stage == COPYFILE_PROGRESS) copyfile_state_get(s, COPYFILE_STATE_COPIED, &done);
	return stage != COPYFILE_ERR && ncCopyStep((uintptr_t)handle, done) ? COPYFILE_CONTINUE : COPYFILE_QUIT;
}

int nc_copy(const char *from, const char *to, uintptr_t handle) {
	copyfile_state_t s = copyfile_state_alloc();
	copyfile_state_set(s, COPYFILE_STATE_STATUS_CB, &copyStep);
	copyfile_state_set(s, COPYFILE_STATE_STATUS_CTX, (void *)handle);
	int r = copyfile(from, to, s, COPYFILE_ALL | COPYFILE_EXCL | COPYFILE_NOFOLLOW) == 0 ? 0 : (errno ? errno : ECANCELED);
	copyfile_state_free(s);
	return r;
}
