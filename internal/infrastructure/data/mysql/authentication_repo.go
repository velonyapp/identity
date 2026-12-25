package mysql

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/velonyapp/identity/internal/domain/entity"
	"github.com/velonyapp/identity/internal/domain/repo"
	"github.com/velonyapp/identity/internal/domain/vo"
)

var _ repo.Authentication = (*authenticationRepo)(nil)

type authenticationRepo struct {
	db  *sql.DB
	log *slog.Logger
}

func NewAuthenticationRepo(
	db *sql.DB,
	log *slog.Logger,
) repo.Authentication {
	return &authenticationRepo{
		db:  db,
		log: log,
	}
}

type repoAuthenticationScanner interface {
	Scan(dest ...any) error
}

func (r *authenticationRepo) FindByUserID(ctx context.Context, userID vo.UserID) (*entity.Authentication, error) {
	const query = `
		SELECT
			authentications.user_id,
			authentications.version,
			local_strategies.password_hash
		FROM authentications
		LEFT JOIN local_strategies
			ON local_strategies.user_id = authentications.user_id
		WHERE authentications.user_id = ?
		LIMIT 1
	`

	row := executor(ctx, r.db).QueryRowContext(ctx, query, userID.String())

	authRow, err := scanRepoAuthenticationRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		r.log.ErrorContext(ctx,
			"failed to find authentication by user ID",
			slog.String("user_id", userID.String()),
			slog.Any("error", err),
		)
		return nil, err
	}

	oauthStrategies, err := r.findOAuthStrategies(ctx, authRow.userID)
	if err != nil {
		return nil, err
	}

	return authRow.toEntity(oauthStrategies), nil
}

func (r *authenticationRepo) FindByOAuthSubject(ctx context.Context, provider vo.OAuthProvider, subject string) (*entity.Authentication, error) {
	const query = `
		SELECT
			authentications.user_id,
			authentications.version,
			local_strategies.password_hash
		FROM authentications
		INNER JOIN oauth_strategies
			ON oauth_strategies.user_id = authentications.user_id
		LEFT JOIN local_strategies
			ON local_strategies.user_id = authentications.user_id
		WHERE oauth_strategies.provider = ?
			AND oauth_strategies.subject = ?
		LIMIT 1
	`

	row := executor(ctx, r.db).QueryRowContext(ctx, query, provider.String(), subject)

	authRow, err := scanRepoAuthenticationRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}

		r.log.ErrorContext(ctx,
			"failed to find authentication by OAuth identity",
			slog.String("provider", provider.String()),
			slog.Any("error", err),
		)
		return nil, err
	}

	oauthStrategies, err := r.findOAuthStrategies(ctx, authRow.userID)
	if err != nil {
		return nil, err
	}

	return authRow.toEntity(oauthStrategies), nil
}

func (r *authenticationRepo) Save(ctx context.Context, authentication *entity.Authentication) error {
	if !authentication.IsDirty() {
		return nil
	}

	if authentication.IsNew() {
		const query = `
			INSERT INTO authentications (
				user_id,
				version
			)
			VALUES (?, ?)
		`

		if _, err := executor(ctx, r.db).ExecContext(ctx, query,
			authentication.UserID().String(),
			authentication.Version(),
		); err != nil {
			r.log.ErrorContext(ctx,
				"failed to insert authentication",
				slog.String("user_id", authentication.UserID().String()),
				slog.Any("error", err),
			)
			return err
		}
	} else {
		const query = `
			UPDATE authentications
			SET
				version = ?
			WHERE user_id = ?
				AND version = ?
		`

		result, err := executor(ctx, r.db).ExecContext(ctx, query,
			authentication.Version(),
			authentication.UserID().String(),
			authentication.Version()-1,
		)
		if err != nil {
			r.log.ErrorContext(ctx,
				"failed to update authentication",
				slog.String("user_id", authentication.UserID().String()),
				slog.Any("error", err),
			)
			return err
		}
		rowsAffected, err := result.RowsAffected()
		if err != nil {
			r.log.ErrorContext(ctx,
				"failed to get affected rows after updating authentication",
				slog.String("user_id", authentication.UserID().String()),
				slog.Any("error", err),
			)
			return err
		}
		if rowsAffected == 0 {
			return repo.ErrAuthenticationVersionConflict
		}
	}

	if err := r.saveLocalStrategy(ctx, authentication); err != nil {
		return err
	}
	if err := r.saveOAuthStrategies(ctx, authentication); err != nil {
		return err
	}

	authentication.MarkPersisted()

	return nil
}

