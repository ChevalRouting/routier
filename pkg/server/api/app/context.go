package app

import (
	"context"
	"net/http"
	"strings"
)

const FriendUserPrefix = "_friend:"

type ctxKey string

const (
	appKey      ctxKey = "app"
	usernameKey ctxKey = "username"
	unixUserKey ctxKey = "unix_user"
	readOnlyKey ctxKey = "read_only"
)

func FromContext(ctx context.Context) *App {
	v, _ := ctx.Value(appKey).(*App)
	return v
}

func UsernameFromContext(ctx context.Context) string {
	v, _ := ctx.Value(usernameKey).(string)
	return v
}

func WithUsername(ctx context.Context, username string) context.Context {
	return context.WithValue(ctx, usernameKey, username)
}

func UnixUserFromContext(ctx context.Context) string {
	v, _ := ctx.Value(unixUserKey).(string)
	return v
}

func WithUnixUser(ctx context.Context, username string) context.Context {
	return context.WithValue(ctx, unixUserKey, username)
}

func ReadOnlyFromContext(ctx context.Context) bool {
	v, _ := ctx.Value(readOnlyKey).(bool)
	return v
}

func WithReadOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, readOnlyKey, true)
}

func FriendUsername(ctx context.Context) (string, bool) {
	u := UsernameFromContext(ctx)
	if name, ok := strings.CutPrefix(u, FriendUserPrefix); ok {
		return name, true
	}

	return "", false
}

func (a *App) Inject() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler { return withApp(a, next) }
}

func withApp(a *App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), appKey, a)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
