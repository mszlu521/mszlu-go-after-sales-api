package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"
)

func main() {
	databasePath := flag.String("db", "./workbench.sqlite3", "course SQLite file")
	migrateOnly := flag.Bool("migrate", false, "apply the course schema migration and exit")
	port := flag.String("port", "8097", "loopback HTTP port")
	flag.Parse()
	if err := run(*databasePath, *migrateOnly, *port); err != nil {
		log.Printf("server stopped: %v", err)
		os.Exit(1)
	}
}

func run(databasePath string, migrateOnly bool, port string) error {
	db, err := openDatabase(databasePath)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	if migrateOnly {
		if err := migrate(db); err != nil {
			return err
		}
		log.Printf("migration 001_after_sales applied to %s", databasePath)
		return nil
	}
	var migrationCount int64
	if err := db.Table("schema_migrations").Where("version = ?", "001_after_sales").Count(&migrationCount).Error; err != nil {
		return fmt.Errorf("check course migration: %w", err)
	}
	if migrationCount != 1 {
		return fmt.Errorf("course migration is missing; run `go run . -db %q -migrate` before starting", databasePath)
	}
	server := &http.Server{
		Handler:           newRouter(db),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second,
	}
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		return fmt.Errorf("listen on 127.0.0.1:%s failed: %w", port, err)
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, terminationSignals()...)
	defer signal.Stop(stop)
	return serveUntilStopped(listener, server, stop, 5*time.Second)
}
