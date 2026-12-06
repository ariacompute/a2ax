package gateway

import (
	"crypto/subtle"
	"io"
	"net/http"
	"strings"

	"github.com/a2aproject/a2a-go/v2/a2asrv"
)

const bearerPrefix = "Bearer "

func authMiddleware(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		if req.URL.Path == a2asrv.WellKnownAgentCardPath {
			next.ServeHTTP(rw, req)
			return
		}

		header := req.Header.Get("Authorization")
		provided := ""
		if strings.HasPrefix(header, bearerPrefix) {
			provided = strings.TrimSpace(strings.TrimPrefix(header, bearerPrefix))
		}
		if subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
			rw.Header().Set("WWW-Authenticate", "Bearer")
			rw.Header().Set("Content-Type", "application/json")
			rw.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(rw, `{"error":"unauthenticated"}`)
			return
		}

		next.ServeHTTP(rw, req)
	})
}
