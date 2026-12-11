package server

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"time"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/handler"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/storage"
)

var retryIntervals = []time.Duration{time.Second, 3 * time.Second, 5 * time.Second}

type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

type querier interface {
	QueryRow(query string, args ...any) *sql.Row
}

func (ps *PostgresStorage) selectValue(q querier, name string) ([]byte, error) {
	var value sql.NullFloat64
	var delta sql.NullInt64
	err := q.QueryRow(
		`SELECT value, delta FROM metrics 
		WHERE id = $1 AND mtype = $2`,
		name, ps.mtype).Scan(&value, &delta)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ps.encode(value, delta), nil
}

func (ps *PostgresStorage) encode(value sql.NullFloat64, delta sql.NullInt64) []byte {
	if ps.mtype == handler.GaugeType {
		return storage.GaugeToBytes(storage.Gauge(value.Float64))
	}
	return storage.CounterToBytes(storage.Counter(delta.Int64))
}

func (ps *PostgresStorage) decode(val []byte) (value, delta any) {
	if ps.mtype == handler.GaugeType {
		return float64(storage.BytesToGauge(val)), nil
	}
	return nil, int64(storage.BytesToCounter(val))
}

func (ps *PostgresStorage) upsert(e execer, name string, val []byte) error {
	value, delta := ps.decode(val)
	_, err := e.Exec(
		`INSERT INTO metrics (id, mtype, value, delta) 
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (id, mtype) 
		DO UPDATE SET value = EXCLUDED.value, delta = EXCLUDED.delta`,
		name, ps.mtype, value, delta)
	return err
}

func (ps *PostgresStorage) selectForUpdate(transaction *sql.Tx, name string) ([]byte, error) {
	var value sql.NullFloat64
	var delta sql.NullInt64
	err := transaction.QueryRow(
		`SELECT value, delta FROM metrics 
		WHERE id = $1 AND mtype = $2 FOR UPDATE`,
		name, ps.mtype).Scan(&value, &delta)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return ps.encode(value, delta), nil
}

func (ps *PostgresStorage) updateOnce(name string, fn func(prev []byte) []byte) error {
	transaction, err := ps.db.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()

	prev, err := ps.selectForUpdate(transaction, name)
	if err != nil {
		return err
	}
	if err := ps.upsert(transaction, name, fn(prev)); err != nil {
		return err
	}
	return transaction.Commit()
}

func isRetriableDBError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgerrcode.IsConnectionException(pgErr.Code) || pgerrcode.IsTransactionRollback(pgErr.Code)
	}
	var netErr net.Error
	return errors.As(err, &netErr) ||
		errors.Is(err, driver.ErrBadConn) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF)
}

func retryOnConnectionError(ctx context.Context, sugar *zap.SugaredLogger, op func() error) error {
	err := op()
	for attempt, interval := range retryIntervals {
		if !isRetriableDBError(err) {
			return err
		}
		sugar.Warnf("Retriable DB error, retry %d/%d in %s: %v", attempt+1, len(retryIntervals), interval, err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
		err = op()
	}
	return err
}
