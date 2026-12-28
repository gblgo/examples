// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Package events contains the payload shared by the two demo services.
// events 包定义两个示例服务共用的消息结构。
package events

type Order struct {
	ID          int64  `json:"id"`
	Publication string `json:"publication"`
}
