package mysql

import (
	"context"
	"database/sql"
	"log/slog"
	"strings"

	"github.com/velonyapp/identity/internal/application/job"
	"github.com/velonyapp/identity/internal/application/port"
	"github.com/velonyapp/identity/internal/infrastructure/messaging/protobuf"

	"google.golang.org/protobuf/encoding/protojson"
)

var _ port.JobPublisher = (*jobPublisher)(nil)

type jobPublisher struct {
	db      *sql.DB
	encoder *protobuf.JobEncoder
	log     *slog.Logger
}

func NewJobPublisher(
	db *sql.DB,
	encoder *protobuf.JobEncoder,
	log *slog.Logger,
) port.JobPublisher {
	return &jobPublisher{
		db:      db,
		encoder: encoder,
		log:     log,
	}
}

func (pub *jobPublisher) Publish(ctx context.Context, job job.Job) error {
	payload, err := pub.encode(ctx, job)
	if err != nil {
		return err
	}

	const query = `
		INSERT INTO outbox_jobs (
			id,
			type,
			payload,
			enqueue_time
		)
		VALUES (?, ?, ?, ?)
	`

	_, err = executor(ctx, pub.db).ExecContext(ctx, query,
		job.ID(),
		job.Type(),
		string(payload),
		job.EnqueueTime(),
	)
	if err != nil {
		pub.log.ErrorContext(ctx,
			"failed to insert job into outbox",
			slog.Any("job_id", job.ID()),
			slog.Any("job_type", job.Type()),
			slog.Any("error", err),
		)
	}

	return err
}

func (pub *jobPublisher) BatchPublish(ctx context.Context, jobs []job.Job) error {
	validJobs := make([]job.Job, 0, len(jobs))
	for _, job := range jobs {
		if job == nil {
			continue
		}

		validJobs = append(validJobs, job)
	}

	if len(validJobs) == 0 {
		return nil
	}

	placeholders := make([]string, len(validJobs))
	args := make([]any, 0, len(validJobs)*4)

	for i, job := range validJobs {
		payload, err := pub.encode(ctx, job)
		if err != nil {
			return err
		}

		placeholders[i] = "(?, ?, ?, ?)"
		args = append(args,
			job.ID(),
			job.Type(),
			string(payload),
			job.EnqueueTime(),
		)
	}

	query := `
		INSERT INTO outbox_jobs (
			id,
			type,
			payload,
			enqueue_time
		)
		VALUES ` + strings.Join(placeholders, ", ")

	if _, err := executor(ctx, pub.db).ExecContext(ctx, query, args...); err != nil {
		pub.log.ErrorContext(ctx,
			"failed to batch insert jobs into outbox",
			slog.Int("job_count", len(validJobs)),
			slog.Any("error", err),
		)
		return err
	}

	return nil
}

func (pub *jobPublisher) encode(ctx context.Context, job job.Job) ([]byte, error) {
	jobPayload, err := pub.encoder.Encode(job)
	if err != nil {
		pub.log.ErrorContext(ctx,
			"failed to encode job",
			slog.Any("job_id", job.ID()),
			slog.Any("job_type", job.Type()),
			slog.Any("error", err),
		)
		return nil, err
	}

	payload, err := protojson.Marshal(jobPayload)
	if err != nil {
		pub.log.ErrorContext(ctx,
			"failed to marshal job payload",
			slog.Any("job_id", job.ID()),
			slog.Any("job_type", job.Type()),
			slog.Any("error", err),
		)
		return nil, err
	}

	return payload, nil
}
