package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

var errWebKitUnavailable = errors.New("webkit2gtk unavailable")

func hasGraphicalSession() bool {
	return os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("DISPLAY") != ""
}

func xdgDataHome() string {
	if base := os.Getenv("XDG_DATA_HOME"); base != "" {
		return base
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "share")
}

func appDataDir() string {
	base := xdgDataHome()
	if base == "" {
		return ""
	}
	dir := filepath.Join(base, "furycube-g3")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ""
	}
	return dir
}

func writeFileIfChanged(path string, content []byte, perm os.FileMode) (bool, error) {
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, content) {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(path, content, perm); err != nil {
		return false, err
	}
	return true, nil
}

// ensureDesktopIcon installs the embedded app icon and a hidden .desktop entry matching
// app_id / WM_CLASS ("furycube-g3") so Wayland compositors (KDE, GNOME, etc.) and X11
// show the Furycube G3 icon instead of a generic Wayland icon.
func ensureDesktopIcon(xdgBase string) (pngPath string, ok bool) {
	if xdgBase == "" {
		return "", false
	}
	svgData, errSVG := guiAssets.ReadFile("ui/icon.svg")
	pngData, errPNG := guiAssets.ReadFile("ui/icon.png")
	if errSVG != nil || errPNG != nil {
		return "", false
	}
	svgPath := filepath.Join(xdgBase, "icons", "hicolor", "scalable", "apps", "furycube-g3.svg")
	pngPath = filepath.Join(xdgBase, "icons", "hicolor", "256x256", "apps", "furycube-g3.png")
	desktopPath := filepath.Join(xdgBase, "applications", "furycube-g3.desktop")

	_, _ = writeFileIfChanged(svgPath, svgData, 0o644)
	if _, err := writeFileIfChanged(pngPath, pngData, 0o644); err != nil {
		return "", false
	}
	desktop := fmt.Sprintf(`[Desktop Entry]
Type=Application
Name=Furycube G3
Comment=Furycube G3 gaming mouse control center
Icon=%s
StartupWMClass=furycube-g3
NoDisplay=true
`, pngPath)
	changed, err := writeFileIfChanged(desktopPath, []byte(desktop), 0o644)
	if err != nil {
		return pngPath, true
	}
	if changed {
		refreshKDECache()
	}
	return pngPath, true
}

func refreshKDECache() {
	for _, bin := range []string{"kbuildsycoca6", "kbuildsycoca5"} {
		if p, err := exec.LookPath(bin); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = exec.CommandContext(ctx, p).Run()
			cancel()
			return
		}
	}
}

func findChromiumBinary() string {
	candidates := []string{
		"chromium",
		"chromium-browser",
		"google-chrome",
		"google-chrome-stable",
		"brave-browser",
		"brave",
		"vivaldi",
		"vivaldi-stable",
		"microsoft-edge",
		"microsoft-edge-stable",
		"ungoogled-chromium",
	}
	for _, name := range candidates {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	absPaths := []string{
		"/opt/brave.com/brave/brave-browser",
		"/opt/google/chrome/google-chrome",
		"/opt/vivaldi/vivaldi",
	}
	for _, p := range absPaths {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func openChromiumApp(bin, targetURL, profileDir string, stopCh <-chan struct{}) error {
	args := []string{
		"--app=" + targetURL,
		"--window-size=1160,740",
		"--class=furycube-g3",
		"--no-first-run",
		"--no-default-browser-check",
	}
	if profileDir != "" {
		if err := os.MkdirAll(profileDir, 0o700); err == nil {
			args = append(args, "--user-data-dir="+profileDir)
		}
	}
	cmd := exec.Command(bin, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	waitDone := make(chan error, 1)
	go func() { waitDone <- cmd.Wait() }()
	select {
	case err := <-waitDone:
		return err
	case <-stopCh:
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-waitDone
		return nil
	}
}

// openGUIWindow tries GTK3+WebKit2GTK (dlopen), then Chromium-family --app mode.
// Returns opened=true if a standalone window ran and exited cleanly.
func openGUIWindow(targetURL string, verbose bool, stopCh <-chan struct{}) (bool, error) {
	if !hasGraphicalSession() {
		return false, nil
	}
	iconPath, _ := ensureDesktopIcon(xdgDataHome())
	baseDir := appDataDir()
	var wkData, wkCache, crProfile string
	if baseDir != "" {
		wkData = filepath.Join(baseDir, "webkit", "data")
		wkCache = filepath.Join(baseDir, "webkit", "cache")
		crProfile = filepath.Join(baseDir, "chromium-app")
		_ = os.MkdirAll(wkData, 0o700)
		_ = os.MkdirAll(wkCache, 0o700)
	}

	if err := openWebKitWindow(targetURL, wkData, wkCache, iconPath, verbose, stopCh); err == nil {
		return true, nil
	} else if verbose {
		log.Printf("native WebKit window unavailable, trying Chromium --app: %v", err)
	}

	if bin := findChromiumBinary(); bin != "" {
		if err := openChromiumApp(bin, targetURL, crProfile, stopCh); err == nil {
			return true, nil
		} else if verbose {
			log.Printf("Chromium --app window failed (%s): %v", bin, err)
		}
	}
	return false, nil
}
