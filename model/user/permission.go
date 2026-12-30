package model

// Permission is one row of the permissions table. Roles are built from permission codes.
type Permission struct {
	ID          string
	Code        string
	Resource    string
	Action      string
	Description string
}
