# Build from the repository root: docker build -f guest/Dockerfile -t ssh-portfolio-guest .
FROM golang:1.26-bookworm@sha256:dc40a13b61304647ed7e5d581d246b86413dfc29d63c6d018310feb93cd98fc0 AS guest-build
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd/tour/ ./cmd/tour/
RUN CGO_ENABLED=0 go build -trimpath -o /out/tour ./cmd/tour

FROM debian:bookworm-slim@sha256:734a72b3d6142a71993b4bc580ca01d8ca687f77a2c422d96a961d3376b179bc
ARG TARGETARCH
RUN apt-get update && apt-get install -y --no-install-recommends bash coreutils ncurses-term procps vim zsh tty-clock cmatrix file chafa git curl ca-certificates unzip && \
    test "$TARGETARCH" = amd64 && \
    curl -fsSL https://github.com/zellij-org/zellij/releases/download/v0.43.1/zellij-x86_64-unknown-linux-musl.tar.gz -o /tmp/zellij.tar.gz && \
    echo '541d98efef5558293ef85ad9acd29e4d920b6e881513b9e77255d8207020d75a  /tmp/zellij.tar.gz' | sha256sum -c - && \
    tar -xzf /tmp/zellij.tar.gz -C /usr/local/bin zellij && \
    curl -fsSL https://github.com/sxyazi/yazi/releases/download/v25.5.31/yazi-x86_64-unknown-linux-musl.zip -o /tmp/yazi.zip && \
    echo 'a2fdc9c35719fa72d94820893eb2fedd93fd1c418c2cf568702643526c358f7a  /tmp/yazi.zip' | sha256sum -c - && \
    unzip -j /tmp/yazi.zip '*/yazi' -d /usr/local/bin && \
    rm /tmp/zellij.tar.gz /tmp/yazi.zip && rm -rf /var/lib/apt/lists/* && \
    groupadd -g 10001 guest && useradd -u 10001 -g 10001 -d /home/guest -s /bin/zsh guest && \
    ln -s /tmp/.home /home/guest && ln -s /portfolio/tour /usr/local/bin/tour
COPY content/about.txt content/technology.txt content/contact.txt /portfolio/
COPY content/projects/ /portfolio/projects/
COPY assets/cv.pdf assets/cv.md assets/portrait.jpg assets/README.txt /portfolio/assets/
COPY guest/demos/ /portfolio/demos/
COPY guest/zshrc /etc/portfolio/.zshrc
COPY guest/bashrc guest/colors.sh /etc/portfolio/
COPY guest/markdown.vim /etc/vim/vimrc.local
COPY guest/share/ /usr/local/share/portfolio/
COPY guest/hud/ /etc/portfolio/hud/
COPY --chmod=755 guest/hud/telemetry /usr/local/bin/hud-telemetry
COPY --chmod=755 guest/hud/status /usr/local/bin/hud-status
COPY --chmod=755 guest/hud/clock /usr/local/bin/hud-clock
COPY --chmod=755 guest/launch guest/neofetch guest/portfolio-shell guest/portfolio-image /usr/local/bin/
COPY guest/projects.tsv /etc/portfolio/projects.tsv
COPY --chmod=755 guest/uname /usr/bin/uname
COPY --from=guest-build /out/tour /portfolio/tour
ENV SHELL=/bin/zsh ZDOTDIR=/etc/portfolio LANG=C.UTF-8
USER 10001:10001
CMD ["/usr/local/bin/launch"]
