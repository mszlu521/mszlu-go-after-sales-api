CREATE TABLE tickets (
  id TEXT PRIMARY KEY,
  owner_id TEXT NOT NULL,
  subject TEXT NOT NULL CHECK (length(subject) BETWEEN 3 AND 120),
  body TEXT NOT NULL CHECK (length(body) BETWEEN 5 AND 4000),
  status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'needs_information', 'resolved')),
  version INTEGER NOT NULL DEFAULT 1 CHECK (version > 0),
  created_at DATETIME NOT NULL,
  updated_at DATETIME NOT NULL
);
CREATE INDEX tickets_owner_created ON tickets(owner_id, created_at DESC, id);
CREATE INDEX tickets_review_queue ON tickets(status, created_at, id);

CREATE TABLE idempotency_records (
  owner_id TEXT NOT NULL,
  idempotency_key TEXT NOT NULL CHECK (length(idempotency_key) BETWEEN 8 AND 80),
  request_hash TEXT NOT NULL CHECK (length(request_hash) = 64),
  ticket_id TEXT NOT NULL UNIQUE REFERENCES tickets(id),
  created_at DATETIME NOT NULL,
  PRIMARY KEY (owner_id, idempotency_key)
);

CREATE TABLE audit_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ticket_id TEXT NOT NULL REFERENCES tickets(id),
  actor_id TEXT NOT NULL,
  event_type TEXT NOT NULL CHECK (event_type IN ('ticket.created', 'ticket.reviewed')),
  from_status TEXT,
  to_status TEXT NOT NULL,
  reason TEXT NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL
);
CREATE INDEX audit_events_ticket ON audit_events(ticket_id, id);
