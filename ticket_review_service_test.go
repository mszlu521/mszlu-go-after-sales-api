package main

import (
	"errors"
	"testing"
	"time"

)

func TestReviewTicketUsesExpectedVersionAndAudits(t *testing.T) {
	db := newTicketServiceTestDB(t)
	created, _, err := createOrReplayTicket(db, "learner-a", "request-0001", ticketInput{Subject: "下载问题", Body: "课程资料下载失败"}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	input := reviewInput{Decision: "needs_information", Reason: "请补充下载时间", ExpectedVersion: 1}
	if _, err := reviewTicketTransaction(db, created.ID, "operator-01", reviewInput{Decision: "resolved", Reason: "已确认", ExpectedVersion: 2}, time.Now().UTC()); !errors.Is(err, errConflict) {
		t.Fatalf("old page error=%v", err)
	}
	var unchanged Ticket
	if err := db.First(&unchanged, "id = ?", created.ID).Error; err != nil {
		t.Fatal(err)
	}
	if unchanged.Status != "open" || unchanged.Version != 1 {
		t.Fatalf("stale request changed ticket: %+v", unchanged)
	}
	updated, err := reviewTicketTransaction(db, created.ID, "operator-01", input, time.Now().UTC())
	if err != nil || updated.Status != input.Decision || updated.Version != 2 {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
	if _, err := reviewTicketTransaction(db, created.ID, "operator-02", input, time.Now().UTC()); !errors.Is(err, errConflict) {
		t.Fatalf("already-reviewed error=%v", err)
	}
	var count int64
	if err := db.Model(&AuditEvent{}).Where("ticket_id = ?", created.ID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("audit events=%d, want create plus one review", count)
	}
}

func TestReviewTicketAuditFailureRollsBack(t *testing.T) {
	db := newTicketServiceTestDB(t)
	created, _, err := createOrReplayTicket(db, "learner-a", "request-0001", ticketInput{Subject: "下载问题", Body: "课程资料下载失败"}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	trigger := `CREATE TRIGGER reject_ticket_review BEFORE INSERT ON audit_events
		WHEN NEW.event_type = 'ticket.reviewed'
		BEGIN SELECT RAISE(ABORT, 'audit unavailable'); END;`
	if err := db.Exec(trigger).Error; err != nil {
		t.Fatal(err)
	}
	_, err = reviewTicketTransaction(db, created.ID, "operator-01", reviewInput{Decision: "resolved", Reason: "已确认", ExpectedVersion: 1}, time.Now().UTC())
	if err == nil {
		t.Fatal("expected audit insert to fail")
	}
	var unchanged Ticket
	if err := db.First(&unchanged, "id = ?", created.ID).Error; err != nil {
		t.Fatal(err)
	}
	if unchanged.Status != "open" || unchanged.Version != 1 {
		t.Fatalf("failed review changed ticket: %+v", unchanged)
	}
	var count int64
	if err := db.Model(&AuditEvent{}).Where("ticket_id = ?", created.ID).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("audit events=%d, want only ticket.created", count)
	}
}
