package server

import (
	"database/sql/driver"
	"errors"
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
			name:      "Error connection failure",
			testErr:   &pgconn.PgError{Code: pgerrcode.ConnectionFailure},
			retriable: true,
		},
		{
			name:      "Error connection exception",
			testErr:   &pgconn.PgError{Code: pgerrcode.ConnectionException},
			retriable: true,
		},
		{
			name:      "Error unique violation",
			testErr:   &pgconn.PgError{Code: pgerrcode.UniqueViolation},
			retriable: false,
		},
		{
			name:      "Error bad connection",
			testErr:   driver.ErrBadConn,
			retriable: true,
		},
		{
			name:      "Common error",
			testErr:   errors.New("test error"),
			retriable: false,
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
	err := retryOnConnectionError(func() error {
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
	err := retryOnConnectionError(func() error {
		calls++
		return driver.ErrBadConn
	})
	assert.ErrorIs(t, err, driver.ErrBadConn)
	assert.Equal(t, 4, calls)
}

func TestRetryOnConnectionErrorNonRetriableNoRetry(t *testing.T) {
	shortenRetryIntervals(t)

	calls := 0
	testErr := errors.New("test error")
	err := retryOnConnectionError(func() error {
		calls++
		return testErr
	})
	assert.ErrorIs(t, err, testErr)
	assert.Equal(t, 1, calls)
}
