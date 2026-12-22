# AWS deployment

Skrewscore runs on the shared **pantheon** host (one `t4g.small` ECS host in `eu-central-1`, see the `pantheon` repo), next to the other apps:

- **Task** `skrewscore-task` (`networkMode: host`): `skrewscore-container` on `127.0.0.1:3200`. Caddy (pantheon's `edge-task`) serves `https://skrewscore.omareloui.com` and proxies to it (the preview websocket included).
- **Data**: `/srv/pantheon/skrewscore/data` on the pantheon data volume → `/app/data/skrewscore.db` (SQLite). Pantheon's daily snapshot policy covers it.
- **Env**: `ADDR=127.0.0.1:3200`, `DB_PATH`, `GOMEMLIMIT=40MiB`. No secrets.
- **Deploys**: pushing to `main` runs `.github/workflows/deploy.yml` (tests → arm64 runner → ECR `skrewscore` → new `skrewscore-task` revision) and waits until `/health` serves the new commit. The service runs a single task (`minimumHealthyPercent=0`): a few seconds of downtime.
- **Image**: `Dockerfile`, a static `CGO_ENABLED=0` binary in distroless, as uid 1001 (the owner of the data dir). `GIT_SHA` build arg → `/health`'s `commit`.

## Setup

1. Pantheon: the `skrewscore.omareloui.com` block in its Caddyfile, the `skrewscore` entry in `MONITOR_APPS`, and the data dir (`sudo mkdir -p /srv/pantheon/skrewscore/data && sudo chown 1001:1001 /srv/pantheon/skrewscore/data` over SSM on the current host; `host/user-data.sh` does it for new ones).
2. DNS: an A record `skrewscore.omareloui.com` → pantheon's Elastic IP.
3. The first image and the service:

```bash
# creates the ECR repository and log group, then stops (no task definition yet)
aws/infra/up.sh

# first image, by hand (CI pushes the next ones)
aws ecr get-login-password | docker login --username AWS --password-stdin <account>.dkr.ecr.eu-central-1.amazonaws.com
docker buildx build --platform linux/arm64 --build-arg GIT_SHA=$(git rev-parse HEAD) \
  -t <account>.dkr.ecr.eu-central-1.amazonaws.com/skrewscore:$(git rev-parse HEAD) --push .

DESIRED=0 aws/infra/up.sh <account>.dkr.ecr.eu-central-1.amazonaws.com/skrewscore:<sha>
```

4. Upload the data (below), then `aws ecs update-service --cluster pantheon --service skrewscore-service --desired-count 1`.

GitHub `Production` environment: secrets `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`; vars `AWS_REGION=eu-central-1`, `ECR_REPOSITORY=skrewscore`, `ECS_TASK_DEFINITION=skrewscore-task`, `CONTAINER_NAME=skrewscore-container`, `ECS_SERVICE=skrewscore-service`, `ECS_CLUSTER=pantheon`.

## Upload the data

`data/skrewscore.db` holds the games copied from the old MongoDB Atlas database (a one-off migration, since removed). Pack a consistent copy:

```bash
rm -rf /tmp/skrewscore-up && mkdir -p /tmp/skrewscore-up
sqlite3 data/skrewscore.db "VACUUM INTO '/tmp/skrewscore-up/skrewscore.db'"

aws s3 mb s3://skrewscore-upload-<random>
aws s3 cp /tmp/skrewscore-up/skrewscore.db s3://skrewscore-upload-<random>/skrewscore.db
aws s3 presign s3://skrewscore-upload-<random>/skrewscore.db --expires-in 900
```

With the service at 0, on the host (`aws ssm start-session --target <instance id>`):

```bash
cd /srv/pantheon/skrewscore/data
sudo rm -f skrewscore.db skrewscore.db-wal skrewscore.db-shm
sudo curl -fsSo skrewscore.db '<presigned url>'
sudo chown 1001:1001 skrewscore.db
```

Then scale the service to 1 and delete the bucket (`aws s3 rb --force s3://skrewscore-upload-<random>`).

## Restore

Restoring the whole data volume from a snapshot is in pantheon's README. For skrewscore alone, copy `skrewscore.db` out of a volume restored from a snapshot and put it back as above (service at 0, remove stale `-wal`/`-shm` files, `chown 1001:1001`).
