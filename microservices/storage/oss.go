// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gblgo/contrib/storage/oss"
	"github.com/gblgo/gbl"
)

// Keep disabled OSS routes separate from upstream failures.
// 单独提示 OSS 未启用，避免与上游请求失败混淆。
func failOSS(c *gbl.Context, err error, message string) {
	if errors.Is(err, oss.ErrUnavailable) {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "OSS unavailable")
		return
	}
	c.AbortWithStatusString(http.StatusBadGateway, message)
}

// @Put("/oss/objects/{name}")
func putOSS(c *gbl.Context, name, text string) string {
	if err := oss.Put(key(c, name), strings.NewReader(text), int64(len(text))); err != nil {
		failOSS(c, err, "upload failed")
	}
	return "uploaded"
}

// @Get("/oss/objects/{name}")
func getOSS(c *gbl.Context, w http.ResponseWriter, name string) {
	src, err := oss.Get(key(c, name))
	if err != nil {
		failOSS(c, err, "download failed")
		return
	}
	stream(w, src)
}

// @Get("/oss/objects/{name}/metadata")
func statOSS(c *gbl.Context, name string) oss.ObjectInfo {
	info, err := oss.Stat(key(c, name))
	if err != nil {
		failOSS(c, err, "metadata unavailable")
	}
	return info
}

// @Delete("/oss/objects/{name}")
func removeOSS(c *gbl.Context, name string) string {
	if err := oss.Delete(key(c, name)); err != nil {
		failOSS(c, err, "delete failed")
	}
	return "deleted"
}

// @Get("/oss/objects/{name}/links")
func linksOSS(c *gbl.Context, w http.ResponseWriter, name string) map[string]string {
	// A signed URL grants access until it expires. Keep it out of caches and logs.
	// 预签名地址在有效期内可直接使用，避免写入缓存或日志。
	w.Header().Set("Cache-Control", "no-store")
	object := key(c, name)
	read, err := oss.PresignGet(object, 5*time.Minute)
	if err != nil {
		failOSS(c, err, "cannot sign download")
	}
	write, err := oss.PresignPut(object, 5*time.Minute)
	if err != nil {
		failOSS(c, err, "cannot sign upload")
	}
	return map[string]string{"get": read, "put": write}
}
