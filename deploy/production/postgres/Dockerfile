# syntax=docker/dockerfile:1.7
# PostgreSQL 19 (Debian 13) + pgBackRest from the PGDG repository that the official image already
# configures. Build: docker build -t nebula-postgres:<version> deploy/production/postgres
FROM postgres:19.0-trixie@sha256:4ea94de574c17f0372722806c949757050fbb1cd7648410fe45d6bba275cc00e

ARG PGBACKREST_VERSION=2.60.1-1.pgdg13+1
# Debian security updates on top of the pinned base (the release Trivy gate fails on fixable
# HIGH/CRITICAL). gosu is removed: the container always runs as postgres (999), so the entrypoint
# never calls it, and its old Go toolchain only adds scanner findings and attack surface.
RUN set -eux; \
    apt-get update; \
    apt-get upgrade -y --no-install-recommends; \
    apt-get install -y --no-install-recommends "pgbackrest=${PGBACKREST_VERSION}"; \
    rm -rf /var/lib/apt/lists/*; \
    rm -f /usr/local/bin/gosu; \
    install -d -o postgres -g postgres -m 0750 /var/spool/pgbackrest; \
    pgbackrest version

COPY pgbackrest.conf /etc/pgbackrest/pgbackrest.conf
COPY --chmod=0755 nebula-pgbackrest /usr/local/bin/nebula-pgbackrest
COPY --chmod=0755 initdb/ /docker-entrypoint-initdb.d/

USER postgres
