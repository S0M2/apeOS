# ApeOS 2.0 (Dusk Gibbon)

[![CI](https://github.com/S0M2/apeOS/actions/workflows/ci.yml/badge.svg)](https://github.com/S0M2/apeOS/actions/workflows/ci.yml)
[![Release](https://github.com/S0M2/apeOS/actions/workflows/release.yml/badge.svg)](https://github.com/S0M2/apeOS/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-be7ef2.svg)](LICENSE)
![Debian 13 Trixie](https://img.shields.io/badge/Base-Debian%2013%20Trixie-ff7a3d.svg)
![Arch](https://img.shields.io/badge/Arch-ARM64%20%7C%20AMD64-7bc496.svg)

Distribution Linux légère basée sur **Debian 13 (Trixie) + noyau backports**, multi-architecture (**ARM64** & **AMD64**), conçue autour d'un environnement tiling **i3 + Polybar + Kitty + Yazi**, du thème **Dusk Gibbon** (`#131016` / `#ff7a3d` / `#be7ef2`), d'outils cybersécurité/dev/virtualisation et de l'installateur SSD **Calamares**.

## Commandes de build & test

```bash
make build        # Génère output/apeos-arm64.iso (+ sha256)
make build-amd64  # Génère output/apeos-amd64.iso (+ sha256)
make test-qemu    # Lance l'ISO ARM64 en UEFI dans QEMU (HVF sur macOS)
make qa           # QA automatisée headless (captures d'écran QEMU)
make pxe-serve    # Démarre le serveur PXE UEFI (ProxyDHCP + HTTP)
```

## Architecture du dépôt

- `Dockerfile` & `Makefile` : environnement de build `live-build` multi-arch avec cache persistant et SquashFS `zstd`.
- `scripts/` : `build-iso.sh`, `run-qemu.sh`, `qa-test.sh`, `pxe-serve.sh`.
- `config/package-lists/` :
  - `base.list.chroot` : noyau, live-boot, UEFI GRUB, Zsh, TLP/zRAM, dev (`go`, `rust`, `clang`, `python3`, `neovim`, `btop`).
  - `tiling.list.chroot` : Xorg, LightDM, `i3-wm`, `polybar`, `kitty`, `picom`, `rofi`, `dunst`, `flameshot`, `calamares`, `firefox-esr`.
  - `security.list.chroot` : `nmap`, `masscan`, `wireshark`, `termshark`, `ffuf`, `sqlmap`, `hydra`, `john`, `aircrack-ng`, `gdb`, `binwalk`, `sleuthkit`.
  - `virtualization.list.chroot` : QEMU/KVM (`x86` & `arm`), `libvirt` (activé à la demande par socket), `virt-manager`.
  - `drivers.list.chroot` : firmwares matériels + Mesa/Vulkan.
- `config/includes.chroot/usr/local/src/apeos/` : outil système unifié `/usr/local/bin/apeos` (TUI, workspaces dynamiques, presse-papiers, scratchpad à la demande, timer, menus Rofi, lock, picom, diagnostic).
- `config/hooks/` : branding, compilation `apeos`, installation Yazi/VSRustium/polices/curseur, utilisateur Live `liveGibbon` (mdp `live`, supprimé automatiquement lors de l'installation SSD via Calamares).

## Raccourcis principaux (`Super` = Cmd / Win)

| Raccourci | Action |
|---|---|
| `Super + A` | Centre de contrôle `apeos` (Dashboard, Bureaux, Chrono, Presse-papiers, Raccourcis) |
| `Super + Enter` | Terminal **Kitty** (Zsh + Powerlevel10k) |
| `Super + Shift + Enter` | Terminal **Scratchpad** flottant (lancé à la demande) |
| `Super + E` | Gestionnaire de fichiers **Yazi** |
| `Super + D` | Lanceur d'applications (**Rofi**) |
| `Super + Shift + V` | Presse-papiers (**Rofi**, `Alt+1..5`) |
| `Super + C` | Actions rapides (cible, IP, chrono, clavier FR/US) |
| `Super + X` | Power Menu |
| `Super + L` | Verrouiller l'écran (`i3lock`) |
| `Super + B` | Firefox ESR (mode sombre + uBlock + FoxyProxy) |
| `Super + F1` | Mémo raccourcis |
| `Super + 1..6` | Changer de workspace |
