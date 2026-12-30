// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gblgo/contrib/storage/minio"
	"github.com/gblgo/gbl"
)

// Keep disabled MinIO routes separate from upstream failures.
// 单独提示 MinIO 未启用，避免与上游请求失败混淆。
func failMinIO(c *gbl.Context, err error, message string) {
	if errors.Is(err, minio.ErrUnavailable) {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "MinIO unavailable")
		return
	}
	c.AbortWithStatusString(http.StatusBadGateway, message)
}

// @Put("/minio/objects/{name}")
func putMinIO(c *gbl.Context, name, text string) string {
	if err := minio.Put(key(c, name), strings.NewReader(text), int64(len(text))); err != nil {
		failMinIO(c, err, "upload failed")
	}
	return "uploaded"
}

// @Get("/minio/objects/{name}")
func getMinIO(c *gbl.Context, w http.ResponseWriter, name string) {
	src, err := minio.Get(key(c, name))
	if err != nil {
		failMinIO(c, err, "download failed")
		return
	}
	stream(w, src)
}

// @Get("/minio/objects/{name}/metadata")
func statMinIO(c *gbl.Context, name string) minio.ObjectInfo {
	info, err := minio.Stat(key(c, name))
	if err != nil {
		failMinIO(c, err, "metadata unavailable")
	}
	return info
}

// @Delete("/minio/objects/{name}")
func removeMinIO(c *gbl.Context, name string) string {
	if err := minio.Delete(key(c, name)); err != nil {
		failMinIO(c, err, "delete failed")
	}
	return "deleted"
}

// @Get("/minio/objects/{name}/links")
func linksMinIO(c *gbl.Context, w http.ResponseWriter, name string) map[string]string {
	// A signed URL grants access until it expires. Keep it out of caches and logs.
	// 预签名地址在有效期内可直接使用，避免写入缓存或日志。
	w.Header().Set("Cache-Control", "no-store")
	object := key(c, name)
	read, err := minio.PresignGet(object, 5*time.Minute)
	if err != nil {
		failMinIO(c, err, "cannot sign download")
	}
	write, err := minio.PresignPut(object, 5*time.Minute)
	if err != nil {
		failMinIO(c, err, "cannot sign upload")
	}
	return map[string]string{"get": read, "put": write}
}
