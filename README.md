# SSH portfolio

This portfolio opens in an SSH client or a browser. Visitors can run an interactive tour, read project notes, and download the CV. Each shell runs in a temporary Docker container with a read-only root filesystem, a private home directory, and no external network access.

## Run locally

Use a Linux machine with an amd64 Docker Engine, Go 1.26 or newer, Node.js 22 or newer, and OpenSSH 9.0 or newer.

```sh
git clone https://github.com/MKmasterg/ssh-portfolio-public.git
cd ssh-portfolio-public
```

Follow the [local development guide](docs/local-development.md) to build the project, create a host key, and start the services. Open the browser terminal at `http://127.0.0.1:8080` or connect with `ssh -p 2222 guest@127.0.0.1`.

## Architecture

```mermaid
flowchart LR
    subgraph Clients
        SSH["SSH client"]
        Browser["Web browser"]
    end

    subgraph Host ["Local services"]
        Gateway["portfolio-gateway<br/>anonymous SSH and SFTP"]
        Web["portfolio-web<br/>browser terminal"]
        Worker["portfolio-worker<br/>Docker policy and limits"]
    end

    subgraph Runtime ["Docker runtime"]
        Engine["Docker Engine"]
        Guest["Guest container<br/>Zsh, tour, content"]
    end

    Assets["assets/<br/>CV and portrait"]
    Cache["Optional project cache<br/>Git mirrors"]

    SSH -->|"127.0.0.1:2222"| Gateway
    Browser -->|"127.0.0.1:8080"| Web
    Web -->|"SSH"| Gateway
    Gateway -->|"Unix socket"| Worker
    Assets -->|"startup catalog"| Gateway
    Worker -->|"Docker Unix socket"| Engine
    Engine --> Guest
    Assets -->|"image build"| Guest
    Cache -->|"read-only mount"| Guest
```

## Code map

| Path | Role |
| --- | --- |
| `cmd/gateway` | Serves SSH shells and read-only SFTP on loopback. |
| `cmd/worker` | Owns access to Docker. Starts, limits, and removes guest containers. |
| `cmd/web`, `internal/webterm`, `web` | Serve the React terminal and open SSH sessions through the gateway. |
| `internal/session` | Defines the terminal frame protocol over the worker's private Unix socket. |
| `cmd/tour`, `guest` | Build the guest image and the tour program. |

## License

The source code uses the [MIT License](LICENSE). Keep the original copyright notice when you use the code.

The owner reserves all rights to the personal content in `content/`, `assets/`, and `guest/share/`. Get written permission before you copy or distribute this content. Do not use this content to represent you or your work.
