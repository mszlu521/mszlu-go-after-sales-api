package main

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"
)

func newTicketServiceTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := openDatabase(filepath.Join(t.TempDir(), "service.sqlite3"))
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
	return db
}

func TestCreateOrReplayTicketIsIdempotentPerOwner(t *testing.T) {
	db := newTicketServiceTestDB(t)
	now := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	input := ticketInput{Subject: "下载问题", Body: "课程资料下载失败"}
	first, replay, err := createOrReplayTicket(db, "learner-a", "request-0001", input, now)
	if err != nil || replay || first.OwnerID != "learner-a" {
		t.Fatalf("first result=%+v replay=%v err=%v", first, replay, err)
	}
	again, replay, err := createOrReplayTicket(db, "learner-a", "request-0001", input, now.Add(time.Second))
	if err != nil || !replay || again.ID != first.ID {
		t.Fatalf("replay result=%+v replay=%v err=%v", again, replay, err)
	}
	if _, _, err := createOrReplayTicket(db, "learner-a", "request-0001", ticketInput{Subject: "其他问题", Body: "同一个键提交了不同内容"}, now); !errors.Is(err, errConflict) {
		t.Fatalf("changed request error=%v", err)
	}
	other, replay, err := createOrReplayTicket(db, "learner-b", "request-0001", input, now)
	if err != nil || replay || other.ID == first.ID || other.OwnerID != "learner-b" {
		t.Fatalf("other owner result=%+v replay=%v err=%v", other, replay, err)
	}
	var tickets, idempotency, events int64
	if err := db.Model(&Ticket{}).Count(&tickets).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&IdempotencyRecord{}).Count(&idempotency).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&AuditEvent{}).Count(&events).Error; err != nil {
		t.Fatal(err)
	}
	if tickets != 2 || idempotency != 2 || events != 2 {
		t.Fatalf("rows tickets=%d idempotency=%d events=%d", tickets, idempotency, events)
	}
}

func TestCreateOrReplayTicketConcurrentIsSingleRow(t *testing.T) {
	db := newTicketServiceTestDB(t)
	input := ticketInput{Subject: "下载问题", Body: "课程资料下载失败"}
	const requests = 8
	var wg sync.WaitGroup
	var mu sync.Mutex
	ids := make(map[string]bool)
	created := 0
	errs := make(chan error, requests)
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ticket, replay, err := createOrReplayTicket(db, "learner-a", "request-0001", input, time.Now().UTC())
			if err != nil {
				errs <- err
				return
			}
			mu.Lock()
			defer mu.Unlock()
			ids[ticket.ID] = true
			if !replay {
				created++
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	var tickets, idempotency, events int64
	if err := db.Model(&Ticket{}).Count(&tickets).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&IdempotencyRecord{}).Count(&idempotency).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&AuditEvent{}).Count(&events).Error; err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || created != 1 || tickets != 1 || idempotency != 1 || events != 1 {
		t.Fatalf("ids=%d created=%d rows tickets=%d idempotency=%d events=%d", len(ids), created, tickets, idempotency, events)
	}
}

func TestCreateTicketAuditFailureRollsBack(t *testing.T) {
	db := newTicketServiceTestDB(t)
	trigger := `CREATE TRIGGER reject_ticket_created BEFORE INSERT ON audit_events
		WHEN NEW.event_type = 'ticket.created'
		BEGIN SELECT RAISE(ABORT, 'audit unavailable'); END;`
	if err := db.Exec(trigger).Error; err != nil {
		t.Fatal(err)
	}
	_, _, err := createOrReplayTicket(db, "learner-a", "request-0001", ticketInput{Subject: "下载问题", Body: "课程资料下载失败"}, time.Now().UTC())
	if err == nil {
		t.Fatal("expected audit insert to fail")
	}
	var tickets, idempotency, events int64
	if err := db.Model(&Ticket{}).Count(&tickets).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&IdempotencyRecord{}).Count(&idempotency).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&AuditEvent{}).Count(&events).Error; err != nil {
		t.Fatal(err)
	}
	if tickets != 0 || idempotency != 0 || events != 0 {
		t.Fatalf("partial create remained: tickets=%d idempotency=%d events=%d", tickets, idempotency, events)
	}
}
