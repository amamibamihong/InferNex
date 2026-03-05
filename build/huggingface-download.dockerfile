FROM hub.oepkgs.net/openfuyao/python:3.11-slim

RUN python3 -m pip install huggingface_hub[cli]

CMD ["hf", "download"]