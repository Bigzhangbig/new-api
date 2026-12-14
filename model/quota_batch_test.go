package model

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openBatchDB(t *testing.T, path string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	return db
}

func batchFixture(t *testing.T) (*gorm.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "batch.db")
	db := openBatchDB(t, path)
	require.NoError(t, db.AutoMigrate(&User{}, &Token{}, &Channel{}, &quotaBatchJournal{}))
	require.NoError(t, db.Create(&User{Id: 1, Username: "fixture", Quota: 100}).Error)
	require.NoError(t, db.Create(&Token{Id: 2, UserId: 1, RemainQuota: 100, Key: "fixture"}).Error)
	require.NoError(t, db.Create(&Channel{Id: 3, Key: "fixture"}).Error)
	return db, path
}

func recordBatchUsage(q *quotaBatchQueue, n int) {
	q.add(BatchUpdateTypeTokenQuota, 2, -n, 0)
	q.add(BatchUpdateTypeChannelUsedQuota, 3, n, 0)
	q.add(BatchUpdateTypeUserQuota, 1, -n, 0)
	q.add(BatchUpdateTypeUsedQuota, 1, n, 1)
}

func checkBatchBalances(t *testing.T, db *gorm.DB, used, requests int) {
	t.Helper()
	var u User
	var token Token
	var c Channel
	require.NoError(t, db.First(&u, 1).Error)
	require.NoError(t, db.First(&token, 2).Error)
	require.NoError(t, db.First(&c, 3).Error)
	assert.Equal(t, 100-used, u.Quota)
	assert.Equal(t, used, u.UsedQuota)
	assert.Equal(t, requests, u.RequestCount)
	assert.Equal(t, 100-used, token.RemainQuota)
	assert.Equal(t, used, token.UsedQuota)
	assert.Equal(t, int64(used), c.UsedQuota)
}

func TestQuotaBatchJournalRejectAndLaterIncrements(t *testing.T) {
	db, _ := batchFixture(t)
	var q quotaBatchQueue
	recordBatchUsage(&q, 7)
	require.NoError(t, db.Exec("CREATE TRIGGER reject_batch BEFORE INSERT ON quota_batch_journals BEGIN SELECT RAISE(ABORT, 'reject'); END").Error)
	require.Error(t, q.flush(db))
	checkBatchBalances(t, db, 0, 0)
	recordBatchUsage(&q, 5)
	require.NoError(t, db.Exec("DROP TRIGGER reject_batch").Error)
	require.NoError(t, q.flush(db))
	require.NoError(t, q.flush(db))
	checkBatchBalances(t, db, 12, 2)
}

func TestQuotaBatchRollbackAndReplayAfterReopen(t *testing.T) {
	db, path := batchFixture(t)
	var q quotaBatchQueue
	recordBatchUsage(&q, 9)
	require.NoError(t, db.Exec("CREATE TRIGGER reject_user BEFORE UPDATE ON users BEGIN SELECT RAISE(ABORT, 'reject'); END").Error)
	require.Error(t, q.flush(db))
	checkBatchBalances(t, db, 0, 0)
	pool, err := db.DB()
	require.NoError(t, err)
	require.NoError(t, pool.Close())
	reopened := openBatchDB(t, path)
	require.NoError(t, reopened.Exec("DROP TRIGGER reject_user").Error)
	var fresh quotaBatchQueue
	require.NoError(t, fresh.flush(reopened))
	require.NoError(t, fresh.flush(reopened))
	checkBatchBalances(t, reopened, 9, 1)
}

func TestQuotaBatchMissingRowBlocksPartialCharge(t *testing.T) {
	db, _ := batchFixture(t)
	require.NoError(t, db.Delete(&Channel{}, 3).Error)
	var q quotaBatchQueue
	recordBatchUsage(&q, 8)
	require.Error(t, q.flush(db))
	require.NoError(t, db.Create(&Channel{Id: 3, Key: "fixture"}).Error)
	checkBatchBalances(t, db, 0, 0)
	require.NoError(t, q.flush(db))
	checkBatchBalances(t, db, 8, 1)
}

