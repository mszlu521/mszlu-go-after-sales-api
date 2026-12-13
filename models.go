package main

import "time"

type Ticket struct {
	ID        string    `json:"id" gorm:"primaryKey;size:36"`
	OwnerID   string    `json:"ownerId" gorm:"not null;index:idx_tickets_owner_created,priority:1"`
	Subject   string    `json:"subject" gorm:"not null"`
	Body      string    `json:"body" gorm:"not null"`
	Status    string    `json:"status" gorm:"not null"`
	Version   int       `json:"version" gorm:"not null"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt" gorm:"index:idx_tickets_owner_created,priority:2,sort:desc"`
}

type IdempotencyRecord struct {
	OwnerID        string    `gorm:"primaryKey;size:80"`
	IdempotencyKey string    `gorm:"primaryKey;size:80"`
	RequestHash    string    `gorm:"not null;size:64"`
	TicketID       string    `gorm:"not null;uniqueIndex;size:36"`
	CreatedAt      time.Time `gorm:"not null"`
}

type AuditEvent struct {
	ID         uint      `json:"id" gorm:"primaryKey"`
	TicketID   string    `json:"ticketId" gorm:"not null;index:idx_audit_ticket"`
	ActorID    string    `json:"actorId" gorm:"not null"`
	EventType  string    `json:"type" gorm:"not null"`
	FromStatus *string   `json:"from"`
	ToStatus   string    `json:"to" gorm:"not null"`
	Reason     string    `json:"reason" gorm:"not null;default:''"`
	CreatedAt  time.Time `json:"createdAt" gorm:"not null;index:idx_audit_ticket"`
}
