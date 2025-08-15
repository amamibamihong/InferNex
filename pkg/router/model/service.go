package model

// Service 后端服务类
type Service struct {
	Url     string
	Host    string
	Metrics map[string]string // 指标字典，存储{指标名: 指标值}
}
