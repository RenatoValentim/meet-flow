package meetings

import "github.com/google/uuid"

func isCanonicalUUID(raw string) bool {
	parsed, err := uuid.Parse(raw)
	return err == nil && parsed.String() == raw
}
