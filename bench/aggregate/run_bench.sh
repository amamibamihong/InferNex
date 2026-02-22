#!/bin/bash
# Auto benchmark runner for InferNex
# Usage: ./run_bench.sh [ip_address]
# Example:
#   ./run_bench.sh              # Auto-detect service IP from Kubernetes
#   ./run_bench.sh 10.96.85.252 # Use specified IP

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CHART_DIR="$(cd "${SCRIPT_DIR}/../../charts/infernex" && pwd)"
OUTPUT_BASE="${SCRIPT_DIR}/outputs"

IP_ADDRESS="$1"
NAMESPACE="istio-system"
RELEASE_NAME="infernex"
SERVICE_NAMESPACE="ai-inference"
SERVICE_PORT=8000

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Get inference service IP from Kubernetes
get_service_ip() {
    # log_info "Looking for inference service in namespace: $SERVICE_NAMESPACE"

    # Find service starting with "infernex" in ai-inference namespace
    local service_info=$(kubectl get service -n "$SERVICE_NAMESPACE" -o json 2>/dev/null | \
        jq -r '.items[] | select(.metadata.name | startswith("infernex")) | "\(.metadata.name) \(.spec.clusterIP) \(.spec.type)"' | \
        head -1)

    if [ -z "$service_info" ]; then
        log_error "No service starting with 'infernex' found in namespace $SERVICE_NAMESPACE"
        return 1
    fi

    local service_name=$(echo "$service_info" | awk '{print $1}')
    local cluster_ip=$(echo "$service_info" | awk '{print $2}')
    local service_type=$(echo "$service_info" | awk '{print $3}')

    # log_info "Found service: $service_name"
    # log_info "  Type: $service_type"
    # log_info "  ClusterIP: $cluster_ip"

    # For NodePort services, try to get NodePort
    if [ "$service_type" = "NodePort" ]; then
        local node_port=$(kubectl get service -n "$SERVICE_NAMESPACE" "$service_name" -o jsonpath='{.spec.ports[?(@.port==8000)].nodePort}' 2>/dev/null)
        if [ -n "$node_port" ]; then
            log_info "  NodePort: $node_port"
        fi
    fi

    echo "$cluster_ip"
}

# Wait for service to be available
wait_for_service() {
	return 0
}

# Wait for pods to be ready (1/1 Running)
wait_for_pods() {
    local max_wait=600  # 10 minutes max
    local interval=5
    local elapsed=0

    log_info "Waiting for inference pods to be ready (1/1 Running)..."

    while [ $elapsed -lt $max_wait ]; do
        # Check if inference-backend pods are in 1/1 Running state
        local pod_status=$(kubectl get pods -n ai-inference -l inference-backend=true --no-headers 2>/dev/null | head -1)
        local ready_count=$(echo "$pod_status" | awk '{print $2}' | cut -d'/' -f1)
        local total_count=$(echo "$pod_status" | awk '{print $2}' | cut -d'/' -f2)
        local status=$(echo "$pod_status" | awk '{print $3}')

        if [ "$ready_count" = "1" ] && [ "$total_count" = "1" ] && [ "$status" = "Running" ]; then
            log_info "Pod is ready (1/1 Running)"
            return 0
        fi

        log_info "Waiting for pod... (${ready_count:-0}/${total_count:-0} ${status:-Unknown}, ${elapsed}s elapsed)"
        sleep $interval
        elapsed=$((elapsed + interval))
    done

    log_error "Timeout waiting for pods to be ready"
    return 1
}

# Check service health
check_service_health() {
    return 0
}

# Install helm chart
install_chart() {
    local values_file=$1
    local config_name=$(basename "$values_file" .yaml)

    log_info "Installing helm chart with config: $config_name"

    cd "$CHART_DIR"
    # helm dependency build

    helm install "$RELEASE_NAME" . -f "$values_file" \
        2>/dev/null || {
        log_warn "Release already exists, upgrading..."
        helm upgrade -n "$NAMESPACE" "$RELEASE_NAME" . -f "$values_file"
    }

    log_info "Helm install/upgrade completed"
}

# Uninstall helm chart
uninstall_chart() {
    log_info "Uninstalling helm chart..."
    helm uninstall "$RELEASE_NAME" 2>/dev/null || true
    log_info "Helm uninstall completed"

    # Give some time for cleanup
    sleep 10
}

# Run benchmark
run_benchmark() {
    local config_name=$1
    local IP_ADDRESS=$2
    local output_dir="${OUTPUT_BASE}/${config_name}"

    log_info "Running benchmark for: $config_name"
    log_info "Output directory: $output_dir"
    log_info "Service IP: $IP_ADDRESS"

    mkdir -p "$output_dir"

    # Copy the values file to output for reference
    cp "${SCRIPT_DIR}/${config_name}.yaml" "${output_dir}/"

    # Run the benchmark
    cd "$SCRIPT_DIR"
    log_info "RUNNING ./myerf.sh $IP_ADDRESS $output_dir"
    ./myperf.sh "$IP_ADDRESS" "$output_dir"

    log_info "Benchmark completed for: $config_name"
}

# Main function
main() {
    log_info "Starting benchmark runner"
    log_info "Chart directory: $CHART_DIR"
    log_info "Script directory: $SCRIPT_DIR"

    # Create output base directory
    mkdir -p "$OUTPUT_BASE"

    # Find all values files matching values.*.yaml pattern (excluding outputs)
    local config_files=()
    while IFS= read -r file; do
        # Skip files in outputs directory
        if [[ "$file" != *"/outputs/"* ]]; then
            config_files+=("$file")
        fi
    done < <(find "$SCRIPT_DIR" -maxdepth 1 -name "values.*.yaml" -type f | sort)

    if [ ${#config_files[@]} -eq 0 ]; then
        log_error "No configuration files found matching pattern: values.*.yaml"
        exit 1
    fi

    log_info "Found ${#config_files[@]} configuration files:"
    for f in "${config_files[@]}"; do
        echo "  - $(basename "$f")"
    done

    # Process each configuration
    for config_file in "${config_files[@]}"; do
        local config_name=$(basename "$config_file" .yaml)
        local output_dir="${OUTPUT_BASE}/${config_name}"

        log_info "============================================"
        log_info "Processing configuration: $config_name"
        log_info "============================================"

        # Install
        install_chart "$config_file"


        # Wait for pods and health check
        if wait_for_pods && check_service_health; then
            IP_ADDRESS=$(get_service_ip)
            log_info "Using IP address: $IP_ADDRESS"
            # Run benchmark
            run_benchmark "$config_name" "$IP_ADDRESS"
        else
            log_error "Failed to start service for $config_name, skipping..."
        fi

        # Uninstall
        uninstall_chart

        log_info "Completed configuration: $config_name"
        log_info ""
    done

    log_info "All benchmarks completed!"
    log_info "Results are in: $OUTPUT_BASE"
}

# Run main
main "$@"
