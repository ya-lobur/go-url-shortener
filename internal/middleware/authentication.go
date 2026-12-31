package middleware

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
)

const sessionCookieName = "user_session"

type sessionContextKey struct{}

// Session identifies the user for this request, including a newly issued session.
type Session struct {
	UserID         string
	ReplacedCookie bool
}

func SessionFromContext(ctx context.Context) Session {
	session, _ := ctx.Value(sessionContextKey{}).(Session)
	return session
}

func Authenticate(secret string) func(handler http.Handler) http.Handler {
	key := []byte(secret)
	if len(key) == 0 {
		key = make([]byte, sha256.Size)
		rand.Read(key)
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var session Session
			cookie, err := r.Cookie(sessionCookieName)
			if err == nil {
				session.UserID = verifiedUserID(key, cookie.Value)
				session.ReplacedCookie = session.UserID == ""
			}
			if session.UserID == "" {
				session.UserID = rand.Text()
				w.Header().Set("Cache-Control", "no-store")
				http.SetCookie(w, &http.Cookie{
					Name:     sessionCookieName,
					Value:    session.UserID + "." + hex.EncodeToString(sessionTag(key, session.UserID)),
					Path:     "/",
					Secure:   r.TLS != nil,
					HttpOnly: true,
					SameSite: http.SameSiteLaxMode,
				})
			}

			ctx := context.WithValue(r.Context(), sessionContextKey{}, session)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func verifiedUserID(key []byte, value string) string {
	id, tag, ok := strings.Cut(value, ".")
	if !ok || id == "" || len(tag) != hex.EncodedLen(sha256.Size) {
		return ""
	}
	provided, err := hex.DecodeString(tag)
	if err != nil || !hmac.Equal(provided, sessionTag(key, id)) {
		return ""
	}
	return id
}

func sessionTag(key []byte, id string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id))
	return mac.Sum(nil)
}
