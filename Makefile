GATEWAY_API_VERSION ?= v1.2.1
INFERENCE_EXTENSION_CRDS_URL ?=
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

.PHONY: install-inference-extension-crds
install-inference-extension-crds:
	@echo "[INFO] Installing Inference Extension CRDs"
	kubectl apply -f https://github.com/kubernetes-sigs/gateway-api-inference-extension/releases/download/v1.1.0/manifests.yaml

.PHONY: install-gateway-api-crds
install-gateway-api-crds:
	@echo "[INFO] Installing Gateway API CRDs version=$(GATEWAY_API_VERSION)"
	kubectl apply --server-side -f https://github.com/kubernetes-sigs/gateway-api/releases/download/$(GATEWAY_API_VERSION)/standard-install.yaml

.PHONY: ensure-istio-namespace
ensure-istio-namespace:
	@if kubectl get namespace $(ISTIO_NAMESPACE) >/dev/null 2>&1; then \
	  echo "[OK] Namespace $(ISTIO_NAMESPACE) already exists"; \
	else \
	  echo "[INFO] Creating namespace $(ISTIO_NAMESPACE)"; \
	  kubectl create namespace $(ISTIO_NAMESPACE); \
	fi

.PHONY: istioctl
istioctl:
	@echo "[INFO] Checking istioctl availability"
	@if command -v $(ISTIOCTL) >/dev/null 2>&1; then \
	  echo "[OK] istioctl found at $$(command -v $(ISTIOCTL))"; \
	else \
	  echo "[INFO] istioctl not found, downloading..."; \
	  TAG=$$(curl -s https://storage.googleapis.com/istio-build/dev/1.28-dev); \
	  URL=https://storage.googleapis.com/istio-build/dev/$$TAG/istioctl-$$TAG-linux-arm64.tar.gz; \
	  echo "[DEBUG] TAG=$$TAG URL=$$URL"; \
	  wget -q $$URL -O /tmp/istioctl.tgz; \
	  tar -xzf /tmp/istioctl.tgz -C /tmp; \
	  rm /tmp/istioctl.tgz; \
	  chmod +x /tmp/istioctl; \
	  echo "[INFO] Moving istioctl to /usr/local/bin/istioctl"; \
	  mv /tmp/istioctl /usr/local/bin/istioctl; \
	  echo "[OK] istioctl installed at /usr/local/bin/istioctl"; \
	fi

.PHONY: istio-install
istio-install: istioctl ensure-istio-namespace
	@echo "[INFO] Installing Istio control plane with Inference Extension"
	TAG=$$(curl -s https://storage.googleapis.com/istio-build/dev/1.28-dev); \
	echo "[DEBUG] Using TAG=$$TAG"; \
	$(ISTIOCTL) install -y --set tag=$$TAG --set hub=gcr.io/istio-testing --set values.pilot.env.ENABLE_GATEWAY_API_INFERENCE_EXTENSION=true
	@echo "[OK] Istio installed"

# 在开发阶段使用helm渲染到npu-deployment.yaml
# 后期可以使用helm install
.PHONY: deploy-vllm
deploy-vllm:
	@if [ -z "$$HF_TOKEN" ]; then \
	  echo "[ERROR] HF_TOKEN is not set"; \
	  exit 1; \
	fi
	@echo "[INFO] Creating/Updating secret hf-token"
	kubectl create secret generic hf-token -n $(NAMESPACE) --from-literal=HF_TOKEN=$$HF_TOKEN --dry-run=client -o yaml | kubectl apply -n $(NAMESPACE) -f -
	@echo "[INFO] Applying vLLM manifests from $(MANIFESTS_DIR)"
	kubectl apply -n $(NAMESPACE) -f $(MANIFESTS_DIR)/base/vllm/npu-deployment.yaml
	kubectl apply -n $(NAMESPACE) -f $(MANIFESTS_DIR)/base/vllm/service.yaml

.PHONY: deploy-inferencepool
deploy-inferencepool:
	@echo "[INFO] Installing InferencePool chart version=$(IGW_CHART_VERSION) provider=$(GATEWAY_PROVIDER)"
	helm install vllm-$(MODEL_NAME) \
	  --namespace $(NAMESPACE) --create-namespace \
	  --set inferencePool.modelServers.matchLabels.app=vllm-$(MODEL_NAME) \
	  --set provider.name=$(GATEWAY_PROVIDER) \
	  --set namespace=$(NAMESPACE) \
	  --set rootCachePath=/home/llm_cache \
	  charts/inferencepool

.PHONY: deploy-inference-gateway
deploy-inference-gateway:
	@echo "[INFO] Applying Inference Gateway manifests (Istio)"
	kubectl apply -n $(NAMESPACE) -f $(MANIFESTS_DIR)/base/gateway/istio/destination-rule.yaml
	kubectl apply -n $(NAMESPACE) -f $(MANIFESTS_DIR)/base/gateway/istio/gateway.yaml
	kubectl apply -n $(NAMESPACE) -f $(MANIFESTS_DIR)/base/gateway/istio/httproute.yaml
	kubectl get httproute -n $(NAMESPACE) llm-route -o yaml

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
