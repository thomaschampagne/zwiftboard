// Package zwift holds the Click V2 protocol facts shared by the BLE and
// config layers: GATT UUIDs, button bits, frame decoding and small helpers.
//
// Protocol notes (Click V2):
//   - activation: write "RideOn"+02 03, then 00 08 00, then 00 08 10 (100ms apart);
//     unlocked device echoes "RideOn" on SyncTX, a locked one sends a 0xFF challenge
//   - keepalive: re-send the raw "RideOn" opcode frame every 3s as a LIVENESS
//     probe — a successful write proves the session is up, a failed one detects
//     the disconnect. It does NOT keep a pod awake: on Windows a lone right pod
//     drops ~65s after its last OWN transmission (a button frame) no matter the
//     payload ("RideOn", +02 03, 00 08 10, 00 08 00 all failed identically), so
//     an idle pod is rebooted with a lone 0x18 before its ~65s watchdog strands
//     it asleep for 30-40s (see ble.Session)
//   - button frames: 0x23 + protobuf; field 1 = uint32 bitmap, bit==0 means pressed
//   - LEFT needs a time-limited unlock granted by Zwift's servers: the pod sends a
//     0xFF 03 challenge and the game relays a server-signed reply as
//     ff 04 00 <reply>. ff 04 00 alone does NOT renew it (proven 2026-10-22);
//     it is only the fallback ack that keeps an already-unlocked pod streaming
package zwift

import (
	"strings"

	"tinygo.org/x/bluetooth"
)

const (
	// CompanyID is Zwift's Bluetooth SIG company identifier.
	CompanyID = 0x094A

	// Service UUIDs (Zwift custom service, same suffix for all).
	ServiceUUID = "00000001-19ca-4651-86e5-fa29dcdd09d1"
	AsyncUUID   = "00000002-19ca-4651-86e5-fa29dcdd09d1" // notify: key presses
	SyncRXUUID  = "00000003-19ca-4651-86e5-fa29dcdd09d1" // write: handshake / keepalive
	SyncTXUUID  = "00000004-19ca-4651-86e5-fa29dcdd09d1" // indicate: handshake reply

	// MsgKeyPad is the frame type carrying the button bitmap.
	MsgKeyPad = 0x23

	// Pod device-type bytes (manufacturer data first byte, company 0x094A).
	// The Click V2 is a PAIR and the side is encoded in the advertisement:
	// 0x0B = LEFT pod (the pair's BLE anchor), 0x0A = RIGHT pod.
	PodRightDeviceID = 0x0A
	PodLeftDeviceID  = 0x0B

	// Zwift Ride grips: 0x08 LEFT, 0x07 RIGHT (verified on firmware 1.3.0,
	// 2026-11-30; see docs/zwift-ride.md).
	RideRightDeviceID = 0x07
	RideLeftDeviceID  = 0x08
)

// Pod is one side of the Click V2 pod pair (both are connected; see AGENTS.md).
type Pod int

const (
	PodUnknown Pod = iota
	PodLeft
	PodRight
)

// String names a pod for labels and log messages.
func (p Pod) String() string {
	switch p {
	case PodLeft:
		return "left"
	case PodRight:
		return "right"
	default:
		return "unknown"
	}
}

// PodSide maps a Zwift manufacturer-data device byte to its pod side, so the
// scanner can tell which pod it found without connecting.
func PodSide(id byte) Pod {
	switch id {
	case PodLeftDeviceID, RideLeftDeviceID:
		return PodLeft
	case PodRightDeviceID, RideRightDeviceID:
		return PodRight
	default:
		return PodUnknown
	}
}

// Buttons maps Click V2 button bits to names. Bit == 0 in the frame means
// pressed (the full Zwift Ride layout does not apply).
var Buttons = map[uint32]string{
	0x00001: "LEFT",  // left module, arrow left
	0x00002: "UP",    // left module, arrow up
	0x00004: "RIGHT", // left module, arrow right
	0x00008: "DOWN",  // left module, arrow down
	0x00010: "A",
	0x00020: "B",
	0x00040: "Y",
	0x00080: "Z",
	0x00100: "MIN",  // left module, minus
	0x01000: "PLUS", // right module, plus
}

