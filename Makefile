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
VLLM_MOONCAKE_ASCEND_IMAGE := vllm-mooncake-ascend:v0.10.0rc1-dev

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

.PHONY: image-push
image-push:
	@echo "[INFO] Pushing EPP image $(EPP_IMAGE) to K8S"
	@echo "[INFO] Removing old image if exists"
	@ctr -n k8s.io images rm localhost/hermes-router/epp:dev 2>/dev/null || true
	$(CONTAINER_RUNTIME) save $(EPP_IMAGE) -o epp_dev.tar
	ctr -n k8s.io images import epp_dev.tar
	@echo "[INFO] Creating localhost tag for EPP image"
	@ctr -n k8s.io images tag $(EPP_IMAGE) localhost/hermes-router/epp:dev 2>/dev/null || \
		ctr -n k8s.io images tag docker.io/$(EPP_IMAGE) localhost/hermes-router/epp:dev
	rm epp_dev.tar
	@echo "[INFO] EPP image pushed successfully"

.PHONY: image-build-push # add by @qinwen
image-build-push: image-build image-push
	@echo "[INFO] EPP image built and pushed successfully"

.PHONY: image-push-vllm-mooncake-ascend
image-push-vllm-mooncake-ascend:
	@echo "[INFO] Pushing vLLM Mooncake Ascend image $(VLLM_MOONCAKE_ASCEND_IMAGE) to K8S"
	$(CONTAINER_RUNTIME) save $(VLLM_MOONCAKE_ASCEND_IMAGE) -o vllm-mooncake-ascend_dev.tar
	ctr -n k8s.io images import vllm-mooncake-ascend_dev.tar
	rm vllm-mooncake-ascend_dev.tar

.PHONY: image-push-proxy
image-push-proxy:
	@echo "[INFO] Pushing Proxy image $(PROXY_IMAGE) to K8S"
	$(CONTAINER_RUNTIME) save $(PROXY_IMAGE) -o proxy_dev.tar
	ctr -n k8s.io images import proxy_dev.tar
	rm proxy_dev.tar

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
	echo '{"model":"$(MODEL)","messages":[{"role":"user","content":"Hello, how are you?"}],"max_tokens":50,"temperature":0.7}' > /tmp/test_request.json; \
	echo "[INFO] Sending POST request to http://$$PROXY_IP:$$PROXY_PORT/v1/chat/completions"; \
	curl -X POST http://$$PROXY_IP:$$PROXY_PORT/v1/chat/completions \
	  -H "Content-Type: application/json" \
	  -d @/tmp/test_request.json \
	  --max-time 30 \
	  -v

