package main

import "gorm.io/gorm"

func listTicketsForOwner(db *gorm.DB, ownerID string) ([]Ticket, error) {
	var tickets []Ticket
	err := db.Where("owner_id = ?", ownerID).Order("created_at DESC, id").Find(&tickets).Error
	return tickets, err
}

func findTicketForOwner(db *gorm.DB, ticketID, ownerID string) (Ticket, error) {
	var ticket Ticket
	err := db.Where("id = ? AND owner_id = ?", ticketID, ownerID).First(&ticket).Error
	return ticket, err
}

func listAuditEventsForOwner(db *gorm.DB, ticketID, ownerID string) ([]AuditEvent, error) {
	var ticket Ticket
	if err := db.Select("id").Where("id = ? AND owner_id = ?", ticketID, ownerID).First(&ticket).Error; err != nil {
		return nil, err
	}
	var events []AuditEvent
	err := db.Where("ticket_id = ?", ticket.ID).Order("id").Find(&events).Error
	return events, err
}
