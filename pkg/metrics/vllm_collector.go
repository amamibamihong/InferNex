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

// Package metrics provides the metrics for the router service.
package metrics

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	io_prometheus_client "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"

	"hermes-router/pkg/discovery"
	"hermes-router/pkg/router/model"
	"hermes-router/pkg/utils/zlog"
)

// VLLMCollector 周期性抓取 vLLM 指标
type VLLMCollector struct {
	config   *model.Config
	interval time.Duration
	metrics  []string

	mu       sync.RWMutex
	running  bool
	stopChan chan struct{}
	ctx      context.Context
	cancel   context.CancelFunc
	httpCli  *http.Client
}

func NewVLLMCollector(config *model.Config) *VLLMCollector {
	ctx, cancel := context.WithCancel(context.Background())
	return &VLLMCollector{
		config:   config,
		interval: time.Duration(config.Collector.Interval) * time.Second,
		metrics:  append([]string(nil), config.Collector.Metrics...),
		stopChan: make(chan struct{}),
		ctx:      ctx,
		cancel:   cancel,
		httpCli:  &http.Client{Timeout: 5 * time.Second},
	}
}

func (c *VLLMCollector) Start() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running {
		return fmt.Errorf("metrics collector already running")
	}
	c.running = true
	zlog.LogInfo("启动 VLLM 指标采集器，间隔: " + c.interval.String())
	go c.loop()
	return nil
}

func (c *VLLMCollector) Stop() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.running {
		return nil
	}
	c.running = false
	c.cancel()
	close(c.stopChan)
	zlog.LogInfo("停止 VLLM 指标采集器")
	return nil
}

func (c *VLLMCollector) IsRunning() bool { c.mu.RLock(); defer c.mu.RUnlock(); return c.running }

func (c *VLLMCollector) loop() {
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	c.collectOnce()
	for {
		select {
		case <-c.ctx.Done():
			return
		case <-c.stopChan:
			return
		case <-ticker.C:
			c.collectOnce()
		}
	}
}

func (c *VLLMCollector) collectOnce() {
	services := discovery.GetServices()
	if len(services) == 0 {
		zlog.LogInfo("VLLM 指标采集：未发现服务")
		return
	}

	for _, svc := range services {
		// 构建metrics URL，在服务URL后添加/metrics
		metricsURL := buildMetricsURL(svc.GetURL())
		if metricsURL == "" {
			continue
		}
		c.fetchMetrics(metricsURL, svc)
	}
}

func buildMetricsURL(serviceURL string) string {
	// serviceURL 格式: http://vllm-service.ai-inference.svc.cluster.local:8000
	// 将其转换为 http://vllm-service.ai-inference.svc.cluster.local:8000/metrics
	if !strings.HasSuffix(serviceURL, "/metrics") {
		return serviceURL + "/metrics"
	}
	return serviceURL
}

func (c *VLLMCollector) fetchMetrics(url string, svc model.Service) {
	resp, err := c.httpCli.Get(url)
	if err != nil {
		zlog.LogError(fmt.Sprintf("获取指标失败 %s: %v", url, err))
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		zlog.LogError(fmt.Sprintf("获取指标失败 %s: status=%d", url, resp.StatusCode))
		return
	}

	// 使用Prometheus官方解析库解析指标
	var parser expfmt.TextParser
	metricFamilies, err := parser.TextToMetricFamilies(resp.Body)
	if err != nil {
		zlog.LogError(fmt.Sprintf("解析Prometheus指标失败 %s: %v", url, err))
		return
	}

	// 遍历所有指标族
	for metricName, metricFamily := range metricFamilies {
		// 检查是否是我们需要的指标
		if !c.isTargetMetric(metricName) {
			continue
		}

		// 处理指标族中的所有指标
		for _, metric := range metricFamily.GetMetric() {
			value := c.extractMetricValue(metric, metricFamily.GetType())
			discovery.UpdateServiceMetric(svc.IP, metricName, value)
			zlog.LogInfo(fmt.Sprintf("%s [%s]: %f", metricName, svc.IP, value))
		}
	}
}

// isTargetMetric 检查指标名是否在配置的目标指标列表中
func (c *VLLMCollector) isTargetMetric(metricName string) bool {
	for _, targetMetric := range c.metrics {
		// 支持前缀匹配，例如配置中的 "vllm:gpu_cache_usage_perc" 可以匹配 "vllm_gpu_cache_usage_perc"
		/*if strings.HasPrefix(metricName, strings.ReplaceAll(targetMetric, ":", "_")) {
			return true
		}*/
		// 也支持精确匹配
		if metricName == targetMetric {
			return true
		}
	}
	return false
}

// extractMetricValue 从Prometheus指标中提取值
func (c *VLLMCollector) extractMetricValue(metric *io_prometheus_client.Metric, metricType io_prometheus_client.MetricType) float64 {
	switch metricType {
	case io_prometheus_client.MetricType_COUNTER:
		if metric.Counter != nil {
			return metric.Counter.GetValue()
		}
	case io_prometheus_client.MetricType_GAUGE:
		if metric.Gauge != nil {
			return metric.Gauge.GetValue()
		}
	case io_prometheus_client.MetricType_HISTOGRAM:
		if metric.Histogram != nil {
			return metric.Histogram.GetSampleSum()
		}
	case io_prometheus_client.MetricType_SUMMARY:
		if metric.Summary != nil {
			return metric.Summary.GetSampleSum()
		}
	case io_prometheus_client.MetricType_UNTYPED:
		if metric.Untyped != nil {
			return metric.Untyped.GetValue()
		}
	}
	return 0.0
}
