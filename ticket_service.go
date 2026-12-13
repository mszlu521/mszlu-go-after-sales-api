package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var errConflict = errors.New("idempotency key conflicts with an earlier request")

func createOrReplayTicket(db *gorm.DB, ownerID, key string, input ticketInput, now time.Time) (Ticket, bool, error) {
	encoded, _ := json.Marshal(input)
	digest := sha256.Sum256(encoded)
	hash := hex.EncodeToString(digest[:])
	id := uuid.NewString()
	ticket := Ticket{ID: id, OwnerID: ownerID, Subject: input.Subject, Body: input.Body, Status: "open", Version: 1, CreatedAt: now, UpdatedAt: now}
	event := AuditEvent{TicketID: id, ActorID: ownerID, EventType: "ticket.created", ToStatus: "open", CreatedAt: now}
	replay := false
	err := db.Transaction(func(tx *gorm.DB) error {
		var existing IdempotencyRecord
		lookup := tx.Where("owner_id = ? AND idempotency_key = ?", ownerID, key).First(&existing).Error
		if lookup == nil {
			if existing.RequestHash != hash {
				return errConflict
			}
			ticket = Ticket{}
			if err := tx.First(&ticket, "id = ?", existing.TicketID).Error; err != nil {
				return err
			}
			replay = true
			return nil
		}
		if !errors.Is(lookup, gorm.ErrRecordNotFound) {
			return lookup
		}
		if err := tx.Create(&ticket).Error; err != nil {
			return err
		}
		if err := tx.Create(&IdempotencyRecord{OwnerID: ownerID, IdempotencyKey: key, RequestHash: hash, TicketID: id, CreatedAt: now}).Error; err != nil {
			return err
		}
		return tx.Create(&event).Error
	})
	if err != nil && !errors.Is(err, errConflict) {
		var existing IdempotencyRecord
		if lookup := db.Where("owner_id = ? AND idempotency_key = ?", ownerID, key).First(&existing).Error; lookup == nil {
			if existing.RequestHash != hash {
				return Ticket{}, false, errConflict
			}
			ticket = Ticket{}
			if lookup = db.First(&ticket, "id = ?", existing.TicketID).Error; lookup == nil {
				return ticket, true, nil
			}
		}
	}
	return ticket, replay, err
}
