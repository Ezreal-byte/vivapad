package globalhotkey

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	x11ShiftMask   uint16 = 1 << 0
	x11LockMask    uint16 = 1 << 1
	x11ControlMask uint16 = 1 << 2
	x11Mod1Mask    uint16 = 1 << 3 // Alt
	x11Mod2Mask    uint16 = 1 << 4 // NumLock
	x11Mod4Mask    uint16 = 1 << 6 // Super

	x11EventKeyPress byte = 2
	x11OpGrabKey     byte = 33
	x11OpUngrabKey   byte = 34
	x11OpGetKeyMap   byte = 101
	x11GrabModeAsync byte = 1
)

type x11Handle struct {
	spec       Spec
	conn       net.Conn
	rootWindow uint32
	keycode    byte
	baseMods   uint16
	mu         sync.Mutex
	closed     bool
}

func (h *x11Handle) Spec() Spec { return h.spec }

func (h *x11Handle) Close() error {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil
	}
	h.closed = true
	conn := h.conn
	h.mu.Unlock()

	if conn != nil {
		_ = conn.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
		for _, extra := range []uint16{0, x11LockMask, x11Mod2Mask, x11LockMask | x11Mod2Mask} {
			var pkt [12]byte
			pkt[0] = x11OpUngrabKey
			pkt[1] = h.keycode
			binary.LittleEndian.PutUint16(pkt[2:4], 3)
			binary.LittleEndian.PutUint32(pkt[4:8], h.rootWindow)
			binary.LittleEndian.PutUint16(pkt[8:10], h.baseMods|extra)
			_, _ = conn.Write(pkt[:])
		}
		_ = conn.Close()
	}
	return nil
}

func parseX11Display(display string) (network, addr string, displayNum int, err error) {
	d := strings.TrimSpace(display)
	if d == "" {
		return "", "", 0, errors.New("empty DISPLAY")
	}
	colon := strings.LastIndexByte(d, ':')
	if colon < 0 {
		return "", "", 0, fmt.Errorf("invalid DISPLAY %q", display)
	}
	host := d[:colon]
	rest := d[colon+1:]
	if dot := strings.IndexByte(rest, '.'); dot >= 0 {
		rest = rest[:dot]
	}
	num, convErr := strconv.Atoi(rest)
	if convErr != nil || num < 0 {
		return "", "", 0, fmt.Errorf("invalid DISPLAY number in %q", display)
	}
	if host == "" || host == "unix" {
		return "unix", fmt.Sprintf("/tmp/.X11-unix/X%d", num), num, nil
	}
	return "tcp", net.JoinHostPort(host, strconv.Itoa(6000+num)), num, nil
}

func readXAuthorityCookie(displayNum int) (string, []byte) {
	authPath := os.Getenv("XAUTHORITY")
	if authPath == "" {
		if home, err := os.UserHomeDir(); err == nil {
			authPath = filepath.Join(home, ".Xauthority")
		}
	}
	if authPath == "" {
		return "", nil
	}
	raw, err := os.ReadFile(authPath)
	if err != nil || len(raw) == 0 {
		return "", nil
	}
	wantDisp := strconv.Itoa(displayNum)
	r := bytes.NewReader(raw)
	readField := func() ([]byte, bool) {
		var length uint16
		if err := binary.Read(r, binary.BigEndian, &length); err != nil {
			return nil, false
		}
		buf := make([]byte, length)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, false
		}
		return buf, true
	}
	var fallbackName string
	var fallbackData []byte
	for r.Len() >= 4 {
		var family uint16
		if err := binary.Read(r, binary.BigEndian, &family); err != nil {
			break
		}
		_, ok1 := readField()
		disp, ok2 := readField()
		name, ok3 := readField()
		data, ok4 := readField()
		if !ok1 || !ok2 || !ok3 || !ok4 {
			break
		}
		if string(name) != "MIT-MAGIC-COOKIE-1" {
			continue
		}
		if string(disp) == wantDisp {
			return string(name), data
		}
		if fallbackData == nil && len(disp) == 0 {
			fallbackName, fallbackData = string(name), data
		}
	}
	return fallbackName, fallbackData
}

func x11KeysymForKey(key string) (uint32, uint32, bool) {
	if len(key) == 1 {
		ch := key[0]
		if ch >= 'A' && ch <= 'Z' {
			return uint32(ch - 'A' + 'a'), uint32(ch), true
		}
		if ch >= '0' && ch <= '9' {
			return uint32(ch), uint32(ch), true
		}
	}
	switch key {
	case "SPACE":
		return 0x0020, 0x0020, true
	case "RETURN", "ENTER":
		return 0xff0d, 0xff0d, true
	case "TAB":
		return 0xff09, 0xff09, true
	case "ESCAPE", "ESC":
		return 0xff1b, 0xff1b, true
	}
	if strings.HasPrefix(key, "F") && len(key) <= 3 {
		if n, err := strconv.Atoi(key[1:]); err == nil && n >= 1 && n <= 12 {
			ks := uint32(0xffbe + n - 1)
			return ks, ks, true
		}
	}
	return 0, 0, false
}

func x11Modifiers(spec Spec) uint16 {
	var m uint16
	if spec.Shift {
		m |= x11ShiftMask
	}
	if spec.Ctrl {
		m |= x11ControlMask
	}
	if spec.Alt {
		m |= x11Mod1Mask
	}
	if spec.Super {
		m |= x11Mod4Mask
	}
	return m
}

func pad4(n int) int {
	return (4 - (n % 4)) % 4
}

