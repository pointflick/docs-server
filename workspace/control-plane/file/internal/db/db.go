// Package db BoltDB-backed persistence for the control-plane (docs/13).
//
// Single-writer embedded store on a PVC mount: the leader pod opens the
// file (bbolt's exclusive file lock makes a second opener fail fast),
// the standby opens it only after promotion. Buckets:
//
//	workloads        "<kind>/<id>"  -> JSON workload (incl. id_pub)
//	enroll_devices   "<edv_id>"     -> JSON enrollment device
//	enroll_sources   "<edv_id>"     -> source string (simulator|paired|manual)
//	enrollments      "<enr_id>"     -> JSON enrollment
//	leases           "<ring_id>"   -> JSON lease (incl. ir_key, counter reserve)
//	meta             "next_ids"     -> JSON map kind->next id
//	command_results  "<ses>|<seq>"  -> JSON result frame
//
// Values are JSON (model tags) except workloads, which use a shadow
// struct because WireWorkload hides id_pub (`json:"-"`) while storage
// must keep it. All writes are single Bolt transactions; reads are
// views. A raw copy of the live file is NOT a backup — use BackupTo
// (online snapshot) for shipped copies (docs/13 failure modes).
package db

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/pointflick/control-plane/internal/model"

	bolt "go.etcd.io/bbolt"
)

// Store is the persistence seam the control-plane writes through.
// A nil Store in the core means in-memory only (workshop/tests).
type Store interface {
	SaveWorkload(w *model.Workload) error
	LoadWorkloads() ([]*model.Workload, error)
	DeleteWorkload(kind string, id int) error

	SaveEnrollDevice(d *model.EnrollDevice) error
	LoadEnrollDevices() ([]*model.EnrollDevice, error)

	SaveEnrollment(e *model.Enrollment) error
	LoadEnrollments() ([]*model.Enrollment, error)

	SaveLease(l *model.Lease) error
	LoadLeases() ([]*model.Lease, error)
	DeleteLease(ringID int) error

	GetMeta(key string) ([]byte, bool, error)
	SetMeta(key string, value []byte) error

	SaveCommandResult(sessionID string, seq int, frame model.CommandResultFrame) error
	LoadCommandResults() (map[string]model.CommandResultFrame, error)

	Close() error
}

var buckets = []string{"workloads", "enroll_devices", "enroll_sources", "enrollments",
	"leases", "meta", "command_results"}

// DB is a bbolt-backed Store.
type DB struct {
	conn *bolt.DB
	path string
}

var _ Store = (*DB)(nil)

// Open creates/opens the BoltDB file at path (parent dirs created).
// Opening a file another process holds fails after the timeout (5 s):
// that is the single-writer fence — only the leader may open it.
func Open(path string) (*DB, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}
	conn, err := bolt.Open(path, 0o640, &bolt.Options{Timeout: 5_000_000_000})
	if err != nil {
		return nil, fmt.Errorf("open boltdb %s: %w", path, err)
	}
	db := &DB{conn: conn, path: path}
	err = conn.Update(func(tx *bolt.Tx) error {
		for _, name := range buckets {
			if _, err := tx.CreateBucketIfNotExists([]byte(name)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("init buckets: %w", err)
	}
	return db, nil
}

// Path returns the backing file path.
func (d *DB) Path() string { return d.path }

// Close releases the file lock.
func (d *DB) Close() error { return d.conn.Close() }

// BackupTo streams a consistent online snapshot to w (docs/13 DR):
// the writer keeps serving; the copy is transaction-consistent.
func (d *DB) BackupTo(w interface{ Write([]byte) (int, error) }) error {
	return d.conn.View(func(tx *bolt.Tx) error {
		_, err := tx.WriteTo(w)
		return err
	})
}

// --- workloads ---------------------------------------------------------------

type storedWorkload struct {
	model.Workload
	StoredIDPub string `json:"id_pub"`
}

func encodeWorkload(w *model.Workload) ([]byte, error) {
	return json.Marshal(storedWorkload{Workload: *w, StoredIDPub: w.IDPub})
}

func decodeWorkload(b []byte) (*model.Workload, error) {
	var sw storedWorkload
	if err := json.Unmarshal(b, &sw); err != nil {
		return nil, err
	}
	sw.IDPub = sw.StoredIDPub
	return &sw.Workload, nil
}

func workloadKey(kind string, id int) string { return model.WorkloadKey(kind, id) }

func (d *DB) SaveWorkload(w *model.Workload) error {
	b, err := encodeWorkload(w)
	if err != nil {
		return err
	}
	return d.conn.Update(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("workloads")).Put([]byte(workloadKey(w.Kind, w.ID)), b)
	})
}

func (d *DB) LoadWorkloads() ([]*model.Workload, error) {
	out := []*model.Workload{}
	err := d.conn.View(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("workloads")).ForEach(func(_, v []byte) error {
			w, err := decodeWorkload(v)
			if err != nil {
				return err
			}
			out = append(out, w)
			return nil
		})
	})
	return out, err
}

