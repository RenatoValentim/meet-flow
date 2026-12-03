package meetings

import "github.com/RenatoValentim/meet-flow/internal/audit"

const (
	fieldTitle        audit.ChangedField = "title"
	fieldAgenda       audit.ChangedField = "agenda"
	fieldScheduledAt  audit.ChangedField = "scheduled_at"
	fieldConfidential audit.ChangedField = "confidential"
	fieldParticipants audit.ChangedField = "participants"
)
