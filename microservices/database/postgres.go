// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build postgres_demo

package main

import (
	"net/http"

	"github.com/gblgo/contrib/database"
	"github.com/gblgo/gbl"
)

// This endpoint exposes node metadata. Enable it only in an isolated demo.
// 此接口会返回节点信息，仅在隔离的演示环境中启用。
type PostgresNode struct {
	Source   string `json:"source" gorm:"-"`
	Database string `json:"database"`
	Node     string `json:"node"`
	Port     int    `json:"port"`
	Standby  bool   `json:"standby"`
}

// Ask the server that executed the SELECT instead of inferring its role from a DSN.
// 由实际执行查询的 PostgreSQL 节点返回角色，避免按连接串猜测。
// @Mapper
type PostgresMapper interface {
	// @Select("SELECT current_database() AS database, current_setting('cluster_name') AS node, inet_server_port() AS port, pg_is_in_recovery() AS standby")
	Location() (PostgresNode, error)
}

var postgres PostgresMapper

// Both transactions and explicit primary reads use this same Mapper method.
// 事务查询与强制读主复用同一个 Mapper 方法。
// @Transactional
func transactionNode() (PostgresNode, error) {
	return postgres.Location()
}

// Capture the source inside the callback before WithSource restores the default.
// 在回调内记录数据源名称，WithSource 返回时会恢复默认数据源。
// @Get("/postgres/route/{target}")
func postgresRoute(c *gbl.Context, target string) PostgresNode {
	var node PostgresNode
	var err error
	read := func() error {
		var readErr error
		node, readErr = postgres.Location()
		node.Source = database.SourceName()
		return readErr
	}
	switch target {
	case "mapper":
		err = read()
	case "primary":
		err = database.WithPrimary(read)
	case "transaction":
		node, err = transactionNode()
		node.Source = database.SourceName()
	case "reporting":
		err = database.WithSource("reporting", read)
	case "sql":
		// Native SQL chooses a new reader for each operation.
		// 原生 SQL 每次查询都重新选择读库。
		db, openErr := database.ReadDB()
		if openErr != nil {
			gbl.Warn("PostgreSQL reader unavailable", "target", target)
			c.AbortWithStatusString(http.StatusServiceUnavailable, "reader unavailable")
		}
		node.Source = database.SourceName()
		err = db.QueryRowContext(c.Context(), "SELECT current_database(), current_setting('cluster_name'), inet_server_port(), pg_is_in_recovery()").Scan(
			&node.Database, &node.Node, &node.Port, &node.Standby,
		)
	default:
		c.AbortWithStatusString(http.StatusBadRequest, "unknown routing target")
	}
	if err != nil {
		gbl.Warn("PostgreSQL routing probe failed", "target", target, "source", node.Source)
		c.AbortWithStatusString(http.StatusServiceUnavailable, "routing query failed")
	}
	// Log the observed server role without exposing the DSN or driver errors.
	// 只记录查询实际命中的节点角色，不输出连接串或驱动错误原文。
	gbl.Info("PostgreSQL route resolved", "target", target, "source", node.Source, "port", node.Port, "standby", node.Standby)
	return node
}
