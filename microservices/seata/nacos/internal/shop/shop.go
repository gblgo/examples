// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package shop contains the local demo's HTTP contract and access checks.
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
	XID         string  `json:"xid"`
	StockBranch Branch  `json:"stockBranch"`
	OrderBranch *Branch `json:"orderBranch,omitempty"`
}

// Branch is evidence from the local AT log, before the global decision.
// Keep the 64-bit branch ID exact in browser JSON.
type Branch struct {
	Database string `json:"database"`
	ID       string `json:"branchId"`
}

// ReadBranch is specific to this demo. Read the committed undo record from
// this service's own pool without enlisting the check in the global transaction.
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
		Scan(&b.Database, &b.ID)
	if err != nil {
		return Branch{}, fmt.Errorf("read AT branch in %s: %w", expected, err)
	}
	if b.Database != expected || b.ID == "" {
		return Branch{}, fmt.Errorf("expected AT branch in %s", expected)
	}
	return b, nil
}

// LocalOnly keeps the demonstration endpoints on the developer's machine.
func LocalOnly(c *gbl.Context) {
	host, _, err := net.SplitHostPort(c.RemoteAddr())
	if err != nil || !net.ParseIP(host).IsLoopback() {
		c.AbortWithStatusString(403, "local demo only")
	}
}
