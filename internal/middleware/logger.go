package middleware

import (
	"net/http"
	"time"

	"go.uber.org/zap"
)

type responseWriter struct {
	http.ResponseWriter
	statusCode   int
	responseSize int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *responseWriter) Write(bytesToWrite []byte) (int, error) {
	if rw.statusCode == 0 {
		rw.statusCode = http.StatusOK
	}
	size, err := rw.ResponseWriter.Write(bytesToWrite)
	rw.responseSize += size
	return size, err
}

func LogMiddleware(logger *zap.SugaredLogger) func(http.Handler) http.Handler {
	return func(logMiddleware http.Handler) http.Handler {
		return http.HandlerFunc(func(resWriter http.ResponseWriter, request *http.Request) {
			start := time.Now()
			midResWriter := &responseWriter{ResponseWriter: resWriter}
			logMiddleware.ServeHTTP(midResWriter, request)

			logger.Infow("*INFO* request",
				"uri", request.RequestURI,
				"method", request.Method,
				"timeExecution", time.Since(start),
				"statusCode", midResWriter.statusCode,
				"responseSize", midResWriter.responseSize,
			)
		})
	}
}
