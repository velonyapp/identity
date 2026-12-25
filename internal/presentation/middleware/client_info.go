package middleware

import (
	"context"
	"net"
	"net/netip"
	"strings"

	"github.com/go-kratos/kratos/v3/metadata"
	"github.com/go-kratos/kratos/v3/middleware"
	"github.com/go-kratos/kratos/v3/middleware/selector"
	"github.com/go-kratos/kratos/v3/transport"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/grpc/peer"
)

type ClientInfo middleware.Middleware

func NewClientInfo() ClientInfo {
	operations := map[string]struct{}{
		"/velony.identity.api.v1.IdentityService/Register":       {},
		"/velony.identity.api.v1.IdentityService/Login":          {},
		"/velony.identity.api.v1.IdentityService/Authenticate":   {},
		"/velony.identity.api.v1.IdentityService/RefreshSession": {},
	}

	extract := func(next middleware.Handler) middleware.Handler {
		return func(ctx context.Context, req any) (any, error) {
			md, ok := metadata.FromServerContext(ctx)
			if ok {
				md = md.Clone()
			} else {
				md = metadata.New()
			}

			md.Set("x-client-user-agent", parseUserAgent(ctx))
			md.Set("x-client-ip", parseIPAddress(ctx))

			return next(metadata.NewServerContext(ctx, md), req)
		}
	}

	selected := selector.Server(extract).
		Match(func(_ context.Context, operation string) bool {
			_, ok := operations[operation]
			return ok
		}).
		Build()

	return ClientInfo(selected)
}

func (m ClientInfo) Middleware() middleware.Middleware {
	return middleware.Middleware(m)
}

func parseUserAgent(ctx context.Context) string {
	tr, ok := transport.FromServerContext(ctx)
	if !ok {
		return ""
	}

	return tr.RequestHeader().Get("User-Agent")
}

func parseIPAddress(ctx context.Context) string {
	remoteIP := parseRemoteIP(ctx)
	if remoteIP == "" {
		return ""
	}

	if !isTrustedProxy(remoteIP) {
		return remoteIP
	}

	tr, ok := transport.FromServerContext(ctx)
	if !ok {
		return remoteIP
	}

	if xff := tr.RequestHeader().Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		for i := len(parts) - 1; i >= 0; i-- {
			candidate := strings.TrimSpace(parts[i])
			if candidate == "" {
				continue
			}
			if !isTrustedProxy(candidate) {
				return candidate
			}
		}
	}

	if realIP := strings.TrimSpace(tr.RequestHeader().Get("X-Real-IP")); realIP != "" {
		return realIP
	}

	return remoteIP
}

func parseRemoteIP(ctx context.Context) string {
	if req, ok := khttp.RequestFromServerContext(ctx); ok && req != nil {
		host, _, err := net.SplitHostPort(req.RemoteAddr)
		if err != nil {
			return req.RemoteAddr
		}
		return host
	}

	if p, ok := peer.FromContext(ctx); ok && p != nil {
		if tcpAddr, ok := p.Addr.(*net.TCPAddr); ok {
			return tcpAddr.IP.String()
		}
	}

	return ""
}

func isTrustedProxy(ip string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return false
	}

	addr = addr.Unmap()
	return addr.IsLoopback() || addr.IsPrivate()
}
