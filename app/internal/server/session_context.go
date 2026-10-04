package server

import (
	"context"
	"crypto/subtle"
	"net/http"
)

type sessionContext struct {
	UserID    int64
	CSRFToken string
}

type sessionContextKey struct{}

func WithSession(request *http.Request, userID int64, csrfToken string) *http.Request {
	ctx := context.WithValue(request.Context(), sessionContextKey{}, sessionContext{
		UserID: userID, CSRFToken: csrfToken,
	})
	return request.WithContext(ctx)
}

func SessionUserID(request *http.Request) (int64, bool) {
	session, ok := request.Context().Value(sessionContextKey{}).(sessionContext)
	return session.UserID, ok && session.UserID != 0
}

func SessionCSRFToken(request *http.Request) (string, bool) {
	session, ok := request.Context().Value(sessionContextKey{}).(sessionContext)
	return session.CSRFToken, ok && session.CSRFToken != ""
}

func ValidCSRFToken(request *http.Request, submitted string) bool {
	expected, ok := SessionCSRFToken(request)
	if !ok || len(expected) != len(submitted) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(submitted)) == 1
}
