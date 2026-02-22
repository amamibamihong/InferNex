#!/bin/bash
# Usage: ./myperf.sh <ip_address> <output_dir>
# Example: ./myperf.sh 192.168.1.100 ./outputs/config-name

IP_ADDRESS=${1:-"localhost"}
OUTPUT_DIR=${2:-"./outputs"}

evalscope perf \
	--parallel 1 10 50 100 \
	--number 20 100 400 500 \
	--model Qwen/Qwen3-8B \
	--url http://${IP_ADDRESS}:8000/v1/chat/completions \
	--api openai \
	--dataset random \
	--min-tokens 1024 \
	--max-tokens 1024 \
	--min-prompt-length 5120 \
	--max-prompt-length 5120 \
	--prefix-length 0 \
	--tokenizer-path Qwen/Qwen3-8B \
	--extra-args '{"ignore_eos":true}' \
	--outputs-dir "${OUTPUT_DIR}" \
	--no-timestamp


