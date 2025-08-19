package metrics

// MetricCollector 指标采集器接口
type MetricCollector interface {
	// Start 启动采集器（后台定时采集）
	Start() error

	// Stop 停止采集器
	Stop() error

	// IsRunning 是否正在运行
	IsRunning() bool
}
