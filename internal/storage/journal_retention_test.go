package storage

import (
	"go.etcd.io/bbolt"
	"testing"
	"time"
)

func TestPruneJournalHistorySeparateBudgets(t *testing.T) {
	m, closeDB := setupTestStorageForActivity(t)
	defer closeDB()
	now := time.Now()
	buckets := []string{ActivityRecordsBucket, "server_a_tool_calls", "server_b_tool_calls", "upstreams"}
	if err := m.db.db.Update(func(tx *bbolt.Tx) error {
		for i, name := range buckets {
			b, err := tx.CreateBucketIfNotExists([]byte(name))
			if err != nil {
				return err
			}
			if err := b.Put(activityKey(now.Add(-time.Duration(i)*time.Hour), "recent"), make([]byte, 64)); err != nil {
				return err
			}
			if err := b.Put(activityKey(now.Add(-8*24*time.Hour), "old"), make([]byte, 64)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	removed, err := m.PruneJournalHistory(now.Add(-7*24*time.Hour), 100)
	if err != nil || removed != [2]int{1, 3} {
		t.Fatalf("removed=%v, err=%v", removed, err)
	}
	if err := m.db.db.View(func(tx *bbolt.Tx) error {
		for i, want := range []int{1, 1, 0, 2} {
			if got := tx.Bucket([]byte(buckets[i])).Stats().KeyN; got != want {
				t.Errorf("%s: %d keys, want %d", buckets[i], got, want)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
