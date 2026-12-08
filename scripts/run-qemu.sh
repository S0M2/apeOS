#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
ISO_PATH="${1:-${ROOT_DIR}/output/apeos-arm64.iso}"

if [ ! -f "${ISO_PATH}" ]; then
    echo "ISO introuvable : ${ISO_PATH}"
    echo "Lance d'abord : make build"
    exit 1
fi

if ! command -v qemu-system-aarch64 >/dev/null 2>&1; then
    echo "qemu-system-aarch64 n'est pas installé."
    echo "Installe-le avec : brew install qemu"
    echo "Ou ouvre directement ${ISO_PATH} dans UTM (Virtualize -> Linux -> Boot ISO)."
    exit 1
fi

# Chercher les firmwares UEFI ARM64 installés par Homebrew QEMU
UEFI_CODE=""
UEFI_VARS_SRC=""
for dir in /opt/homebrew/share/qemu /usr/local/share/qemu; do
    if [ -f "${dir}/edk2-aarch64-code.fd" ]; then
        UEFI_CODE="${dir}/edk2-aarch64-code.fd"
        UEFI_VARS_SRC="${dir}/edk2-arm-vars.fd"
        break
    fi
done

if [ -z "${UEFI_CODE}" ]; then
    echo "Firmware UEFI edk2-aarch64-code.fd introuvable."
    exit 1
fi

# Copie temporaire inscriptible pour la NVRAM UEFI
UEFI_VARS="/tmp/apeos-edk2-vars.fd"
if [ -f "${UEFI_VARS_SRC}" ]; then
    cp -f "${UEFI_VARS_SRC}" "${UEFI_VARS}"
fi

echo "==> Démarrage d'ApeOS dans QEMU (ARM64 HVF)..."
echo "    ISO : ${ISO_PATH}"

QEMU_ARGS=(
    -machine virt,accel=hvf,highmem=on
    -cpu host
    -smp 4
    -m 4096
    -drive "if=pflash,format=raw,readonly=on,file=${UEFI_CODE}"
)

if [ -f "${UEFI_VARS}" ]; then
    QEMU_ARGS+=(-drive "if=pflash,format=raw,file=${UEFI_VARS}")
fi

QEMU_ARGS+=(
    -device virtio-gpu-pci
    -device qemu-xhci
    -device usb-kbd
    -device usb-tablet
    -device intel-hda
    -device hda-duplex
    -nic user,model=virtio-net-pci
    -device virtio-scsi-pci,id=scsi0
    -drive "file=${ISO_PATH},if=none,id=cd0,media=cdrom,readonly=on"
    -device scsi-cd,bus=scsi0.0,drive=cd0,bootindex=1
    -display cocoa
)

exec qemu-system-aarch64 "${QEMU_ARGS[@]}"