func (d *DB) DeleteWorkload(kind string, id int) error {
	return d.conn.Update(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("workloads")).Delete([]byte(workloadKey(kind, id)))
	})
}

// --- enroll devices ------------------------------------------------------------

func (d *DB) SaveEnrollDevice(dev *model.EnrollDevice) error {
	// The source lives under its own key in enroll_sources (not inside the
	// device JSON) so simulator/paired/manual provenance survives restarts
	// independently of the in-memory simulator registry.
	rec := *dev
	src := rec.Source
	rec.Source = ""
	b, err := json.Marshal(&rec)
	if err != nil {
		return err
	}
	return d.conn.Update(func(tx *bolt.Tx) error {
		if err := tx.Bucket([]byte("enroll_devices")).Put([]byte(dev.ID), b); err != nil {
			return err
		}
		srcBucket := tx.Bucket([]byte("enroll_sources"))
		if src != "" {
			return srcBucket.Put([]byte(dev.ID), []byte(src))
		}
		return srcBucket.Delete([]byte(dev.ID))
	})
}

func (d *DB) LoadEnrollDevices() ([]*model.EnrollDevice, error) {
	out := []*model.EnrollDevice{}
	sources := map[string]string{}
	err := d.conn.View(func(tx *bolt.Tx) error {
		if b := tx.Bucket([]byte("enroll_sources")); b != nil {
			if err := b.ForEach(func(k, v []byte) error {
				sources[string(k)] = string(v)
				return nil
			}); err != nil {
				return err
			}
		}
		return tx.Bucket([]byte("enroll_devices")).ForEach(func(_, v []byte) error {
			var dev model.EnrollDevice
			if err := json.Unmarshal(v, &dev); err != nil {
				return err
			}
			// enroll_sources is authoritative when present; legacy records
			// written before the split keep their inline source as fallback.
			if src, ok := sources[dev.ID]; ok {
				dev.Source = src
			}
			out = append(out, &dev)
			return nil
		})
	})
	return out, err
}

// --- enrollments ---------------------------------------------------------------

func (d *DB) SaveEnrollment(e *model.Enrollment) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	return d.conn.Update(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("enrollments")).Put([]byte(e.ID), b)
	})
}

func (d *DB) LoadEnrollments() ([]*model.Enrollment, error) {
	out := []*model.Enrollment{}
	err := d.conn.View(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("enrollments")).ForEach(func(_, v []byte) error {
			var e model.Enrollment
			if err := json.Unmarshal(v, &e); err != nil {
				return err
			}
			out = append(out, &e)
			return nil
		})
	})
	return out, err
}

// --- leases ----------------------------------------------------------------------

func (d *DB) SaveLease(l *model.Lease) error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	return d.conn.Update(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("leases")).Put([]byte(fmt.Sprint(l.RingID)), b)
	})
}

func (d *DB) LoadLeases() ([]*model.Lease, error) {
	out := []*model.Lease{}
	err := d.conn.View(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("leases")).ForEach(func(_, v []byte) error {
			var l model.Lease
			if err := json.Unmarshal(v, &l); err != nil {
				return err
			}
			out = append(out, &l)
			return nil
		})
	})
	return out, err
}

func (d *DB) DeleteLease(ringID int) error {
	return d.conn.Update(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("leases")).Delete([]byte(fmt.Sprint(ringID)))
	})
}

// --- meta --------------------------------------------------------------------------

func (d *DB) GetMeta(key string) ([]byte, bool, error) {
	var val []byte
	err := d.conn.View(func(tx *bolt.Tx) error {
		val = tx.Bucket([]byte("meta")).Get([]byte(key))
		return nil
	})
	if err != nil || val == nil {
		return nil, false, err
	}
	return append([]byte(nil), val...), true, nil
}

func (d *DB) SetMeta(key string, value []byte) error {
	return d.conn.Update(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("meta")).Put([]byte(key), value)
	})
}

// --- command results -----------------------------------------------------------------

func commandKey(sessionID string, seq int) string {
	return model.CommandKey(sessionID, seq)
}

func (d *DB) SaveCommandResult(sessionID string, seq int, frame model.CommandResultFrame) error {
	b, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	return d.conn.Update(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("command_results")).Put([]byte(commandKey(sessionID, seq)), b)
	})
}

func (d *DB) LoadCommandResults() (map[string]model.CommandResultFrame, error) {
	out := map[string]model.CommandResultFrame{}
	err := d.conn.View(func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("command_results")).ForEach(func(k, v []byte) error {
			var frame model.CommandResultFrame
			if err := json.Unmarshal(v, &frame); err != nil {
				return err
			}
			out[string(k)] = frame
			return nil
		})
	})
	return out, err
}
