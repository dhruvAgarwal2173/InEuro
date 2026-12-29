// Command migrate applies database migrations as the schema owner.
package main

import (
	"database/sql"
	"log"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"sarvam-hackathon26/server/db"
	"sarvam-hackathon26/server/internal/platform"
)

func main() {
	conn, err := sql.Open("pgx", platform.MustEnv("MIGRATE_DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	goose.SetBaseFS(db.Migrations)
	if err := goose.SetDialect("postgres"); err != nil {
		log.Fatal(err)
	}
	if err := goose.Up(conn, "migrations"); err != nil {
		log.Fatal(err)
	}
}
