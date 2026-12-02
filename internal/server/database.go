package server

import (
	"database/sql"

	_ "github.com/jackc/pgx/v5/stdlib"
	"go.uber.org/zap"
)

func OpenDatabase(databaseDSN string, sugar *zap.SugaredLogger) (*sql.DB, func()) {
	if databaseDSN == "" {
		return nil, func() {}
	}
	db, err := sql.Open("pgx", databaseDSN)
	if err != nil {
		sugar.Fatalf("Database connection is unreachble: %v", err)
	}
	return db, func() {
		db.Close()
	}
}
