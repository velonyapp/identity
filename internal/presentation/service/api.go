package service

import (
	"context"
	"errors"

	"github.com/golang-jwt/jwt/v5"
	v1 "github.com/velonyapp/identity/gen/api/v1"
	"github.com/velonyapp/identity/internal/application/command"
	"github.com/velonyapp/identity/internal/application/common"
	"github.com/velonyapp/identity/internal/application/query"

	kjwt "github.com/go-kratos/kratos/contrib/middleware/jwt/v3"
	"github.com/go-kratos/kratos/v3/metadata"
	"go.einride.tech/aip/resourcename"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var (
	ErrInvalidUserResourceName           = errors.New("invalid user resource name")
	ErrInvalidUserBatchSize              = errors.New("cannot fetch more than 100 users at once")
	ErrInvalidAuthenticationResourceName = errors.New("invalid authentication resource name")
	ErrInvalidSessionResourceName        = errors.New("invalid session resource name")
	ErrSessionParentMismatch             = errors.New("session does not match parent user")

	ErrUnauthenticated = errors.New("unauthenticated")
	ErrForbidden       = errors.New("unauthorized")
)

const (
	userResourcePattern           = "users/{user}"
	userMaximumBatchSize          = 100
	authenticationResourcePattern = "users/{user}/authentication"
	sessionResourcePattern        = "users/{user}/sessions/{session}"
)

type API struct {
	v1.UnimplementedIdentityServiceServer

	commandBus *command.Bus
	queryBus   *query.Bus
}

func NewAPI(
	commandBus *command.Bus,
	queryBus *query.Bus,
) *API {
	return &API{
		commandBus: commandBus,
		queryBus:   queryBus,
	}
}

func (s *API) GetUser(ctx context.Context, req *v1.GetUserRequest) (*v1.User, error) {
	userID, err := parseUserName(req.Name)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		subject, err := parseSubject(ctx)
		if err != nil {
			return nil, err
		}

		userID = subject
	}

	result, err := query.Send(ctx, s.queryBus, query.GetUser{
		UserID: userID,
	})
	if err != nil {
		return nil, err
	}

	return &v1.User{
		Name:       formatUserName(result.User.ID),
		Username:   result.User.Username,
		Email:      result.User.Email,
		AvatarKey:  result.User.AvatarKey,
		CreateTime: timestamppb.New(result.User.CreateTime),
	}, nil
}

func (s *API) BatchGetUsers(ctx context.Context, req *v1.BatchGetUsersRequest) (*v1.BatchGetUsersResponse, error) {
	if len(req.Names) > userMaximumBatchSize {
		return nil, ErrInvalidUserBatchSize
	}

	userIDs := make([]string, len(req.Names))
	for i, name := range req.Names {
		userID, err := parseUserName(name)
		if err != nil {
			return nil, err
		}

		if isSelf(userID) {
			subject, err := parseSubject(ctx)
			if err != nil {
				return nil, err
			}

			userID = subject
		}

		userIDs[i] = userID
	}

	result, err := query.Send(ctx, s.queryBus, query.BatchGetUsers{
		UserIDs: userIDs,
	})
	if err != nil {
		return nil, err
	}

	users := make([]*v1.User, len(result.Users))
	for i, user := range result.Users {
		users[i] = &v1.User{
			Name:       formatUserName(user.ID),
			Username:   user.Username,
			Email:      user.Email,
			AvatarKey:  user.AvatarKey,
			CreateTime: timestamppb.New(user.CreateTime),
		}
	}

	return &v1.BatchGetUsersResponse{
		Users: users,
	}, nil
}

func (s *API) LookupUsers(ctx context.Context, req *v1.LookupUsersRequest) (*v1.LookupUsersResponse, error) {
	if len(req.Names) > userMaximumBatchSize {
		return nil, ErrInvalidUserBatchSize
	}

	userIDs := make([]string, len(req.Names))
	for i, name := range req.Names {
		userID, err := parseUserName(name)
		if err != nil {
			return nil, err
		}

		if isSelf(userID) {
			subject, err := parseSubject(ctx)
			if err != nil {
				return nil, err
			}

			userID = subject
		}

		userIDs[i] = userID
	}

	result, err := query.Send(ctx, s.queryBus, query.LookupUsers{
		UserIDs: userIDs,
	})
	if err != nil {
		return nil, err
	}

	users := make(map[string]*v1.User, len(result.Users))
	for i, name := range req.Names {
		user, ok := result.Users[userIDs[i]]
		if !ok {
			continue
		}

		users[name] = &v1.User{
			Name:       formatUserName(user.ID),
			Username:   user.Username,
			Email:      user.Email,
			AvatarKey:  user.AvatarKey,
			CreateTime: timestamppb.New(user.CreateTime),
		}
	}

	return &v1.LookupUsersResponse{
		Users: users,
	}, nil
}

