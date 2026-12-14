package model

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/bytedance/gopkg/util/gopool"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Only created when batch updates are explicitly enabled. Applied rows retain
// their immutable receipt so a lost INSERT or COMMIT response is safe to retry.
type quotaBatchJournal struct {
	ID        string `gorm:"size:32;primaryKey"`
	Digest    string `gorm:"size:64;not null"`
	Payload   string `gorm:"not null"`
	CreatedAt int64
	AppliedAt int64 `gorm:"not null;default:0;index"`
}

type userQuotaChange struct{ Quota, Used, Requests int }
type quotaChanges struct {
	Version  int
	Users    map[int]userQuotaChange
	Tokens   map[int]int
	Channels map[int]int
}

type quotaBatchQueue struct {
	mu          sync.Mutex
	current     *quotaChanges
	flushMu     sync.Mutex
	unconfirmed *quotaBatchJournal
}

var quotaUpdates quotaBatchQueue

func InitBatchUpdater() error {
	if common.BatchUpdateInterval <= 0 {
		return errors.New("batch update interval must be positive")
	}
	if common.IsMasterNode {
		if err := DB.AutoMigrate(&quotaBatchJournal{}); err != nil {
			return err
		}
	}
	// Non-master nodes may not migrate; fail closed if the master hasn't provisioned the table.
	if err := DB.Select("id, digest, payload, created_at, applied_at").Limit(1).Find(&[]quotaBatchJournal{}).Error; err != nil {
		return err
	}
	gopool.Go(func() {
		for {
			if err := quotaUpdates.flush(DB); err != nil {
				common.SysError("batch update pending; retry required: " + err.Error())
			}
			time.Sleep(time.Duration(common.BatchUpdateInterval) * time.Second)
		}
	})
	return nil
}

func addNewRecord(kind, id, delta int) {
	quotaUpdates.add(kind, id, delta, 0)
}

// A usage increment and its associated request count must share one snapshot.
func (q *quotaBatchQueue) add(kind, id, delta, requests int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.current == nil {
		q.current = &quotaChanges{Version: 1, Users: make(map[int]userQuotaChange), Tokens: make(map[int]int), Channels: make(map[int]int)}
	}
	switch kind {
	case BatchUpdateTypeTokenQuota:
		q.current.Tokens[id] += delta
	case BatchUpdateTypeChannelUsedQuota:
		q.current.Channels[id] += delta
	case BatchUpdateTypeUserQuota, BatchUpdateTypeUsedQuota, BatchUpdateTypeRequestCount:
		user := q.current.Users[id]
		switch kind {
		case BatchUpdateTypeUserQuota:
			user.Quota += delta
		case BatchUpdateTypeUsedQuota:
			user.Used += delta
			user.Requests += requests
		case BatchUpdateTypeRequestCount:
			user.Requests += delta
		}
		q.current.Users[id] = user
	default:
		panic("unknown quota batch type")
	}
}

// The hot queue is still in memory until the journal INSERT commits. Never
// hold its mutex during database I/O or merge new deltas into an uncertain ID.
func (q *quotaBatchQueue) persist(db *gorm.DB) error {
	if q.unconfirmed == nil {
		q.mu.Lock()
		if q.current == nil {
			q.mu.Unlock()
			return nil
		}
		raw, err := common.Marshal(q.current)
		if err != nil {
			q.mu.Unlock()
			return err
		}
		q.unconfirmed = &quotaBatchJournal{ID: common.GetUUID(), Digest: fmt.Sprintf("%x", sha256.Sum256(raw)), Payload: string(raw)}
		q.current = nil
		q.mu.Unlock()
	}
	row := *q.unconfirmed
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
		return err
	}
	// An ambiguous commit may have been processed by another replica before retry.
	var receipt quotaBatchJournal
	if err := db.Select("id").Where("id = ? AND digest = ?", row.ID, row.Digest).Take(&receipt).Error; err != nil {
		return err
	}
	q.unconfirmed = nil
	return nil
}

func (q *quotaBatchQueue) flush(db *gorm.DB) error {
	q.flushMu.Lock()
	defer q.flushMu.Unlock()
	// Retry a previous ambiguous journal write before sealing new changes.
	if q.unconfirmed != nil {
		if err := q.persist(db); err != nil {
			return err
		}
	}
	if err := q.persist(db); err != nil {
		return err
	}

	var rows []quotaBatchJournal
	var firstErr error
	scan := db.Where("applied_at = 0").FindInBatches(&rows, 16, func(_ *gorm.DB, _ int) error {
		for _, row := range rows {
			if err := row.apply(db); err != nil && firstErr == nil {
				firstErr = fmt.Errorf("batch %s: %w", row.ID, err)
			}
		}
		return nil
	})
	return errors.Join(firstErr, scan.Error)
}

func (row quotaBatchJournal) apply(db *gorm.DB) error {
	if fmt.Sprintf("%x", sha256.Sum256([]byte(row.Payload))) != row.Digest {
		return errors.New("quota batch checksum mismatch")
	}
	var changes quotaChanges
	if err := common.UnmarshalJsonStr(row.Payload, &changes); err != nil {
		return err
	}
	if changes.Version != 1 || changes.Users == nil || changes.Tokens == nil || changes.Channels == nil {
		return errors.New("invalid quota batch")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		// Claim and counters are in the SAME transaction. Other replicas and
		// retries after a committed-but-unacknowledged transaction cannot reapply.
		claim := tx.Model(&quotaBatchJournal{}).Where("id = ? AND digest = ? AND applied_at = 0", row.ID, row.Digest).
			Updates(map[string]any{"applied_at": common.GetTimestamp(), "payload": ""})
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected == 0 {
			return tx.Select("id").Where("id = ? AND digest = ? AND applied_at <> 0", row.ID, row.Digest).Take(&quotaBatchJournal{}).Error
		}
		for _, id := range slices.Sorted(maps.Keys(changes.Tokens)) {
			delta := changes.Tokens[id]
			if delta == 0 {
				continue
			}
			if err := checkQuotaUpdate(tx.Model(&Token{}).Where("id = ?", id).Updates(map[string]any{
				"remain_quota":  gorm.Expr("remain_quota + ?", delta),
				"used_quota":    gorm.Expr("used_quota - ?", delta),
				"accessed_time": common.GetTimestamp(),
			})); err != nil {
				return fmt.Errorf("token %d: %w", id, err)
			}
		}
		for _, id := range slices.Sorted(maps.Keys(changes.Channels)) {
			delta := changes.Channels[id]
			if delta == 0 {
				continue
			}
			if err := checkQuotaUpdate(tx.Model(&Channel{}).Where("id = ?", id).Update("used_quota", gorm.Expr("used_quota + ?", delta))); err != nil {
				return fmt.Errorf("channel %d: %w", id, err)
			}
		}
		for _, id := range slices.Sorted(maps.Keys(changes.Users)) {
			u := changes.Users[id]
			if u == (userQuotaChange{}) {
				continue
			}
			if err := checkQuotaUpdate(tx.Model(&User{}).Where("id = ?", id).Updates(map[string]any{
				"quota":         gorm.Expr("quota + ?", u.Quota),
				"used_quota":    gorm.Expr("used_quota + ?", u.Used),
				"request_count": gorm.Expr("request_count + ?", u.Requests),
			})); err != nil {
				return fmt.Errorf("user %d: %w", id, err)
			}
		}
		return nil
	})
}

func checkQuotaUpdate(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return fmt.Errorf("expected one quota row, got %d", result.RowsAffected)
	}
	return nil
}
