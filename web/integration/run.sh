#!/usr/bin/env bash
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
cd "$root"
for cmd in docker go npm ssh-keygen python3 curl; do
  command -v "$cmd" >/dev/null || { echo "Blocked prerequisite: $cmd is required" >&2; exit 2; }
done
if ! node -e "const fs=require('fs'); const p=require('./web/node_modules/playwright'); for(const name of ['chromium','webkit']) if(!fs.existsSync(p[name].executablePath())) process.exit(1)"; then
  echo 'Blocked prerequisite: install Playwright browsers with npx --prefix web playwright install chromium webkit (run npm --prefix web ci first).' >&2
  exit 2
fi
docker_socket=${DOCKER_SOCKET:-}
if [[ -z $docker_socket ]]; then
  docker_host=${DOCKER_HOST:-$(docker context inspect --format '{{.Endpoints.docker.Host}}')}
  if [[ $docker_host != unix://* ]]; then
    echo 'Blocked prerequisite: the worker needs a local Docker Engine Unix socket. Set DOCKER_SOCKET to its path.' >&2
    exit 2
  fi
  docker_socket=${docker_host#unix://}
fi
docker_cmd=(docker --host "unix://$docker_socket")
"${docker_cmd[@]}" info >/dev/null 2>&1 || { echo "Blocked prerequisite: Docker Engine unavailable at $docker_socket; start Docker or set DOCKER_SOCKET" >&2; exit 2; }
state=$(mktemp -d "${TMPDIR:-/tmp}/portfolio-pw.XXXXXXXX")
installation="pw-$(basename "$state")"
image="ssh-portfolio-guest:$installation"
results="$root/web/test-results/$installation"
logs="$results/services"
mkdir -p "$logs"
worker=''; gateway=''; web=''
cleanup() {
  for pid in "$web" "$gateway" "$worker"; do [[ -z $pid ]] || kill "$pid" 2>/dev/null || true; done
  for pid in "$web" "$gateway" "$worker"; do [[ -z $pid ]] || wait "$pid" 2>/dev/null || true; done
  ids=$("${docker_cmd[@]}" ps -aq --filter "label=ssh-portfolio.installation=$installation" 2>/dev/null || true)
  [[ -z $ids ]] || "${docker_cmd[@]}" rm -f $ids >/dev/null 2>&1 || true
  "${docker_cmd[@]}" image rm "$image" >/dev/null 2>&1 || true
  rm -rf "$state"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
# Reserve distinct ephemeral ports. Services bind loopback and fail if another process wins the race.
read -r ssh_port web_port < <(python3 -c 'import socket; a=socket.socket(); b=socket.socket(); a.bind(("127.0.0.1",0)); b.bind(("127.0.0.1",0)); print(a.getsockname()[1],b.getsockname()[1])')
echo "Integration artifacts: $results"
npm --prefix web run build >"$logs/build.log" 2>&1 || { cat "$logs/build.log"; exit 1; }
for service in worker gateway web; do go build -o "$state/$service" "./cmd/$service" >>"$logs/build.log" 2>&1 || { cat "$logs/build.log"; exit 1; }; done
"${docker_cmd[@]}" build -f guest/Dockerfile -t "$image" . >>"$logs/build.log" 2>&1 || { cat "$logs/build.log"; exit 1; }
ssh-keygen -q -t ed25519 -N '' -f "$state/host_key"
"$state/worker" -socket "$state/worker.sock" -docker-socket "$docker_socket" -image "$image" -installation "$installation" -capacity 2 >"$logs/worker.log" 2>&1 & worker=$!
for _ in {1..200}; do [[ -S $state/worker.sock ]] && break; kill -0 "$worker" 2>/dev/null || { cat "$logs/worker.log"; exit 1; }; sleep .1; done
[[ -S $state/worker.sock ]] || { echo 'Worker readiness timed out' >&2; exit 1; }
"$state/gateway" -listen "127.0.0.1:$ssh_port" -host-key "$state/host_key" -worker-socket "$state/worker.sock" -assets-dir "$root/assets" >"$logs/gateway.log" 2>&1 & gateway=$!
"$state/web" -listen "127.0.0.1:$web_port" -ssh-address "127.0.0.1:$ssh_port" -ssh-host-key "$state/host_key.pub" -ssh-host 127.0.0.1 -ssh-port "$ssh_port" -sessions 1 -per-source 1 >"$logs/web.log" 2>&1 & web=$!
for _ in {1..200}; do curl -fsS "http://127.0.0.1:$web_port/" >/dev/null 2>&1 && break; kill -0 "$gateway" "$web" 2>/dev/null || { cat "$logs/gateway.log" "$logs/web.log"; exit 1; }; sleep .1; done
curl -fsS "http://127.0.0.1:$web_port/" >/dev/null || { echo 'Web readiness timed out' >&2; exit 1; }
PORTFOLIO_TEST_OUTPUT="$results/playwright" PORTFOLIO_TEST_URL="http://127.0.0.1:$web_port" npx --prefix web playwright test --config web/playwright.config.js "$@"
