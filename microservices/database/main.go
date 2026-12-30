// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// This demo links all three dialects so it can switch databases via configuration.
// A real application only needs the import for its chosen driver.
// 示例同时引入三种方言，方便通过配置切换数据库。实际项目只需引入所选驱动。
package main

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/gblgo/contrib/database"
	orm "github.com/gblgo/contrib/orm/gorm"
	_ "github.com/gblgo/contrib/orm/gorm/mysql"
	_ "github.com/gblgo/contrib/orm/gorm/postgres"
	_ "github.com/gblgo/contrib/orm/gorm/sqlite"
	"github.com/gblgo/gbl"
)

type User struct {
	Id   int64  `json:"id" gorm:"primaryKey;autoIncrement:false"`
	Name string `json:"name"`
}

func (User) TableName() string { return "gbl_demo_users" }

// Only the demo creates a table. Production schema changes belong in migrations.
// 仅示例自动建表，生产环境请通过迁移脚本管理表结构。
var initSchema = sync.OnceValue(func() error {
	db, err := database.DB()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err = db.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS gbl_demo_users (id BIGINT PRIMARY KEY, name VARCHAR(80) NOT NULL)")
	return err
})

func ready(c *gbl.Context) {
	if initSchema() != nil {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "database unavailable")
	}
}

// @Mapper
type UserMapper interface {
	orm.BaseMapper[User, int64]

	// @Select("SELECT id, name FROM gbl_demo_users WHERE name = @name ORDER BY id")
	FindByName(name string) ([]User, error)

	// @Update("UPDATE gbl_demo_users SET name = @name WHERE id = @id")
	UpdateName(id int64, name string) error
}

var users UserMapper

// Read back the update on the same primary connection before commit.
// 提交前通过同一条主库连接读回修改结果。
// @Transactional
func rename(id int64, name string) (*User, error) {
	if err := users.UpdateName(id, name); err != nil {
		return nil, err
	}
	return users.GetById(id)
}

// @Patch("/users/{id}/{name}")
func changeName(c *gbl.Context, id int64, name string) User {
	if id <= 0 || name == "" || len(name) > 80 {
		c.AbortWithStatusString(http.StatusBadRequest, "invalid user")
	}
	ready(c)
	u, err := rename(id, name)
	if err != nil {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "rename failed")
	}
	if u == nil {
		c.AbortWithStatusString(http.StatusNotFound, "user not found")
	}
	return *u
}

// @Put("/users/{id}/{name}")
func save(c *gbl.Context, id int64, name string) User {
	if id <= 0 || name == "" || len(name) > 80 {
		c.AbortWithStatusString(http.StatusBadRequest, "invalid user")
	}
	u := User{Id: id, Name: name}
	ready(c)
	// Preserve the native GORM upsert semantics of PUT.
	// 保留 GORM 原生的插入或更新行为，实现 PUT 语义。
	db, err := orm.DB()
	if err != nil || db.Save(&u).Error != nil {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "write failed")
	}
	return u
}

// @Get("/users/{id}")
func find(c *gbl.Context, id int64) User {
	ready(c)
	u, err := users.GetById(id)
	if err != nil {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "read failed")
	}
	if u == nil {
		c.AbortWithStatusString(http.StatusNotFound, "user not found")
	}
	return *u
}

// @Get("/count")
func count(c *gbl.Context) int64 {
	ready(c)
	n, err := users.Count()
	if err != nil {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "count failed")
	}
	return n
}

// @Get("/sql/count")
func sqlCount(c *gbl.Context) int64 {
	ready(c)
	// Native SQL selects a reader explicitly. The mapper uses GORM DBResolver.
	// 原生 SQL 显式选择读库，Mapper 则由 GORM DBResolver 自动路由。
	db, err := database.ReadDB()
	var n int64
	if err != nil || db.QueryRowContext(c.Context(), "SELECT COUNT(*) FROM gbl_demo_users").Scan(&n) != nil {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "SQL count failed")
	}
	return n
}

// @Get("/users/{id}/primary")
func latest(c *gbl.Context, id int64) User {
	ready(c)
	// Bypass replication lag without opening a transaction.
	// 强制读主，避免复制延迟，无需开启事务。
	var row *User
	err := database.WithPrimary(func() error {
		var err error
		row, err = users.GetById(id)
		return err
	})
	if err != nil {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "primary read failed")
	}
	if row == nil {
		c.AbortWithStatusString(http.StatusNotFound, "user not found")
	}
	return *row
}

// @Get("/reporting/count")
func report(c *gbl.Context) int64 {
	// Both PostgreSQL profiles and the MySQL cluster profile supply this source.
	// 两套 PostgreSQL 配置和 MySQL 集群配置都提供该报表库，复用同一个 Mapper。
	var count int64
	err := database.WithSource("reporting", func() error {
		var err error
		count, err = users.Count()
		return err
	})
	if err != nil {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "reporting source unavailable")
	}
	return count
}

func main() { gbl.Run() }
