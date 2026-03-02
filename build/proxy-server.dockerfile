FROM python:3.10-slim

WORKDIR /app

COPY component/proxy-server/requirements.txt .

RUN apt-get update && apt-get install -y --no-install-recommends \
    libssl-dev \
    gcc \
    && rm -rf /var/lib/apt/lists/* \
    && pip install --no-cache-dir --upgrade pip \
    && pip install --no-cache-dir -r requirements.txt

COPY component/proxy-server/k8s_proxy_server_example.py .