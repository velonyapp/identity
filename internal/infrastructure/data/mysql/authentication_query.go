package mysql

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/application/query"
)

var _ query.Authentication = (*authenticationQuery)(nil)

type authenticationQuery struct {
	db  *sql.DB
	log *slog.Logger
}

func NewAuthenticationQuery(
	db *sql.DB,
	log *slog.Logger,
) query.Authentication {
	return &authenticationQuery{
		db:  db,
		log: log,
	}
}

func (q *authenticationQuery) Find(ctx context.Context, scope query.AuthenticationScope) (*common.AuthenticationResult, error) {
	const query = `
		SELECT
			authentications.user_id,
			local_strategies.user_id IS NOT NULL
		FROM authentications
		LEFT JOIN local_strategies
			ON local_strategies.user_id = authentications.user_id
		WHERE authentications.user_id = ?
		LIMIT 1
	`

	var (
		id       string
		hasLocal bool
	)

	if err := executor(ctx, q.db).QueryRowContext(ctx, query, scope.UserID.String()).Scan(
		&id,
		&hasLocal,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		q.log.ErrorContext(ctx,
			"failed to find authentication",
			slog.String("user_id", scope.UserID.String()),
			slog.Any("error", err),
		)
		return nil, err
	}

	const oauthQuery = `
		SELECT provider
		FROM oauth_strategies
		WHERE user_id = ?
		ORDER BY provider ASC
	`

	rows, err := executor(ctx, q.db).QueryContext(ctx, oauthQuery, id)
	if err != nil {
		q.log.ErrorContext(ctx,
			"failed to find OAuth providers",
			slog.String("user_id", scope.UserID.String()),
			slog.Any("error", err),
		)
		return nil, err
	}
	defer rows.Close()

	var oauthProviders []string
	for rows.Next() {
		var provider string
		if err := rows.Scan(&provider); err != nil {
			q.log.ErrorContext(ctx,
				"failed to scan OAuth provider",
				slog.String("user_id", scope.UserID.String()),
				slog.Any("error", err),
			)
			return nil, err
		}

		oauthProviders = append(oauthProviders, provider)
	}

	if err := rows.Err(); err != nil {
		q.log.ErrorContext(ctx,
			"failed to iterate OAuth providers",
			slog.String("user_id", scope.UserID.String()),
			slog.Any("error", err),
		)
		return nil, err
	}

	return &common.AuthenticationResult{
		UserID:         id,
		PasswordSet:    hasLocal,
		OAuthProviders: oauthProviders,
	}, nil
}
