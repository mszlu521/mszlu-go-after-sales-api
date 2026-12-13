package main

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"gorm.io/gorm"
)

func TestTicketQueriesKeepOwnerBoundary(t *testing.T) {
	db, err := openDatabase(filepath.Join(t.TempDir(), "queries.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	rows := []Ticket{
		{ID: "ticket-a", OwnerID: "learner-a", Subject: "A 的问题", Body: "页面下载失败", Status: "open", Version: 1, CreatedAt: now, UpdatedAt: now},
		{ID: "ticket-b", OwnerID: "learner-b", Subject: "B 的问题", Body: "页面登录失败", Status: "open", Version: 1, CreatedAt: now.Add(time.Second), UpdatedAt: now.Add(time.Second)},
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&AuditEvent{TicketID: "ticket-a", ActorID: "learner-a", EventType: "ticket.created", ToStatus: "open", CreatedAt: now}).Error; err != nil {
		t.Fatal(err)
	}

	got, err := listTicketsForOwner(db, "learner-a")
	if err != nil || len(got) != 1 || got[0].ID != "ticket-a" {
		t.Fatalf("owner list = %#v, err=%v", got, err)
	}
	if _, err := findTicketForOwner(db, "ticket-a", "learner-b"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("cross-owner detail error = %v", err)
	}
	events, err := listAuditEventsForOwner(db, "ticket-a", "learner-b")
	if !errors.Is(err, gorm.ErrRecordNotFound) || len(events) != 0 {
		t.Fatalf("cross-owner audit = %#v, err=%v", events, err)
	}
	events, err = listAuditEventsForOwner(db, "ticket-a", "learner-a")
	if err != nil || len(events) != 1 || events[0].EventType != "ticket.created" {
		t.Fatalf("owner audit = %#v, err=%v", events, err)
	}
}
