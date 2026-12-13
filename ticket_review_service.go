package main

import (
	"time"

	"gorm.io/gorm"
)

type reviewInput struct {
	Decision        string `json:"decision"`
	Reason          string `json:"reason"`
	ExpectedVersion int    `json:"expectedVersion"`
}

func reviewTicketTransaction(db *gorm.DB, ticketID, actorID string, input reviewInput, now time.Time) (Ticket, error) {
	var updated Ticket
	err := db.Transaction(func(tx *gorm.DB) error {
		var before Ticket
		if err := tx.Where("id = ?", ticketID).First(&before).Error; err != nil {
			return err
		}
		result := tx.Model(&Ticket{}).Where("id = ? AND status = ? AND version = ?", before.ID, "open", input.ExpectedVersion).
			Updates(map[string]any{"status": input.Decision, "version": gorm.Expr("version + 1"), "updated_at": now})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return errConflict
		}
		from := before.Status
		event := AuditEvent{TicketID: before.ID, ActorID: actorID, EventType: "ticket.reviewed", FromStatus: &from,
			ToStatus: input.Decision, Reason: input.Reason, CreatedAt: now}
		if err := tx.Create(&event).Error; err != nil {
			return err
		}
		return tx.First(&updated, "id = ?", before.ID).Error
	})
	return updated, err
}
