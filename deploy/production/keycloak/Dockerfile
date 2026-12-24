# syntax=docker/dockerfile:1.7
# Keycloak with build-time options baked in, so the container runs `start --optimized` (no
# re-augmentation at boot, faster start, read-only /opt/keycloak).
# Build: docker build -t nebula-keycloak:<version> deploy/production/keycloak
FROM quay.io/keycloak/keycloak:26.8.4@sha256:d6fa62cdbf02f731d58ecc23d26dc90d3696a7bd839d6452189ad19b454bb165 AS builder
ENV KC_DB=postgres \
    KC_HEALTH_ENABLED=true \
    KC_METRICS_ENABLED=true \
    KC_CACHE=local
# Single node: local caches, no cluster discovery. Switch to KC_CACHE=ispn (jdbc-ping) for HA.

# Keycloak 26.8.4 bundles guava 33.7.2 (fixes CVE-2026-102554), so the guava override is gone.

RUN /opt/keycloak/bin/kc.sh build

FROM quay.io/keycloak/keycloak:26.8.4@sha256:d6fa62cdbf02f731d58ecc23d26dc90d3696a7bd839d6452189ad19b454bb165
COPY --from=builder /opt/keycloak/ /opt/keycloak/
COPY --chmod=0755 nebula-entrypoint.sh /opt/keycloak/bin/nebula-entrypoint.sh
# Nebula login theme (ADR-0036): CSS + images extending keycloak.v2. Themes are read at runtime,
# not by `kc.sh build`, so it is copied after the build stage (a CSS change does not re-run the
# build). Root-owned and read-only for uid 1000; production keeps Keycloak's theme cache on.
COPY themes/nebula /opt/keycloak/themes/nebula
USER 1000
ENTRYPOINT ["/opt/keycloak/bin/nebula-entrypoint.sh"]
CMD ["start", "--optimized"]
