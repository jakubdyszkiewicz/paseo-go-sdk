# A disposable Paseo daemon for the integration tests: the mock provider
# (enabled in development mode) and a Git repository with a main branch at
# /test/project.
FROM node:24-bookworm-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates git \
 && rm -rf /var/lib/apt/lists/*
ARG PASEO_VERSION
RUN test -n "$PASEO_VERSION" && npm install -g --no-fund --no-audit "@getpaseo/cli@${PASEO_VERSION}"
RUN git init -q -b main /test/project \
 && git -C /test/project -c user.name=test -c user.email=test@example.com commit -q --allow-empty -m init
ENV PASEO_HOME=/paseo \
    PASEO_LISTEN=0.0.0.0:6767 \
    PASEO_NODE_ENV=development \
    PASEO_DICTATION_ENABLED=false
EXPOSE 6767
CMD ["paseo", "daemon", "run"]
