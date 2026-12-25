package mysql

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/application/query"
	"github.com/velonyapp/identity/internal/domain/vo"
)

var _ query.Session = (*sessionQuery)(nil)

type sessionQuery struct {
	db  *sql.DB
	log *slog.Logger
}

func NewSessionQuery(
	db *sql.DB,
	log *slog.Logger,
) query.Session {
	return &sessionQuery{
		db:  db,
		log: log,
	}
}

type querySessionScanner interface {
	Scan(dest ...any) error
}

func (q *sessionQuery) Find(ctx context.Context, sessionID vo.SessionID, scope query.SessionScope) (*common.SessionResult, error) {
	const query = `
		SELECT
			id,
			user_id,
			user_agent,
			ip_address,
			create_time,
			last_active_time,
			expire_time
		FROM sessions
		WHERE id = ?
			AND user_id = ?
			AND revoke_time IS NULL
			AND expire_time > ?
		LIMIT 1
	`

	now := time.Now().UTC()

	row := executor(ctx, q.db).QueryRowContext(ctx, query,
		sessionID.String(),
		scope.UserID.String(),
		now,
	)

	session, err := scanQuerySession(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		q.log.ErrorContext(ctx,
			"failed to find session",
			slog.String("session_id", sessionID.String()),
			slog.String("user_id", scope.UserID.String()),
			slog.Any("error", err),
		)
		return nil, err
	}

	return &session, nil
}

func (q *sessionQuery) List(ctx context.Context, scope query.SessionScope) ([]common.SessionResult, error) {
	const query = `
		SELECT
			id,
			user_id,
			user_agent,
			ip_address,
			create_time,
			last_active_time,
			expire_time
		FROM sessions
		WHERE user_id = ?
			AND revoke_time IS NULL
			AND expire_time > ?
		ORDER BY
			create_time DESC,
			id DESC
	`

	now := time.Now().UTC()

	rows, err := executor(ctx, q.db).QueryContext(ctx, query,
		scope.UserID.String(),
		now,
	)
	if err != nil {
		q.log.ErrorContext(ctx,
			"failed to list sessions",
			slog.String("user_id", scope.UserID.String()),
			slog.Any("error", err),
		)
		return nil, err
	}
	defer rows.Close()

	var sessions []common.SessionResult

	for rows.Next() {
		session, err := scanQuerySession(rows)
		if err != nil {
			q.log.ErrorContext(ctx,
				"failed to scan session during list",
				slog.String("user_id", scope.UserID.String()),
				slog.Any("error", err),
			)
			return nil, err
		}

		sessions = append(sessions, session)
	}

	if err := rows.Err(); err != nil {
		q.log.ErrorContext(ctx,
			"failed to iterate sessions during list",
			slog.String("user_id", scope.UserID.String()),
			slog.Any("error", err),
		)
		return nil, err
	}

	return sessions, nil
}

func scanQuerySession(scanner querySessionScanner) (common.SessionResult, error) {
	var (
		id             string
		userID         string
		userAgentRaw   sql.NullString
		ipAddressRaw   sql.NullString
		createTime     time.Time
		lastActiveTime time.Time
		expireTime     time.Time
	)

	if err := scanner.Scan(
		&id,
		&userID,
		&userAgentRaw,
		&ipAddressRaw,
		&createTime,
		&lastActiveTime,
		&expireTime,
	); err != nil {
		return common.SessionResult{}, err
	}

	var userAgent *string
	if userAgentRaw.Valid {
		value := userAgentRaw.String
		userAgent = &value
	}

	var ipAddress *string
	if ipAddressRaw.Valid {
		value := ipAddressRaw.String
		ipAddress = &value
	}

	return common.SessionResult{
		ID:             id,
		UserID:         userID,
		UserAgent:      userAgent,
		IPAddress:      ipAddress,
		CreateTime:     createTime,
		LastActiveTime: lastActiveTime,
		ExpireTime:     expireTime,
	}, nil
}
