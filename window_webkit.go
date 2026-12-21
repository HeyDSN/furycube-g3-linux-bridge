//go:build linux && cgo

package main

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>

typedef struct {
    double red;
    double green;
    double blue;
    double alpha;
} fc_rgba;

typedef int (*fn_gtk_init_check)(int*, char***);
typedef void* (*fn_gtk_window_new)(int);
typedef void (*fn_gtk_window_set_title)(void*, const char*);
typedef void (*fn_gtk_window_set_default_size)(void*, int, int);
typedef void (*fn_gtk_window_set_position)(void*, int);
typedef int (*fn_gtk_window_set_icon_from_file)(void*, const char*, void**);
typedef void (*fn_gtk_window_set_icon_name)(void*, const char*);
typedef void (*fn_gtk_widget_set_size_request)(void*, int, int);
typedef void (*fn_gtk_container_add)(void*, void*);
typedef void (*fn_gtk_widget_show_all)(void*);
typedef void (*fn_gtk_main)(void);
typedef void (*fn_gtk_main_quit)(void);

typedef unsigned long (*fn_g_signal_connect_data)(void*, const char*, void*, void*, void*, int);
typedef void (*fn_g_object_unref)(void*);
typedef unsigned int (*fn_g_idle_add)(int (*)(void*), void*);
typedef void (*fn_g_set_prgname)(const char*);
typedef void (*fn_g_set_application_name)(const char*);

typedef void* (*fn_webkit_website_data_manager_new)(const char*, ...);
typedef void* (*fn_webkit_web_context_new_with_website_data_manager)(void*);
typedef void* (*fn_webkit_web_view_new_with_context)(void*);
typedef void* (*fn_webkit_web_view_new)(void);
typedef void (*fn_webkit_web_view_load_uri)(void*, const char*);
typedef void (*fn_webkit_web_view_set_background_color)(void*, const fc_rgba*);
typedef void* (*fn_webkit_web_view_get_settings)(void*);
typedef void (*fn_webkit_settings_set_enable_developer_extras)(void*, int);

static void *lib_gtk = NULL;
static void *lib_gobj = NULL;
static void *lib_glib = NULL;
static void *lib_wk = NULL;

static fn_gtk_init_check p_gtk_init_check;
static fn_gtk_window_new p_gtk_window_new;
static fn_gtk_window_set_title p_gtk_window_set_title;
static fn_gtk_window_set_default_size p_gtk_window_set_default_size;
static fn_gtk_window_set_position p_gtk_window_set_position;
static fn_gtk_window_set_icon_from_file p_gtk_window_set_icon_from_file;
static fn_gtk_window_set_icon_name p_gtk_window_set_icon_name;
static fn_gtk_widget_set_size_request p_gtk_widget_set_size_request;
static fn_gtk_container_add p_gtk_container_add;
static fn_gtk_widget_show_all p_gtk_widget_show_all;
static fn_gtk_main p_gtk_main;
static fn_gtk_main_quit p_gtk_main_quit;

static fn_g_signal_connect_data p_g_signal_connect_data;
static fn_g_object_unref p_g_object_unref;
static fn_g_idle_add p_g_idle_add;
static fn_g_set_prgname p_g_set_prgname;
static fn_g_set_application_name p_g_set_application_name;

static fn_webkit_website_data_manager_new p_wk_data_mgr_new;
static fn_webkit_web_context_new_with_website_data_manager p_wk_ctx_new_with_mgr;
static fn_webkit_web_view_new_with_context p_wk_view_new_with_ctx;
static fn_webkit_web_view_new p_wk_view_new;
static fn_webkit_web_view_load_uri p_wk_load_uri;
static fn_webkit_web_view_set_background_color p_wk_set_bg;
static fn_webkit_web_view_get_settings p_wk_get_settings;
static fn_webkit_settings_set_enable_developer_extras p_wk_set_dev;

