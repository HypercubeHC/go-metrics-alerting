package server

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenDatabaseEmptyDSN(t *testing.T) {
	pinger, closeDB := OpenDatabase("", testSugar())
	assert.Nil(t, pinger)
	assert.NotPanics(t, closeDB)
}

func TestOpenDatabaseValidDSN(t *testing.T) {
	db, closeDB := OpenDatabase("postgres://testuser:testpass@localhost:5432/db?sslmode=disable", testSugar())
	require.NotNil(t, db)
	assert.NotPanics(t, closeDB)
}
