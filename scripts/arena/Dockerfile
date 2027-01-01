# docker build --build-arg HARNESS=codex -t woody-arena:codex scripts/arena
FROM python:3.13-slim AS download
ARG HARNESS
COPY fetch_driver.py /opt/
RUN python3 -I /opt/fetch_driver.py "$HARNESS"

FROM python:3.13-slim
ARG HARNESS
RUN apt-get update && apt-get install -y --no-install-recommends git libstdc++6 libatomic1 \
    && rm -rf /var/lib/apt/lists/*
COPY --from=download --chmod=0755 /opt/driver /usr/local/bin/${HARNESS}
USER 65534:65534
WORKDIR /tmp
