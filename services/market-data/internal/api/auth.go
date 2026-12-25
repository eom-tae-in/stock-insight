package api

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/eom-tae-in/stock-insight/services/market-data/internal/tracing"
)

const (
	audience = "stock-insight-api"
	// 사용자 토큰과 서비스 토큰은 scope로 구분한다(ADR-0023, ADR-0026).
	scopeUser     = "openid"
	scopeInternal = "internal"
	// 토큰의 scope가 아니라 사용자 토큰의 admin 표시로 확인한다.
	scopeAdmin = "admin"
)

// Auth는 auth 서비스가 발급한 access 토큰을 확인한다.
type Auth struct{ verifier *oidc.IDTokenVerifier }

// NewAuth는 jwksURI의 열쇠로 서명을, issuer와 받는 곳과 만료를 확인한다. 열쇠는 처음 쓸 때 받아 둔다.
func NewAuth(ctx context.Context, issuer, jwksURI string) *Auth {
	client := &http.Client{Timeout: 5 * time.Second, Transport: tracing.Transport()}
	keys := oidc.NewRemoteKeySet(oidc.ClientContext(ctx, client), jwksURI)
	return &Auth{oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: audience})}
}

// allow는 scopes 가운데 하나가 있는 토큰만 통과시킨다.
func (a *Auth) allow(next handler, scopes ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := a.check(r, scopes); err != nil {
			writeError(w, r, err)
			return
		}
		if err := next(w, r); err != nil {
			writeError(w, r, err)
		}
	}
}

func (a *Auth) check(r *http.Request, scopes []string) error {
	denied := &problem{status: http.StatusUnauthorized, code: "UNAUTHENTICATED"}
	scheme, raw, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || raw == "" {
		return denied
	}
	token, err := a.verifier.Verify(r.Context(), raw)
	if err != nil {
		if strings.Contains(err.Error(), "fetching keys") {
			// auth에 닿지 못한 것이다. 401로 답하면 멀쩡한 로그인이 끊긴다.
			slog.ErrorContext(r.Context(), "signing keys are not reachable", "error", err)
			return &problem{status: http.StatusServiceUnavailable, code: "UPSTREAM_UNAVAILABLE", retryAfter: time.Second}
		}
		return denied
	}
	var claims struct {
		Scope []string `json:"scope"`
		Admin bool     `json:"admin"`
	}
	if err := token.Claims(&claims); err != nil {
		return denied
	}
	if claims.Admin && slices.Contains(claims.Scope, scopeUser) && slices.Contains(scopes, scopeAdmin) {
		return nil
	}
	if slices.ContainsFunc(claims.Scope, func(scope string) bool { return slices.Contains(scopes, scope) }) {
		return nil
	}
	if slices.Contains(scopes, scopeUser) {
		return denied // 사용자 API의 약속서에는 403이 없다
	}
	return &problem{status: http.StatusForbidden, code: "FORBIDDEN"}
}
