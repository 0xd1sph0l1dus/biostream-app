package store

import (
	"context"
	"fmt"

	"github.com/biostream/biostream/pkg/domain"
	"github.com/jackc/pgx/v5"
)

const shardColumns = `id, sample_id, idx, status, byte_start, byte_end, read_start, read_end,
	total_reads, done_reads, mapped_reads, result_key, attempt, error, created_at, updated_at`

// ShardRepo persists shards.
type ShardRepo struct{ db *DB }

// NewShardRepo builds a shard repository.
func NewShardRepo(db *DB) *ShardRepo { return &ShardRepo{db: db} }

// BulkCreate inserts all shards of a sample in one batch (idempotent).
func (r *ShardRepo) BulkCreate(ctx context.Context, shards []domain.Shard) error {
	batch := &pgx.Batch{}
	for _, s := range shards {
		batch.Queue(`
			INSERT INTO shards (id, sample_id, idx, status, byte_start, byte_end, read_start, read_end,
				total_reads, done_reads, mapped_reads, result_key, attempt, error, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,0,0,'',0,'', now(), now())
			ON CONFLICT (sample_id, idx) DO NOTHING`,
			s.ID, s.SampleID, s.Index, string(domain.ShardPending),
			s.ByteStart, s.ByteEnd, s.ReadStart, s.ReadEnd, s.TotalReads)
	}
	br := r.db.pool.SendBatch(ctx, batch)
	defer br.Close()
	for range shards {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("bulk create shards: %w", err)
		}
	}
	return nil
}

// ListBySample returns all shards of a sample ordered by index.
func (r *ShardRepo) ListBySample(ctx context.Context, sampleID string) ([]domain.Shard, error) {
	rows, err := r.db.pool.Query(ctx, `SELECT `+shardColumns+` FROM shards WHERE sample_id=$1 ORDER BY idx`, sampleID)
	if err != nil {
		return nil, fmt.Errorf("list shards: %w", err)
	}
	defer rows.Close()

	var out []domain.Shard
	for rows.Next() {
		var s domain.Shard
		var status string
		if err := rows.Scan(&s.ID, &s.SampleID, &s.Index, &status, &s.ByteStart, &s.ByteEnd,
			&s.ReadStart, &s.ReadEnd, &s.TotalReads, &s.DoneReads, &s.MappedReads,
			&s.ResultKey, &s.Attempt, &s.Error, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan shard: %w", err)
		}
		s.Status = domain.ShardStatus(status)
		out = append(out, s)
	}
	return out, rows.Err()
}

// UpdateProgress records best-effort progress reported by a running worker.
func (r *ShardRepo) UpdateProgress(ctx context.Context, sampleID string, index int, doneReads int64) error {
	_, err := r.db.pool.Exec(ctx, `
		UPDATE shards
		SET done_reads=$3,
		    status=CASE WHEN status=$4 THEN $5 ELSE status END,
		    updated_at=now()
		WHERE sample_id=$1 AND idx=$2 AND status NOT IN ($6, $7)`,
		sampleID, index, doneReads,
		string(domain.ShardPending), string(domain.ShardRunning),
		string(domain.ShardCompleted), string(domain.ShardFailed))
	if err != nil {
		return fmt.Errorf("update shard progress: %w", err)
	}
	return nil
}

// MarkCompleted records a successful shard result.
func (r *ShardRepo) MarkCompleted(ctx context.Context, sampleID string, index int, resultKey string, totalReads, mappedReads int64) error {
	_, err := r.db.pool.Exec(ctx, `
		UPDATE shards
		SET status=$3, result_key=$4, total_reads=$5, done_reads=$5, mapped_reads=$6, updated_at=now()
		WHERE sample_id=$1 AND idx=$2`,
		sampleID, index, string(domain.ShardCompleted), resultKey, totalReads, mappedReads)
	if err != nil {
		return fmt.Errorf("mark shard completed: %w", err)
	}
	return nil
}

// MarkFailed records a shard failure and bumps the attempt counter.
func (r *ShardRepo) MarkFailed(ctx context.Context, sampleID string, index int, reason string) error {
	_, err := r.db.pool.Exec(ctx, `
		UPDATE shards SET status=$3, error=$4, attempt=attempt+1, updated_at=now()
		WHERE sample_id=$1 AND idx=$2`,
		sampleID, index, string(domain.ShardFailed), reason)
	if err != nil {
		return fmt.Errorf("mark shard failed: %w", err)
	}
	return nil
}
