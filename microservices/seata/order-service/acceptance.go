// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build gbl_acceptance

package main

import (
	"github.com/gblgo/gbl"
	"github.com/go-sql-driver/mysql"
)

// @Mapper
type FailureMapper interface {
	// @Insert("INSERT INTO purchase_order (id, quantity) VALUES (@id, @quantity)")
	Duplicate(id int64, quantity int)
}

var failures FailureMapper

// @GlobalTransactional
func failAfterDeduction(id int64, quantity int) error {
	if err := placeOrder(id, quantity); err != nil {
		return err
	}
	// This deliberate duplicate has no error result. The generated Mapper
	// must panic after both real branches committed under the same XID.
	// 刻意触发重复写入。该方法没有错误返回值，两个真实分支在同一 XID 下提交后，生成的 Mapper 必须触发 panic。
	failures.Duplicate(id, quantity)
	return nil
}

// @Post("/test/abort/{id}/{quantity}")
func abortOrder(c *gbl.Context, id int64, quantity int) {
	defer func() {
		if v := recover(); v != nil {
			if e, ok := v.(*mysql.MySQLError); ok && e.Number == 1062 {
				c.AbortWithStatusString(409, "rolled back after panic")
			}
			panic(v)
		}
	}()
	if err := failAfterDeduction(id, quantity); err != nil {
		c.AbortWithStatusString(503, "failed before duplicate")
	}
}
