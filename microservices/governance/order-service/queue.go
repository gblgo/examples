// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"sync"

	"github.com/gblgo/gbl"
)

type job struct{ run func() }

var (
	pending = make(chan job, 16)
	start   sync.Once
)

// Bind the submitting request to the callback inside our custom job.
// 将提交请求的快照绑定到自定义任务中的回调。
// @Async
func enqueue(task func()) bool {
	select {
	case pending <- job{run: task}:
		return true
	default:
		return false
	}
}

// Start the long-lived loop without inheriting the first caller's headers.
// 常驻循环不继承首个调用者的请求头，每个任务使用自己的快照。
// @Worker
func runWorker() {
	for j := range pending {
		j.run()
	}
}

// @Get("/queued/{id}")
func queued(c *gbl.Context, id int64) *User {
	start.Do(func() { go runWorker() })
	type reply struct {
		user *User
		err  error
	}
	// Never pass the pooled HTTP context to the worker. A buffered reply
	// lets the worker finish even when the original client has disconnected.
	// 不把复用的 HTTP 上下文交给后台任务。使用缓冲通道，客户端断开后任务仍可结束。
	done := make(chan reply, 1)
	if !enqueue(func() {
		u, err := lookup(id)
		done <- reply{u, err}
	}) {
		c.AbortWithStatusString(503, "queue full")
		return nil
	}
	select {
	case r := <-done:
		return result(c, id, r.user, r.err)
	case <-c.Context().Done():
		return nil
	}
}
