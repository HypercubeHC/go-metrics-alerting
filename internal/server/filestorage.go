package server

import (
	"database/sql"

	"go.uber.org/zap"

	"github.com/HypercubeHC/go-metrics-alerting.git/internal/config"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/handler"
	"github.com/HypercubeHC/go-metrics-alerting.git/internal/storage"
)

type FileStorage struct {
	*storage.MemStorage[string, []byte]
	onWrite func()
}

func NewFileStorage(strg *storage.MemStorage[string, []byte], onWrite func()) *FileStorage {
	return &FileStorage{MemStorage: strg, onWrite: onWrite}
}

func (fs *FileStorage) Set(name string, val []byte) {
	fs.MemStorage.Set(name, val)
	fs.onWrite()
}

func (fs *FileStorage) Update(name string, fn func(prev []byte) []byte) {
	fs.MemStorage.Update(name, fn)
	fs.onWrite()
}

func SetupStorages(conf *config.ServerConfig, sugar *zap.SugaredLogger, db *sql.DB) (gauge, counter handler.Repository, saver *FileSaver) {
	if db != nil {
		if err := RunMigrations(db); err != nil {
			sugar.Errorf("Failed to run migrations. Back to file storage: %v", err)
		} else {
			return NewPostgresStorage(db, handler.GaugeType, sugar), NewPostgresStorage(db, handler.CounterType, sugar), nil
		}
	}

	gaugeStorage, counterStorage := storage.New[string, []byte](), storage.New[string, []byte]()
	gauge, counter = gaugeStorage, counterStorage

	if conf.FileStoragePath == "" {
		return gauge, counter, nil
	}

	saver = NewFileSaver(conf.FileStoragePath, gaugeStorage, counterStorage)
	if conf.Restore {
		if err := saver.Load(); err != nil {
			sugar.Errorf("Failed to restore metrics from %s: %v", conf.FileStoragePath, err)
		}
	}

	if conf.StoreInterval == 0 {
		syncSave := func() { SaveMetrics(saver, sugar, "") }
		gauge = NewFileStorage(gaugeStorage, syncSave)
		counter = NewFileStorage(counterStorage, syncSave)
	} else {
		go RunStoreTicker(saver, conf.StoreInterval, sugar)
	}
	return gauge, counter, saver
}
