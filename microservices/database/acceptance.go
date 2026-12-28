// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build gbl_acceptance

package main

import (
	"errors"

	orm "github.com/gblgo/contrib/orm/gorm"
)

var basic orm.BaseMapper[User, int64]

// Combine custom SQL with the built-in CRUD methods.
// 将自定义 SQL 与内置的增删改查方法配合使用。
// @Mapper
type TestMapper interface {
	// @Select("SELECT id, name FROM gbl_demo_users WHERE id = @id")
	One(id int64) *User
	// @Select("SELECT COUNT(*) FROM gbl_demo_users")
	Total() int64
	// @Insert("INSERT INTO gbl_demo_users (id,name) VALUES (@id,@name)")
	Add(id int64, name string)
	// @Insert("INSERT INTO gbl_demo_users (id,name) VALUES (@id,@name)")
	TryAdd(id int64, name string) (int64, error)
	// @Update("UPDATE gbl_demo_users SET name = @name WHERE id = @id")
	Set(id int64, name string) int64
	// @Delete("DELETE FROM gbl_demo_users WHERE id = @id")
	Remove(id int64) error
}

var custom TestMapper

// @Transactional
func acceptDuplicate() (handled bool, err error) {
	custom.Add(10, "first")
	_, err = custom.TryAdd(10, "duplicate")
	if err == nil {
		return false, errors.New("expected a duplicate")
	}
	return true, users.UpdateName(10, "accepted")
}

// @Transactional
func returnFailure() error {
	custom.Add(11, "first")
	_, err := custom.TryAdd(11, "duplicate")
	return err
}

// @Transactional
func manualRollback() {
	custom.Add(12, "first")
	if _, err := custom.TryAdd(12, "duplicate"); err != nil {
		panic(err)
	}
}

// @Transactional
func automaticRollback() {
	custom.Add(13, "first")
	custom.Add(13, "duplicate")
}

// @Transactional
func nested() int64 {
	custom.Add(14, "outer")
	if returnFailure() == nil {
		panic("expected inner error")
	}
	return custom.Set(14, "saved")
}