static int fc_load_libs(void) {
    if (lib_gtk && lib_gobj && lib_glib && lib_wk) return 0;

    lib_glib = dlopen("libglib-2.0.so.0", RTLD_LAZY | RTLD_GLOBAL);
    lib_gobj = dlopen("libgobject-2.0.so.0", RTLD_LAZY | RTLD_GLOBAL);
    lib_gtk = dlopen("libgtk-3.so.0", RTLD_LAZY | RTLD_GLOBAL);
    if (!lib_glib || !lib_gobj || !lib_gtk) return 1;

    lib_wk = dlopen("libwebkit2gtk-4.1.so.0", RTLD_LAZY | RTLD_GLOBAL);
    if (!lib_wk) {
        lib_wk = dlopen("libwebkit2gtk-4.0.so.37", RTLD_LAZY | RTLD_GLOBAL);
    }
    if (!lib_wk) return 2;

    p_gtk_init_check = (fn_gtk_init_check)dlsym(lib_gtk, "gtk_init_check");
    p_gtk_window_new = (fn_gtk_window_new)dlsym(lib_gtk, "gtk_window_new");
    p_gtk_window_set_title = (fn_gtk_window_set_title)dlsym(lib_gtk, "gtk_window_set_title");
    p_gtk_window_set_default_size = (fn_gtk_window_set_default_size)dlsym(lib_gtk, "gtk_window_set_default_size");
    p_gtk_window_set_position = (fn_gtk_window_set_position)dlsym(lib_gtk, "gtk_window_set_position");
    p_gtk_window_set_icon_from_file = (fn_gtk_window_set_icon_from_file)dlsym(lib_gtk, "gtk_window_set_icon_from_file");
    p_gtk_window_set_icon_name = (fn_gtk_window_set_icon_name)dlsym(lib_gtk, "gtk_window_set_icon_name");
    p_gtk_widget_set_size_request = (fn_gtk_widget_set_size_request)dlsym(lib_gtk, "gtk_widget_set_size_request");
    p_gtk_container_add = (fn_gtk_container_add)dlsym(lib_gtk, "gtk_container_add");
    p_gtk_widget_show_all = (fn_gtk_widget_show_all)dlsym(lib_gtk, "gtk_widget_show_all");
    p_gtk_main = (fn_gtk_main)dlsym(lib_gtk, "gtk_main");
    p_gtk_main_quit = (fn_gtk_main_quit)dlsym(lib_gtk, "gtk_main_quit");

    p_g_signal_connect_data = (fn_g_signal_connect_data)dlsym(lib_gobj, "g_signal_connect_data");
    p_g_object_unref = (fn_g_object_unref)dlsym(lib_gobj, "g_object_unref");
    p_g_idle_add = (fn_g_idle_add)dlsym(lib_glib, "g_idle_add");
    p_g_set_prgname = (fn_g_set_prgname)dlsym(lib_glib, "g_set_prgname");
    p_g_set_application_name = (fn_g_set_application_name)dlsym(lib_glib, "g_set_application_name");

    p_wk_data_mgr_new = (fn_webkit_website_data_manager_new)dlsym(lib_wk, "webkit_website_data_manager_new");
    p_wk_ctx_new_with_mgr = (fn_webkit_web_context_new_with_website_data_manager)dlsym(lib_wk, "webkit_web_context_new_with_website_data_manager");
    p_wk_view_new_with_ctx = (fn_webkit_web_view_new_with_context)dlsym(lib_wk, "webkit_web_view_new_with_context");
    p_wk_view_new = (fn_webkit_web_view_new)dlsym(lib_wk, "webkit_web_view_new");
    p_wk_load_uri = (fn_webkit_web_view_load_uri)dlsym(lib_wk, "webkit_web_view_load_uri");
    p_wk_set_bg = (fn_webkit_web_view_set_background_color)dlsym(lib_wk, "webkit_web_view_set_background_color");
    p_wk_get_settings = (fn_webkit_web_view_get_settings)dlsym(lib_wk, "webkit_web_view_get_settings");
    p_wk_set_dev = (fn_webkit_settings_set_enable_developer_extras)dlsym(lib_wk, "webkit_settings_set_enable_developer_extras");

    if (!p_gtk_init_check || !p_gtk_window_new || !p_gtk_window_set_title ||
        !p_gtk_window_set_default_size || !p_gtk_window_set_position ||
        !p_gtk_widget_set_size_request || !p_gtk_container_add ||
        !p_gtk_widget_show_all || !p_gtk_main || !p_gtk_main_quit ||
        !p_g_signal_connect_data || !p_g_idle_add ||
        !p_wk_view_new || !p_wk_load_uri) {
        return 3;
    }
    return 0;
}

static void fc_on_destroy(void *widget, void *data) {
    (void)widget;
    (void)data;
    p_gtk_main_quit();
}

static int fc_suppress_context_menu(void *wv, void *menu, void *ev, void *ht, void *data) {
    (void)wv; (void)menu; (void)ev; (void)ht; (void)data;
    return 1;
}

static int fc_idle_quit(void *data) {
    (void)data;
    if (p_gtk_main_quit) p_gtk_main_quit();
    return 0;
}

static void fc_quit_window(void) {
    if (p_g_idle_add) {
        p_g_idle_add(fc_idle_quit, NULL);
    }
}

