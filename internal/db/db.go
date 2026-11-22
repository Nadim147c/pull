package db

import (
	"database/sql"
	"log"
	"os"
	"path/filepath"
	"sync"

	"github.com/adrg/xdg"
	_ "github.com/glebarez/go-sqlite"
)

type Database struct{ *sql.DB }

var DB = sync.OnceValue(func() *Database {
	dbPath := filepath.Join(xdg.DataHome, "pull", "pull.db")

	err := os.MkdirAll(filepath.Dir(dbPath), 0o750)
	if err != nil {
		log.Fatal(err)
	}

	conn, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)")
	if err != nil {
		log.Fatal(err)
	}

	return &Database{conn}
})
