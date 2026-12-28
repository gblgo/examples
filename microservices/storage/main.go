// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gblgo/contrib/storage"
	_ "github.com/gblgo/contrib/storage/minio"
	_ "github.com/gblgo/contrib/storage/oss"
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

// @Put("/objects/{name}")
func put(c *gbl.Context, name, text string) string {
	if err := storage.Put(key(c, name), strings.NewReader(text), int64(len(text))); err != nil {
		c.AbortWithStatusString(502, "upload failed")
	}
	return "uploaded"
}

// @Get("/objects/{name}")
func get(c *gbl.Context, w http.ResponseWriter, name string) {
	src, err := storage.Get(key(c, name))
	if err != nil {
		c.AbortWithStatusString(502, "download failed")
		return
	}
	// Stream the response and release the SDK connection before returning.
	// 流式写回内容，在处理函数返回前释放 SDK 连接。
	defer src.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment")
	if _, err := io.Copy(w, src); err != nil {
		gbl.Warn("Download interrupted")
	}
}

// @Get("/objects/{name}/metadata")
func stat(c *gbl.Context, name string) storage.ObjectInfo {
	info, err := storage.Stat(key(c, name))
	if err != nil {
		c.AbortWithStatusString(502, "metadata unavailable")
	}
	return info
}

// @Delete("/objects/{name}")
func remove(c *gbl.Context, name string) string {
	if err := storage.Delete(key(c, name)); err != nil {
		c.AbortWithStatusString(502, "delete failed")
	}
	return "deleted"
}

// @Get("/objects/{name}/links")
func links(c *gbl.Context, w http.ResponseWriter, name string) map[string]string {
	// A signed URL grants access until it expires. Keep it out of caches and logs.
	// 预签名地址在有效期内可直接使用，避免写入缓存或日志。
	w.Header().Set("Cache-Control", "no-store")
	object := key(c, name)
	read, err := storage.PresignGet(object, 5*time.Minute)
	if err != nil {
		c.AbortWithStatusString(502, "cannot sign download")
	}
	write, err := storage.PresignPut(object, 5*time.Minute)
	if err != nil {
		c.AbortWithStatusString(502, "cannot sign upload")
	}
	return map[string]string{"get": read, "put": write}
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
