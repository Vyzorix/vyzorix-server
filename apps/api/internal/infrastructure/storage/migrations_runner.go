package storage

import (
	"database/sql"

	mig "github.com/VinnsEdesigner/vyzorix/apps/api/internal/infrastructure/storage/migrations"
)

// runMigrations applies the schema steps owned by the migrations package.
func runMigrations(db *sql.DB) error {
	return mig.Run(db)
}
