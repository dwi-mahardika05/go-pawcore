package model

type Role struct {
	ID          string
	Name        string
	Description string
	IsSystem    bool
	Permissions []string
}