func TestQuotaBatchConcurrentAddDuringFlush(t *testing.T) {
	db, _ := batchFixture(t)
	var q quotaBatchQueue
	recordBatchUsage(&q, 11)
	during := make(chan struct{})
	resume := make(chan struct{})
	require.NoError(t, db.Callback().Create().Before("gorm:create").Register("test:pause_insert", func(*gorm.DB) {
		if during != nil {
			close(during)
			<-resume
			during = nil
		}
	}))
	done := make(chan error, 1)
	go func() { done <- q.flush(db) }()
	<-during
	recordBatchUsage(&q, 3)
	close(resume)
	require.NoError(t, <-done)
	checkBatchBalances(t, db, 11, 1)
	require.NoError(t, q.flush(db))
	checkBatchBalances(t, db, 14, 2)
}

// Drop the acknowledgement after SQLite has durably committed, rather than
// simulating a rollback. 1 = journal INSERT; 2 = the balance transaction.
type lostCommitPool struct {
	*sql.DB
	remaining int
}
type lostCommitTx struct {
	*sql.Tx
	lose bool
}

var errLostBatchAck = errors.New("simulated missing commit acknowledgement")

func (p *lostCommitPool) BeginTx(ctx context.Context, opts *sql.TxOptions) (gorm.ConnPool, error) {
	tx, err := p.DB.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	p.remaining--
	return &lostCommitTx{Tx: tx, lose: p.remaining == 0}, nil
}
func (tx *lostCommitTx) Commit() error {
	if err := tx.Tx.Commit(); err != nil {
		return err
	}
	if tx.lose {
		return errLostBatchAck
	}
	return nil
}
func TestQuotaBatchLostCommitAcknowledgement(t *testing.T) {
	for _, test := range []struct {
		name   string
		commit int
	}{{"journal", 1}, {"balances", 2}} {
		t.Run(test.name, func(t *testing.T) {
			db, _ := batchFixture(t)
			pool, err := db.DB()
			require.NoError(t, err)
			unreliable := db.Session(&gorm.Session{NewDB: true, Context: context.Background()})
			unreliable.Statement.ConnPool = &lostCommitPool{DB: pool, remaining: test.commit}
			var q, peer quotaBatchQueue
			recordBatchUsage(&q, 4)
			require.ErrorIs(t, q.flush(unreliable), errLostBatchAck)
			if test.commit == 1 {
				checkBatchBalances(t, db, 0, 0)
			} else {
				checkBatchBalances(t, db, 4, 1)
			}
			// A second worker can discover the committed insert before the first retries.
			require.NoError(t, peer.flush(db))
			checkBatchBalances(t, db, 4, 1)
			require.NoError(t, q.flush(db))
			checkBatchBalances(t, db, 4, 1)
		})
	}
}

func TestQuotaBatchCompetingSnapshotsApplyOnce(t *testing.T) {
	db, _ := batchFixture(t)
	var q quotaBatchQueue
	recordBatchUsage(&q, 5)
	require.NoError(t, q.persist(db))
	var snapshot quotaBatchJournal
	require.NoError(t, db.First(&snapshot).Error)
	require.NoError(t, snapshot.apply(db))
	require.NoError(t, snapshot.apply(db))
	checkBatchBalances(t, db, 5, 1)
}

func TestQuotaBatchQuarantinesCorruptionWithoutBlockingBacklog(t *testing.T) {
	db, _ := batchFixture(t)
	var q quotaBatchQueue
	recordBatchUsage(&q, 3)
	require.NoError(t, q.persist(db))
	var damaged quotaBatchJournal
	require.NoError(t, db.First(&damaged).Error)
	originalPayload := damaged.Payload
	require.NoError(t, db.Model(&damaged).Update("payload", "{}").Error)
	// Span multiple journal pages. One corrupt batch must neither partially
	// charge nor hide healthy work on a later page.
	for i := 0; i < 17; i++ {
		recordBatchUsage(&q, 1)
		require.NoError(t, q.persist(db))
	}
	require.Error(t, q.flush(db))
	checkBatchBalances(t, db, 17, 17)
	require.Error(t, q.flush(db))
	checkBatchBalances(t, db, 17, 17)
	require.NoError(t, db.Model(&damaged).Update("payload", originalPayload).Error)
	require.NoError(t, q.flush(db))
	checkBatchBalances(t, db, 20, 18)
}
