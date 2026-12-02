package overlaylog

import (
	"bufio"
	"crypto/rand"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Writer serializes disk access but cannot infer edit order from concurrent
// callers. Submit records in Overlay operation order from one worker. The
// stable .lock inodes are never unlinked: removal creates a split-lock race.
// The OS releases its advisory lock on process death; stale pid/start metadata
// is diagnostic only and is replaced on acquisition, never trusted for liveness.
type Writer struct {
	mu                    sync.Mutex
	path                  string
	file, lock, baseLock  *os.File
	baseLockPath          string
	buffer                *bufio.Writer
	policy                SyncPolicy
	every, pending, count int
	size                  int64
	failure               error
	owner                 string
	deferredHeader        []byte
	basePath              string
}

func Open(path string, fp Fingerprint) (*Writer, error) {
	return OpenWithPolicy(path, fp, EveryRecord, 1)
}

// OpenWithPolicy rebuilds the log while holding its exclusive kernel lock.
// every must be positive for EveryN. Existing logs must be replayed BEFORE Open.
// Rebuild uses truncate after acquisition, never rename over open Windows
// handles. A crash in the header write leaves an empty recoverable prefix.
func OpenWithPolicy(path string, fp Fingerprint, policy SyncPolicy, every int) (*Writer, error) {
	w, _, err := openWriter(path, fp, policy, every, "truncate")
	return w, err
}

func openWriter(path string, fp Fingerprint, policy SyncPolicy, every int, mode string) (*Writer, *Recovered, error) {
	if policy > OnClose || policy == EveryN && every <= 0 {
		return nil, nil, fmt.Errorf("invalid sync policy")
	}
	if path == "" {
		return nil, nil, fmt.Errorf("empty overlay journal path")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, err
	}
	header, err := encodeHeader(fp)
	if err != nil {
		return nil, nil, err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, nil, err
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, nil, err
	}
	if err = lockFile(lock); err != nil {
		lock.Close()
		return nil, nil, err
	}
	baseLockPath := LogPath(filepath.Dir(path), fp.Path) + ".lock"
	var baseLock *os.File
	fail := func(e error) (*Writer, *Recovered, error) {
		if baseLock != nil {
			baseLock.Close()
		}
		lock.Close()
		return nil, nil, e
	}
	// Also lock the base key, so alternate log filenames in the caller's
	// recovery directory cannot create competing writers for the same base.
	if baseLockPath != path+".lock" {
		baseLock, err = os.OpenFile(baseLockPath, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return fail(err)
		}
		if err = lockFile(baseLock); err != nil {
			return fail(err)
		}
	}
	// The held OS lock, not the timestamp or pid, decides stale ownership.
	if err = lock.Truncate(0); err != nil {
		return fail(err)
	}
	token := make([]byte, 16)
	if _, err = rand.Read(token); err != nil {
		return fail(err)
	}
	owner := fmt.Sprintf("pid=%d\nstart_ns=%d\ntoken=%x\n", os.Getpid(), time.Now().UnixNano(), token)
	if _, err = io.WriteString(lock, owner); err != nil {
		return fail(err)
	}
	var recovered *Recovered
	if mode == "resume" {
		actual, e := ReadHeader(path)
		if e != nil {
			return fail(e)
		}
		if actual != fp {
			return fail(ErrBaseChanged)
		}
		recovered, err = Replay(path, fp)
		if err != nil {
			return fail(err)
		}
	}
	if mode == "discard" {
		actual, e := ReadHeader(path)
		if e != nil && fp != (Fingerprint{}) {
			return fail(e)
		}
		if e == nil && actual != fp {
			return fail(ErrBaseChanged)
		}
		return &Writer{path: path, lock: lock, baseLock: baseLock, baseLockPath: baseLockPath, owner: owner, basePath: fp.Path}, nil, nil
	}
	flags := os.O_CREATE | os.O_TRUNC | os.O_WRONLY
	if mode == "create" {
		flags = os.O_CREATE | os.O_EXCL | os.O_WRONLY
	}
	if mode == "resume" {
		flags = os.O_WRONLY
	}
	file, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return fail(err)
	}
	w := &Writer{path: path, file: file, lock: lock, buffer: bufio.NewWriterSize(file, 64<<10), policy: policy, every: every, owner: owner, baseLock: baseLock, baseLockPath: baseLockPath, size: int64(len(header)), basePath: fp.Path}
	if mode == "resume" {
		w.count = len(recovered.Records)
		for _, rec := range recovered.Records {
			w.size += int64(framePrefix + recordFixed + len(rec.Data))
		}
		// Only the invalid suffix is removed, under the exclusive lock. All valid
		// frames stay in place, so a crash never destroys the recovered prefix.
		if err = file.Truncate(w.size); err == nil {
			_, err = file.Seek(w.size, io.SeekStart)
		}
		if err == nil {
			err = file.Sync()
		}
	} else if _, err = w.buffer.Write(header); err == nil {
		err = w.flush()
	}
	if err != nil {
		file.Close()
		return fail(err)
	}
	return w, recovered, nil
}

