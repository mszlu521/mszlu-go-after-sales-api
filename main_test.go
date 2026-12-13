package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"
)

func testRouter(t *testing.T) (*gorm.DB, http.Handler) {
	t.Helper()
	db, err := openDatabase(filepath.Join(t.TempDir(), "workbench.sqlite3"))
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
	return db, newRouter(db)
}

func perform(handler http.Handler, method, path, token, key string, body any) *httptest.ResponseRecorder {
	var encoded []byte
	if body != nil {
		encoded, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(encoded))
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	return response
}

func decodeTicket(t *testing.T, response *httptest.ResponseRecorder) Ticket {
	t.Helper()
	var ticket Ticket
	if err := json.Unmarshal(response.Body.Bytes(), &ticket); err != nil {
		t.Fatalf("decode ticket response %q: %v", response.Body.String(), err)
	}
	return ticket
}

func TestCreateReplayAndKeyConflict(t *testing.T) {
	db, handler := testRouter(t)
	input := map[string]string{"subject": "源码下载异常", "body": "下载链接返回 503"}
	created := perform(handler, http.MethodPost, "/v1/tickets", "learner-a-token", "request-0001", input)
	if created.Code != http.StatusCreated {
		t.Fatalf("first status=%d body=%s", created.Code, created.Body.String())
	}
	first := decodeTicket(t, created)
	if first.OwnerID != "learner-a" || first.Status != "open" || first.Version != 1 {
		t.Fatalf("unexpected ticket: %+v", first)
	}
	replay := perform(handler, http.MethodPost, "/v1/tickets", "learner-a-token", "request-0001", input)
	if replay.Code != http.StatusOK || decodeTicket(t, replay).ID != first.ID {
		t.Fatalf("replay status=%d body=%s", replay.Code, replay.Body.String())
	}
	changed := perform(handler, http.MethodPost, "/v1/tickets", "learner-a-token", "request-0001", map[string]string{"subject": "其他请求", "body": "同一个 key 不可复用"})
	if changed.Code != http.StatusConflict {
		t.Fatalf("changed input status=%d body=%s", changed.Code, changed.Body.String())
	}
	var ticketCount int64
	if err := db.Model(&Ticket{}).Count(&ticketCount).Error; err != nil || ticketCount != 1 {
		t.Fatalf("ticket count=%d err=%v", ticketCount, err)
	}
}

func TestOwnerIsolationRolesAndAuditRead(t *testing.T) {
	db, handler := testRouter(t)
	created := perform(handler, http.MethodPost, "/v1/tickets", "learner-a-token", "request-0002", map[string]string{"subject": "源码下载异常", "body": "下载链接返回 503"})
	if created.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	ticket := decodeTicket(t, created)
	if response := perform(handler, http.MethodGet, "/v1/tickets/"+ticket.ID, "learner-b-token", "", nil); response.Code != http.StatusNotFound {
		t.Fatalf("cross-owner read status=%d", response.Code)
	}
	if response := perform(handler, http.MethodGet, "/v1/review-queue", "learner-a-token", "", nil); response.Code != http.StatusForbidden {
		t.Fatalf("learner review queue status=%d", response.Code)
	}
	if response := perform(handler, http.MethodGet, "/v1/review-queue", "operator-token", "", nil); response.Code != http.StatusOK {
		t.Fatalf("operator review queue status=%d", response.Code)
	}
	audit := perform(handler, http.MethodGet, "/v1/tickets/"+ticket.ID+"/audit", "learner-a-token", "", nil)
	if audit.Code != http.StatusOK || !bytes.Contains(audit.Body.Bytes(), []byte("ticket.created")) {
		t.Fatalf("owner audit status=%d body=%s", audit.Code, audit.Body.String())
	}
	var count int64
	if err := db.Model(&Ticket{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("ticket count=%d err=%v", count, err)
	}
}

func TestReviewUsesExpectedVersionAndCommitsAudit(t *testing.T) {
	db, handler := testRouter(t)
	created := perform(handler, http.MethodPost, "/v1/tickets", "learner-a-token", "request-0003", map[string]string{"subject": "源码下载异常", "body": "下载链接返回 503"})
	ticket := decodeTicket(t, created)
	decision := map[string]any{"decision": "needs_information", "reason": "请提供下载时间", "expectedVersion": 1}
	reviewed := perform(handler, http.MethodPost, "/v1/tickets/"+ticket.ID+"/review", "operator-token", "", decision)
	if reviewed.Code != http.StatusOK {
		t.Fatalf("review status=%d body=%s", reviewed.Code, reviewed.Body.String())
	}
	result := decodeTicket(t, reviewed)
	if result.Status != "needs_information" || result.Version != 2 {
		t.Fatalf("review result=%+v", result)
	}
	stale := perform(handler, http.MethodPost, "/v1/tickets/"+ticket.ID+"/review", "operator-token", "", decision)
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale review status=%d", stale.Code)
	}
	if response := perform(handler, http.MethodGet, "/v1/tickets/"+ticket.ID+"/audit", "learner-a-token", "", nil); response.Code != http.StatusOK {
		t.Fatalf("audit status=%d", response.Code)
	} else {
		var events []AuditEvent
		if err := json.Unmarshal(response.Body.Bytes(), &events); err != nil {
			t.Fatal(err)
		}
		if len(events) != 2 || events[1].EventType != "ticket.reviewed" {
			t.Fatalf("audit events=%+v", events)
		}
	}
	var events int64
	if err := db.Model(&AuditEvent{}).Where("ticket_id = ?", ticket.ID).Count(&events).Error; err != nil || events != 2 {
		t.Fatalf("event count=%d err=%v", events, err)
	}
}

