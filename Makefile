GATEWAY_API_VERSION ?= v1.2.1
MANIFESTS_DIR ?= ./manifests
ISTIO_NAMESPACE ?= istio-system
ISTIOCTL ?= istioctl
IGW_CHART_VERSION ?= v1.1.0
GATEWAY_PROVIDER ?= istio
MODEL ?= Qwen/Qwen3-8B
MODEL_NAME := $(shell printf '%s' '$(MODEL)' | tr '/A-Z' '-a-z')
NAMESPACE ?= router-dev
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

CONTAINER_RUNTIME := $(shell { command -v docker >/dev/null 2>&1 && echo "docker"; command -v podman >/dev/null 2>&1 && echo "podman"; } || echo "unknown")
export CONTAINER_RUNTIME
TARGETOS := linux
TARGETARCH := $(shell go env GOARCH)
PLATFORMS := linux/arm64
EPP_IMAGE := hermes-router/epp:dev
ISTIO_TAG := $(shell curl -s https://storage.googleapis.com/istio-build/dev/1.28-dev)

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
	--build-arg COMMIT=$(shell git rev-parse HEAD) \
	-t $(EPP_IMAGE) \
	-f Dockerfile.epp \
	.

.PHONY: image-push
image-push:
	@echo "[INFO] Pushing EPP image $(EPP_IMAGE) to K8S"
	$(CONTAINER_RUNTIME) save $(EPP_IMAGE) -o $(EPP_IMAGE).tar
	ctr -n k8s.io images import $(EPP_IMAGE).tar
	rm $(EPP_IMAGE).tar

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

# 在开发阶段使用helm渲染到npu-deployment.yaml
# 后期可以使用helm install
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
		--set hf.token=$$HF_TOKEN
		--set modelServer.rootCachePath=/home/llm_cache

.PHONY: deploy-inferencepool
deploy-inferencepool:
	@echo "[INFO] Installing InferencePool chart version=$(IGW_CHART_VERSION) provider=$(GATEWAY_PROVIDER)"
	helm upgrade --install inference-pool charts/inferencepool \
	  --namespace $(NAMESPACE) --create-namespace \
	  --set inferencePool.modelServers.matchLabels.app=vllm-$(MODEL_NAME) \
	  --set provider.name=$(GATEWAY_PROVIDER) \
	  --set namespace=$(NAMESPACE)

.PHONY: deploy-inference-gateway
deploy-inference-gateway:
	@echo "[INFO] Installing/Upgrading Inference Gateway via Helm chart"
	helm upgrade --install inference-gateway charts/gateway \
	  -n $(NAMESPACE) --create-namespace \
	  --set gateway.className=$(GATEWAY_PROVIDER) \
	  --set httpRoute.backend.name=vllm-$(MODEL_NAME) \
	  --set destinationRule.host=vllm-$(MODEL_NAME)-epp
	@echo "[INFO] Showing HTTPRoute details"
	kubectl get httproute -n $(NAMESPACE) -o name | grep llm-route | xargs -r kubectl -n $(NAMESPACE) get -o yaml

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

.PHONY: cleanup
cleanup:
	@echo "[WARN] Cleaning up inference demo resources"
	-helm uninstall -n $(NAMESPACE) vllm-$(MODEL_NAME)
	-kubectl delete -n $(NAMESPACE) -f $(MANIFESTS_DIR)/base/inferenceobjective.yaml --ignore-not-found
	-kubectl delete -n $(NAMESPACE) -f $(MANIFESTS_DIR)/base/vllm/npu-deployment.yaml --ignore-not-found
	-kubectl delete -n $(NAMESPACE) secret hf-token --ignore-not-found
	-kubectl delete -n $(NAMESPACE) -f $(MANIFESTS_DIR)/base/gateway/istio/gateway.yaml --ignore-not-found
	-kubectl delete -n $(NAMESPACE) -f $(MANIFESTS_DIR)/base/gateway/istio/destination-rule.yaml --ignore-not-found
	-kubectl delete -n $(NAMESPACE) -f $(MANIFESTS_DIR)/base/gateway/istio/httproute.yaml --ignore-not-found
	-$(ISTIOCTL) uninstall -y --purge
	-kubectl delete ns $(ISTIO_NAMESPACE)
	-kubectl delete ns $(NAMESPACE)
