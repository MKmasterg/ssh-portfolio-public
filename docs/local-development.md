# Local development

Run these commands from the repository root. Use Docker Engine API 1.42 or newer and make sure your user can access its Unix socket. The guest image supports amd64.

## Build and create a host key

```sh
make build
state="$HOME/.local/state/ssh-portfolio"
install -d -m 700 "$state/run"
ssh-keygen -t ed25519 -N '' -f "$state/host_key"
ssh-keygen -lf "$state/host_key.pub" -E sha256
```

Create the key once and keep it across restarts. Compare the fingerprint with the one your SSH client shows on first connection. If you set `STATE_DIR` when running Make, use the same path for `state` below.

## Start the services

Start the worker in the first terminal. For a rootless engine or Docker Desktop, set `DOCKER_SOCKET` to the path in your Docker context before starting the worker.

```sh
state="$HOME/.local/state/ssh-portfolio"
"$state/bin/portfolio-worker" \
  -socket "$state/run/worker.sock" \
  -docker-socket "${DOCKER_SOCKET:-/var/run/docker.sock}"
```

Start the SSH gateway in a second terminal.

```sh
state="$HOME/.local/state/ssh-portfolio"
"$state/bin/portfolio-gateway" \
  -host-key "$state/host_key" \
  -worker-socket "$state/run/worker.sock" \
  -assets-dir "$PWD/assets"
```

Start the browser terminal in a third terminal.

```sh
state="$HOME/.local/state/ssh-portfolio"
"$state/bin/portfolio-web" -ssh-host-key "$state/host_key.pub"
```

Open `http://127.0.0.1:8080`, select **Open terminal**, and enter the displayed SSH command. On a phone or tablet, use the key bar for Esc, Tab, Ctrl, Alt, and the arrows. Ctrl and Alt apply to the next keystroke. Tap an armed modifier again to clear it. Swipe inside the expanded terminal to scroll. On desktop, select **Keys** to open the bar.

For an SSH client, run `ssh -p 2222 guest@127.0.0.1`. Run `tour` at the prompt. A terminal with at least 120 columns and 32 rows opens the Zellij dashboard automatically.

To check downloads, run `scp -P 2222 guest@127.0.0.1:/assets/cv.pdf .` in a separate terminal. The gateway serves read-only SFTP on the same port.

Stop the web service and gateway with Ctrl-C before stopping the worker.

### Optional project mirrors

The tour shows project summaries without a cache. To enable cloning inside the guest, mirror a project into a local directory and pass that directory to the worker with `-project-cache`.

```sh
cache="$HOME/.local/state/ssh-portfolio/projects"
mkdir -p "$cache"
git clone --mirror https://github.com/MKmasterg/bandit-wargame.git "$cache/bandit-wargame.git"
```

The mirror directory name must match the name in `guest/projects.tsv`. The worker mounts the cache read-only. The guest uses it to clone into its own temporary home.

## Run the tests

```sh
make check
npm --prefix web ci
npm --prefix web exec -- playwright install chromium webkit
npm --prefix web run test:integration
```

`make check` checks formatting and module files, then runs `go vet` and the race tests. Browser integration needs Python 3, curl, OpenSSH, and a running Docker Engine. It builds the guest image and starts a local stack on test ports with a dedicated Docker installation ID. If the browser binaries need system libraries, run `npm --prefix web exec -- playwright install-deps chromium webkit`.

After editing `web/src/`, rebuild the browser bundle with `npm --prefix web run build` and rebuild the web service so it embeds the updated files.
