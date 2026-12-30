// Package repository (site) is the PostgreSQL implementation of the site module's core.Store.
//
// One repository per table (setting.go, menu.go, message.go), each built on a *db.Executor.
// Store bundles them into the single core.Store the service sees.
package repository

import (
	core "github.com/dwi-mahardika05/go-pawcore/core/site"
	dbx "github.com/dwi-mahardika05/go-pawcore/db"
)

// Store bundles the repositories. The embedded repositories promote their methods, so a method
// added to a repository is automatically part of the Store.
type Store struct {
	*SettingRepository
	*MenuRepository
	*MessageRepository
}

var _ core.Store = (*Store)(nil)

// NewStore builds the Store on the pools of rw.
func NewStore(rw *dbx.ReaderWriter) *Store {
	x := dbx.NewExecutor(rw)
	return &Store{
		SettingRepository: NewSettingRepository(x),
		MenuRepository:    NewMenuRepository(x),
		MessageRepository: NewMessageRepository(x),
	}
}
