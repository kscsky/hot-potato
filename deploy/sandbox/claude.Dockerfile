FROM node:22-alpine

RUN apk add --no-cache bash git ca-certificates \
    && npm install -g @anthropic-ai/claude-code

ENV HOME=/tmp
ENV CLI=/usr/local/bin/claude

USER node
WORKDIR /workspace