func x11ConnectAndGrab(conn net.Conn, spec Spec, authName string, authData []byte, onTrigger func()) (*x11Handle, error) {
	ksLow, ksHigh, ok := x11KeysymForKey(spec.Key)
	if !ok {
		_ = conn.Close()
		return nil, fmt.Errorf("X11 keysym unavailable for %q", spec.Key)
	}
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))

	// 1. Connection Setup Request (little-endian 'l', protocol 11.0).
	nameLen, dataLen := len(authName), len(authData)
	setupReq := make([]byte, 12+nameLen+pad4(nameLen)+dataLen+pad4(dataLen))
	setupReq[0] = 'l'
	binary.LittleEndian.PutUint16(setupReq[2:4], 11)
	binary.LittleEndian.PutUint16(setupReq[4:6], 0)
	binary.LittleEndian.PutUint16(setupReq[6:8], uint16(nameLen))
	binary.LittleEndian.PutUint16(setupReq[8:10], uint16(dataLen))
	off := 12
	copy(setupReq[off:], authName)
	off += nameLen + pad4(nameLen)
	copy(setupReq[off:], authData)
	if _, err := conn.Write(setupReq); err != nil {
		_ = conn.Close()
		return nil, err
	}

	var hdr [8]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		_ = conn.Close()
		return nil, err
	}
	status := hdr[0]
	extraBytes := int(binary.LittleEndian.Uint16(hdr[6:8])) * 4
	body := make([]byte, extraBytes)
	if _, err := io.ReadFull(conn, body); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if status != 1 || len(body) < 32 {
		_ = conn.Close()
		return nil, errors.New("X11 connection setup rejected")
	}

	minKeycode := body[26]
	maxKeycode := body[27]
	vendorLen := int(binary.LittleEndian.Uint16(body[16:18]))
	numFormats := int(body[21])
	numRoots := int(body[20])
	if numRoots == 0 || maxKeycode < minKeycode {
		_ = conn.Close()
		return nil, errors.New("X11 setup missing root screen")
	}
	screenOffset := 32 + vendorLen + pad4(vendorLen) + numFormats*8
	if screenOffset+4 > len(body) {
		_ = conn.Close()
		return nil, errors.New("X11 truncated screen setup")
	}
	rootWindow := binary.LittleEndian.Uint32(body[screenOffset : screenOffset+4])

	// 2. GetKeyboardMapping (opcode 101) to resolve keycode for spec.Key.
	count := byte(int(maxKeycode) - int(minKeycode) + 1)
	var kmReq [8]byte
	kmReq[0] = x11OpGetKeyMap
	kmReq[2] = 2
	kmReq[4] = minKeycode
	kmReq[5] = count
	if _, err := conn.Write(kmReq[:]); err != nil {
		_ = conn.Close()
		return nil, err
	}
	var repHdr [32]byte
	if _, err := io.ReadFull(conn, repHdr[:]); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if repHdr[0] != 1 {
		_ = conn.Close()
		return nil, errors.New("X11 GetKeyboardMapping failed")
	}
	keysymsPerKeycode := int(repHdr[1])
	repWords := int(binary.LittleEndian.Uint32(repHdr[4:8]))
	repBody := make([]byte, repWords*4)
	if _, err := io.ReadFull(conn, repBody); err != nil {
		_ = conn.Close()
		return nil, err
	}
	var targetKeycode byte
	if keysymsPerKeycode > 0 {
		for kcIdx := 0; kcIdx < int(count); kcIdx++ {
			for col := 0; col < keysymsPerKeycode; col++ {
				pos := (kcIdx*keysymsPerKeycode + col) * 4
				if pos+4 > len(repBody) {
					break
				}
				sym := binary.LittleEndian.Uint32(repBody[pos : pos+4])
				if sym == ksLow || sym == ksHigh {
					targetKeycode = minKeycode + byte(kcIdx)
					break
				}
			}
			if targetKeycode != 0 {
				break
			}
		}
	}
	if targetKeycode == 0 {
		_ = conn.Close()
		return nil, fmt.Errorf("X11 keycode not found for %q", spec.Key)
	}

	// 3. GrabKey (opcode 33) on RootWindow across Lock/NumLock combinations.
	baseMods := x11Modifiers(spec)
	for _, extra := range []uint16{0, x11LockMask, x11Mod2Mask, x11LockMask | x11Mod2Mask} {
		var grab [16]byte
		grab[0] = x11OpGrabKey
		grab[1] = 0
		binary.LittleEndian.PutUint16(grab[2:4], 4)
		binary.LittleEndian.PutUint32(grab[4:8], rootWindow)
		binary.LittleEndian.PutUint16(grab[8:10], baseMods|extra)
		grab[10] = targetKeycode
		grab[11] = x11GrabModeAsync
		grab[12] = x11GrabModeAsync
		if _, err := conn.Write(grab[:]); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	_ = conn.SetDeadline(time.Time{})

	h := &x11Handle{
		spec:       spec,
		conn:       conn,
		rootWindow: rootWindow,
		keycode:    targetKeycode,
		baseMods:   baseMods,
	}
	go func() {
		var pkt [32]byte
		for {
			if _, err := io.ReadFull(conn, pkt[:]); err != nil {
				return
			}
			code := pkt[0] & 0x7f
			if code == 0 {
				continue
			}
			if code == x11EventKeyPress && pkt[1] == targetKeycode && onTrigger != nil {
				onTrigger()
			}
		}
	}()
	return h, nil
}
