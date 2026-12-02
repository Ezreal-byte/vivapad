package overlaylog

import (
	"bufio"
	"errors"
	"hash/crc32"
	"io"
	"os"
)

// Replay streams a closed/quiescent journal without consulting its lock. It
// returns only the CRC-verified prefix and never resynchronizes after damage.
// Memory is bounded by MaxLogBytes of data plus MaxRecords record descriptors;
// malformed lengths are checked against the remaining file BEFORE allocation.
// An incomplete header is a normal crash prefix with no recoverable edits.
func Replay(path string, current Fingerprint) (*Recovered, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, ErrInvalidHeader
	}
	if info.Size() > MaxLogBytes {
		return nil, ErrLogTooLarge
	}
	limited := &io.LimitedReader{R: f, N: info.Size()}
	r := bufio.NewReaderSize(limited, 64<<10)
	out := &Recovered{}
	truncated := func() (*Recovered, error) { out.Truncated = true; out.Dropped = 1; return out, nil }
	fp, err := readHeader(r)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return truncated()
	}
	if err != nil {
		return nil, err
	}
	if fp != current {
		return nil, ErrBaseChanged
	}
	remaining := info.Size() - int64(headerFixed+len(fp.Path)+4)
	for remaining > 0 {
		if len(out.Records) >= MaxRecords {
			return nil, ErrLogTooLarge
		}
		var prefix [framePrefix]byte
		if _, err = io.ReadFull(r, prefix[:]); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				return truncated()
			}
			return nil, err
		}
		remaining -= framePrefix
		length := order.Uint64(prefix[:8])
		if length > MaxDataBytes+recordFixed {
			return nil, ErrLogTooLarge
		}
		if length < recordFixed || int64(length) > remaining {
			return truncated()
		}
		var fixed [recordFixed]byte
		if _, err = io.ReadFull(r, fixed[:]); err != nil {
			return nil, err
		}
		rec := Record{Op: Op(fixed[0]), Start: int64(order.Uint64(fixed[1:])), End: int64(order.Uint64(fixed[9:]))}
		rec.Data = make([]byte, int(length)-recordFixed)
		if _, err = io.ReadFull(r, rec.Data); err != nil {
			return nil, err
		}
		crc := crc32.New(crcTable)
		crc.Write(prefix[:8])
		crc.Write(fixed[:])
		crc.Write(rec.Data)
		if crc.Sum32() != order.Uint32(prefix[8:]) || validRecord(rec) != nil {
			return truncated()
		}
		if rec.Op == Save {
			out.Records = nil
			if remaining != int64(length) {
				return truncated()
			}
			return out, nil
		}
		out.Records = append(out.Records, rec)
		remaining -= int64(length)
	}
	return out, nil
}
