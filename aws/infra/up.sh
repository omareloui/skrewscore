#!/usr/bin/env bash
# Creates (or completes) skrewscore's part of the pantheon host: ECR repository, log
# group, task definition and service. The host itself (instance, data
# volume, Caddy, snapshots) is in the pantheon repo: run its host/up.sh first.
# Safe to re-run.
#
#   aws/infra/up.sh [image]
#
# With an image the task definition is registered with it; without one the
# existing task definition is kept (the first run needs an image, CI then
# pushes the next ones). DESIRED=0 creates the service stopped.
set -euo pipefail

cd "$(dirname "$0")"

IMAGE="${1:-}"
REGION="${AWS_REGION:-eu-central-1}"
DESIRED="${DESIRED:-1}"
CLUSTER=pantheon
SERVICE=skrewscore-service
FAMILY=skrewscore-task

export AWS_REGION="$REGION" AWS_PAGER=""
ACCOUNT=$(aws sts get-caller-identity --query Account --output text)

log() { printf '\033[1m==> %s\033[0m\n' "$*"; }

aws ecs describe-clusters --clusters "$CLUSTER" --query 'clusters[?status==`ACTIVE`].clusterName' --output text | grep -q . || {
  echo "no ECS cluster $CLUSTER: run host/up.sh of the pantheon repo first" >&2
  exit 1
}

if ! aws ecr describe-repositories --repository-names skrewscore >/dev/null 2>&1; then
  log "Creating the ECR repository"
  aws ecr create-repository --repository-name skrewscore --image-scanning-configuration scanOnPush=true >/dev/null
fi
aws ecr put-lifecycle-policy --repository-name skrewscore --lifecycle-policy-text file://ecr-lifecycle.json >/dev/null
aws logs create-log-group --log-group-name /ecs/skrewscore 2>/dev/null || true
aws logs put-retention-policy --log-group-name /ecs/skrewscore --retention-in-days 14

# --- Task definition and service --------------------------------------------
if [ -z "$IMAGE" ] && ! aws ecs describe-task-definition --task-definition "$FAMILY" >/dev/null 2>&1; then
  echo "no $FAMILY yet, pass an image: aws/infra/up.sh $ACCOUNT.dkr.ecr.$REGION.amazonaws.com/skrewscore:<tag>" >&2
  exit 1
fi
if [ -n "$IMAGE" ]; then
  log "Registering $FAMILY with $IMAGE"
  TASK_DEF_FILE=$(mktemp)
  sed -e "s|__IMAGE__|$IMAGE|" -e "s|__ACCOUNT__|$ACCOUNT|g" -e "s|__REGION__|$REGION|g" \
    task-definition.json >"$TASK_DEF_FILE"
  aws ecs register-task-definition --cli-input-json "file://$TASK_DEF_FILE" >/dev/null
  rm -f "$TASK_DEF_FILE"
fi
TASK_DEF=$(aws ecs describe-task-definition --task-definition "$FAMILY" --query taskDefinition.taskDefinitionArn --output text)

SERVICE_STATUS=$(aws ecs describe-services --cluster "$CLUSTER" --services "$SERVICE" --query 'services[0].status' --output text 2>/dev/null || true)
if [ "$SERVICE_STATUS" != "ACTIVE" ]; then
  log "Creating $SERVICE (desired $DESIRED)"
  aws ecs create-service --cluster "$CLUSTER" --service-name "$SERVICE" --task-definition "$TASK_DEF" \
    --desired-count "$DESIRED" --launch-type EC2 \
    --deployment-configuration 'minimumHealthyPercent=0,maximumPercent=100,deploymentCircuitBreaker={enable=true,rollback=true}' \
    >/dev/null
elif [ -n "$IMAGE" ]; then
  aws ecs update-service --cluster "$CLUSTER" --service "$SERVICE" --task-definition "$TASK_DEF" --desired-count "$DESIRED" >/dev/null
fi

log "Done"
echo "service: $SERVICE on $CLUSTER, https://skrewscore.omareloui.com"
