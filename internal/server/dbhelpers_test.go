package server

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
)

func shortenRetryIntervals(t *testing.T) {
	t.Helper()
	original := retryIntervals
	retryIntervals = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	t.Cleanup(func() { retryIntervals = original })
}

func TestIsRetriableDBError(t *testing.T) {
	tests := []struct {
		name      string
		testErr   error
		retriable bool
	}{
		{
			name:      "Error nil",
			testErr:   nil,
			retriable: false,
		},
		{
			name:      "Common error",
			testErr:   errors.New("test error"),
			retriable: false,
		},
		{
			name:      "Context canceled",
			testErr:   context.Canceled,
			retriable: false,
		},
		{
			name:      "Context deadline",
			testErr:   context.DeadlineExceeded,
			retriable: false,
		},
		{
			name:      "Wrapped context deadline",
			testErr:   errors.Join(errors.New("test error"), context.DeadlineExceeded),
			retriable: false,
		},
		{
			name:      "Error unique violation (Class 23)",
			testErr:   &pgconn.PgError{Code: pgerrcode.UniqueViolation},
			retriable: false,
		},
		{
			name:      "Error connection failure (Class 08)",
			testErr:   &pgconn.PgError{Code: pgerrcode.ConnectionFailure},
			retriable: true,
		},
		{
			name:      "Error connection exception (Class 08)",
			testErr:   &pgconn.PgError{Code: pgerrcode.ConnectionException},
			retriable: true,
		},
		{
			name:      "Error serialization failure (Class 40)",
			testErr:   &pgconn.PgError{Code: pgerrcode.SerializationFailure},
			retriable: true,
		},
		{
			name:      "Error deadlock detected (Class 40)",
			testErr:   &pgconn.PgError{Code: pgerrcode.DeadlockDetected},
			retriable: true,
		},
		{
			name:      "Error bad connection",
			testErr:   driver.ErrBadConn,
			retriable: true,
		},
		{
			name:      "Error net.Error (DNS)",
			testErr:   &net.DNSError{IsTimeout: true},
			retriable: true,
		},
		{
			name:      "Error net.Error (connection refused)",
			testErr:   &net.OpError{Op: "dial", Err: errors.New("connection refused")},
			retriable: true,
		},
		{
			name:      "Error io.EOF",
			testErr:   io.EOF,
			retriable: true,
		},
		{
			name:      "Error io.ErrUnexpectedEOF",
			testErr:   io.ErrUnexpectedEOF,
			retriable: true,
		},
		{
			name:      "Wrapped io.ErrUnexpectedEOF",
			testErr:   errors.Join(errors.New("read tcp"), io.ErrUnexpectedEOF),
			retriable: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.retriable, isRetriableDBError(test.testErr))
		})
	}
}

func TestRetryOnConnectionErrorSucceedsAfterRetries(t *testing.T) {
	shortenRetryIntervals(t)

	calls := 0
	err := retryOnConnectionError(context.Background(), testSugar(), func() error {
		calls++
		if calls < 3 {
			return driver.ErrBadConn
		}
		return nil
	})
	assert.NoError(t, err)
	assert.Equal(t, 3, calls)
}

func TestRetryOnConnectionErrorBadConnection(t *testing.T) {
	shortenRetryIntervals(t)

	calls := 0
	err := retryOnConnectionError(context.Background(), testSugar(), func() error {
		calls++
		return driver.ErrBadConn
	})
	assert.ErrorIs(t, err, driver.ErrBadConn)
	assert.Equal(t, 4, calls)
}

func TestRetryOnConnectionErrorContextCancel(t *testing.T) {
	shortenRetryIntervals(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	calls := 0
	err := retryOnConnectionError(ctx, testSugar(), func() error {
		calls++
		return driver.ErrBadConn
	})
	assert.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, 1, calls)
}

func TestRetryOnConnectionErrorNonRetriableNoRetry(t *testing.T) {
	shortenRetryIntervals(t)

	calls := 0
	testErr := errors.New("test error")
	err := retryOnConnectionError(context.Background(), testSugar(), func() error {
		calls++
		return testErr
	})
	assert.ErrorIs(t, err, testErr)
	assert.Equal(t, 1, calls)
}
