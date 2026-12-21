package main

// Root side of `sudo ./furycube-g3-linux-bridge` and `pkexec ./furycube-g3-linux-bridge -acl-helper`.
// Root only grants the invoking user temporary access to the mouse's hidraw node and restores the
// previous permissions on exit. The bridge itself (and the GUI window) always runs unprivileged.

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const grantInterval = 500 * time.Millisecond

// invokingUser works out who ran sudo/pkexec (or who -user names).
func invokingUser(flagUser string) (uid, gid uint32, err error) {
	var u *user.User
	switch {
	case flagUser != "":
		if u, err = user.Lookup(flagUser); err != nil {
			u, err = user.LookupId(flagUser)
		}
	case os.Getenv("SUDO_UID") != "":
		u, err = user.LookupId(os.Getenv("SUDO_UID"))
	case os.Getenv("PKEXEC_UID") != "":
		u, err = user.LookupId(os.Getenv("PKEXEC_UID"))
	default:
		return 0, 0, errors.New("running as root but cannot tell which user to serve; use sudo from your own account or pass -user NAME")
	}
	if err != nil {
		return 0, 0, err
	}
	id, _ := strconv.ParseUint(u.Uid, 10, 32)
	gd, _ := strconv.ParseUint(u.Gid, 10, 32)
	if id == 0 {
		return 0, 0, errors.New("refusing to run the network-facing bridge as root; use sudo from a normal account or pass -user NAME")
	}
	return uint32(id), uint32(gd), nil
}

func stillGranted(path string, uid uint32) bool {
	raw, err := getACL(path)
	if err != nil {
		return false
	}
	es, err := parseACL(raw)
	return err == nil && hasUserRW(es, uid)
}

func setEnvValue(env []string, key, value string) []string {
	prefix := key + "="
	for i, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			env[i] = prefix + value
			return env
		}
	}
	return append(env, prefix+value)
}

func getEnvValue(env []string, key string) string {
	prefix := key + "="
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			return strings.TrimPrefix(entry, prefix)
		}
	}
	return ""
}

// brokerChildEnv prepares the environment for the unprivileged bridge child when started via sudo.
// sudo strips display variables by default, so restore HOME, USER, XDG_RUNTIME_DIR, and WAYLAND_DISPLAY.
func brokerChildEnv(baseEnv []string, u *user.User, runtimeDir string) []string {
	env := make([]string, len(baseEnv))
	copy(env, baseEnv)
	env = setEnvValue(env, "FURYCUBE_BROKERED", "1")
	if u != nil {
		if u.HomeDir != "" {
			env = setEnvValue(env, "HOME", u.HomeDir)
		}
		if u.Username != "" {
			env = setEnvValue(env, "USER", u.Username)
		}
	}
	if runtimeDir != "" && getEnvValue(env, "XDG_RUNTIME_DIR") == "" {
		if st, err := os.Stat(runtimeDir); err == nil && st.IsDir() {
			env = setEnvValue(env, "XDG_RUNTIME_DIR", runtimeDir)
		}
	}
	if getEnvValue(env, "WAYLAND_DISPLAY") == "" && getEnvValue(env, "DISPLAY") == "" {
		if rd := getEnvValue(env, "XDG_RUNTIME_DIR"); rd != "" {
			if matches, err := filepath.Glob(filepath.Join(rd, "wayland-*")); err == nil {
				sort.Strings(matches)
				for _, m := range matches {
					if strings.HasSuffix(m, ".lock") {
						continue
					}
					if st, err := os.Stat(m); err == nil && st.Mode()&os.ModeSocket != 0 {
						env = setEnvValue(env, "WAYLAND_DISPLAY", filepath.Base(m))
						break
					}
				}
			}
		}
	}
	return env
}

type grantTracker struct {
	uid    uint32
	grants map[string]*aclGrant
}

func newGrantTracker(uid uint32) *grantTracker {
	return &grantTracker{uid: uid, grants: map[string]*aclGrant{}}
}

func (gt *grantTracker) sync() {
	info := findDevice(sysHidraw)
	if info == nil {
		return
	}
	if _, ok := gt.grants[info.path]; ok {
		if stillGranted(info.path, gt.uid) {
			return
		}
		// The node was recreated (replug): it is a fresh file, nothing to restore.
		delete(gt.grants, info.path)
	}
	g, err := grantAccess(info.path, gt.uid)
	if err != nil {
		log.Printf("[root] %v", err)
		return
	}
	gt.grants[info.path] = g
	if g.changed {
		log.Printf("[root] gave uid %d access to %s until the bridge exits", gt.uid, info.path)
	}
}

func (gt *grantTracker) revokeAll() {
	for path, g := range gt.grants {
		if err := g.revoke(); err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, syscall.ENOENT) {
			log.Printf("[root] could not restore permissions on %s: %v", path, err)
		} else if g.changed {
			log.Printf("[root] restored permissions on %s", path)
		}
	}
}