func (s *API) DeleteUser(ctx context.Context, req *v1.DeleteUserRequest) (*emptypb.Empty, error) {
	userID, err := parseUserName(req.Name)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	if _, err := command.Send(ctx, s.commandBus, command.DeleteUser{
		UserID: userID,
	}); err != nil {
		return nil, err
	}

	return &emptypb.Empty{}, nil
}

func (s *API) ChangeUserUsername(ctx context.Context, req *v1.ChangeUserUsernameRequest) (*v1.User, error) {
	userID, err := parseUserName(req.Name)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	result, err := command.Send(ctx, s.commandBus, command.ChangeUsername{
		UserID:   userID,
		Username: req.Username,
	})
	if err != nil {
		return nil, err
	}

	return &v1.User{
		Name:       formatUserName(result.User.ID),
		Username:   result.User.Username,
		Email:      result.User.Email,
		AvatarKey:  result.User.AvatarKey,
		CreateTime: timestamppb.New(result.User.CreateTime),
	}, nil
}

func (s *API) RequestUserEmailChange(ctx context.Context, req *v1.RequestUserEmailChangeRequest) (*v1.RequestUserEmailChangeResponse, error) {
	userID, err := parseUserName(req.Name)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	if _, err := command.Send(ctx, s.commandBus, command.RequestEmailChange{
		UserID: userID,
		Email:  req.Email,
	}); err != nil {
		return nil, err
	}

	return &v1.RequestUserEmailChangeResponse{}, nil
}

func (s *API) ConfirmUserEmailChange(ctx context.Context, req *v1.ConfirmUserEmailChangeRequest) (*v1.User, error) {
	userID, err := parseUserName(req.Name)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	result, err := command.Send(ctx, s.commandBus, command.ConfirmEmailChange{
		UserID: userID,
		Token:  req.Token,
	})
	if err != nil {
		return nil, err
	}

	return &v1.User{
		Name:       formatUserName(result.User.ID),
		Username:   result.User.Username,
		Email:      result.User.Email,
		AvatarKey:  result.User.AvatarKey,
		CreateTime: timestamppb.New(result.User.CreateTime),
	}, nil
}

func (s *API) RemoveUserEmail(ctx context.Context, req *v1.RemoveUserEmailRequest) (*v1.User, error) {
	userID, err := parseUserName(req.Name)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	result, err := command.Send(ctx, s.commandBus, command.RemoveEmail{
		UserID: userID,
	})
	if err != nil {
		return nil, err
	}

	return &v1.User{
		Name:       formatUserName(result.User.ID),
		Username:   result.User.Username,
		Email:      result.User.Email,
		AvatarKey:  result.User.AvatarKey,
		CreateTime: timestamppb.New(result.User.CreateTime),
	}, nil
}

func (s *API) RequestUserAvatarChange(ctx context.Context, req *v1.RequestUserAvatarChangeRequest) (*v1.RequestUserAvatarChangeResponse, error) {
	userID, err := parseUserName(req.Name)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	result, err := command.Send(ctx, s.commandBus, command.RequestAvatarChange{
		UserID: userID,
	})
	if err != nil {
		return nil, err
	}

	return &v1.RequestUserAvatarChangeResponse{
		UploadUrl: result.UploadURL,
	}, nil
}

func (s *API) RemoveUserAvatar(ctx context.Context, req *v1.RemoveUserAvatarRequest) (*v1.User, error) {
	userID, err := parseUserName(req.Name)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	result, err := command.Send(ctx, s.commandBus, command.RemoveAvatar{
		UserID: userID,
	})
	if err != nil {
		return nil, err
	}

	return &v1.User{
		Name:       formatUserName(result.User.ID),
		Username:   result.User.Username,
		Email:      result.User.Email,
		AvatarKey:  result.User.AvatarKey,
		CreateTime: timestamppb.New(result.User.CreateTime),
	}, nil
}

func (s *API) GetAuthentication(ctx context.Context, req *v1.GetAuthenticationRequest) (*v1.Authentication, error) {
	userID, err := parseAuthenticationName(req.Name)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	result, err := query.Send(ctx, s.queryBus, query.GetAuthentication{
		UserID: userID,
	})
	if err != nil {
		return nil, err
	}

	return toProtoAuthentication(result.Authentication), nil
}

