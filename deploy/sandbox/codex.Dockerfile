FROM node:22-alpine

RUN apk add --no-cache bash git ca-certificates \
    && npm install -g @openai/codex

ENV HOME=/tmp
ENV CLI=/usr/local/bin/codex

USER node
WORKDIR /workspace
