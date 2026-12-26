package mysql

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/velonyapp/identity/internal/domain/entity"
	"github.com/velonyapp/identity/internal/domain/repo"
	"github.com/velonyapp/identity/internal/domain/vo"
)

var _ repo.Session = (*sessionRepo)(nil)

type sessionRepo struct {
	db  *sql.DB
	log *slog.Logger
}

func NewSessionRepo(
	db *sql.DB,
	log *slog.Logger,
) repo.Session {
	return &sessionRepo{
		db:  db,
		log: log,
	}
}

type repoSessionScanner interface {
	Scan(dest ...any) error
}

func (r *sessionRepo) FindByID(ctx context.Context, sessionID vo.SessionID) (*entity.Session, error) {
	const query = `
		SELECT
			id,
			user_id,
			token_hash,
			user_agent,
			ip_address,
			create_time,
			last_active_time,
			expire_time,
			revoke_time,
			version
		FROM sessions
		WHERE id = ?
		LIMIT 1
	`

	row := executor(ctx, r.db).QueryRowContext(ctx, query, sessionID.String())

	session, err := scanRepoSession(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		r.log.ErrorContext(ctx,
			"failed to find session by session id",
			slog.String("session_id", sessionID.String()),
			slog.Any("error", err),
		)
		return nil, err
	}

	return session, nil
}

func (r *sessionRepo) FindByIDs(ctx context.Context, sessionIDs []vo.SessionID) (map[vo.SessionID]*entity.Session, error) {
	results := make(map[vo.SessionID]*entity.Session, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return results, nil
	}

	placeholders := make([]string, len(sessionIDs))
	args := make([]any, len(sessionIDs))

	for i, sessionID := range sessionIDs {
		placeholders[i] = "?"
		args[i] = sessionID.String()
	}

	query := `
		SELECT
			id,
			user_id,
			token_hash,
			user_agent,
			ip_address,
			create_time,
			last_active_time,
			expire_time,
			revoke_time,
			version
		FROM sessions
		WHERE id IN (` + strings.Join(placeholders, ", ") + `)
	`

	rows, err := executor(ctx, r.db).QueryContext(ctx, query, args...)
	if err != nil {
		r.log.ErrorContext(ctx,
			"failed to find sessions by session ids",
			slog.Int("session_count", len(sessionIDs)),
			slog.Any("error", err),
		)
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		session, err := scanRepoSession(rows)
		if err != nil {
			r.log.ErrorContext(ctx,
				"failed to scan session during batch find",
				slog.Any("error", err),
			)
			return nil, err
		}

		results[session.ID()] = session
	}

	if err := rows.Err(); err != nil {
		r.log.ErrorContext(ctx,
			"failed to iterate sessions during batch find",
			slog.Any("error", err),
		)
		return nil, err
	}

	return results, nil
}

func (r *sessionRepo) Save(ctx context.Context, session *entity.Session) error {
	if !session.IsDirty() {
		return nil
	}

	var userAgent any
	if session.HasUserAgent() {
		userAgent = session.UserAgent().String()
	}

	var ipAddress any
	if session.HasIPAddress() {
		ipAddress = session.IPAddress().String()
	}

	var revokeTime any
	if session.RevokeTime() != nil {
		revokeTime = *session.RevokeTime()
	}

	if session.IsNew() {
		const query = `
			INSERT INTO sessions (
				id,
				user_id,
				token_hash,
				user_agent,
				ip_address,
				create_time,
				last_active_time,
				expire_time,
				revoke_time,
				version
			)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`

		if _, err := executor(ctx, r.db).ExecContext(ctx, query,
			session.ID().String(),
			session.UserID().String(),
			session.TokenHash().Bytes(),
			userAgent,
			ipAddress,
			session.CreateTime(),
			session.LastActiveTime(),
			session.ExpireTime(),
			revokeTime,
			session.Version(),
		); err != nil {
			r.log.ErrorContext(ctx,
				"failed to insert session",
				slog.String("session_id", session.ID().String()),
				slog.String("user_id", session.UserID().String()),
				slog.Any("error", err),
			)
			return err
		}
	} else {
		const query = `
		    UPDATE sessions
		    SET
		        user_agent = ?,
		        ip_address = ?,
		        last_active_time = ?,
		        revoke_time = ?,
		        version = ?
		    WHERE id = ?
		        AND version = ?
		`

		result, err := executor(ctx, r.db).ExecContext(ctx, query,
			userAgent,
			ipAddress,
			session.LastActiveTime(),
			revokeTime,
			session.Version(),
			session.ID().String(),
			session.Version()-1,
		)
		if err != nil {
			r.log.ErrorContext(ctx,
				"failed to update session",
				slog.String("session_id", session.ID().String()),
				slog.String("user_id", session.UserID().String()),
				slog.Any("error", err),
			)
			return err
		}
		rowsAffected, err := result.RowsAffected()
		if err != nil {
			r.log.ErrorContext(ctx,
				"failed to get affected rows after updating session",
				slog.String("session_id", session.ID().String()),
				slog.Any("error", err),
			)
			return err
		}
		if rowsAffected == 0 {
			return repo.ErrSessionVersionConflict
		}
	}

	session.MarkPersisted()

	return nil
}