func (s *API) SetAuthenticationPassword(ctx context.Context, req *v1.SetAuthenticationPasswordRequest) (*v1.Authentication, error) {
	userID, err := parseAuthenticationName(req.Name)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	result, err := command.Send(ctx, s.commandBus, command.SetPassword{
		UserID:   userID,
		Password: req.Password,
	})
	if err != nil {
		return nil, err
	}

	return toProtoAuthentication(result.Authentication), nil
}

func (s *API) ChangeAuthenticationPassword(ctx context.Context, req *v1.ChangeAuthenticationPasswordRequest) (*v1.Authentication, error) {
	userID, err := parseAuthenticationName(req.Name)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	result, err := command.Send(ctx, s.commandBus, command.ChangePassword{
		UserID:          userID,
		CurrentPassword: req.CurrentPassword,
		NewPassword:     req.NewPassword,
	})
	if err != nil {
		return nil, err
	}

	return toProtoAuthentication(result.Authentication), nil
}

func (s *API) RemoveAuthenticationPassword(ctx context.Context, req *v1.RemoveAuthenticationPasswordRequest) (*v1.Authentication, error) {
	userID, err := parseAuthenticationName(req.Name)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	result, err := command.Send(ctx, s.commandBus, command.RemovePassword{
		UserID:          userID,
		CurrentPassword: req.CurrentPassword,
	})
	if err != nil {
		return nil, err
	}

	return toProtoAuthentication(result.Authentication), nil
}

func (s *API) LinkAuthenticationOAuthProvider(ctx context.Context, req *v1.LinkAuthenticationOAuthProviderRequest) (*v1.Authentication, error) {
	userID, err := parseAuthenticationName(req.Name)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	result, err := command.Send(ctx, s.commandBus, command.LinkOAuthProvider{
		UserID:       userID,
		Provider:     parseOAuthProvider(req.Provider),
		Code:         req.Code,
		RedirectURI:  req.RedirectUri,
		CodeVerifier: req.CodeVerifier,
	})
	if err != nil {
		return nil, err
	}

	return toProtoAuthentication(result.Authentication), nil
}

func (s *API) UnlinkAuthenticationOAuthProvider(ctx context.Context, req *v1.UnlinkAuthenticationOAuthProviderRequest) (*v1.Authentication, error) {
	userID, err := parseAuthenticationName(req.Name)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	result, err := command.Send(ctx, s.commandBus, command.UnlinkOAuthProvider{
		UserID:   userID,
		Provider: parseOAuthProvider(req.Provider),
	})
	if err != nil {
		return nil, err
	}

	return toProtoAuthentication(result.Authentication), nil
}

func (s *API) Register(ctx context.Context, req *v1.RegisterRequest) (*v1.RegisterResponse, error) {
	result, err := command.Send(ctx, s.commandBus, command.Register{
		Username:  req.Username,
		Password:  req.Password,
		UserAgent: parseUserAgent(ctx),
		IPAddress: parseIPAddress(ctx),
	})
	if err != nil {
		return nil, err
	}

	return &v1.RegisterResponse{
		Session:                formatSessionName(result.UserID, result.SessionID),
		AccessToken:            result.AccessToken,
		RefreshToken:           result.RefreshToken,
		AccessTokenExpireTime:  timestamppb.New(result.AccessTokenExpireTime),
		RefreshTokenExpireTime: timestamppb.New(result.RefreshTokenExpireTime),
	}, nil
}

func (s *API) Login(ctx context.Context, req *v1.LoginRequest) (*v1.LoginResponse, error) {
	result, err := command.Send(ctx, s.commandBus, command.Login{
		Identity:  req.Identity,
		Password:  req.Password,
		UserAgent: parseUserAgent(ctx),
		IPAddress: parseIPAddress(ctx),
	})
	if err != nil {
		return nil, err
	}

	return &v1.LoginResponse{
		Session:                formatSessionName(result.UserID, result.SessionID),
		AccessToken:            result.AccessToken,
		RefreshToken:           result.RefreshToken,
		AccessTokenExpireTime:  timestamppb.New(result.AccessTokenExpireTime),
		RefreshTokenExpireTime: timestamppb.New(result.RefreshTokenExpireTime),
	}, nil
}

