FROM debian:trixie

ARG TARGETARCH=arm64
ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update && apt-get install -y --no-install-recommends \
    live-build \
    debootstrap \
    squashfs-tools \
    xorriso \
    mtools \
    dosfstools \
    grub-common \
    grub2-common \
    cpio \
    gzip \
    xz-utils \
    ca-certificates \
    curl \
    wget \
    sudo \
    procps \
    && if [ "${TARGETARCH}" = "amd64" ]; then \
        apt-get install -y --no-install-recommends grub-efi-amd64-bin grub-pc-bin isolinux syslinux-common; \
       else \
        apt-get install -y --no-install-recommends grub-efi-arm64-bin; \
       fi \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /work
