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
	"testing"
)

func TestNewServerConfig(t *testing.T) {
	t.Run("creates_server_config_with_default_values", func(t *testing.T) {
		// given
		// no setup needed

		// when
		serverCfg := NewServerConfig()

		// then
		if serverCfg == nil {
			t.Errorf("NewServerConfig() returned nil, expected non-nil ServerConfig")
		}

		if serverCfg.BindAddress != "0.0.0.0" {
			t.Errorf("NewServerConfig().BindAddress = %s, expected '0.0.0.0'", serverCfg.BindAddress)
		}

		const defaultInsecurePort = 8099
		if serverCfg.InsecurePort != defaultInsecurePort {
			t.Errorf("NewServerConfig().InsecurePort = %d, expected %d", serverCfg.InsecurePort, defaultInsecurePort)
		}

		if serverCfg.SecurePort != 0 {
			t.Errorf("NewServerConfig().SecurePort = %d, expected 0", serverCfg.SecurePort)
		}
	})

	t.Run("creates_independent_instances", func(t *testing.T) {
		// given
		// no setup needed

		// when
		serverCfg1 := NewServerConfig()
		serverCfg2 := NewServerConfig()

		// then
		if serverCfg1 == serverCfg2 {
			t.Errorf("NewServerConfig() returns same instance, expected different instances")
		}

		// 修改一个实例不应该影响另一个实例
		const testPort = 9999
		serverCfg1.InsecurePort = testPort
		if serverCfg2.InsecurePort == testPort {
			t.Errorf("Modifying one instance affected another, expected independent instances")
		}
	})

	t.Run("server_config_fields_are_modifiable", func(t *testing.T) {
		// given
		serverCfg := NewServerConfig()

		// when
		serverCfg.BindAddress = "127.0.0.1"
		serverCfg.InsecurePort = 9090
		serverCfg.SecurePort = 8443

		// then
		if serverCfg.BindAddress != "127.0.0.1" {
			t.Errorf("Modified BindAddress = %s, expected '127.0.0.1'", serverCfg.BindAddress)
		}

		const expectedInsecurePort = 9090
		if serverCfg.InsecurePort != expectedInsecurePort {
			t.Errorf("Modified InsecurePort = %d, expected %d", serverCfg.InsecurePort, expectedInsecurePort)
		}

		const expectedSecurePort = 8443
		if serverCfg.SecurePort != expectedSecurePort {
			t.Errorf("Modified SecurePort = %d, expected %d", serverCfg.SecurePort, expectedSecurePort)
		}
	})
}

func TestServerConfigPortAssignment(t *testing.T) {
	t.Run("valid_ports", func(t *testing.T) {
		// given
		serverCfg := NewServerConfig()
		const insecurePort = 8080
		const securePort = 8443

		// when
		serverCfg.InsecurePort = insecurePort
		serverCfg.SecurePort = securePort

		// then
		if serverCfg.InsecurePort != insecurePort {
			t.Errorf("InsecurePort = %d, expected %d", serverCfg.InsecurePort, insecurePort)
		}
		if serverCfg.SecurePort != securePort {
			t.Errorf("SecurePort = %d, expected %d", serverCfg.SecurePort, securePort)
		}
	})

	t.Run("zero_secure_port_valid", func(t *testing.T) {
		// given
		serverCfg := NewServerConfig()
		const insecurePort = 8080
		const securePort = 0

		// when
		serverCfg.InsecurePort = insecurePort
		serverCfg.SecurePort = securePort

		// then
		if serverCfg.InsecurePort != insecurePort {
			t.Errorf("InsecurePort = %d, expected %d", serverCfg.InsecurePort, insecurePort)
		}
		if serverCfg.SecurePort != securePort {
			t.Errorf("SecurePort = %d, expected %d", serverCfg.SecurePort, securePort)
		}
	})

	t.Run("max_port_valid", func(t *testing.T) {
		// given
		serverCfg := NewServerConfig()
		const insecurePort = maxSecurePort
		const securePort = maxSecurePort

		// when
		serverCfg.InsecurePort = insecurePort
		serverCfg.SecurePort = securePort

		// then
		if serverCfg.InsecurePort != insecurePort {
			t.Errorf("InsecurePort = %d, expected %d", serverCfg.InsecurePort, insecurePort)
		}
		if serverCfg.SecurePort != securePort {
			t.Errorf("SecurePort = %d, expected %d", serverCfg.SecurePort, securePort)
		}
	})
}

func TestServerConfigPortRangeValidation(t *testing.T) {
	t.Helper()
	t.Run("negative_port_invalid", func(t *testing.T) {
		// given
		const insecurePort = -1
		const securePort = 8443

		// when
		isPortValid := func(port int) bool {
			return port >= 0 && port <= maxSecurePort
		}

		// then
		if isPortValid(insecurePort) {
			t.Errorf("Expected insecurePort %d to be invalid", insecurePort)
		}
		if !isPortValid(securePort) {
			t.Errorf("Expected securePort %d to be valid", securePort)
		}
	})

	t.Run("port_too_large_invalid", func(t *testing.T) {
		// given
		const insecurePort = maxSecurePort + 1
		const securePort = 8443

		// when
		isPortValid := func(port int) bool {
			return port >= 0 && port <= maxSecurePort
		}

		// then
		if isPortValid(insecurePort) {
			t.Errorf("Expected insecurePort %d to be invalid", insecurePort)
		}
		if !isPortValid(securePort) {
			t.Errorf("Expected securePort %d to be valid", securePort)
		}
	})
}

func TestServerConfigConstants(t *testing.T) {
	t.Run("max_secure_port_constant", func(t *testing.T) {
		// given
		expectedMaxPort := 65535

		// when & then
		if maxSecurePort != expectedMaxPort {
			t.Errorf("maxSecurePort = %d, expected %d", maxSecurePort, expectedMaxPort)
		}
	})
}