// LeftButtons and RightButtons are the Click V2's two pods' buttons, in
// table order. The LEFT pod owns the four arrows and MINUS; the RIGHT pod
// owns Y Z A B and PLUS. The split is a protocol fact (it matches the bits
// above), so it lives here and not in the UI.
var (
	LeftButtons  = []string{"LEFT", "UP", "RIGHT", "DOWN", "MIN"}
	RightButtons = []string{"Y", "Z", "A", "B", "PLUS"}
)

// RideButtons maps Zwift Ride grip bits to Zwift's own button names
// (LS1/LS2/LB left, RS1/RS2/RB right). The Click V2 uses the same layout, so
// shared bits sit at the same place under the Ride's labels. Verified on
// firmware 1.3.0 (2026-11-30). Analog paddles (field 3) are not decoded.
var RideButtons = map[uint32]string{
	0x00001: "LEFT",
	0x00002: "UP",
	0x00004: "RIGHT",
	0x00008: "DOWN",
	0x00010: "A",
	0x00020: "B",
	0x00040: "Y",
	0x00080: "Z",
	0x00100: "LS1",
	0x00200: "LS2",
	0x00400: "LB",
	0x00800: "ONOFF_L",
	0x01000: "RS1",
	0x02000: "RS2",
	0x04000: "RB",
	0x08000: "ONOFF_R",
}

// RideLeftButtons are the left grip's buttons, in display order.
var RideLeftButtons = []string{"LEFT", "UP", "RIGHT", "DOWN", "LS1", "LS2", "LB", "ONOFF_L"}

// RideRightButtons are the right grip's buttons: the only Ride buttons a
// profile's single: map may use.
var RideRightButtons = []string{"A", "B", "Y", "Z", "RS1", "RS2", "RB", "ONOFF_R"}

// IsRide reports whether a manufacturer-data device id is a Zwift Ride grip.
func IsRide(id byte) bool {
	return id == RideLeftDeviceID || id == RideRightDeviceID
}

// DeviceID returns the Zwift device id from manufacturer data
// (company 0x094A, first data byte = device ID).
func DeviceID(r bluetooth.ScanResult) (byte, bool) {
	for _, m := range r.ManufacturerData() {
		if m.CompanyID == CompanyID && len(m.Data) > 0 {
			return m.Data[0], true
		}
	}
	return 0, false
}

// IsZwift reports whether a scan result looks like a Zwift controller:
// manufacturer data match or a "zwift…" local name.
func IsZwift(r bluetooth.ScanResult) (deviceID byte, ok bool) {
	id, match := DeviceID(r)
	if match {
		return id, true
	}
	if strings.HasPrefix(strings.ToLower(r.LocalName()), "zwift") {
		return 0, true
	}
	return 0, false
}

// Bitmap extracts protobuf field 1 (varint) = key bitmap from frame payload,
// skipping other fields.
func Bitmap(p []byte) (uint32, bool) {
	for i := 0; i < len(p); {
		tag, n := uvarint(p[i:])
		if n == 0 {
			return 0, false
		}
		i += n
		num, wt := tag>>3, tag&7
		switch wt {
		case 0:
			v, n := uvarint(p[i:])
			if n == 0 {
				return 0, false
			}
			i += n
			if num == 1 {
				return uint32(v), true
			}
		case 1:
			i += 8
		case 2:
			l, n := uvarint(p[i:])
			if n == 0 {
				return 0, false
			}
			i += n + int(l)
		case 5:
			i += 4
		default:
			return 0, false
		}
	}
	return 0, false
}

func uvarint(b []byte) (uint64, int) {
	var x uint64
	for i, c := range b {
		if i == 10 {
			return 0, 0
		}
		x |= uint64(c&0x7f) << (7 * uint(i))
		if c < 0x80 {
			return x, i + 1
		}
	}
	return 0, 0
}

// ShortName is a compact device name for labels.
func ShortName(n string) string {
	if n == "" {
		return "zwift"
	}
	return strings.ReplaceAll(n, " ", "")
}

// Tail is the last 5 chars of a BLE address (86:04) for compact labels.
func Tail(addr string) string {
	if len(addr) > 5 {
		return addr[len(addr)-5:]
	}
	return addr
}