func (r *sessionRepo) BatchSave(ctx context.Context, sessions []*entity.Session) error {
	var (
		newSessions      []*entity.Session
		existingSessions []*entity.Session
	)

	for _, session := range sessions {
		if session == nil || !session.IsDirty() {
			continue
		}

		if session.IsNew() {
			newSessions = append(newSessions, session)
		} else {
			existingSessions = append(existingSessions, session)
		}
	}

	if len(newSessions) == 0 && len(existingSessions) == 0 {
		return nil
	}

	if len(newSessions) > 0 {
		placeholders := make([]string, len(newSessions))
		args := make([]any, 0, len(newSessions)*10)

		for i, session := range newSessions {
			var userAgent any
			if session.HasUserAgent() {
				userAgent = session.UserAgent().String()
			}
			var ipAddress any
			if session.HasIPAddress() {
				ipAddress = session.IPAddress().String()
			}
			var revokeTime any
			if session.RevokeTime() != nil {
				revokeTime = *session.RevokeTime()
			}

			placeholders[i] = "(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"
			args = append(args,
				session.ID().String(),
				session.UserID().String(),
				session.TokenHash().Bytes(),
				userAgent,
				ipAddress,
				session.CreateTime(),
				session.LastActiveTime(),
				session.ExpireTime(),
				revokeTime,
				session.Version(),
			)
		}

		query := `
			INSERT INTO sessions (
				id,
				user_id,
				token_hash,
				user_agent,
				ip_address,
				create_time,
				last_active_time,
				expire_time,
				revoke_time,
				version
			)
			VALUES ` + strings.Join(placeholders, ", ")

		if _, err := executor(ctx, r.db).ExecContext(ctx, query, args...); err != nil {
			r.log.ErrorContext(ctx,
				"failed to batch insert sessions",
				slog.Int("session_count", len(newSessions)),
				slog.Any("error", err),
			)
			return err
		}
	}
	if len(existingSessions) > 0 {
		placeholders := make([]string, len(existingSessions))
		args := make([]any, 0, len(existingSessions)*7)

		for i, session := range existingSessions {
			var userAgent any
			if session.HasUserAgent() {
				userAgent = session.UserAgent().String()
			}
			var ipAddress any
			if session.HasIPAddress() {
				ipAddress = session.IPAddress().String()
			}
			var revokeTime any
			if session.RevokeTime() != nil {
				revokeTime = *session.RevokeTime()
			}

			placeholders[i] = "ROW(?, ?, ?, ?, ?, ?, ?)"
			args = append(args,
				session.ID().String(),
				userAgent,
				ipAddress,
				session.LastActiveTime(),
				revokeTime,
				session.Version(),
				session.Version()-1,
			)
		}

		query := `
			UPDATE sessions AS s
			JOIN (
				VALUES ` + strings.Join(placeholders, ", ") + `
			) AS v (
				id,
				user_agent,
				ip_address,
				last_active_time,
				revoke_time,
				version,
				expected_version
			)
				ON s.id = v.id
				AND s.version = v.expected_version
			SET
				s.user_agent = v.user_agent,
				s.ip_address = v.ip_address,
				s.last_active_time = v.last_active_time,
				s.revoke_time = v.revoke_time,
				s.version = v.version
		`

		result, err := executor(ctx, r.db).ExecContext(ctx, query, args...)
		if err != nil {
			r.log.ErrorContext(ctx,
				"failed to batch update sessions",
				slog.Int("session_count", len(existingSessions)),
				slog.Any("error", err),
			)
			return err
		}

		rowsAffected, err := result.RowsAffected()
		if err != nil {
			r.log.ErrorContext(ctx,
				"failed to get affected rows after batch updating sessions",
				slog.Int("session_count", len(existingSessions)),
				slog.Any("error", err),
			)
			return err
		}

		if rowsAffected != int64(len(existingSessions)) {
			return repo.ErrSessionVersionConflict
		}
	}

	for _, session := range newSessions {
		session.MarkPersisted()
	}
	for _, session := range existingSessions {
		session.MarkPersisted()
	}

	return nil
}

func scanRepoSession(scanner repoSessionScanner) (*entity.Session, error) {
	var (
		idRaw             string
		userIDRaw         string
		tokenHashRaw      []byte
		userAgentRaw      sql.NullString
		ipAddressRaw      sql.NullString
		createTimeRaw     time.Time
		lastActiveTimeRaw time.Time
		expireTimeRaw     time.Time
		revokeTimeRaw     sql.NullTime
		versionRaw        uint32
	)

	if err := scanner.Scan(
		&idRaw,
		&userIDRaw,
		&tokenHashRaw,
		&userAgentRaw,
		&ipAddressRaw,
		&createTimeRaw,
		&lastActiveTimeRaw,
		&expireTimeRaw,
		&revokeTimeRaw,
		&versionRaw,
	); err != nil {
		return nil, err
	}

	id, _ := vo.NewSessionID(idRaw)
	userID, _ := vo.NewUserID(userIDRaw)
	tokenHash, _ := vo.NewSessionTokenHash(tokenHashRaw)
	var userAgent *vo.UserAgent
	if userAgentRaw.Valid {
		value, _ := vo.NewUserAgent(userAgentRaw.String)
		userAgent = &value
	}
	var ipAddress *vo.IPAddress
	if ipAddressRaw.Valid {
		value, _ := vo.NewIPAddress(ipAddressRaw.String)
		ipAddress = &value
	}
	createTime := createTimeRaw
	lastActiveTime := lastActiveTimeRaw
	expireTime := expireTimeRaw
	var revokeTime *time.Time
	if revokeTimeRaw.Valid {
		value := revokeTimeRaw.Time
		revokeTime = &value
	}
	version := versionRaw

	return entity.ReconstituteSession(
		id,
		userID,
		tokenHash,
		userAgent,
		ipAddress,
		createTime,
		lastActiveTime,
		expireTime,
		revokeTime,
		version,
	), nil
}
