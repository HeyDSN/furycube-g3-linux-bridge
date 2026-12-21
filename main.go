// furycube-g3-linux-bridge is a standalone offline Linux control center for the Furycube G3
// gaming mouse. It opens a native window (GTK3 + WebKit2GTK via runtime dlopen, with a
// Chromium --app fallback) and sends HID feature reports directly over /dev/hidraw.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

const (
	listenPort      = "10086"
	sysHidraw       = "/sys/class/hidraw"
	g3DeviceID      = 0x66 // 102, Furycube G3 device identifier in receiver heartbeats
	statusReportID  = 0x03 // input report from receiver: 03 66 41 <state> <battery %>
	ackCmd          = 0x50 // input report from receiver: 03 66 50 <status> <report id>
	scanInterval    = time.Second
	hidReadBufBytes = 64
)

// Report IDs the app will forward to the mouse. Other reports, including bootloader/calibration
// IDs such as 0x10, 0xA0, and 0x22, are refused by forwardLocked.
var allowedReports = map[byte]bool{0x04: true, 0x05: true, 0x06: true, 0x08: true, 0x09: true, 0x0C: true}

type hidAck struct {
	reportID byte
	ok       bool
}

type hub struct {
	mu            sync.Mutex
	writeMu       sync.Mutex // serializes HID writes without holding mu during waits
	lastWrite     time.Time
	minWriteGap   time.Duration
	ackTimeout    time.Duration
	ackCh         chan hidAck
	dev           *deviceInfo
	file          *os.File
	status        []byte // latest receiver presence frame
	seen          time.Time
	permDenied    bool
	verbose       bool
	writeFn       func(*os.File, []byte) error // setFeature; replaceable in tests
	nudgeCh       chan struct{}
	authStatusFn  func() (elevating, canElevate bool, authErr string)
	requestAuthFn func() error
}

func newHub(verbose bool) *hub {
	return &hub{
		ackCh:   make(chan hidAck, 4),
		verbose: verbose,
		writeFn: setFeature,
		nudgeCh: make(chan struct{}, 1),
	}
}

func (h *hub) enableWritePacing() {
	h.writeMu.Lock()
	h.minWriteGap = 350 * time.Millisecond
	h.ackTimeout = 600 * time.Millisecond
	h.writeMu.Unlock()
}

func (h *hub) notifyAck(reportID byte, ok bool) {
	select {
	case h.ackCh <- hidAck{reportID: reportID, ok: ok}:
	default:
	}
}

func (h *hub) nudge() {
	select {
	case h.nudgeCh <- struct{}{}:
	default:
	}
}

func (h *hub) vlog(format string, args ...any) {
	if h.verbose {
		log.Printf(format, args...)
	}
}

// forward writes one configuration report to the mouse, cutting or zero-padding the payload
// to the exact size the device's report descriptor declares for that report ID.
func (h *hub) forward(dev byte, report []byte) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.forwardLocked(dev, report)
}

func (h *hub) forwardLocked(dev byte, report []byte) bool {
	if dev != g3DeviceID {
		log.Printf("refused: unsupported device id %#x", dev)
		return false
	}
	id := report[0]
	if !allowedReports[id] {
		log.Printf("refused: report %#x not on the allow list", id)
		return false
	}
	file, info := h.file, h.dev
	if file == nil {
		log.Printf("dropped report %#x: mouse not connected", id)
		return false
	}
	size := info.sizes[id]
	if size == 0 {
		log.Printf("refused: device does not declare feature report %#x", id)
		return false
	}
	pkt := make([]byte, size)
	copy(pkt, report)
	if err := h.writeFn(file, pkt); err != nil {
		log.Printf("write report %#x failed: %v", id, err)
		return false
	}
	log.Printf("sent report %#x (%d bytes)", id, size)
	return true
}

// monitor keeps the hidraw node open while the mouse is attached and tracks heartbeats/ACKs.
func (h *hub) monitor() {
	var lastErr string
	for first := true; ; first = false {
		if !first {
			select {
			case <-time.After(scanInterval):
			case <-h.nudgeCh:
			}
		}
		h.mu.Lock()
		attached := h.file != nil
		h.mu.Unlock()
		if attached {
			continue
		}
		info := findDevice(sysHidraw)
		if info == nil {
			h.mu.Lock()
			h.permDenied = false
			h.mu.Unlock()
			continue
		}
		f, err := os.OpenFile(info.path, os.O_RDWR, 0)
		if err != nil {
			denied := errors.Is(err, os.ErrPermission)
			h.mu.Lock()
			h.permDenied = denied
			h.mu.Unlock()
			if msg := err.Error(); msg != lastErr {
				log.Printf("cannot open %s: %v (click Unlock Device in the app, or run with sudo)", info.path, err)
				lastErr = msg
			}
			continue
		}
		lastErr = ""
		h.mu.Lock()
		h.file, h.dev = f, info
		h.permDenied = false
		h.mu.Unlock()
		log.Printf("mouse attached on %s", info.path)
		go h.readLoop(f, info)
	}
}

func reportSizeOK(reportID byte, devSize, payloadLen int) bool {
	if devSize <= 0 {
		return false
	}
	if devSize == payloadLen {
		return true
	}
	// Wired mode (1d57:2266) omits trailing zero-padding bytes present on the 2.4 GHz receiver.
	return (reportID == 0x04 && devSize == 52 && payloadLen == 56) ||
		(reportID == 0x05 && devSize == 13 && payloadLen == 15)
}