func (w *Writer) flush() error {
	if err := w.buffer.Flush(); err != nil {
		return err
	}
	if err := w.file.Sync(); err != nil {
		return err
	}
	w.pending = 0
	return nil
}

// Append is synchronous; never call it directly from a UI observer. Each frame
// is buffered (prefix + fixed fields + data) and synced once per policy boundary.
// Save is terminal: it closes and removes the journal, rather than appending
// indefinitely after a successful save. An I/O error poisons this writer.
func (w *Writer) Append(rec Record) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.append(rec)
}

func (w *Writer) append(rec Record) error {
	if w.file == nil && w.deferredHeader != nil {
		file, err := os.OpenFile(w.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			w.failure = err
			return err
		}
		w.file = file
		w.buffer = bufio.NewWriterSize(file, 64<<10)
		_, err = w.buffer.Write(w.deferredHeader)
		if err == nil {
			err = w.flush()
		}
		w.deferredHeader = nil
		if err != nil {
			w.failure = err
			return err
		}
	}
	if w.file == nil {
		return os.ErrClosed
	}
	if w.failure != nil {
		return w.failure
	}
	if err := validRecord(rec); err != nil {
		return err
	}
	if rec.Op == Save {
		return w.remove()
	}
	size := int64(framePrefix + recordFixed + len(rec.Data))
	if w.count >= MaxRecords || size > MaxLogBytes-w.size {
		return ErrLogTooLarge
	}
	var prefix [framePrefix]byte
	var fixed [recordFixed]byte
	order.PutUint64(prefix[:8], uint64(recordFixed+len(rec.Data)))
	fixed[0] = byte(rec.Op)
	order.PutUint64(fixed[1:], uint64(rec.Start))
	order.PutUint64(fixed[9:], uint64(rec.End))
	crc := crc32.New(crcTable)
	crc.Write(prefix[:8])
	crc.Write(fixed[:])
	crc.Write(rec.Data)
	order.PutUint32(prefix[8:], crc.Sum32())
	for _, b := range [][]byte{prefix[:], fixed[:], rec.Data} {
		if n, err := w.buffer.Write(b); err != nil {
			w.failure = err
			return err
		} else if n != len(b) {
			w.failure = io.ErrShortWrite
			return w.failure
		}
	}
	w.size += size
	w.count++
	w.pending++
	if w.policy == EveryRecord || w.policy == EveryN && w.pending >= w.every {
		w.failure = w.flush()
	}
	return w.failure
}

func (w *Writer) closeData() error {
	if w.file == nil {
		return w.failure
	}
	err := errors.Join(w.failure, w.flush(), w.file.Close())
	w.file = nil
	w.failure = err
	return err
}
func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	err := w.closeData()
	w.deferredHeader = nil
	if w.lock != nil {
		err = errors.Join(err, w.lock.Close())
		w.lock = nil
	}
	if w.baseLock != nil {
		err = errors.Join(err, w.baseLock.Close())
		w.baseLock = nil
	}
	return err
}

// Remove closes all data handles before deleting, while retaining the lock
// until deletion completes. After Close, Remove reacquires the locks and
// checks its generation token, so it cannot delete a newer writer's journal.
// A missing journal is already removed.
func (w *Writer) Remove() error { w.mu.Lock(); defer w.mu.Unlock(); return w.remove() }
func (w *Writer) remove() error {
	w.deferredHeader = nil
	if w.lock == nil {
		lock, err := os.OpenFile(w.path+".lock", os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return err
		}
		if err = lockFile(lock); err != nil {
			lock.Close()
			return err
		}
		metadata, err := io.ReadAll(io.LimitReader(lock, 4096))
		if err != nil {
			lock.Close()
			return err
		}
		if string(metadata) != w.owner {
			lock.Close()
			return ErrLocked
		}
		if w.baseLockPath != w.path+".lock" {
			baseLock, err := os.OpenFile(w.baseLockPath, os.O_CREATE|os.O_RDWR, 0600)
			if err != nil {
				lock.Close()
				return err
			}
			if err = lockFile(baseLock); err != nil {
				baseLock.Close()
				lock.Close()
				return err
			}
			w.baseLock = baseLock
		}
		w.lock = lock
	}
	err := w.closeData()
	removeErr := os.Remove(w.path)
	if errors.Is(removeErr, os.ErrNotExist) {
		removeErr = nil
	}
	err = errors.Join(err, removeErr, w.lock.Close())
	w.lock = nil
	if w.baseLock != nil {
		err = errors.Join(err, w.baseLock.Close())
		w.baseLock = nil
	}
	return err
}
