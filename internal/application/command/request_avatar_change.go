package command

import (
	"context"
	"errors"
	"time"

	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/application/port"
	"github.com/velonyapp/identity/internal/domain/entity"
	"github.com/velonyapp/identity/internal/domain/repo"
	"github.com/velonyapp/identity/internal/domain/vo"
)

type RequestAvatarChange struct {
	UserID string
}

type RequestAvatarChangeResult struct {
	UploadURL string
}

func (RequestAvatarChange) resultType() RequestAvatarChangeResult {
	return RequestAvatarChangeResult{}
}

type RequestAvatarChangeHandler Handler[RequestAvatarChange, RequestAvatarChangeResult]

type requestAvatarChangeHandler struct {
	userRepo     repo.User
	avatarRepo   repo.Avatar
	unitOfWork   port.UnitOfWork
	jobPublisher port.JobPublisher
	assetService port.AssetService
}

func NewRequestAvatarChangeHandler(
	userRepo repo.User,
	avatarRepo repo.Avatar,
	unitOfWork port.UnitOfWork,
	jobPublisher port.JobPublisher,
	assetService port.AssetService,
) RequestAvatarChangeHandler {
	return &requestAvatarChangeHandler{
		userRepo:     userRepo,
		avatarRepo:   avatarRepo,
		unitOfWork:   unitOfWork,
		jobPublisher: jobPublisher,
		assetService: assetService,
	}
}

func (h *requestAvatarChangeHandler) Handle(
	ctx context.Context,
	cmd RequestAvatarChange,
) (RequestAvatarChangeResult, error) {
	now := time.Now().UTC()

	userID, _ := vo.NewUserID(cmd.UserID)

	user, err := h.userRepo.FindByID(ctx, userID)
	if err != nil {
		return RequestAvatarChangeResult{}, err
	}
	if user == nil {
		return RequestAvatarChangeResult{}, common.ErrUserNotFound
	}
	if now.Before(user.NextAvatarChangeRequestTime()) {
		return RequestAvatarChangeResult{}, common.ErrRateLimitExceeded
	}

	avatar, uploadURL, err := h.assetService.CreateAvatar(ctx, userID)
	if err != nil {
		return RequestAvatarChangeResult{}, err
	}

	if err := user.RequestAvatarChange(avatar.ID(), common.AvatarChangeRequestTTL, common.AvatarChangeRequestCooldown, now); err != nil {
		if errors.Is(err, entity.ErrAvatarAlreadySet) {
			return RequestAvatarChangeResult{}, common.ErrAvatarAlreadyExists
		}
		if errors.Is(err, entity.ErrAvatarChangeRequestRateLimitExceeded) {
			return RequestAvatarChangeResult{}, common.ErrRateLimitExceeded
		}

		return RequestAvatarChangeResult{}, err
	}

	if err := h.unitOfWork.Do(ctx, func(ctx context.Context) error {
		if err := h.avatarRepo.Create(ctx, avatar); err != nil {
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
		return RequestAvatarChangeResult{}, err
	}

	return RequestAvatarChangeResult{
		UploadURL: uploadURL,
	}, nil
}
