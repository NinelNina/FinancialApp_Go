package api

import (
	"bytes"
	"context"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"log"
	"maps"
	"net/http"
	"time"
)

func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %v", r.Method, r.URL.Path, time.Since(start))
	})
}

const DefaultTimeout = 2 * time.Second

type bufferedResponse struct {
	header http.Header
	status int
	bytes.Buffer
}

func (b *bufferedResponse) Header() http.Header { return b.header }
func (b *bufferedResponse) WriteHeader(code int) {
	if b.status == 0 {
		b.status = code
	}
}
func (b *bufferedResponse) Write(data []byte) (int, error) {
	b.WriteHeader(http.StatusOK)
	return b.Buffer.Write(data)
}

func Timeout(next http.Handler, timeout time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		response := &bufferedResponse{header: make(http.Header)}
		done := make(chan any, 1)
		go func() {
			defer func() { done <- recover() }()
			next.ServeHTTP(response, r.WithContext(ctx))
		}()
		select {
		case failure := <-done:
			if failure != nil {
				panic(failure)
			}
		case <-ctx.Done():
			writeTimeout(w)
			return
		}
		if ctx.Err() != nil {
			writeTimeout(w)
			return
		}
		maps.Copy(w.Header(), response.header)
		if response.status != 0 {
			w.WriteHeader(response.status)
		}
		_, _ = response.WriteTo(w)
	})
}

func writeTimeout(w http.ResponseWriter) {
	writeError(w, http.StatusGatewayTimeout, "request timed out or canceled")
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch status.Code(err) {
	case codes.InvalidArgument:
		writeError(w, http.StatusBadRequest, status.Convert(err).Message())
	case codes.Unauthenticated:
		writeError(w, http.StatusUnauthorized, status.Convert(err).Message())
	case codes.AlreadyExists, codes.FailedPrecondition, codes.Aborted:
		writeError(w, http.StatusConflict, status.Convert(err).Message())
	case codes.DeadlineExceeded, codes.Canceled:
		writeTimeout(w)
	default:
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}
