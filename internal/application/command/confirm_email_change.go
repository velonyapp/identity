package command

import (
	"context"
	"errors"
	"time"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/application/job"
	"github.com/velonyapp/identity/internal/application/port"
	"github.com/velonyapp/identity/internal/domain/entity"
	"github.com/velonyapp/identity/internal/domain/repo"
	"github.com/velonyapp/identity/internal/domain/vo"
)

type ConfirmEmailChange struct {
	UserID string
	Token  string
}

type ConfirmEmailChangeResult struct {
	User common.UserResult
}

func (ConfirmEmailChange) resultType() ConfirmEmailChangeResult {
	return ConfirmEmailChangeResult{}
}

type ConfirmEmailChangeHandler Handler[ConfirmEmailChange, ConfirmEmailChangeResult]

type confirmEmailChangeHandler struct {
	userRepo            repo.User
	avatarRepo          repo.Avatar
	unitOfWork          port.UnitOfWork
	jobPublisher        port.JobPublisher
	requestTokenManager port.EmailChangeRequestTokenManager
}

func NewConfirmEmailChangeHandler(
	userRepo repo.User,
	avatarRepo repo.Avatar,
	unitOfWork port.UnitOfWork,
	jobPublisher port.JobPublisher,
	requestTokenManager port.EmailChangeRequestTokenManager,
) ConfirmEmailChangeHandler {
	return &confirmEmailChangeHandler{
		userRepo:            userRepo,
		avatarRepo:          avatarRepo,
		unitOfWork:          unitOfWork,
		jobPublisher:        jobPublisher,
		requestTokenManager: requestTokenManager,
	}
}

func (h *confirmEmailChangeHandler) Handle(
	ctx context.Context,
	cmd ConfirmEmailChange,
) (ConfirmEmailChangeResult, error) {
	now := time.Now().UTC()

	userID, _ := vo.NewUserID(cmd.UserID)

	user, err := h.userRepo.FindByID(ctx, userID)
	if err != nil {
		return ConfirmEmailChangeResult{}, err
	}
	if user == nil {
		return ConfirmEmailChangeResult{}, common.ErrUserNotFound
	}

	if user.HasEmailChangeRequest() {
		requestToken, err := vo.NewEmailChangeRequestToken(cmd.Token)
		if err != nil {
			return ConfirmEmailChangeResult{}, common.ErrInvalidRequestToken
		}

		if err := h.requestTokenManager.Verify(ctx, requestToken, user.EmailChangeRequest().Token()); err != nil {
			if errors.Is(err, port.ErrEmailChangeRequestTokenInvalid) {
				return ConfirmEmailChangeResult{}, common.ErrInvalidRequestToken
			}

			return ConfirmEmailChangeResult{}, err
		}
	}

	var oldEmail *vo.Email
	if user.HasEmail() {
		oldEmail = user.Email()
	}

	if err := user.ConfirmEmailChange(now); err != nil {
		if errors.Is(err, entity.ErrEmailChangeNotRequested) {
			return ConfirmEmailChangeResult{}, common.ErrChangeNotRequested
		}
		if errors.Is(err, entity.ErrEmailChangeRequestExpired) {
			return ConfirmEmailChangeResult{}, common.ErrChangeRequestExpired
		}
		if errors.Is(err, entity.ErrEmailAlreadySet) {
			userResult := common.UserResult{
				ID:         user.ID().String(),
				Username:   user.Username().String(),
				CreateTime: user.CreateTime(),
			}
			if user.HasEmail() {
				value := user.Email().String()
				userResult.Email = &value
			}
			if user.HasAvatar() {
				avatar, err := h.avatarRepo.FindByID(ctx, *user.AvatarID())
				if err != nil {
					return ConfirmEmailChangeResult{}, err
				}

				value := avatar.Key().String()
				userResult.AvatarKey = &value
			}

			return ConfirmEmailChangeResult{
				User: userResult,
			}, nil
		}

		return ConfirmEmailChangeResult{}, err
	}

	if err := h.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if oldEmail != nil {
			if err := h.jobPublisher.Publish(ctx, job.NewSendEmail(
				oldEmail.String(),
				"emailTemplates/email-changed",
				map[string]string{
					"username":    user.Username().String(),
					"old_email":   oldEmail.String(),
					"new_email":   user.Email().String(),
					"change_time": now.Format(time.RFC3339),
				},
				now,
			)); err != nil {
				return err
			}
		}

		if err := h.userRepo.Save(ctx, user); err != nil {
			if errors.Is(err, repo.ErrEmailAlreadyExists) {
				return common.ErrEmailAlreadyExists
			}
			if errors.Is(err, repo.ErrUserVersionConflict) {
				return common.ErrVersionConflict
			}

			return err
		}

		return nil
	}); err != nil {
		return ConfirmEmailChangeResult{}, err
	}

	userResult := common.UserResult{
		ID:         user.ID().String(),
		Username:   user.Username().String(),
		CreateTime: user.CreateTime(),
	}
	if user.HasEmail() {
		value := user.Email().String()
		userResult.Email = &value
	}
	if user.HasAvatar() {
		avatar, err := h.avatarRepo.FindByID(ctx, *user.AvatarID())
		if err != nil {
			return ConfirmEmailChangeResult{}, err
		}

		value := avatar.Key().String()
		userResult.AvatarKey = &value
	}

	return ConfirmEmailChangeResult{
		User: userResult,
	}, nil
}
