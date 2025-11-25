########################################
# Versions / Providers
########################################
GATEWAY_API_VERSION ?= v1.2.1
IGW_CHART_VERSION ?= v1.1.0
GATEWAY_PROVIDER ?= istio

########################################
# Paths / Namespaces / Tools
########################################
MANIFESTS_DIR ?= ./manifests
ISTIO_NAMESPACE ?= istio-system
ISTIOCTL ?= istioctl
NAMESPACE ?= router-dev

########################################
# Model Configuration
########################################
# comment 怎么在这里定义了model名称啊，应该定义在values.yaml里
MODEL ?= Qwen/Qwen3-8B
MODEL_NAME := $(shell printf '%s' '$(MODEL)' | tr '/A-Z' '-a-z')

########################################
# Build / Runtime
########################################
CONTAINER_RUNTIME := $(shell command -v nerdctl >/dev/null 2>&1 && echo "nerdctl" && exit 0; command -v docker >/dev/null 2>&1 && echo "docker" && exit 0; command -v podman >/dev/null 2>&1 && echo "podman" && exit 0; echo "unknown")
export CONTAINER_RUNTIME
TARGETOS := linux
TARGETARCH := $(shell go env GOARCH)
PLATFORMS := linux/arm64
EPP_IMAGE := hermes-router/epp:dev
PROXY_IMAGE := hermes-router/proxy:dev
VLLM_MOONCAKE_ASCEND_IMAGE := vllm-mooncake-ascend:v0.11.0rc1-dev

