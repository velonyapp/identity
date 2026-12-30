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

type RemoveEmail struct {
	UserID string
}

type RemoveEmailResult struct {
	User common.UserResult
}

func (RemoveEmail) resultType() RemoveEmailResult {
	return RemoveEmailResult{}
}

type RemoveEmailHandler Handler[RemoveEmail, RemoveEmailResult]

type removeEmailHandler struct {
	userRepo     repo.User
	avatarRepo   repo.Avatar
	unitOfWork   port.UnitOfWork
	jobPublisher port.JobPublisher
}

func NewRemoveEmailHandler(
	userRepo repo.User,
	avatarRepo repo.Avatar,
	unitOfWork port.UnitOfWork,
	jobPublisher port.JobPublisher,
) RemoveEmailHandler {
	return &removeEmailHandler{
		userRepo:     userRepo,
		avatarRepo:   avatarRepo,
		unitOfWork:   unitOfWork,
		jobPublisher: jobPublisher,
	}
}

func (h *removeEmailHandler) Handle(
	ctx context.Context,
	cmd RemoveEmail,
) (RemoveEmailResult, error) {
	now := time.Now().UTC()

	userID, _ := vo.NewUserID(cmd.UserID)

	user, err := h.userRepo.FindByID(ctx, userID)
	if err != nil {
		return RemoveEmailResult{}, err
	}
	if user == nil {
		return RemoveEmailResult{}, common.ErrUserNotFound
	}

	var oldEmail *vo.Email
	if user.HasEmail() {
		oldEmail = user.Email()
	}

	if err := user.RemoveEmail(now); err != nil {
		if errors.Is(err, entity.ErrEmailNotSet) {
			userResult := common.UserResult{
				ID:         user.ID().String(),
				Username:   user.Username().String(),
				CreateTime: user.CreateTime(),
			}
			if user.HasAvatar() {
				avatar, err := h.avatarRepo.FindByID(ctx, *user.AvatarID())
				if err != nil {
					return RemoveEmailResult{}, err
				}

				value := avatar.Key().String()
				userResult.AvatarKey = &value
			}

			return RemoveEmailResult{
				User: userResult,
			}, nil
		}

		return RemoveEmailResult{}, err
	}

	if err := h.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if oldEmail != nil {
			if err := h.jobPublisher.Publish(ctx, job.NewSendEmail(
				oldEmail.String(),
				"emailTemplates/email-removed",
				map[string]string{
					"username":    user.Username().String(),
					"old_email":   oldEmail.String(),
					"remove_time": now.Format(time.RFC3339),
				},
				now,
			)); err != nil {
				return err
			}
		}

		if err := h.userRepo.Save(ctx, user); err != nil {
			if errors.Is(err, repo.ErrUserVersionConflict) {
				return common.ErrVersionConflict
			}

			return err
		}

		return nil
	}); err != nil {
		return RemoveEmailResult{}, err
	}

	userResult := common.UserResult{
		ID:         user.ID().String(),
		Username:   user.Username().String(),
		CreateTime: user.CreateTime(),
	}
	if user.HasAvatar() {
		avatar, err := h.avatarRepo.FindByID(ctx, *user.AvatarID())
		if err != nil {
			return RemoveEmailResult{}, err
		}

		value := avatar.Key().String()
		userResult.AvatarKey = &value
	}

	return RemoveEmailResult{
		User: userResult,
	}, nil
}