func (s *API) Authenticate(ctx context.Context, req *v1.AuthenticateRequest) (*v1.AuthenticateResponse, error) {
	result, err := command.Send(ctx, s.commandBus, command.Authenticate{
		Provider:     parseOAuthProvider(req.Provider),
		Code:         req.Code,
		RedirectURI:  req.RedirectUri,
		CodeVerifier: req.CodeVerifier,
		UserAgent:    parseUserAgent(ctx),
		IPAddress:    parseIPAddress(ctx),
	})
	if err != nil {
		return nil, err
	}

	return &v1.AuthenticateResponse{
		Session:                formatSessionName(result.UserID, result.SessionID),
		AccessToken:            result.AccessToken,
		RefreshToken:           result.RefreshToken,
		AccessTokenExpireTime:  timestamppb.New(result.AccessTokenExpireTime),
		RefreshTokenExpireTime: timestamppb.New(result.RefreshTokenExpireTime),
		NewUser:                result.NewUser,
	}, nil
}

func (s *API) Logout(ctx context.Context, req *v1.LogoutRequest) (*v1.LogoutResponse, error) {
	userID, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	sessionID, err := parseSessionID(ctx)
	if err != nil {
		return nil, err
	}

	if _, err := command.Send(ctx, s.commandBus, command.Logout{
		UserID:    userID,
		SessionID: sessionID,
	}); err != nil {
		return nil, err
	}

	return &v1.LogoutResponse{}, nil
}

func (s *API) GetSession(ctx context.Context, req *v1.GetSessionRequest) (*v1.Session, error) {
	userID, sessionID, err := parseSessionName(req.Name)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	result, err := query.Send(ctx, s.queryBus, query.GetSession{
		UserID:    userID,
		SessionID: sessionID,
	})
	if err != nil {
		return nil, err
	}

	return &v1.Session{
		Name:           formatSessionName(result.Session.UserID, result.Session.ID),
		UserAgent:      result.Session.UserAgent,
		IpAddress:      result.Session.IPAddress,
		CreateTime:     timestamppb.New(result.Session.CreateTime),
		LastActiveTime: timestamppb.New(result.Session.LastActiveTime),
		ExpireTime:     timestamppb.New(result.Session.ExpireTime),
	}, nil
}

func (s *API) ListSessions(ctx context.Context, req *v1.ListSessionsRequest) (*v1.ListSessionsResponse, error) {
	userID, err := parseUserName(req.Parent)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	result, err := query.Send(ctx, s.queryBus, query.ListSessions{
		UserID: userID,
	})
	if err != nil {
		return nil, err
	}

	sessions := make([]*v1.Session, len(result.Sessions))
	for i, session := range result.Sessions {
		sessions[i] = &v1.Session{
			Name:           formatSessionName(session.UserID, session.ID),
			UserAgent:      session.UserAgent,
			IpAddress:      session.IPAddress,
			CreateTime:     timestamppb.New(session.CreateTime),
			LastActiveTime: timestamppb.New(session.LastActiveTime),
			ExpireTime:     timestamppb.New(session.ExpireTime),
		}
	}

	return &v1.ListSessionsResponse{
		Sessions: sessions,
	}, nil
}

func (s *API) RefreshSession(ctx context.Context, req *v1.RefreshSessionRequest) (*v1.RefreshSessionResponse, error) {
	userID, sessionID, err := parseSessionName(req.Name)
	if err != nil {
		return nil, err
	}

	result, err := command.Send(ctx, s.commandBus, command.RefreshSession{
		UserID:       userID,
		SessionID:    sessionID,
		RefreshToken: req.RefreshToken,
		UserAgent:    parseUserAgent(ctx),
		IPAddress:    parseIPAddress(ctx),
	})
	if err != nil {
		return nil, err
	}

	return &v1.RefreshSessionResponse{
		AccessToken:           result.AccessToken,
		AccessTokenExpireTime: timestamppb.New(result.AccessTokenExpireTime),
	}, nil
}

func (s *API) RevokeSession(ctx context.Context, req *v1.RevokeSessionRequest) (*v1.RevokeSessionResponse, error) {
	userID, sessionID, err := parseSessionName(req.Name)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(userID) {
		userID = subject
	}

	if userID != subject {
		return nil, ErrForbidden
	}

	if _, err := command.Send(ctx, s.commandBus, command.RevokeSession{
		UserID:    userID,
		SessionID: sessionID,
	}); err != nil {
		return nil, err
	}

	return &v1.RevokeSessionResponse{}, nil
}

