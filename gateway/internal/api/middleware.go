package api

import (
	"context"
	authv1 "gateway/auth/v1"
	"log"
	"net/http"
	"strings"
	"time"
)

const DefaultRequestTimeout = 2 * time.Second

func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %v", r.Method, r.URL.Path, time.Since(start))
	})
}

func Timeout(d time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), d)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func JWTAuth(authClient authv1.AuthServiceClient, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			writeError(w, http.StatusUnauthorized, "требуется авторизация (Bearer токен)")
			return
		}

		token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		if token == "" {
			writeError(w, http.StatusUnauthorized, "пустой токен авторизации")
			return
		}

		resp, err := authClient.ValidateToken(r.Context(), &authv1.ValidateTokenRequest{Token: token})
		if err != nil {
			writeGRPCError(w, r.Context(), err)
			return
		}
		if !resp.GetValid() {
			writeError(w, http.StatusUnauthorized, "недействительный или просроченный токен")
			return
		}

		next(w, r)
	}
}
