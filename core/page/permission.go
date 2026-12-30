package core

// Permission codes this module enforces. The permission itself lives in the database
// (migration 00006_page.sql).
const permPageManage = "page:manage" // create, edit, publish and delete pages; see drafts
