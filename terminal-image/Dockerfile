FROM alpine:3.19

# Install common CLI tools
RUN apk add --no-cache \
    bash \
    curl \
    wget \
    vim \
    nano \
    jq \
    yq \
    git \
    openssh-client \
    ca-certificates \
    bind-tools \
    netcat-openbsd \
    busybox-extras \
    less \
    tree \
    htop \
    ncurses

# Install kubectl
RUN curl -LO "https://dl.k8s.io/release/$(curl -L -s https://dl.k8s.io/release/stable.txt)/bin/linux/amd64/kubectl" \
    && chmod +x kubectl \
    && mv kubectl /usr/local/bin/

# Install helm (without checksum verification for simplicity)
RUN curl -fsSL https://get.helm.sh/helm-v3.13.0-linux-amd64.tar.gz | tar xz \
    && mv linux-amd64/helm /usr/local/bin/ \
    && rm -rf linux-amd64

# Create a non-root user
RUN adduser -D -s /bin/bash ckad
USER ckad
WORKDIR /home/ckad

# Default command
CMD ["/bin/bash"]