// runBroker starts the unprivileged bridge, keeps the mouse's node accessible to its user
// while it runs, and puts the permissions back when it exits. It returns the exit code.
func runBroker(flagUser string) int {
	uid, gid, err := invokingUser(flagUser)
	if err != nil {
		fmt.Fprintln(os.Stderr, "furycube-g3-linux-bridge:", err)
		return 1
	}
	u, _ := user.LookupId(strconv.FormatUint(uint64(uid), 10))
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "furycube-g3-linux-bridge:", err)
		return 1
	}
	// Pdeathsig fires when the creating *thread* exits, so pin this goroutine to its thread.
	runtime.LockOSThread()
	cmd := exec.Command(self, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = brokerChildEnv(os.Environ(), u, fmt.Sprintf("/run/user/%d", uid))
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{Uid: uid, Gid: gid},
		Pdeathsig:  syscall.SIGKILL,
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "furycube-g3-linux-bridge: cannot start unprivileged bridge:", err)
		return 1
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)

	tracker := newGrantTracker(uid)
	defer tracker.revokeAll()
	tracker.sync()

	tick := time.NewTicker(grantInterval)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			tracker.sync()
		case s := <-sigs:
			cmd.Process.Signal(s)
		case err := <-done:
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				return ee.ExitCode()
			}
			if err != nil {
				return 1
			}
			return 0
		}
	}
}

// runACLHelper is the root side spawned by pkexec. It grants temporary POSIX ACLs to the
// invoking user until stdin reaches EOF (parent exited or died) or a signal arrives.
func runACLHelper() int {
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "furycube-g3-linux-bridge: -acl-helper must be run as root via pkexec")
		return 1
	}
	uid, _, err := invokingUser("")
	if err != nil {
		fmt.Fprintln(os.Stderr, "furycube-g3-linux-bridge:", err)
		return 1
	}
	tracker := newGrantTracker(uid)
	defer tracker.revokeAll()

	tracker.sync()
	fmt.Fprintln(os.Stdout, "READY")

	eof := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		close(eof)
	}()
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)

	tick := time.NewTicker(grantInterval)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			tracker.sync()
		case <-eof:
			return 0
		case <-sigs:
			return 0
		}
	}
}

// canOpenMouseWithoutRoot returns true when a G3 hidraw node is present and already RW accessible.
func canOpenMouseWithoutRoot(sysRoot string) bool {
	info := findDevice(sysRoot)
	if info == nil {
		return false
	}
	f, err := os.OpenFile(info.path, os.O_RDWR, 0)
	if err != nil {
		return false
	}
	f.Close()
	return true
}

// aclHelper manages an unprivileged client's pkexec -acl-helper child process.
type aclHelper struct {
	mu         sync.Mutex
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	running    bool
	elevating  bool
	lastErr    string
	pkexecPath string
	done       chan struct{}
}

func newACLHelper() *aclHelper {
	p, _ := exec.LookPath("pkexec")
	return &aclHelper{pkexecPath: p}
}

func (a *aclHelper) available() bool {
	return a.pkexecPath != ""
}

func (a *aclHelper) status() (elevating, canElevate bool, authErr string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.elevating, a.pkexecPath != "" && !a.running, a.lastErr
}

func (a *aclHelper) start(onReady func(), onExit func(error)) error {
	a.mu.Lock()
	if a.pkexecPath == "" {
		a.lastErr = "pkexec not found; run with sudo or add a udev rule."
		err := errors.New(a.lastErr)
		a.mu.Unlock()
		return err
	}
	if a.running || a.elevating {
		a.mu.Unlock()
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		a.lastErr = "Could not locate binary path for elevation."
		a.mu.Unlock()
		return err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	cmd := exec.Command(a.pkexecPath, exe, "-acl-helper")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		a.mu.Unlock()
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		a.mu.Unlock()
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		stdin.Close()
		stdout.Close()
		a.lastErr = "Could not start pkexec: " + err.Error()
		a.mu.Unlock()
		return err
	}
	done := make(chan struct{})
	a.cmd = cmd
	a.stdin = stdin
	a.elevating = true
	a.lastErr = ""
	a.done = done
	a.mu.Unlock()

	readyCh := make(chan bool, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			if strings.TrimSpace(sc.Text()) == "READY" {
				readyCh <- true
				return
			}
		}
		readyCh <- false
	}()

	go func() {
		ready := <-readyCh
		if ready {
			a.mu.Lock()
			a.elevating = false
			a.running = true
			a.lastErr = ""
			a.mu.Unlock()
			if onReady != nil {
				onReady()
			}
		}
		waitErr := cmd.Wait()
		a.mu.Lock()
		a.elevating = false
		a.running = false
		if a.stdin != nil {
			a.stdin.Close()
			a.stdin = nil
		}
		a.cmd = nil
		if !ready {
			a.lastErr = friendlyAuthError(waitErr, stderr.String())
		}
		a.mu.Unlock()
		close(done)
		if onExit != nil {
			onExit(waitErr)
		}
	}()
	return nil
}

func friendlyAuthError(err error, stderr string) string {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		switch ee.ExitCode() {
		case 126:
			return "Authentication cancelled. Click Unlock Device to try again."
		case 127:
			return "Authentication failed. Click Unlock Device to try again."
		}
	}
	msg := strings.TrimSpace(stderr)
	if msg != "" {
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = msg[:i]
		}
		return msg
	}
	if err != nil {
		return "Permission helper exited: " + err.Error()
	}
	return "Permission helper stopped before granting access."
}

func (a *aclHelper) stop() {
	a.mu.Lock()
	stdin := a.stdin
	a.stdin = nil
	done := a.done
	cmd := a.cmd
	a.mu.Unlock()

	if stdin != nil {
		stdin.Close()
	}
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		if cmd != nil && cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-done
	}
}
