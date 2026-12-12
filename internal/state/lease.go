package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

var ErrLeaseHeld = errors.New("another process holds the lease")

// Lease is a kernel-owned, non-expiring process lease. Its file stays in place:
// unlinking a live flock target would allow two owners to lock different inodes.
// Process exit releases the lock even when no deferred cleanup can run.
type Lease struct{ file *os.File }

func TryLease(name string) (*Lease, error) {
	return TryLeaseIn(filepath.Dir(WorkflowPath("lease-"+name+".lock")), name)
}

// TryLeaseIn keeps a fixed family of lease anchors with its managed data.
func TryLeaseIn(dir, name string) (*Lease, error) {
	if name == "" || filepath.Base(name) != name || strings.Contains(name, "..") {
		return nil, fmt.Errorf("invalid lease name")
	}
	if !IsManagedPath(dir) {
		return nil, fmt.Errorf("lease directory is outside managed storage")
	}
	if err := MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := OpenFile(filepath.Join(dir, "lease-"+name+".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, ErrLeaseHeld
		}
		return nil, err
	}
	return &Lease{file: f}, nil
}

const (
	withLeaseDefaultWait = 2 * time.Second
	withLeaseRetryStep   = 10 * time.Millisecond
)

// WithLease acquires the named managed lease (retrying brief ErrLeaseHeld
// contention up to a bounded deadline), runs fn, and releases the lease.
func WithLease(name string, fn func() error) error {
	deadline := time.Now().Add(withLeaseDefaultWait)
	for {
		lease, err := TryLease(name)
		if err == nil {
			defer lease.Close()
			return fn()
		}
		if !errors.Is(err, ErrLeaseHeld) || !time.Now().Before(deadline) {
			return err
		}
		time.Sleep(withLeaseRetryStep)
	}
}

func (l *Lease) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	f := l.file
	l.file = nil
	return f.Close()
}