########################################
# Revisions / Tags
########################################
ISTIO_TAG := $(shell curl -s https://storage.googleapis.com/istio-build/dev/1.28-dev)
COMMIT := $(shell git rev-parse HEAD)
BUILD_REF := $(shell git rev-parse --abbrev-ref HEAD)-$(shell date +%Y%m%d%H%M%S)

.PHONY: help
help:
	@echo "Targets:"
	@echo "  install-gateway-api-crds      Install Gateway API CRDs (version=$(GATEWAY_API_VERSION))"
	@echo "  install-inference-extension-crds  Install Inference Extension CRDs"
	@echo "  istioctl                      Ensure istioctl is available in PATH"
	@echo "  ensure-istio-namespace        Ensure namespace $(ISTIO_NAMESPACE) exists"
	@echo "  istio-install                 Install Istio with Inference Extension enabled"
	@echo "  deploy-vllm                   Create HF token secret and apply vLLM manifests"
	@echo "  deploy-inferencepool          Install InferencePool chart (version=$(IGW_CHART_VERSION))"
	@echo "  deploy-inference-gateway      Apply Inference Gateway (Istio) manifests"
	@echo "  cleanup-inference             Cleanup inference demo resources"
	@echo ""
	@echo "Image Build & Push:"
	@echo "  image-build                   Build EPP image"
	@echo "  image-push                    Push EPP image to K8S (with localhost tag)"
	@echo "  image-build-push              Build and push EPP image in one command"
	@echo ""
	@echo "Debug & Logs:"
	@echo "  debug                         Show pods/services/deployments status"
	@echo "  logs-pd                       Show last 50 lines of decode/prefill/proxy pod logs"
	@echo "  logs-pd-follow               Follow logs of decode/prefill/proxy pods in real-time"
	@echo "  test-request                 Send a test request to proxy service"

# 创建k8s命名空间，需要判断命名空间是否存在
.PHONY: create-namespace
create-namespace:
	@if kubectl get namespace $(NAMESPACE) >/dev/null 2>&1; then \
	  echo "[OK] Namespace $(NAMESPACE) already exists"; \
	else \
	  echo "[INFO] Creating namespace $(NAMESPACE)"; \
	  kubectl create namespace $(NAMESPACE); \
	fi

# 构建EPP镜像，这里需要判断本地有哪些容器构建工具，并使用对应的工具构建
.PHONY: image-build
image-build:
	@echo "[INFO] Building EPP image using $(CONTAINER_RUNTIME)"
	$(CONTAINER_RUNTIME) build \
	--platform=$(PLATFORMS) \
	--build-arg TARGETOS=linux \
	--build-arg TARGETARCH=arm64 \
	--build-arg COMMIT=$(COMMIT) \
	--build-arg BUILD_REF=$(BUILD_REF) \
	-t $(EPP_IMAGE) \
	-f Dockerfile.epp \
	.

.PHONY: image-build-proxy
image-build-proxy:
	@echo "[INFO] Building Proxy image using $(CONTAINER_RUNTIME)"
	$(CONTAINER_RUNTIME) build \
	--platform=$(PLATFORMS) \
	--build-arg TARGETOS=linux \
	--build-arg TARGETARCH=arm64 \
	--build-arg COMMIT=$(COMMIT) \
	--build-arg BUILD_REF=$(BUILD_REF) \
	-t $(PROXY_IMAGE) \
	-f scripts/proxy/Dockerfile \
	.

.PHONY: image-build-vllm-mooncake-ascend
image-build-vllm-mooncake-ascend:
	@echo "[INFO] Building vLLM Mooncake Ascend image using $(CONTAINER_RUNTIME)"
	$(CONTAINER_RUNTIME) build \
	--platform=$(PLATFORMS) \
	--build-arg CANN_VERSION=8.2.RC1 \
	--build-arg COMPILE_CUSTOM_KERNELS=1 \
	-t $(VLLM_MOONCAKE_ASCEND_IMAGE) \
	-f Dockerfile.v5 \
	.

.PHONY: install-inference-extension-crds
install-inference-extension-crds:
	@echo "[INFO] Installing Inference Extension CRDs"
	kubectl apply -f https://github.com/kubernetes-sigs/gateway-api-inference-extension/releases/download/$(IGW_CHART_VERSION)/manifests.yaml

.PHONY: install-gateway-api-crds
install-gateway-api-crds:
	@echo "[INFO] Installing Gateway API CRDs version=$(GATEWAY_API_VERSION)"
	kubectl apply --server-side -f https://github.com/kubernetes-sigs/gateway-api/releases/download/$(GATEWAY_API_VERSION)/standard-install.yaml

.PHONY: check-istioctl
check-istioctl:
	@echo "[INFO] Checking istioctl availability"
	@if command -v $(ISTIOCTL) >/dev/null 2>&1; then \
	  echo "[OK] istioctl found at $$(command -v $(ISTIOCTL))"; \
	else \
	  echo "[WARN] istioctl not found"; \
	  exit 1; \
	fi

.PHONY: istio-install
istio-install: check-istioctl
	@echo "[INFO] Installing Istio control plane with Inference Extension"
	echo "[DEBUG] Using TAG=$(ISTIO_TAG)"
	$(ISTIOCTL) install -y --set tag=$(ISTIO_TAG) --set hub=gcr.io/istio-testing --set values.pilot.env.ENABLE_GATEWAY_API_INFERENCE_EXTENSION=true
	@echo "[OK] Istio installed"

.PHONY: deploy-vllm
deploy-vllm:
	@if [ -z "$$HF_TOKEN" ]; then \
	  echo "[ERROR] HF_TOKEN is not set"; \
	  exit 1; \
	fi

	@echo "[INFO] Installing vLLM chart"
	helm upgrade --install vllm charts/vllm \
		-n ${NAMESPACE} --create-namespace \
		--set hf.createSecret=true \
		--set hf.secretName=hf-token \
		--set hf.secretKey=HF_TOKEN \
		--set hf.token=$$HF_TOKEN \
		--set modelServer.rootCachePath=/home/llm_cache

.PHONY: deploy-vllm-pd
deploy-vllm-pd:
	@if [ -z "$$HF_TOKEN" ]; then \
	  echo "[ERROR] HF_TOKEN is not set"; \
	  exit 1; \
	fi

	@echo "[INFO] Installing vLLM PD chart"
	helm upgrade --install vllm-pd charts/vllm-pd \
		-n ${NAMESPACE} --create-namespace \
		--set modelServer.name=$(MODEL) \

.PHONY: deploy-inferencepool
deploy-inferencepool:
	@echo "[INFO] Installing InferencePool chart version=$(IGW_CHART_VERSION) provider=$(GATEWAY_PROVIDER)"
	helm upgrade --install vllm-$(MODEL_NAME) \
	  oci://registry.k8s.io/gateway-api-inference-extension/charts/inferencepool \
	  --version $(IGW_CHART_VERSION) \
	  --namespace $(NAMESPACE) --create-namespace \
	  -f charts/inferencepool/values.yaml \
	  --set provider.name=$(GATEWAY_PROVIDER)

.PHONY: deploy-inference-gateway
deploy-inference-gateway:
	@echo "[INFO] Installing/Upgrading Inference Gateway via Helm chart"
	helm upgrade --install inference-gateway charts/gateway \
	  -n $(NAMESPACE) --create-namespace \
	  --set gateway.className=$(GATEWAY_PROVIDER) \
	  --set httpRoute.backend.name=vllm-$(MODEL_NAME)
	@echo "[INFO] Showing HTTPRoute details"
	kubectl get httproute -n $(NAMESPACE) -o name | grep llm-route | xargs -r kubectl -n $(NAMESPACE) get -o yaml

# 部署聚合架构的开发环境
.PHONY: dev-env
dev-env: istio-install deploy-vllm deploy-inferencepool deploy-inference-gateway
	@echo "[INFO] Installing Istio control plane with Inference Extension"
	@echo "[INFO] Istio installed"
	@echo "[INFO] Deploying development environment"
	@echo "[INFO] vLLM: $(MODEL)"
	@echo "[INFO] InferencePool: $(IGW_CHART_VERSION)"
	@echo "[INFO] Inference Gateway: $(GATEWAY_PROVIDER)"
	@echo "[INFO] Deploying development environment"
	@echo "[INFO] vLLM: $(MODEL)"
	@echo "[INFO] InferencePool: $(IGW_CHART_VERSION)"
	@echo "[INFO] Inference Gateway: $(GATEWAY_PROVIDER)"

# 部署PD架构的开发环境 add by @qinwen
.PHONY: dev-env-pd 
dev-env-pd: istio-install deploy-vllm-pd deploy-inferencepool deploy-inference-gateway
	@echo "[INFO] Installing Istio control plane with Inference Extension"
	@echo "[INFO] Istio installed"
	@echo "[INFO] Deploying development environment"
	@echo "[INFO] vLLM: $(MODEL)"
	@echo "[INFO] InferencePool: $(IGW_CHART_VERSION)"
	@echo "[INFO] Inference Gateway: $(GATEWAY_PROVIDER)"
	@echo "[INFO] Deploying development environment"
	@echo "[INFO] vLLM: $(MODEL)"
	@echo "[INFO] InferencePool: $(IGW_CHART_VERSION)"
	@echo "[INFO] Inference Gateway: $(GATEWAY_PROVIDER)"

.PHONY: cleanup
cleanup:
	@echo "[WARN] Cleaning up inference demo resources"
	-helm uninstall -n $(NAMESPACE) inference-gateway
	-helm uninstall -n $(NAMESPACE) vllm-$(MODEL_NAME) 
	-helm uninstall -n $(NAMESPACE) vllm
	-kubectl delete -n $(NAMESPACE) -f $(MANIFESTS_DIR)/base/inferenceobjective.yaml --ignore-not-found
	-kubectl delete -n $(NAMESPACE) -f $(MANIFESTS_DIR)/base/vllm/proxy-deployment.yaml --ignore-not-found
	-kubectl delete -n $(NAMESPACE) -f $(MANIFESTS_DIR)/base/vllm/proxy-service.yaml --ignore-not-found
	-kubectl delete -n $(NAMESPACE) -f $(MANIFESTS_DIR)/base/vllm/proxy-rbac.yaml --ignore-not-found
	-$(ISTIOCTL) uninstall -y --purge
	-kubectl delete ns $(ISTIO_NAMESPACE)
	-kubectl delete ns $(NAMESPACE)


########################################
# Debug
########################################
.PHONY: uninstall-proxy
uninstall-proxy:
	@echo "[INFO] Uninstalling Proxy chart"
	helm uninstall -n $(NAMESPACE) vllm-pd

.PHONY: debug
debug:
	@echo "[INFO] Debugging Proxy chart"
	kubectl get pods -n $(NAMESPACE) -o wide
	kubectl get services -n $(NAMESPACE) -o wide
	kubectl get deployments -n $(NAMESPACE) -o wide
	kubectl logs -n $(NAMESPACE) -l app=proxy-server

.PHONY: test-request
test-request:
	@echo "[INFO] Sending test request to proxy service"
	@PROXY_SVC=$$(kubectl get svc -n $(NAMESPACE) -l proxy-service=true -o jsonpath='{.items[0].metadata.name}' 2>/dev/null); \
	if [ -z "$$PROXY_SVC" ]; then \
	  echo "[ERROR] No proxy service found with label proxy-service=true"; \
	  exit 1; \
	fi; \
	PROXY_IP=$$(kubectl get svc -n $(NAMESPACE) $$PROXY_SVC -o jsonpath='{.spec.clusterIP}'); \
	PROXY_PORT=$$(kubectl get svc -n $(NAMESPACE) $$PROXY_SVC -o jsonpath='{.spec.ports[?(@.name=="http-api")].port}'); \
	echo "[INFO] Proxy service: $$PROXY_SVC ($$PROXY_IP:$$PROXY_PORT)"; \
	echo "[INFO] Creating test request..."; \
	printf '%s\n' '{' \
	  '  "model": "$(MODEL)",' \
	  '  "messages": [' \
	  '    {' \
	  '      "role": "user",' \
	  '      "content": "你是一位资深的云原生与人工智能基础设施工程师，同时具备扎实的软件工程背景和对开源社区生态的深刻理解。请以“从单体架构到分布式推理：现代 AI 工程化落地的技术演进与实践挑战”为题，撰写一篇兼具技术深度与可读性的综述性文章。文章需涵盖以下核心维度：历史演进：简要回顾从传统单体服务到微服务，再到当前面向大模型的推理服务架构的变迁逻辑，重点说明驱动架构变化的关键技术因素（如算力瓶颈、模型规模、延迟要求等）。关键技术组件：分析当前主流的大模型推理部署方案（如 vLLM、Triton Inference Server、TGI 等）在调度、显存管理、批处理（continuous batching）、并行策略（tensor/pipeline/model parallelism）等方面的实现差异与优化思路。工程化挑战：讨论在实际生产环境中部署分布式推理服务时常见的问题，例如 GPU/NPU 资源隔离、容器化支持（Docker/Podman）、设备权限管理（如 /dev/davinci*）、KV 缓存传输效率、跨节点通信开销，以及如何通过 Helm Charts 和 Kubernetes Operators 实现标准化交付。运维与可观测性：说明如何对推理服务进行监控（如 Prometheus 指标、日志结构化）、如何基于命名空间（如 monitoring-ns 标签）实现细粒度观测，以及如何通过端口转发（kubectl port-forward）进行调试而不影响生产流量。未来展望：结合你对开源社区（如 Arch Linux CN、openEuler）和开发者工具链（如 starship、fzf、autojump、tmux）的理解，探讨开发者体验（Developer Experience, DevEx）在 AI 基础设施演进中的作用，以及“代码即基础设施”（Code-as-Infrastructure）理念如何进一步降低 AI 工程门槛。文章应避免泛泛而谈，需结合真实场景（如 LLM 服务在低延迟高吞吐场景下的调度需求），适当引用开源项目的设计哲学，并体现对标准化、自动化、可复现性等工程原则的重视。语言风格应专业但不晦涩，适合具有中级以上系统工程经验的技术读者阅读。"' \
	  '    }' \
	  '  ],'  \
	  '  "max_tokens": 1000,' \
	  '  "temperature": 0.7' \
	  '}' > /tmp/test_request.json; \
	echo "[INFO] Sending POST request to http://$$PROXY_IP:$$PROXY_PORT/v1/chat/completions"; \
	curl -X POST http://$$PROXY_IP:$$PROXY_PORT/v1/chat/completions \
	  -H "Content-Type: application/json" \
	  -d @/tmp/test_request.json \
	  --max-time 30 \
	  -v

.PHONY: port-forward
port-forward:
	@echo "[INFO] Port forwarding to proxy service"
	@GATEWAY_SVC=$$(kubectl get svc -n $(NAMESPACE) -o yaml | yq '.items[] | select(.metadata.name | test("inference-gateway")).metadata.name' | head -n1); \
	if [ -z "$$GATEWAY_SVC" ]; then \
	  echo "[ERROR] No inference gateway service found in namespace $(NAMESPACE)"; \
	  exit 1; \
	fi; \
	ENDPOINT="http://localhost:8001"; \
	echo "[INFO] Using service $$GATEWAY_SVC, endpoint $$ENDPOINT"; \
	kubectl port-forward -n $(NAMESPACE) service/$$GATEWAY_SVC 8001:80
