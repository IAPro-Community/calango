# Calango presentation site.
#
#   docker build -t calango-site .
#   docker run --rm -p 8080:8080 calango-site
#   open http://localhost:8080
#
# Final image: non-root nginx, ~20 MB, no build tools.
# Base pinned by digest of the multi-arch index (amd64 + arm64); to update, see scripts/image-pins.mjs.

FROM nginxinc/nginx-unprivileged:1.27-alpine@sha256:65e3e85dbaed8ba248841d9d58a899b6197106c23cb0ff1a132b7bfe0547e4c0

LABEL org.opencontainers.image.title="Calango — site" \
      org.opencontainers.image.description="Calango presentation site" \
      org.opencontainers.image.source="https://github.com/IAPro-Community/calango" \
      org.opencontainers.image.licenses="AGPL-3.0-only"

COPY deploy/nginx.site.conf /etc/nginx/conf.d/default.conf
COPY site/ /usr/share/nginx/html/

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1