func (s *API) BatchRevokeSessions(ctx context.Context, req *v1.BatchRevokeSessionsRequest) (*v1.BatchRevokeSessionsResponse, error) {
	parentUserID, err := parseUserName(req.Parent)
	if err != nil {
		return nil, err
	}

	subject, err := parseSubject(ctx)
	if err != nil {
		return nil, err
	}

	if isSelf(parentUserID) {
		parentUserID = subject
	}

	if parentUserID != subject {
		return nil, ErrForbidden
	}

	sessionIDs := make([]string, len(req.Names))
	for i, name := range req.Names {
		userID, sessionID, err := parseSessionName(name)
		if err != nil {
			return nil, err
		}

		if isSelf(userID) {
			userID = subject
		}

		if userID != parentUserID {
			return nil, ErrSessionParentMismatch
		}

		sessionIDs[i] = sessionID
	}

	if _, err := command.Send(ctx, s.commandBus, command.BatchRevokeSessions{
		UserID:     parentUserID,
		SessionIDs: sessionIDs,
	}); err != nil {
		return nil, err
	}

	return &v1.BatchRevokeSessionsResponse{}, nil
}

func isSelf(userID string) bool {
	return userID == "me"
}

func parseSubject(ctx context.Context) (string, error) {
	claims, ok := kjwt.FromContext(ctx)
	if !ok {
		return "", ErrUnauthenticated
	}

	subject, err := claims.GetSubject()
	if err != nil || subject == "" {
		return "", ErrUnauthenticated
	}

	return subject, nil
}

func parseSessionID(ctx context.Context) (string, error) {
	claims, ok := kjwt.FromContext(ctx)
	if !ok {
		return "", ErrUnauthenticated
	}

	mapClaims, ok := claims.(jwt.MapClaims)
	if !ok {
		return "", ErrUnauthenticated
	}

	sessionID, ok := mapClaims["sid"].(string)
	if !ok || sessionID == "" {
		return "", ErrUnauthenticated
	}

	return sessionID, nil
}

func parseUserName(name string) (string, error) {
	var userID string
	if err := resourcename.Sscan(name, userResourcePattern, &userID); err != nil {
		return "", ErrInvalidUserResourceName
	}

	return userID, nil
}

func formatUserName(userID string) string {
	return resourcename.Sprint(userResourcePattern, userID)
}

func parseAuthenticationName(name string) (string, error) {
	var userID string
	if err := resourcename.Sscan(name, authenticationResourcePattern, &userID); err != nil {
		return "", ErrInvalidAuthenticationResourceName
	}

	return userID, nil
}

func formatAuthenticationName(userID string) string {
	return resourcename.Sprint(authenticationResourcePattern, userID)
}

func parseSessionName(name string) (string, string, error) {
	var userID, sessionID string
	if err := resourcename.Sscan(name, sessionResourcePattern, &userID, &sessionID); err != nil {
		return "", "", ErrInvalidSessionResourceName
	}

	return userID, sessionID, nil
}

func formatSessionName(userID, sessionID string) string {
	return resourcename.Sprint(sessionResourcePattern, userID, sessionID)
}

func parseUserAgent(ctx context.Context) string {
	md, ok := metadata.FromServerContext(ctx)
	if !ok {
		return ""
	}

	return md.Get("x-client-user-agent")
}

func parseIPAddress(ctx context.Context) string {
	md, ok := metadata.FromServerContext(ctx)
	if !ok {
		return ""
	}

	return md.Get("x-client-ip")
}

func parseOAuthProvider(provider v1.OAuthProvider) string {
	switch provider {
	case v1.OAuthProvider_OAUTH_PROVIDER_GOOGLE:
		return "google"
	case v1.OAuthProvider_OAUTH_PROVIDER_APPLE:
		return "apple"
	case v1.OAuthProvider_OAUTH_PROVIDER_META:
		return "meta"
	default:
		return ""
	}
}

func toProtoAuthentication(auth common.AuthenticationResult) *v1.Authentication {
	oauthProviders := make([]v1.OAuthProvider, 0, len(auth.OAuthProviders))
	for _, provider := range auth.OAuthProviders {
		switch provider {
		case "google":
			oauthProviders = append(oauthProviders, v1.OAuthProvider_OAUTH_PROVIDER_GOOGLE)
		case "apple":
			oauthProviders = append(oauthProviders, v1.OAuthProvider_OAUTH_PROVIDER_APPLE)
		case "meta":
			oauthProviders = append(oauthProviders, v1.OAuthProvider_OAUTH_PROVIDER_META)
		}
	}

	return &v1.Authentication{
		Name:           formatAuthenticationName(auth.UserID),
		PasswordSet:    auth.PasswordSet,
		OauthProviders: oauthProviders,
	}
}