func (h *hub) sendPacedReport(dev byte, report []byte, requireConnected bool) (int, string) {
	h.writeMu.Lock()
	defer h.writeMu.Unlock()

	if h.minWriteGap > 0 && !h.lastWrite.IsZero() {
		if wait := h.minWriteGap - time.Since(h.lastWrite); wait > 0 {
			time.Sleep(wait)
		}
	}
	// Drain stale ACKs before issuing a new report.
	for {
		select {
		case <-h.ackCh:
		default:
			goto drained
		}
	}
drained:
	h.mu.Lock()
	if requireConnected && !h.guiStatusLocked().Connected {
		h.mu.Unlock()
		return http.StatusConflict, "Connect the receiver or USB cable and wake the mouse."
	}
	if requireConnected && (h.dev == nil || !reportSizeOK(report[0], h.dev.sizes[report[0]], len(report))) {
		h.mu.Unlock()
		return http.StatusServiceUnavailable, "Could not send settings to the mouse. Check the connection and bridge log."
	}
	ok := h.forwardLocked(dev, report)
	isWireless := h.dev != nil && h.dev.conn == connWireless
	if ok {
		h.lastWrite = time.Now()
	}
	h.mu.Unlock()
	if !ok {
		return http.StatusServiceUnavailable, "Could not send settings to the mouse. Check the connection and bridge log."
	}

	if isWireless && h.ackTimeout > 0 {
		deadline := time.NewTimer(h.ackTimeout)
		defer deadline.Stop()
		for {
			select {
			case ack := <-h.ackCh:
				if ack.reportID != report[0] {
					continue
				}
				if !ack.ok {
					log.Printf("mouse NACKed report %#x", report[0])
				}
				time.Sleep(80 * time.Millisecond)
				h.lastWrite = time.Now()
				return http.StatusNoContent, ""
			case <-deadline.C:
				h.vlog("timeout waiting for ack on report %#x", report[0])
				h.lastWrite = time.Now()
				return http.StatusNoContent, ""
			}
		}
	}
	return http.StatusNoContent, ""
}

func (h *hub) readLoop(f *os.File, info *deviceInfo) {
	buf := make([]byte, hidReadBufBytes)
	for {
		n, err := f.Read(buf)
		if err != nil {
			break
		}
		if n >= 5 && buf[0] == statusReportID && buf[1] == g3DeviceID && buf[2] == 0x41 {
			frame := append([]byte{info.conn, 0x01}, buf[1:5]...)
			h.mu.Lock()
			h.status = frame
			h.seen = time.Now()
			h.mu.Unlock()
		} else if n >= 5 && buf[0] == statusReportID && buf[1] == g3DeviceID && buf[2] == ackCmd {
			h.notifyAck(buf[4], buf[3] == 0)
			h.vlog("<- ack report %#x status=%d", buf[4], buf[3])
		}
	}
	f.Close()
	h.mu.Lock()
	h.file, h.dev, h.status = nil, nil, nil
	h.seen = time.Time{}
	h.mu.Unlock()
	log.Printf("mouse detached")
}

func main() {
	verbose := flag.Bool("v", false, "log HID reports and window diagnostics")
	asUser := flag.String("user", "", "when started as root: user to run the app as (default: the sudo caller)")
	web := flag.Bool("web", false, "serve the configuration panel in a browser instead of opening a standalone window")
	aclHelperMode := flag.Bool("acl-helper", false, "internal: grant temporary hidraw ACLs for the invoking user")
	flag.Parse()

	if *aclHelperMode {
		os.Exit(runACLHelper())
	}
	// Under sudo, root only grants temporary hidraw access; the app runs as the caller.
	if os.Geteuid() == 0 {
		os.Exit(runBroker(*asUser))
	}

	h := newHub(*verbose)
	h.enableWritePacing()
	var aclClient *aclHelper
	if os.Getenv("FURYCUBE_BROKERED") == "" && !canOpenMouseWithoutRoot(sysHidraw) {
		aclClient = newACLHelper()
		defer aclClient.stop()
		h.authStatusFn = aclClient.status
		h.requestAuthFn = func() error {
			return aclClient.start(h.nudge, nil)
		}
	}

	go h.monitor()
	srv := &http.Server{Handler: h.guiHandler(), ReadHeaderTimeout: 5 * time.Second}

	// Listen on both loopback families so localhost resolves consistently.
	var listened int
	for _, addr := range []string{"127.0.0.1:" + listenPort, "[::1]:" + listenPort} {
		l, err := net.Listen("tcp", addr)
		if err != nil {
			log.Printf("listen %s: %v", addr, err)
			continue
		}
		listened++
		go srv.Serve(l)
	}
	if listened == 0 {
		fmt.Fprintln(os.Stderr, "could not listen on port "+listenPort+" (is another instance already running?)")
		os.Exit(1)
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	stopCh := make(chan struct{})
	go func() {
		<-sig
		close(stopCh)
	}()

	panelURL := "http://127.0.0.1:" + listenPort + "/"
	log.Printf("Furycube G3 panel ready at http://localhost:%s/", listenPort)
	if !*web {
		if opened, _ := openGUIWindow(panelURL, *verbose, stopCh); opened {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = srv.Shutdown(ctx)
			return
		}
		if hasGraphicalSession() {
			_ = exec.Command("xdg-open", panelURL).Start()
		}
	}

	<-stopCh
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
