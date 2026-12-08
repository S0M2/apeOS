#!/usr/bin/env bash
set -euo pipefail

ARCH="${ARCH:-$(dpkg --print-architecture)}"
BUILD_DIR="/tmp/apeos-build"
OUTPUT_DIR="/work/output"
ISO_NAME="apeos-${ARCH}.iso"
VOL_LABEL="APEOS_$(echo "${ARCH}" | tr '[:lower:]' '[:upper:]')"

if [ "${ARCH}" = "amd64" ]; then
    BOOTLOADERS="syslinux,grub-efi"
    LINUX_FLAVOUR="amd64"
else
    BOOTLOADERS="grub-efi"
    LINUX_FLAVOUR="arm64"
fi

echo "==> [ApeOS] Préparation du répertoire de build (${ARCH}) : ${BUILD_DIR}"
rm -rf "${BUILD_DIR}"
mkdir -p "${BUILD_DIR}" /work/cache
ln -sfn /work/cache "${BUILD_DIR}/cache"
cd "${BUILD_DIR}"

echo "==> [ApeOS] Configuration de live-build (Debian 13 Trixie ${ARCH} + backports + cache persistant)"
lb config \
    --architectures "${ARCH}" \
    --linux-flavours "${LINUX_FLAVOUR}" \
    --distribution trixie \
    --backports true \
    --archive-areas "main contrib non-free non-free-firmware" \
    --binary-images iso-hybrid \
    --bootloaders "${BOOTLOADERS}" \
    --debian-installer none \
    --cache true \
    --cache-packages true \
    --cache-stages "bootstrap" \
    --apt-recommends true \
    --apt-indices false \
    --memtest none \
    --iso-application "ApeOS" \
    --iso-publisher "ApeOS Project" \
    --iso-volume "${VOL_LABEL}" \
    --bootappend-live "boot=live components quiet splash hostname=apeos live-config.nocomponents=user-setup,lightdm locales=fr_FR.UTF-8 keyboard-layouts=fr"

echo "==> [ApeOS] Copie de la configuration personnalisée"
cp -r /work/config/* "${BUILD_DIR}/config/"
find "${BUILD_DIR}/config" -name '.DS_Store' -delete

# Assurer les permissions d'exécution sur les hooks et scripts
find "${BUILD_DIR}/config/hooks" -type f \( -name "*.chroot" -o -name "*.binary" \) -exec chmod +x {} +
if [ -d "${BUILD_DIR}/config/includes.chroot/usr/local/bin" ]; then
    find "${BUILD_DIR}/config/includes.chroot/usr/local/bin" -maxdepth 1 -type f -exec chmod +x {} +
fi

echo "==> [ApeOS] Lancement de lb build (${ARCH}) avec SquashFS zstd..."
export LB_CHROOT_SQUASHFS_COMPRESSION_TYPE="zstd"
export LB_CHROOT_SQUASHFS_COMPRESSION_LEVEL="15"
lb build 2>&1 | tee "${OUTPUT_DIR}/build-${ARCH}.log"

ISO_FOUND=$(find "${BUILD_DIR}" -maxdepth 1 -name "*.iso" | head -n 1 || true)
if [ -z "${ISO_FOUND}" ]; then
    echo "ERREUR: Aucune image ISO générée. Vérifie ${OUTPUT_DIR}/build-${ARCH}.log"
    exit 1
fi

mkdir -p "${OUTPUT_DIR}"
cp -f "${ISO_FOUND}" "${OUTPUT_DIR}/${ISO_NAME}"
sha256sum "${OUTPUT_DIR}/${ISO_NAME}" > "${OUTPUT_DIR}/${ISO_NAME}.sha256"

echo "==> [ApeOS] Build ${ARCH} terminé avec succès !"
echo "    ISO : ${OUTPUT_DIR}/${ISO_NAME}"
ls -lh "${OUTPUT_DIR}/${ISO_NAME}"
