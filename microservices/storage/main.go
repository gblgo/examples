// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"io"
	"net"
	"net/http"
	"regexp"

	"github.com/gblgo/gbl"
)

var validName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

// Keep every operation, including signed URLs, inside the demo prefix.
// 所有操作都限定在示例前缀下，包括生成预签名地址。
func key(c *gbl.Context, name string) string {
	if !validName.MatchString(name) {
		c.AbortWithStatusString(400, "invalid file name")
	}
	return "gbl-demo/" + name
}

// Stream the SDK response before the handler returns and release its connection.
// 在处理函数返回前写回 SDK 响应并释放连接。
func stream(w http.ResponseWriter, src io.ReadCloser) {
	defer src.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment")
	if _, err := io.Copy(w, src); err != nil {
		gbl.Warn("Download interrupted")
	}
}

// Limit the demo to direct loopback requests. Do not put it behind a proxy.
// 示例仅允许本机回环直连，请勿通过反向代理对外暴露。
func localOnly(c *gbl.Context) {
	host, _, err := net.SplitHostPort(c.RemoteAddr())
	if err != nil || !net.ParseIP(host).IsLoopback() {
		c.AbortWithStatusString(403, "local demo only")
	}
}

func main() {
	gbl.Use(localOnly)
	gbl.Run()
}
