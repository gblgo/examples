// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package shop contains the local demo's HTTP contract and access checks.
// shop 包定义本地示例的 HTTP 接口和访问检查。
package shop

import (
	"context"
	"fmt"
	"net"
	"time"

	_ "github.com/gblgo/cloud-alibaba/nacos"
	"github.com/gblgo/contrib/database"
	_ "github.com/gblgo/contrib/orm/gorm/mysql"
	"github.com/gblgo/gbl"
)

type Stock struct {
	Warehouse string `json:"warehouse"`
	Available int    `json:"available"`
	Instance  string `json:"instance"`
}

type Deduction struct {
	Remaining   int     `json:"remaining"`
	XId         string  `json:"xid"`
	StockBranch Branch  `json:"stockBranch"`
	OrderBranch *Branch `json:"orderBranch,omitempty"`
}

// Branch is evidence from the local AT log, before the global decision.
// Keep the 64-bit branch identifier exact in browser JSON.
// Branch 在全局决议前记录本地 AT 日志中的分支信息，浏览器读取 JSON 时需保留 64 位分支编号的精度。
type Branch struct {
	Database string `json:"database"`
	Id       string `json:"branchId"`
}

// ReadBranch is specific to this demo. Read the committed undo record from
// this service's own pool without enlisting the check in the global transaction.
// ReadBranch 仅用于本示例，通过本服务的连接池读取已提交的回滚记录，查询本身不加入全局事务。
func ReadBranch(xid, expected string) (Branch, error) {
	db, err := database.DB()
	if err != nil {
		return Branch{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var b Branch
	err = db.QueryRowContext(ctx,
		"SELECT DATABASE(), branch_id FROM gbl_nacos_undo_log WHERE xid = ? AND log_status = 0", xid).
		Scan(&b.Database, &b.Id)
	if err != nil {
		return Branch{}, fmt.Errorf("read AT branch in %s: %w", expected, err)
	}
	if b.Database != expected || b.Id == "" {
		return Branch{}, fmt.Errorf("expected AT branch in %s", expected)
	}
	return b, nil
}

// LocalOnly keeps the demonstration endpoints on the developer's machine.
// LocalOnly 仅允许开发者从本机访问示例接口。
func LocalOnly(c *gbl.Context) {
	host, _, err := net.SplitHostPort(c.RemoteAddr())
	if err != nil || !net.ParseIP(host).IsLoopback() {
		c.AbortWithStatusString(403, "local demo only")
	}
}
