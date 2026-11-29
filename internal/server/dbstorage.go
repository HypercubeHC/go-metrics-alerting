package server

import (
	"context"
	"database/sql"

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
	val, err := ps.selectValue(ps.db, name)
	if err != nil {
		ps.sugar.Errorf("Error with SELECT query for get %s: %v", name, err)
		return nil, false
	}
	return val, val != nil
}

func (ps *PostgresStorage) Set(name string, val []byte) {
	if err := ps.upsert(ps.db, name, val); err != nil {
		ps.sugar.Errorf("Error with INSERT INTO query for set %s: %v", name, err)
	}
}

func (ps *PostgresStorage) Update(name string, fn func(prev []byte) []byte) {
	transaction, err := ps.db.Begin()
	if err != nil {
		ps.sugar.Errorf("Error with transaction for update %s: %v", name, err)
		return
	}
	defer transaction.Rollback()

	prev, err := ps.selectForUpdate(transaction, name)
	if err != nil {
		ps.sugar.Errorf("Error with query for update %s: %v", name, err)
		return
	}

	if err := ps.upsert(transaction, name, fn(prev)); err != nil {
		ps.sugar.Errorf("Error with execution transaction for update %s: %v", name, err)
		return
	}
	if err := transaction.Commit(); err != nil {
		ps.sugar.Errorf("Error with commit transaction for update %s: %v", name, err)
	}
}

func (ps *PostgresStorage) Keys() []string {
	var keys []string
	rows, err := ps.db.Query(`SELECT id FROM metrics WHERE mtype = $1`, ps.mtype)
	if err != nil {
		ps.sugar.Errorf("Postgres Keys: %v", err)
		return nil
	}
	defer rows.Close()

	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			ps.sugar.Errorf("Error with row scan: %v", err)
			return keys
		}
		keys = append(keys, name)
	}
	if err := rows.Err(); err != nil {
		ps.sugar.Errorf("Error with rows iteration: %v", err)
	}
	return keys
}

func (ps *PostgresStorage) Iter(ctx context.Context, fn func(name string, val []byte) error) error {
	rows, err := ps.db.QueryContext(ctx, `SELECT id, value, delta FROM metrics WHERE mtype = $1`, ps.mtype)
	if err != nil {
		ps.sugar.Errorf("Error with SELECT query: %v", err)
		return err
	}
	defer rows.Close()

	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return err
		}
		var name string
		var value sql.NullFloat64
		var delta sql.NullInt64
		if err := rows.Scan(&name, &value, &delta); err != nil {
			return err
		}
		if err := fn(name, ps.encode(value, delta)); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (ps *PostgresStorage) Size() int {
	var size int
	if err := ps.db.QueryRow(`SELECT count(*) FROM metrics WHERE mtype = $1`, ps.mtype).Scan(&size); err != nil {
		ps.sugar.Errorf("Postgres Size: %v", err)
	}
	return size
}

func (ps *PostgresStorage) Delete(name string) {
	if _, err := ps.db.Exec(`DELETE FROM metrics WHERE id = $1 AND mtype = $2`, name, ps.mtype); err != nil {
		ps.sugar.Errorf("Postgres Delete %s: %v", name, err)
	}
}
