package dto

import (
	"time"

	core "github.com/dwi-mahardika05/go-pawcore/core/site"
	model "github.com/dwi-mahardika05/go-pawcore/model/site"
)

// ---------------------------------------------------------------- settings

type SettingResponse struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	Group     string `json:"group"`
	Label     string `json:"label"`
	InputType string `json:"input_type"`
	IsPublic  bool   `json:"is_public"`
}

func NewSettingResponse(s model.Setting) SettingResponse {
	return SettingResponse{Key: s.Key, Value: s.Value, Group: s.Group, Label: s.Label, InputType: s.InputType, IsPublic: s.IsPublic}
}

// SettingListResponse is every setting. There are a few dozen at most and the set is fixed by a
// migration, so it is not paged.
type SettingListResponse struct {
	Items []SettingResponse `json:"items"`
}

func NewSettingListResponse(list []model.Setting) SettingListResponse {
	items := make([]SettingResponse, len(list))
	for i, s := range list {
		items[i] = NewSettingResponse(s)
	}
	return SettingListResponse{Items: items}
}

// UpdateSettingsRequest maps setting keys to their new values: {"values": {"site_name": "..."}}.
type UpdateSettingsRequest struct {
	Values map[string]string `json:"values"`
}

// ---------------------------------------------------------------- menus

// MenuItemRequest is one link of a menu. is_active defaults to true when left out.
type MenuItemRequest struct {
	Label      string            `json:"label"`
	URL        string            `json:"url"`
	OpenNewTab bool              `json:"open_new_tab"`
	IsActive   *bool             `json:"is_active"`
	Children   []MenuItemRequest `json:"children"`
}

// SetMenuRequest replaces the whole menu of the location in the route.
type SetMenuRequest struct {
	Items []MenuItemRequest `json:"items"`
}

func (r SetMenuRequest) Model() []model.MenuItem { return menuItemModels(r.Items) }

func menuItemModels(items []MenuItemRequest) []model.MenuItem {
	out := make([]model.MenuItem, len(items))
	for i, it := range items {
		active := it.IsActive == nil || *it.IsActive
		out[i] = model.MenuItem{Label: it.Label, URL: it.URL, OpenNewTab: it.OpenNewTab, IsActive: active, Children: menuItemModels(it.Children)}
	}
	return out
}

type MenuItemResponse struct {
	ID         string             `json:"id"`
	Label      string             `json:"label"`
	URL        string             `json:"url"`
	OpenNewTab bool               `json:"open_new_tab"`
	IsActive   bool               `json:"is_active"`
	Children   []MenuItemResponse `json:"children"`
}

type MenuResponse struct {
	Location string             `json:"location"`
	Items    []MenuItemResponse `json:"items"`
}

func NewMenuResponse(m model.Menu) MenuResponse {
	return MenuResponse{Location: m.Location, Items: menuItemResponses(m.Items)}
}

func menuItemResponses(items []model.MenuItem) []MenuItemResponse {
	out := make([]MenuItemResponse, len(items))
	for i, it := range items {
		out[i] = MenuItemResponse{ID: it.ID, Label: it.Label, URL: it.URL, OpenNewTab: it.OpenNewTab, IsActive: it.IsActive, Children: menuItemResponses(it.Children)}
	}
	return out
}

// MenuListResponse is the header and footer menus.
type MenuListResponse struct {
	Items []MenuResponse `json:"items"`
}

func NewMenuListResponse(list []model.Menu) MenuListResponse {
	items := make([]MenuResponse, len(list))
	for i, m := range list {
		items[i] = NewMenuResponse(m)
	}
	return MenuListResponse{Items: items}
}

// ---------------------------------------------------------------- contact messages

// ContactRequest is the public contact form.
type ContactRequest struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Subject string `json:"subject"`
	Message string `json:"message"`
}

// Input adds where the request came from (set by the handler, never by the client).
func (r ContactRequest) Input(ip, userAgent string) core.ContactInput {
	return core.ContactInput{Name: r.Name, Email: r.Email, Subject: r.Subject, Message: r.Message, IP: ip, UserAgent: userAgent}
}

// SetMessageReadRequest marks a message read or unread. read is required.
type SetMessageReadRequest struct {
	Read *bool `json:"read"`
}

type MessageResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Subject   string    `json:"subject"`
	Message   string    `json:"message"`
	IP        string    `json:"ip"`
	IsRead    bool      `json:"is_read"`
	CreatedAt time.Time `json:"created_at"`
}

func NewMessageResponse(m model.Message) MessageResponse {
	return MessageResponse{ID: m.ID, Name: m.Name, Email: m.Email, Subject: m.Subject, Message: m.Body, IP: m.IP, IsRead: m.IsRead, CreatedAt: m.CreatedAt}
}

// MessageListResponse is a page of messages plus the overall number of unread ones.
type MessageListResponse struct {
	ListResponse[MessageResponse]
	Unread int `json:"unread"`
}

func NewMessageListResponse(l core.MessageList) MessageListResponse {
	return MessageListResponse{ListResponse: NewListResponse(l.Result, NewMessageResponse), Unread: l.Unread}
}
