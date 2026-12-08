#!/usr/bin/env bash
set -euo pipefail

: "${APP_DIR:?APP_DIR is required}"
: "${GHCR_OWNER:?GHCR_OWNER is required}"
: "${GHCR_USER:?GHCR_USER is required}"
: "${IMAGE_TAG:?IMAGE_TAG is required}"

if [[ ! "$GHCR_OWNER" =~ ^[a-z0-9._-]+$ ]]; then
  echo "Invalid GHCR_OWNER: $GHCR_OWNER" >&2
  exit 1
fi

if [[ ! "$IMAGE_TAG" =~ ^[a-zA-Z0-9._-]+$ ]]; then
  echo "Invalid IMAGE_TAG: $IMAGE_TAG" >&2
  exit 1
fi

IFS= read -r GHCR_TOKEN
if [[ -z "$GHCR_TOKEN" ]]; then
  echo "GHCR_TOKEN must be provided on stdin" >&2
  exit 1
fi

cd "$APP_DIR"

COMPOSE=(docker compose -f docker-compose.yml -f docker-compose.prod.yml)
STATE_FILE=".last_deployed_tag"

cleanup() {
  docker logout ghcr.io >/dev/null 2>&1 || true
}
trap cleanup EXIT

smoke_check() {
  local url="$1"
  local attempts=15
  local delay=2
  local i

  for ((i = 1; i <= attempts; i++)); do
    if command -v curl >/dev/null 2>&1; then
      if curl -fsS --max-time 3 "$url" >/dev/null 2>&1; then
        return 0
      fi
    elif command -v wget >/dev/null 2>&1; then
      if wget -qO- --timeout=3 "$url" >/dev/null 2>&1; then
        return 0
      fi
    else
      echo "Neither curl nor wget is installed on the VPS" >&2
      return 1
    fi
    sleep "$delay"
  done

  return 1
}

verify_stack() {
  echo "Running post-deploy smoke checks..."
  smoke_check "http://127.0.0.1:8080/healthz" || { echo "Backend health check failed" >&2; return 1; }
  smoke_check "http://127.0.0.1:3000/healthz" || { echo "Frontend proxy health check failed" >&2; return 1; }
  echo "Smoke checks passed."
}

PREV_TAG=""
if [[ -f "$STATE_FILE" ]]; then
  CANDIDATE_TAG="$(tr -d '[:space:]' < "$STATE_FILE")"
  if [[ -n "$CANDIDATE_TAG" && "$CANDIDATE_TAG" != "$IMAGE_TAG" && "$CANDIDATE_TAG" =~ ^[a-zA-Z0-9._-]+$ ]]; then
    PREV_TAG="$CANDIDATE_TAG"
  fi
fi

echo "Logging in to ghcr.io..."
printf '%s\n' "$GHCR_TOKEN" | docker login ghcr.io -u "$GHCR_USER" --password-stdin

export GHCR_OWNER IMAGE_TAG

echo "Pulling images for tag ${IMAGE_TAG}..."
"${COMPOSE[@]}" pull

deploy_ok=true
echo "Starting containers for tag ${IMAGE_TAG}..."
if ! "${COMPOSE[@]}" up -d --no-build --remove-orphans --wait --wait-timeout 60; then
  echo "docker compose up failed for tag ${IMAGE_TAG}" >&2
  deploy_ok=false
fi

if [[ "$deploy_ok" == "true" ]] && ! verify_stack; then
  deploy_ok=false
fi

if [[ "$deploy_ok" != "true" ]]; then
  echo "=== Recent container logs ===" >&2
  "${COMPOSE[@]}" logs --tail=50 >&2 || true

  if [[ -n "$PREV_TAG" ]]; then
    echo "Rolling back to previous tag ${PREV_TAG}..." >&2
    export IMAGE_TAG="$PREV_TAG"
    if "${COMPOSE[@]}" up -d --no-build --remove-orphans --wait --wait-timeout 60 && verify_stack; then
      echo "Rollback to ${PREV_TAG} succeeded." >&2
    else
      echo "Rollback to ${PREV_TAG} also failed! Manual intervention required." >&2
    fi
  else
    echo "No previous GHCR tag recorded in ${STATE_FILE}; skipping automatic rollback." >&2
  fi
  exit 1
fi

printf '%s\n' "$IMAGE_TAG" > "$STATE_FILE"

echo "Pruning unused images older than 7 days..."
docker image prune -af --filter "until=168h" >/dev/null 2>&1 || true

echo "Deployment succeeded: ${IMAGE_TAG}"