static int fc_open_window(const char *url, const char *title, const char *data_dir, const char *cache_dir, const char *icon_path, int verbose) {
    if (fc_load_libs() != 0) return -1;
    // Set Wayland app_id / X11 WM_CLASS before gtk_init_check so desktop icon matches.
    if (p_g_set_prgname) p_g_set_prgname("furycube-g3");
    if (p_g_set_application_name) p_g_set_application_name(title);
    if (!p_gtk_init_check(NULL, NULL)) return -2;

    void *win = p_gtk_window_new(0); // GTK_WINDOW_TOPLEVEL
    if (!win) return -3;
    p_gtk_window_set_title(win, title);
    p_gtk_window_set_default_size(win, 1160, 740);
    p_gtk_window_set_position(win, 1); // GTK_WIN_POS_CENTER
    p_gtk_widget_set_size_request(win, 900, 600);
    if (icon_path && icon_path[0] && p_gtk_window_set_icon_from_file) {
        p_gtk_window_set_icon_from_file(win, icon_path, NULL);
    }
    if (p_gtk_window_set_icon_name) {
        p_gtk_window_set_icon_name(win, "furycube-g3");
    }

    void *webview = NULL;
    if (data_dir && cache_dir && data_dir[0] && cache_dir[0] &&
        p_wk_data_mgr_new && p_wk_ctx_new_with_mgr && p_wk_view_new_with_ctx) {
        void *mgr = p_wk_data_mgr_new(
            "base-data-directory", data_dir,
            "base-cache-directory", cache_dir,
            (const char *)NULL
        );
        if (mgr) {
            void *ctx = p_wk_ctx_new_with_mgr(mgr);
            if (ctx) {
                webview = p_wk_view_new_with_ctx(ctx);
                if (p_g_object_unref) p_g_object_unref(ctx);
            }
            if (p_g_object_unref) p_g_object_unref(mgr);
        }
    }
    if (!webview) {
        webview = p_wk_view_new();
    }
    if (!webview) return -4;

    if (p_wk_set_bg) {
        fc_rgba bg = {0.043, 0.051, 0.078, 1.0}; // #0b0d14
        p_wk_set_bg(webview, &bg);
    }
    if (p_wk_get_settings && p_wk_set_dev && verbose) {
        void *settings = p_wk_get_settings(webview);
        if (settings) p_wk_set_dev(settings, 1);
    }
    if (!verbose) {
        p_g_signal_connect_data(webview, "context-menu", (void*)fc_suppress_context_menu, NULL, NULL, 0);
    }
    p_g_signal_connect_data(win, "destroy", (void*)fc_on_destroy, NULL, NULL, 0);

    p_gtk_container_add(win, webview);
    p_wk_load_uri(webview, url);
    p_gtk_widget_show_all(win);
    p_gtk_main();
    return 0;
}
*/
import "C"

import (
	"fmt"
	"os"
	"runtime"
	"unsafe"
)

func openWebKitWindow(targetURL, dataDir, cacheDir, iconPath string, verbose bool, stopCh <-chan struct{}) error {
	// Avoid WebKitGTK Wayland+NVIDIA DMABUF blank-window bug when not explicitly overridden.
	if os.Getenv("WAYLAND_DISPLAY") != "" && os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER") == "" {
		if _, err := os.Stat("/proc/driver/nvidia/version"); err == nil {
			_ = os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
		}
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	done := make(chan struct{})
	defer close(done)
	if stopCh != nil {
		go func() {
			select {
			case <-stopCh:
				C.fc_quit_window()
			case <-done:
			}
		}()
	}

	cURL := C.CString(targetURL)
	cTitle := C.CString("Furycube G3")
	cData := C.CString(dataDir)
	cCache := C.CString(cacheDir)
	cIcon := C.CString(iconPath)
	defer C.free(unsafe.Pointer(cURL))
	defer C.free(unsafe.Pointer(cTitle))
	defer C.free(unsafe.Pointer(cData))
	defer C.free(unsafe.Pointer(cCache))
	defer C.free(unsafe.Pointer(cIcon))

	v := C.int(0)
	if verbose {
		v = 1
	}
	rc := int(C.fc_open_window(cURL, cTitle, cData, cCache, cIcon, v))
	switch rc {
	case 0:
		return nil
	case -1:
		return fmt.Errorf("%w: GTK3 or WebKit2GTK runtime libraries not found", errWebKitUnavailable)
	case -2:
		return fmt.Errorf("%w: GTK display initialization failed", errWebKitUnavailable)
	default:
		return fmt.Errorf("%w: WebKit window creation failed (%d)", errWebKitUnavailable, rc)
	}
}
