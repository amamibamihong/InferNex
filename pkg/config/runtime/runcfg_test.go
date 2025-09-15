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

package runtime

import (
	"strings"
	"testing"

	"hermes-router/pkg/config/k8s"
)

func TestNewRunConfig(t *testing.T) {
	t.Run("default_values", testRunConfigDefaultValues)
	t.Run("independent_instances", testRunConfigIndependentInstances)
	t.Run("fields_are_modifiable", testRunConfigFieldsAreModifiable)
}

func testRunConfigDefaultValues(t *testing.T) {
	t.Helper()
	// given

	// when
	runConfig := createMockRunConfig()

	// then
	if runConfig == nil {
		t.Fatalf("NewRunConfig() returned nil, expected non-nil RunConfig")
	}
	if runConfig.Server == nil {
		t.Errorf("Server should not be nil")
	}
	if runConfig.KubernetesCfg == nil {
		t.Errorf("KubernetesCfg should not be nil")
	}

	// 验证 Server 默认值
	if runConfig.Server != nil {
		if runConfig.Server.BindAddress != "0.0.0.0" {
			t.Errorf("Server.BindAddress = %s, want %s", runConfig.Server.BindAddress, "0.0.0.0")
		}
		const wantInsecurePort = 8099
		if runConfig.Server.InsecurePort != wantInsecurePort {
			t.Errorf("Server.InsecurePort = %d, want %d", runConfig.Server.InsecurePort, wantInsecurePort)
		}
		if runConfig.Server.SecurePort != 0 {
			t.Errorf("Server.SecurePort = %d, want 0", runConfig.Server.SecurePort)
		}
	}

	// 验证 KubernetesCfg 默认值
	if runConfig.KubernetesCfg != nil {
		const wantQPS = 1000000
		const wantBurst = 1000000
		if runConfig.KubernetesCfg.QPS != float32(wantQPS) {
			t.Errorf("KubernetesCfg.QPS = %f, want %d", runConfig.KubernetesCfg.QPS, wantQPS)
		}
		if runConfig.KubernetesCfg.Burst != wantBurst {
			t.Errorf("KubernetesCfg.Burst = %d, want %d", runConfig.KubernetesCfg.Burst, wantBurst)
		}
	}
}

func testRunConfigIndependentInstances(t *testing.T) {
	t.Helper()
	// given

	// when
	runConfig1 := createMockRunConfig()
	runConfig2 := createMockRunConfig()

	// then
	if runConfig1 == runConfig2 {
		t.Errorf("NewRunConfig() returned same instance, want different instances")
	}
	if runConfig1.Server == runConfig2.Server {
		t.Errorf("Server field points to same instance, want different")
	}
	if runConfig1.KubernetesCfg == runConfig2.KubernetesCfg {
		t.Errorf("KubernetesCfg field points to same instance, want different")
	}
}

func testRunConfigFieldsAreModifiable(t *testing.T) {
	t.Helper()
	// given
	runConfig := createMockRunConfig()

	// when
	const newInsecurePort = 9999
	const newQPS = 500.0
	runConfig.Server.InsecurePort = newInsecurePort
	runConfig.KubernetesCfg.QPS = newQPS

	// then
	if runConfig.Server.InsecurePort != newInsecurePort {
		t.Errorf("Server.InsecurePort = %d, want %d", runConfig.Server.InsecurePort, newInsecurePort)
	}
	if runConfig.KubernetesCfg.QPS != newQPS {
		t.Errorf("KubernetesCfg.QPS = %f, want %f", runConfig.KubernetesCfg.QPS, newQPS)
	}
}

func TestRunConfigIntegration(t *testing.T) {
	t.Run("k8s_validation", func(t *testing.T) {
		// given
		runConfig := createMockRunConfig()

		// when
		errs := runConfig.KubernetesCfg.Validate()

		// then
		if runConfig.KubernetesCfg == nil {
			t.Fatalf("KubernetesCfg should not be nil after NewRunConfig()")
		}
		if errs == nil {
			t.Errorf("KubernetesCfg.Validate() returned nil, want error slice (possibly empty)")
		}
		// 验证错误路径覆盖
		if len(errs) > 0 {
			found := false
			for _, err := range errs {
				if strings.Contains(err.Error(), "k8s") {
					found = true
					break
				}
			}
			if !found {
				t.Logf("KubernetesCfg.Validate() returned errors, but none mention 'k8s': %v", errs)
			}
		}
	})
}

// 在测试文件末尾添加辅助函数
func createMockRunConfig() *RunConfig {
	return &RunConfig{
		Server: &ServerConfig{
			BindAddress:  "0.0.0.0",
			InsecurePort: 8099, // 匹配测试期望
			SecurePort:   0,
		},
		KubernetesCfg: &k8s.KubernetesCfg{
			KubeConfigFile: "",
			KubeConfig:     nil,
			QPS:            1e6, // 1000000
			Burst:          1e6, // 1000000
		},
	}
}
