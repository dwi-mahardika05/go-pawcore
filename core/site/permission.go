package core

// Permission codes this module enforces. The permissions themselves live in the database
// (migration 00005_site.sql); these are the names the code checks for.
const (
	permSettingManage = "setting:manage" // change settings and menus, read the unpublished parts
	permMessageManage = "message:manage" // read, mark and delete contact messages
)
