package server

import (
	"context"
	"database/sql"
	"errors"

	"go.uber.org/zap"
)

type PostgresStorage struct {
	db    *sql.DB
	mtype string
	sugar *zap.SugaredLogger
}

func NewPostgresStorage(db *sql.DB, mtype string, sugar *zap.SugaredLogger) *PostgresStorage {
	return &PostgresStorage{db: db, mtype: mtype, sugar: sugar}
}

func (ps *PostgresStorage) Get(name string) ([]byte, bool) {
	var val []byte
	err := retryOnConnectionError(context.Background(), ps.sugar, func() error {
		var err error
		val, err = ps.selectValue(ps.db, name)
		return err
	})
	if err != nil {
		ps.sugar.Errorf("Error with SELECT query for get %s: %v", name, err)
		return nil, false
	}
	return val, val != nil
}

func (ps *PostgresStorage) Set(name string, val []byte) {
	err := retryOnConnectionError(context.Background(), ps.sugar, func() error { return ps.upsert(ps.db, name, val) })
	if err != nil {
		ps.sugar.Errorf("Error with INSERT INTO query for set %s: %v", name, err)
	}
}

func (ps *PostgresStorage) Update(name string, fn func(prev []byte) []byte) {
	err := retryOnConnectionError(context.Background(), ps.sugar, func() error { return ps.updateOnce(name, fn) })
	if err != nil {
		ps.sugar.Errorf("Error with update %s: %v", name, err)
	}
}

func (ps *PostgresStorage) Keys() []string {
	var keys []string
	err := retryOnConnectionError(context.Background(), ps.sugar, func() error {
		rows, err := ps.db.Query(`SELECT id FROM metrics WHERE mtype = $1`, ps.mtype)
		if err != nil {
			return err
		}
		defer rows.Close()

		keys = nil
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			keys = append(keys, name)
		}
		return rows.Err()
	})
	if err != nil {
		ps.sugar.Errorf("Error with query for get keys: %v", err)
	}
	return keys
}

func (ps *PostgresStorage) Iter(ctx context.Context, fn func(name string, val []byte) error) error {
	var snapshotStorage []struct {
		name string
		val  []byte
	}
	err := retryOnConnectionError(ctx, ps.sugar, func() error {
		rows, err := ps.db.QueryContext(ctx, `SELECT id, value, delta FROM metrics WHERE mtype = $1`, ps.mtype)
		if err != nil {
			return err
		}
		defer rows.Close()

		snapshotStorage = nil
		for rows.Next() {
			var name string
			var value sql.NullFloat64
			var delta sql.NullInt64
			if err := rows.Scan(&name, &value, &delta); err != nil {
				return err
			}
			snapshotStorage = append(snapshotStorage, struct {
				name string
				val  []byte
			}{
				name: name,
				val:  ps.encode(value, delta),
			})
		}
		return rows.Err()
	})
	if err != nil {
		if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			ps.sugar.Errorf("Error with SELECT query: %v", err)
		}
		return err
	}

	for _, row := range snapshotStorage {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := fn(row.name, row.val); err != nil {
			return err
		}
	}
	return nil
}

func (ps *PostgresStorage) Size() int {
	var size int
	err := retryOnConnectionError(context.Background(), ps.sugar, func() error {
		return ps.db.QueryRow(`SELECT count(*) FROM metrics WHERE mtype = $1`, ps.mtype).Scan(&size)
	})
	if err != nil {
		ps.sugar.Errorf("Error with query for get size: %v", err)
	}
	return size
}

func (ps *PostgresStorage) Delete(name string) {
	err := retryOnConnectionError(context.Background(), ps.sugar, func() error {
		_, err := ps.db.Exec(`DELETE FROM metrics WHERE id = $1 AND mtype = $2`, name, ps.mtype)
		return err
	})
	if err != nil {
		ps.sugar.Errorf("Error with query for delete %s: %v", name, err)
	}
}
