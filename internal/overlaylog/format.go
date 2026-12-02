package overlaylog

import (
	"encoding/binary"
	"hash/crc32"
	"io"
)

var order = binary.LittleEndian
var crcTable = crc32.MakeTable(crc32.Castagnoli)
var magic = [8]byte{'V', 'P', 'O', 'L', 'O', 'G', '\r', '\n'}

const version uint32 = 1
const headerFixed = 96 // magic, version, path length, size, mtime, head, tail
const framePrefix = 12 // uint64 payload length, uint32 CRC32C(length || payload)
const recordFixed = 17 // uint8 op, int64 start, int64 end

func encodeHeader(fp Fingerprint) ([]byte, error) {
	if fp.Size < 0 || len(fp.Path) > maxPathBytes {
		return nil, ErrInvalidHeader
	}
	b := make([]byte, headerFixed+len(fp.Path)+4)
	copy(b, magic[:])
	order.PutUint32(b[8:], version)
	order.PutUint32(b[12:], uint32(len(fp.Path)))
	order.PutUint64(b[16:], uint64(fp.Size))
	order.PutUint64(b[24:], uint64(fp.ModTime))
	copy(b[32:], fp.Head[:])
	copy(b[64:], fp.Tail[:])
	copy(b[96:], fp.Path)
	order.PutUint32(b[len(b)-4:], crc32.Checksum(b[:len(b)-4], crcTable))
	return b, nil
}

func readHeader(r io.Reader) (Fingerprint, error) {
	var fixed [headerFixed]byte
	if _, err := io.ReadFull(r, fixed[:]); err != nil {
		return Fingerprint{}, err
	}
	if string(fixed[:8]) != string(magic[:]) {
		return Fingerprint{}, ErrInvalidHeader
	}
	if order.Uint32(fixed[8:]) != version {
		return Fingerprint{}, ErrVersion
	}
	n := order.Uint32(fixed[12:])
	if n > maxPathBytes {
		return Fingerprint{}, ErrInvalidHeader
	}
	tail := make([]byte, int(n)+4)
	if _, err := io.ReadFull(r, tail); err != nil {
		return Fingerprint{}, err
	}
	h := crc32.New(crcTable)
	h.Write(fixed[:])
	h.Write(tail[:n])
	if h.Sum32() != order.Uint32(tail[n:]) {
		return Fingerprint{}, ErrInvalidHeader
	}
	fp := Fingerprint{Path: string(tail[:n]), Size: int64(order.Uint64(fixed[16:])), ModTime: int64(order.Uint64(fixed[24:]))}
	copy(fp.Head[:], fixed[32:64])
	copy(fp.Tail[:], fixed[64:96])
	if fp.Size < 0 {
		return Fingerprint{}, ErrInvalidHeader
	}
	return fp, nil
}

func validRecord(rec Record) error {
	if len(rec.Data) > MaxDataBytes {
		return ErrLogTooLarge
	}
	switch rec.Op {
	case Replace:
		if rec.Start < 0 || rec.End < rec.Start {
			return ErrInvalidRecord
		}
	case Undo, Redo, Save:
		if rec.Start != 0 || rec.End != 0 || len(rec.Data) != 0 {
			return ErrInvalidRecord
		}
	default:
		return ErrInvalidRecord
	}
	return nil
}
