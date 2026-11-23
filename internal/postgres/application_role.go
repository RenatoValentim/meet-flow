package postgres

// ApplicationRole is the database role that holds the only privileges the served application has.
// Migrate creates it without login. Schema changes stay with the role that runs Migrate.
const ApplicationRole = "meet_flow_application"
