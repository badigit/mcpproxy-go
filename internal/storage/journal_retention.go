package storage

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"time"

	"go.etcd.io/bbolt"
)

// PruneJournalHistory keeps recent entries within a separate payload budget for each journal.
func (m *Manager) PruneJournalHistory(cutoff time.Time, maxBytes int64) ([2]int, error) {
	var removed [2]int
	type entry struct {
		bucket    *bbolt.Bucket
		key       []byte
		timestamp int64
		size      int64
	}
	err := m.db.db.Update(func(tx *bbolt.Tx) error {
		var journals [2][]entry
		if err := tx.ForEach(func(name []byte, bucket *bbolt.Bucket) error {
			journal := 0
			if string(name) != ActivityRecordsBucket {
				if !bytes.HasPrefix(name, []byte("server_")) || !bytes.HasSuffix(name, []byte("_tool_calls")) {
					return nil
				}
				journal = 1
			}
			return bucket.ForEach(func(key, value []byte) error {
				prefix, _, ok := bytes.Cut(key, []byte("_"))
				ts, err := strconv.ParseInt(string(prefix), 10, 64)
				if !ok || err != nil || value == nil {
					return fmt.Errorf("invalid journal entry in %q", name)
				}
				journals[journal] = append(journals[journal], entry{bucket, bytes.Clone(key), ts, int64(len(key) + len(value))})
				return nil
			})
		}); err != nil {
			return err
		}
		for journal, entries := range journals {
			sort.SliceStable(entries, func(i, j int) bool { return entries[i].timestamp > entries[j].timestamp })
			remaining := maxBytes
			for _, e := range entries {
				if e.timestamp >= cutoff.UnixNano() && e.size <= remaining {
					remaining -= e.size
					continue
				}
				if err := e.bucket.Delete(e.key); err != nil {
					return err
				}
				removed[journal]++
			}
		}
		return nil
	})
	return removed, err
}