func (r *authenticationRepo) findOAuthStrategies(ctx context.Context, userID vo.UserID) ([]vo.OAuthStrategy, error) {
	const query = `
		SELECT
			provider,
			subject
		FROM oauth_strategies
		WHERE user_id = ?
		ORDER BY provider ASC
	`

	rows, err := executor(ctx, r.db).QueryContext(ctx, query, userID.String())
	if err != nil {
		r.log.ErrorContext(ctx,
			"failed to find OAuth strategies",
			slog.String("user_id", userID.String()),
			slog.Any("error", err),
		)
		return nil, err
	}
	defer rows.Close()

	var strategies []vo.OAuthStrategy
	for rows.Next() {
		var (
			providerRaw string
			subjectRaw  string
		)

		if err := rows.Scan(&providerRaw, &subjectRaw); err != nil {
			r.log.ErrorContext(ctx,
				"failed to scan OAuth strategy",
				slog.String("user_id", userID.String()),
				slog.Any("error", err),
			)
			return nil, err
		}

		provider, _ := vo.NewOAuthProvider(providerRaw)
		strategy, _ := vo.NewOAuthStrategy(provider, subjectRaw)
		strategies = append(strategies, strategy)
	}

	if err := rows.Err(); err != nil {
		r.log.ErrorContext(ctx,
			"failed to iterate OAuth strategies",
			slog.String("user_id", userID.String()),
			slog.Any("error", err),
		)
		return nil, err
	}

	return strategies, nil
}

func (r *authenticationRepo) saveLocalStrategy(ctx context.Context, authentication *entity.Authentication) error {
	if authentication.LocalStrategy() == nil {
		const query = `
			DELETE FROM local_strategies
			WHERE user_id = ?
		`

		if _, err := executor(ctx, r.db).ExecContext(ctx, query,
			authentication.UserID().String(),
		); err != nil {
			r.log.ErrorContext(ctx,
				"failed to delete local strategy",
				slog.String("user_id", authentication.UserID().String()),
				slog.Any("error", err),
			)
			return err
		}

		return nil
	}

	const query = `
		INSERT INTO local_strategies (
			user_id,
			password_hash
		)
		VALUES (?, ?)
		ON DUPLICATE KEY UPDATE
			password_hash = ?
	`

	if _, err := executor(ctx, r.db).ExecContext(ctx, query,
		authentication.UserID().String(),
		authentication.LocalStrategy().PasswordHash().Bytes(),

		authentication.LocalStrategy().PasswordHash().Bytes(),
	); err != nil {
		r.log.ErrorContext(ctx,
			"failed to save local strategy",
			slog.String("user_id", authentication.UserID().String()),
			slog.Any("error", err),
		)
		return err
	}

	return nil
}

func (r *authenticationRepo) saveOAuthStrategies(ctx context.Context, authentication *entity.Authentication) error {
	const deleteQuery = `
		DELETE FROM oauth_strategies
		WHERE user_id = ?
	`

	if _, err := executor(ctx, r.db).ExecContext(ctx, deleteQuery, authentication.UserID().String()); err != nil {
		r.log.ErrorContext(ctx,
			"failed to delete OAuth strategies",
			slog.String("user_id", authentication.UserID().String()),
			slog.Any("error", err),
		)
		return err
	}

	strategies := authentication.OAuthStrategies()
	if len(strategies) == 0 {
		return nil
	}

	const insertQuery = `
		INSERT INTO oauth_strategies (
			user_id,
			provider,
			subject
		)
		VALUES (?, ?, ?)
	`

	for _, strategy := range strategies {
		if _, err := executor(ctx, r.db).ExecContext(ctx, insertQuery,
			authentication.UserID().String(),
			strategy.Provider().String(),
			strategy.Subject(),
		); err != nil {
			var mysqlErr *mysql.MySQLError
			if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 &&
				strings.Contains(mysqlErr.Message, "uq_oauth_strategies_provider_subject") {
				return repo.ErrOAuthAccountAlreadyExists
			}

			r.log.ErrorContext(ctx,
				"failed to save OAuth strategy",
				slog.String("user_id", authentication.UserID().String()),
				slog.String("provider", strategy.Provider().String()),
				slog.Any("error", err),
			)
			return err
		}
	}

	return nil
}

type repoAuthenticationRow struct {
	userID        vo.UserID
	version       uint32
	localStrategy *vo.LocalStrategy
}

func (a repoAuthenticationRow) toEntity(oauthStrategies []vo.OAuthStrategy) *entity.Authentication {
	return entity.ReconstituteAuthentication(
		a.userID,
		a.localStrategy,
		oauthStrategies,
		a.version,
	)
}

func scanRepoAuthenticationRow(scanner repoAuthenticationScanner) (repoAuthenticationRow, error) {
	var (
		userIDRaw       string
		version         uint32
		passwordHashRaw []byte
	)

	if err := scanner.Scan(
		&userIDRaw,
		&version,
		&passwordHashRaw,
	); err != nil {
		return repoAuthenticationRow{}, err
	}

	userID, _ := vo.NewUserID(userIDRaw)
	var localStrategy *vo.LocalStrategy
	if passwordHashRaw != nil {
		passwordHash, _ := vo.NewPasswordHash(passwordHashRaw)

		value := vo.NewLocalStrategy(passwordHash)
		localStrategy = &value
	}

	return repoAuthenticationRow{
		userID:        userID,
		version:       version,
		localStrategy: localStrategy,
	}, nil
}
