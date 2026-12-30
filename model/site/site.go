package model

import "time"

// Setting is one site-wide value (site name, logo, contact details, ...). The set of keys is
// fixed by a migration; the administrator only changes values.
type Setting struct {
	Key       string
	Value     string
	Group     string // general | seo | contact | social | landing
	Label     string
	InputType string // text | textarea | image | url | email | layout | background | blocks | font | toggle | phone | location | chrome | theme
	IsPublic  bool
}

// MenuItem is one link of a navigation menu. A menu is two levels deep at most.
type MenuItem struct {
	ID         string
	Label      string
	URL        string
	OpenNewTab bool
	IsActive   bool
	Children   []MenuItem
}

// Menu is the navigation of one place on the site.
type Menu struct {
	Location string // header | footer
	Items    []MenuItem
}

// Message is a message sent through the public contact form.
type Message struct {
	ID        string
	Name      string
	Email     string
	Subject   string
	Body      string
	IP        string
	UserAgent string
	IsRead    bool
	CreatedAt time.Time
}
