// Package overlaylog stores bounded, append-only large-file edit journals.
// Version 1 uses little-endian integers. The header is magic "VPOLOG\r\n",
// uint32 version, uint32 path byte length, int64 base size, int64 Unix-ns mtime,
// 32-byte head hash, 32-byte tail hash, path bytes, then CRC32C of that header.
// Frames are uint64 payload length, CRC32C(length bytes || payload), and payload:
// uint8 op, int64 start, int64 end, followed by data bytes. Control records have
// zero offsets and no data. A Save marker is terminal and retires prior edits;
// Writer implements it by closing/removing the file rather than appending it.
//
// It deliberately has no dependency on largefile: callers can restore Records
// through largefile's adapter without introducing an import cycle.
//
// All writers for a base must share the caller's recovery directory and the
// same canonical base path (resolve aliases before LogPath/Open). Exclusion
// covers both the log path and base-path hash within that directory.
//
// All disk operations are synchronous. Call Open/Append/Close/Remove on a
// non-UI worker, and only enqueue from an edit observer. Append buffers each
// frame and flushes it with a single fsync at the selected durability boundary.
// EveryRecord (the default) acknowledges only durable records; other policies
// may lose the last batch on a crash. This does not guarantee power-loss
// durability of directory entries on every filesystem.
package overlaylog

import "errors"

const (
	MaxLogBytes  int64 = 256 << 20
	MaxDataBytes       = 64 << 20
	// MaxRecords matches largefile.MaxPieces; an adapter test guards this contract.
	MaxRecords   = 1_000_000
	maxPathBytes = 32 << 10
)

var (
	ErrBaseChanged     = errors.New("overlay journal base changed")
	ErrLogTooLarge     = errors.New("overlay journal exceeds limits")
	ErrLocked          = errors.New("overlay journal is locked")
	ErrInvalidHeader   = errors.New("invalid overlay journal header")
	ErrVersion         = errors.New("unsupported overlay journal version")
	ErrInvalidRecord   = errors.New("invalid overlay journal record")
	ErrLockUnsupported = errors.New("overlay journal locking unsupported on this platform")
)

type Op uint8

const (
	Replace Op = iota + 1
	Undo
	Redo
	Save
)

type Record struct {
	Op         Op
	Start, End int64
	Data       []byte
}

// Fingerprint intentionally samples only the first and last min(size, 64 KiB)
// bytes (overlapping for small files). Changes outside these samples with the
// same size and mtime CANNOT be detected. It is not a whole-file digest.
type Fingerprint struct {
	Path       string
	Size       int64
	ModTime    int64 // Unix nanoseconds
	Head, Tail [32]byte
}

type Recovered struct {
	Records   []Record
	Truncated bool
	// Dropped is 1 for an unreadable suffix, 0 otherwise. Its record count is
	// unknowable after damaged framing; the suffix is never scanned or skipped.
	Dropped int
}

type SyncPolicy uint8

const (
	EveryRecord SyncPolicy = iota
	EveryN
	OnClose
)
