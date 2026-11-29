package server

import (
	"database/sql"

	_ "github.com/jackc/pgx/v5/stdlib"
	"go.uber.org/zap"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/handler"
)

func OpenDatabase(databaseDSN string, sugar *zap.SugaredLogger) (handler.Pinger, func()) {
	if databaseDSN == "" {
		return nil, func() {}
	}
	pinger, err := sql.Open("pgx", databaseDSN)
	if err != nil {
		sugar.Fatalf("Database connection is unreachble: %v", err)
	}
	return pinger, func() {
		pinger.Close()
	}
}
