#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

ISO_PATH="${1:-${ROOT_DIR}/output/apeos-amd64.iso}"
TARGET_MAC="${PXE_MAC:-}"
HTTP_PORT="${PXE_HTTP_PORT:-8080}"
PXE_DIR="${ROOT_DIR}/output/pxe"

if [ ! -f "${ISO_PATH}" ]; then
    echo "ERREUR: ISO amd64 introuvable : ${ISO_PATH}"
    echo "Lance d'abord : make build-amd64"
    exit 1
fi

DNSMASQ_BIN="$(command -v dnsmasq 2>/dev/null || true)"
for candidate in /opt/homebrew/sbin/dnsmasq /opt/homebrew/opt/dnsmasq/sbin/dnsmasq /usr/local/sbin/dnsmasq; do
    if [ -z "${DNSMASQ_BIN}" ] && [ -x "${candidate}" ]; then
        DNSMASQ_BIN="${candidate}"
    fi
done

if [ -z "${DNSMASQ_BIN}" ]; then
    echo "dnsmasq n'est pas installé sur ton Mac."
    echo "Installe-le avec : brew install dnsmasq"
    exit 1
fi

# Détecter l'interface réseau active et l'IP locale du Mac
IFACE="${PXE_IFACE:-$(route -n get default 2>/dev/null | awk '/interface:/ {print $2; exit}')}"
if [ -z "${IFACE}" ]; then
    echo "Impossible de détecter l'interface réseau. Spécifie-la : PXE_IFACE=en0 make pxe-serve"
    exit 1
fi

MAC_IP=$(ipconfig getifaddr "${IFACE}" 2>/dev/null || true)
if [ -z "${MAC_IP}" ]; then
    echo "Aucune IPv4 trouvée sur ${IFACE}. Vérifie ta connexion Ethernet ou passe PXE_IFACE=<iface>."
    exit 1
fi

echo "==> [ApeOS PXE] Interface : ${IFACE} (${MAC_IP})"
echo "==> [ApeOS PXE] Cible MAC : ${TARGET_MAC}"
echo "==> [ApeOS PXE] Extraction des fichiers Live depuis ${ISO_PATH}..."

rm -rf "${PXE_DIR}"
mkdir -p "${PXE_DIR}/boot/grub"

# Extraire vmlinuz, initrd.img et filesystem.squashfs depuis l'ISO
bsdtar -xf "${ISO_PATH}" -C "${PXE_DIR}" --strip-components=1 live/vmlinuz live/initrd.img live/filesystem.squashfs

# Configuration GRUB PXE (embarquée dans grubx64.efi : zéro prompt grub> en ProxyDHCP !)
cat <<EOF > "${PXE_DIR}/boot/grub/grub.cfg"
set timeout=3
set default=0
insmod all_video
insmod efinet
insmod net
insmod http
insmod tftp
insmod linux
insmod normal

# S'assurer que l'interface réseau UEFI a bien son IP DHCP
net_bootp

menuentry "ApeOS 2.0 (Dusk Gibbon) — PXE Live Boot (AMD64)" {
    echo "Telechargement du noyau ApeOS depuis http://${MAC_IP}:${HTTP_PORT}/vmlinuz ..."
    linux (http,${MAC_IP}:${HTTP_PORT})/vmlinuz boot=live components quiet splash hostname=apeos live-config.nocomponents=user-setup,lightdm locales=fr_FR.UTF-8 keyboard-layouts=fr fetch=http://${MAC_IP}:${HTTP_PORT}/filesystem.squashfs
    echo "Telechargement de initrd.img ..."
    initrd (http,${MAC_IP}:${HTTP_PORT})/initrd.img
    echo "Demarrage d'ApeOS..."
}
EOF

# Générer un grubx64.efi standalone avec grub.cfg embarqué à l'intérieur
echo "==> [ApeOS PXE] Génération du bootloader UEFI PXE autonome (grubx64.efi)..."
docker run --rm --platform linux/amd64 \
    -v "${PXE_DIR}:/pxe" \
    apeos-builder-trixie-amd64 \
    grub-mkstandalone \
        --format=x86_64-efi \
        --output=/pxe/grubx64.efi \
        --modules="efinet net http tftp linux normal all_video configfile" \
        "boot/grub/grub.cfg=/pxe/boot/grub/grub.cfg"

# Lancer le serveur HTTP en arrière-plan (avec logs visibles pour suivre les téléchargements)
echo "==> [ApeOS PXE] Démarrage serveur HTTP sur http://${MAC_IP}:${HTTP_PORT}/"
python3 -m http.server "${HTTP_PORT}" --directory "${PXE_DIR}" &
HTTP_PID=$!
trap 'echo ""; echo "==> Arrêt du serveur PXE/HTTP..."; kill "${HTTP_PID}" 2>/dev/null || true' EXIT INT TERM

echo ""
echo "================================================================"
echo "  SERVEUR PXE APEOS ACTIF (UEFI AMD64)"
echo "  Mac IP     : ${MAC_IP} (${IFACE})"
echo "  Serveur MAC: ${TARGET_MAC} (filtré, aucun impact sur le LAN)"
echo "  HTTP       : http://${MAC_IP}:${HTTP_PORT}/filesystem.squashfs"
echo "================================================================"
echo "  → Démarre ton serveur AMD en UEFI Network Boot (PXE / F12)."
echo "  → Ctrl+C ici pour tout arrêter proprement."
echo ""

# ProxyDHCP + TFTP strictement filtré sur la MAC du serveur AMD
exec sudo "${DNSMASQ_BIN}" \
    --no-daemon \
    --port=0 \
    --interface="${IFACE}" \
    --bind-interfaces \
    --dhcp-range="${MAC_IP},proxy" \
    --dhcp-host="${TARGET_MAC},set:apeos" \
    --dhcp-ignore="tag:!apeos" \
    --enable-tftp \
    --tftp-root="${PXE_DIR}" \
    --pxe-service=tag:apeos,x86-64_EFI,"Boot ApeOS 2.0 (UEFI PXE)",grubx64.efi \
    --log-dhcp