func TestAuditFailureRollsBackReview(t *testing.T) {
	db, handler := testRouter(t)
	created := perform(handler, http.MethodPost, "/v1/tickets", "learner-a-token", "request-0004", map[string]string{"subject": "源码下载异常", "body": "下载链接返回 503"})
	ticket := decodeTicket(t, created)
	if err := db.Exec(`CREATE TRIGGER reject_review_audit BEFORE INSERT ON audit_events WHEN NEW.event_type = 'ticket.reviewed' BEGIN SELECT RAISE(ABORT, 'audit unavailable'); END`).Error; err != nil {
		t.Fatal(err)
	}
	response := perform(handler, http.MethodPost, "/v1/tickets/"+ticket.ID+"/review", "operator-token", "", map[string]any{"decision": "resolved", "reason": "已确认", "expectedVersion": 1})
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("review status=%d body=%s", response.Code, response.Body.String())
	}
	var unchanged Ticket
	if err := db.First(&unchanged, "id = ?", ticket.ID).Error; err != nil {
		t.Fatal(err)
	}
	if unchanged.Status != "open" || unchanged.Version != 1 {
		t.Fatalf("failed review changed ticket: %+v", unchanged)
	}
}

func TestConcurrentSameKeyCreatesOneTicket(t *testing.T) {
	db, handler := testRouter(t)
	const workers = 8
	responses := make([]int, workers)
	var wait sync.WaitGroup
	for i := range workers {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			response := perform(handler, http.MethodPost, "/v1/tickets", "learner-a-token", "concurrent-0001", map[string]string{"subject": "源码下载异常", "body": "下载链接返回 503"})
			responses[index] = response.Code
		}(i)
	}
	wait.Wait()
	created := 0
	replayed := 0
	for _, status := range responses {
		switch status {
		case http.StatusCreated:
			created++
		case http.StatusOK:
			replayed++
		default:
			t.Fatalf("unexpected concurrent response status=%d", status)
		}
	}
	if created != 1 || replayed != workers-1 {
		t.Fatalf("created=%d replayed=%d", created, replayed)
	}
	var count int64
	if err := db.Model(&Ticket{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("ticket count=%d err=%v", count, err)
	}
}

func TestMigrationIsRepeatableAndStrictRequestBoundaries(t *testing.T) {
	db, handler := testRouter(t)
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		body   string
		typ    string
		status int
	}{
		{name: "unknown field", body: `{"subject":"异常","body":"下载失败","ownerId":"learner-b"}`, typ: "application/json", status: http.StatusBadRequest},
		{name: "second JSON value", body: `{"subject":"异常","body":"下载失败"} {}`, typ: "application/json", status: http.StatusBadRequest},
		{name: "wrong content type", body: `{"subject":"异常","body":"下载失败"}`, typ: "text/plain", status: http.StatusUnsupportedMediaType},
		{name: "oversized body", body: `{"subject":"异常","body":"` + strings.Repeat("x", maxBodyBytes) + `"}`, typ: "application/json", status: http.StatusRequestEntityTooLarge},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1/tickets", strings.NewReader(test.body))
			req.Header.Set("Authorization", "Bearer learner-a-token")
			req.Header.Set("Idempotency-Key", "request-0005")
			req.Header.Set("Content-Type", test.typ)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != test.status {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
	unauthenticated := httptest.NewRecorder()
	handler.ServeHTTP(unauthenticated, httptest.NewRequest(http.MethodGet, "/v1/tickets", nil))
	if unauthenticated.Code != http.StatusUnauthorized || unauthenticated.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("unauthenticated status=%d headers=%v", unauthenticated.Code, unauthenticated.Header())
	}
}

func TestInitialMigrationRefusesUnversionedDatabaseWithoutChangingIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.sqlite3")
	db, err := openDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE application_data (id INTEGER PRIMARY KEY, value TEXT NOT NULL)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO application_data(value) VALUES (?)", "keep-me").Error; err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	db, err = openDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	err = migrate(db)
	if err == nil || !strings.Contains(err.Error(), "nonempty, unversioned") {
		t.Fatalf("migration error=%v", err)
	}
	sqlDB, err = db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("refused migration changed the existing database file")
	}
}
