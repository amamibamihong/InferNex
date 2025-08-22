/*
 * Copyright (c) 2024 Huawei Technologies Co., Ltd.
 * openFuyao is licensed under Mulan PSL v2.
 * You can use this software according to the terms and conditions of the Mulan PSL v2.
 * You may obtain a copy of Mulan PSL v2 at:
 *          http://license.coscl.org.cn/MulanPSL2
 * THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
 * EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
 * MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
 * See the Mulan PSL v2 for more details.
 */

// Package model provides the router model for the router service.
package model

import "fmt"

// Service 后端服务类
type Service struct {
	Name           string             // 服务名称
	NameSpace      string             // 命名空间
	IP             string             // 服务IP地址
	Port           int                // 服务端口
	Metrics        map[string]float64 // 指标字典，存储{指标名: 指标值}
	KVCacheHitRate float64            // kv cache 命中率
	Score          float64            // 服务得分
}

// GetURL 根据IP和Port组合生成访问URL
func (s *Service) GetURL() string {
	return fmt.Sprintf("http://%s:%d", s.IP, s.Port)
}

// GetHost 获取主机标识（用于兼容性）
func (s *Service) GetHost() string {
	return s.IP
}
