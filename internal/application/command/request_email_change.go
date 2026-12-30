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

type RequestEmailChange struct {
	UserID string
	Email  string
}

type RequestEmailChangeResult struct {
}

func (RequestEmailChange) resultType() RequestEmailChangeResult {
	return RequestEmailChangeResult{}
}

type RequestEmailChangeHandler Handler[RequestEmailChange, RequestEmailChangeResult]

type requestEmailChangeHandler struct {
	userRepo            repo.User
	unitOfWork          port.UnitOfWork
	jobPublisher        port.JobPublisher
	requestTokenManager port.EmailChangeRequestTokenManager
}

func NewRequestEmailChangeHandler(
	userRepo repo.User,
	unitOfWork port.UnitOfWork,
	jobPublisher port.JobPublisher,
	requestTokenManager port.EmailChangeRequestTokenManager,
) RequestEmailChangeHandler {
	return &requestEmailChangeHandler{
		userRepo:            userRepo,
		unitOfWork:          unitOfWork,
		jobPublisher:        jobPublisher,
		requestTokenManager: requestTokenManager,
	}
}

func (h *requestEmailChangeHandler) Handle(
	ctx context.Context,
	cmd RequestEmailChange,
) (RequestEmailChangeResult, error) {
	now := time.Now().UTC()

	userID, _ := vo.NewUserID(cmd.UserID)

	user, err := h.userRepo.FindByID(ctx, userID)
	if err != nil {
		return RequestEmailChangeResult{}, err
	}
	if user == nil {
		return RequestEmailChangeResult{}, common.ErrUserNotFound
	}

	newEmail, err := vo.NewEmail(cmd.Email)
	if err != nil {
		return RequestEmailChangeResult{}, common.ErrInvalidEmail
	}

	existingUser, err := h.userRepo.FindByEmail(ctx, newEmail)
	if err != nil {
		return RequestEmailChangeResult{}, err
	}
	if existingUser != nil {
		return RequestEmailChangeResult{}, common.ErrEmailAlreadyExists
	}

	requestToken, err := h.requestTokenManager.Generate(ctx)
	if err != nil {
		return RequestEmailChangeResult{}, err
	}

	if err := user.RequestEmailChange(newEmail, requestToken, common.EmailChangeRequestTTL, common.EmailChangeRequestCooldown, now); err != nil {
		if errors.Is(err, entity.ErrEmailAlreadySet) {
			return RequestEmailChangeResult{}, common.ErrEmailAlreadyExists
		}
		if errors.Is(err, entity.ErrEmailChangeRequestRateLimitExceeded) {
			return RequestEmailChangeResult{}, common.ErrRateLimitExceeded
		}

		return RequestEmailChangeResult{}, err
	}

	if err := h.unitOfWork.Do(ctx, func(ctx context.Context) error {
		jobs := make([]job.Job, 0, 2)
		jobs = append(jobs, job.NewSendEmail(
			newEmail.String(),
			"emailTemplates/confirm-email-change",
			map[string]string{
				"username":    user.Username().String(),
				"new_email":   user.EmailChangeRequest().Email().String(),
				"token":       user.EmailChangeRequest().Token().String(),
				"expire_time": user.EmailChangeRequest().ExpireTime().Format(time.RFC3339),
			},
			now,
		))
		if user.HasEmail() {
			jobs = append(jobs, job.NewSendEmail(
				user.Email().String(),
				"emailTemplates/email-change-requested",
				map[string]string{
					"username":     user.Username().String(),
					"old_email":    user.Email().String(),
					"new_email":    user.EmailChangeRequest().Email().String(),
					"request_time": now.Format(time.RFC3339),
					"expire_time":  user.EmailChangeRequest().ExpireTime().Format(time.RFC3339),
				},
				now,
			))
		}

		if err := h.jobPublisher.BatchPublish(ctx, jobs); err != nil {
			return err
		}

		if err := h.userRepo.Save(ctx, user); err != nil {
			if errors.Is(err, repo.ErrUserVersionConflict) {
				return common.ErrVersionConflict
			}

			return err
		}

		return nil
	}); err != nil {
		return RequestEmailChangeResult{}, err
	}

	return RequestEmailChangeResult{}, nil
}
