package organizations

// DepartmentID identifies a Department. It is a random identifier and never changes.
type DepartmentID string

// Department is an area of an Organization.
type Department struct {
	ID           DepartmentID
	Organization ID
	Name         string
	Code         string
}

// DepartmentInput is what an Organization Admin supplies for a Department. Code may be empty.
type DepartmentInput struct {
	Name string
	Code string
}

// Settings are the Organization details an Organization Admin can change.
type Settings struct {
	Name     string
	TimeZone string
}
