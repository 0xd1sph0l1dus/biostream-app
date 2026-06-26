package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/biostream/biostream/pkg/domain"
	"github.com/jackc/pgx/v5"
)

const sampleColumns = `id, name, status, input_key, ref_key, manifest_key, result_key,
	read_count, shard_count, mapped_reads, error, created_at, updated_at`

// SampleRepo persists samples.
type SampleRepo struct{ db *DB }

// NewSampleRepo builds a sample repository.
func NewSampleRepo(db *DB) *SampleRepo { return &SampleRepo{db: db} }

// Create inserts a new sample.
func (r *SampleRepo) Create(ctx context.Context, s *domain.Sample) error {
	_, err := r.db.pool.Exec(ctx, `
		INSERT INTO samples (id, name, status, input_key, ref_key, manifest_key, result_key,
			read_count, shard_count, mapped_reads, error, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11, now(), now())`,
		s.ID, s.Name, string(s.Status), s.InputKey, s.RefKey, s.ManifestKey, s.ResultKey,
		s.ReadCount, s.ShardCount, s.MappedReads, s.Error)
	if err != nil {
		return fmt.Errorf("create sample: %w", err)
	}
	return nil
}

func scanSample(row pgx.Row) (*domain.Sample, error) {
	var s domain.Sample
	var status string
	if err := row.Scan(&s.ID, &s.Name, &status, &s.InputKey, &s.RefKey, &s.ManifestKey, &s.ResultKey,
		&s.ReadCount, &s.ShardCount, &s.MappedReads, &s.Error, &s.CreatedAt, &s.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("scan sample: %w", err)
	}
	s.Status = domain.SampleStatus(status)
	return &s, nil
}

// Get fetches a sample by id.
func (r *SampleRepo) Get(ctx context.Context, id string) (*domain.Sample, error) {
	row := r.db.pool.QueryRow(ctx, `SELECT `+sampleColumns+` FROM samples WHERE id=$1`, id)
	return scanSample(row)
}

// List returns recent samples.
func (r *SampleRepo) List(ctx context.Context, limit int) ([]domain.Sample, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	rows, err := r.db.pool.Query(ctx, `SELECT `+sampleColumns+` FROM samples ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("list samples: %w", err)
	}
	defer rows.Close()

	var out []domain.Sample
	for rows.Next() {
		var s domain.Sample
		var status string
		if err := rows.Scan(&s.ID, &s.Name, &status, &s.InputKey, &s.RefKey, &s.ManifestKey, &s.ResultKey,
			&s.ReadCount, &s.ShardCount, &s.MappedReads, &s.Error, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan sample: %w", err)
		}
		s.Status = domain.SampleStatus(status)
		out = append(out, s)
	}
	return out, rows.Err()
}

// UpdateStatus sets the status and (optional) error message.
func (r *SampleRepo) UpdateStatus(ctx context.Context, id string, status domain.SampleStatus, errMsg string) error {
	_, err := r.db.pool.Exec(ctx,
		`UPDATE samples SET status=$2, error=$3, updated_at=now() WHERE id=$1`,
		id, string(status), errMsg)
	if err != nil {
		return fmt.Errorf("update sample status: %w", err)
	}
	return nil
}

// SetValidated records the read count, shard count and manifest key.
func (r *SampleRepo) SetValidated(ctx context.Context, id string, readCount int64, shardCount int, manifestKey string) error {
	_, err := r.db.pool.Exec(ctx,
		`UPDATE samples SET status=$2, read_count=$3, shard_count=$4, manifest_key=$5, updated_at=now() WHERE id=$1`,
		id, string(domain.SampleValidated), readCount, shardCount, manifestKey)
	if err != nil {
		return fmt.Errorf("set validated: %w", err)
	}
	return nil
}

// ClaimMerge atomically transitions aligning -> merging. It returns true only
// for the single caller that wins the race, ensuring the merge runs once.
func (r *SampleRepo) ClaimMerge(ctx context.Context, id string) (bool, error) {
	tag, err := r.db.pool.Exec(ctx,
		`UPDATE samples SET status=$2, updated_at=now() WHERE id=$1 AND status=$3`,
		id, string(domain.SampleMerging), string(domain.SampleAligning))
	if err != nil {
		return false, fmt.Errorf("claim merge: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// SetCompleted records the merged result and final mapped-read count.
func (r *SampleRepo) SetCompleted(ctx context.Context, id, resultKey string, mappedReads int64) error {
	_, err := r.db.pool.Exec(ctx,
		`UPDATE samples SET status=$2, result_key=$3, mapped_reads=$4, updated_at=now() WHERE id=$1`,
		id, string(domain.SampleCompleted), resultKey, mappedReads)
	if err != nil {
		return fmt.Errorf("set completed: %w", err)
	}
	return nil
}
