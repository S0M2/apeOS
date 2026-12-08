#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
ISO_PATH="${1:-${ROOT_DIR}/output/apeos-arm64.iso}"
QA_DIR="${ROOT_DIR}/output/qa"
MON_SOCK="/tmp/apeos-qa-mon.sock"

if [ ! -f "${ISO_PATH}" ]; then
    echo "ISO introuvable : ${ISO_PATH}"
    echo "Lance d'abord : make build"
    exit 1
fi

if ! command -v qemu-system-aarch64 >/dev/null 2>&1; then
    echo "qemu-system-aarch64 requis (brew install qemu)."
    exit 1
fi

UEFI_CODE=""
UEFI_VARS_SRC=""
for dir in /opt/homebrew/share/qemu /usr/local/share/qemu; do
    if [ -f "${dir}/edk2-aarch64-code.fd" ]; then
        UEFI_CODE="${dir}/edk2-aarch64-code.fd"
        UEFI_VARS_SRC="${dir}/edk2-arm-vars.fd"
        break
    fi
done

mkdir -p "${QA_DIR}"
rm -f "${MON_SOCK}" "${QA_DIR}"/*.png "${QA_DIR}"/*.ppm "${QA_DIR}/serial.log"
UEFI_VARS="/tmp/apeos-qa-vars.fd"
[ -f "${UEFI_VARS_SRC}" ] && cp -f "${UEFI_VARS_SRC}" "${UEFI_VARS}"

qmp_cmd() {
    python3 - "${MON_SOCK}" "$1" <<'PY'
import socket, sys, time
s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
s.settimeout(3.0)
s.connect(sys.argv[1])
s.sendall((sys.argv[2] + "\n").encode())
time.sleep(0.25)
try:
    s.recv(4096)
except Exception:
    pass
s.close()
PY
}

snap() {
    local name="$1"
    local ppm="${QA_DIR}/${name}.ppm"
    local png="${QA_DIR}/${name}.png"
    qmp_cmd "screendump ${ppm}"
    sleep 0.5
    if [ -f "${ppm}" ]; then
        sips -s format png "${ppm}" --out "${png}" >/dev/null 2>&1 && rm -f "${ppm}"
        echo "  [QA] Capture sauvegardée : ${png}"
    fi
}

echo "==> [ApeOS QA] Démarrage headless QEMU ARM64 HVF sur ${ISO_PATH}..."
qemu-system-aarch64 \
    -machine virt,accel=hvf,highmem=on \
    -cpu host \
    -smp 4 \
    -m 4096 \
    -drive "if=pflash,format=raw,readonly=on,file=${UEFI_CODE}" \
    -drive "if=pflash,format=raw,file=${UEFI_VARS}" \
    -device virtio-gpu-pci \
    -device qemu-xhci \
    -device usb-kbd \
    -device usb-tablet \
    -nic user,model=virtio-net-pci \
    -device virtio-scsi-pci,id=scsi0 \
    -drive "file=${ISO_PATH},if=none,id=cd0,media=cdrom,readonly=on" \
    -device scsi-cd,bus=scsi0.0,drive=cd0,bootindex=1 \
    -display none \
    -serial "file:${QA_DIR}/serial.log" \
    -monitor "unix:${MON_SOCK},server,nowait" &
QEMU_PID=$!
trap 'kill "${QEMU_PID}" 2>/dev/null || true; rm -f "${MON_SOCK}"' EXIT INT TERM

# Attendre le socket monitor
for _ in $(seq 1 30); do
    [ -S "${MON_SOCK}" ] && break
    sleep 0.2
done

echo "==> [ApeOS QA] Capture 1/6 : GRUB (t+9s)..."
sleep 9
snap "01-grub"
qmp_cmd "sendkey ret"

echo "==> [ApeOS QA] Capture 2/6 : Boot / Plymouth (t+17s)..."
sleep 8
snap "02-boot"

echo "==> [ApeOS QA] Attente du bureau i3 + Polybar (t+45s)..."
sleep 28
snap "03-desktop"

echo "==> [ApeOS QA] Capture 4/6 : Centre de Contrôle apeos (Super+A en AZERTY = scancode q)..."
qmp_cmd "sendkey meta_l-q"
sleep 4
snap "04-apeos-tui"
qmp_cmd "sendkey a"
sleep 1

echo "==> [ApeOS QA] Capture 5/6 : ApeOS Todo (Super+Shift+T)..."
qmp_cmd "sendkey meta_l-shift-t"
sleep 3
snap "05-apeos-todo"
qmp_cmd "sendkey a"
sleep 1

echo "==> [ApeOS QA] Capture 6/6 : Firefox Startpage Dusk Gibbon (Super+B -> Workspace 2)..."
qmp_cmd "sendkey meta_l-b"
sleep 2
qmp_cmd "sendkey meta_l-2"
sleep 12
snap "06-firefox-startpage"

echo "==> [ApeOS QA] Extinction propre de QEMU..."
qmp_cmd "quit"
wait "${QEMU_PID}" 2>/dev/null || true

echo ""
echo "==> [ApeOS QA] Terminé ! Artefacts dans ${QA_DIR} :"
ls -lh "${QA_DIR}"
