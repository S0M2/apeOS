<div align="center">
  <img src="config/includes.chroot/usr/share/backgrounds/apeos/logo.png" alt="ApeOS Logo" width="136" />

  <h1>ApeOS 2.0 — Dusk Gibbon</h1>
  <p><strong>Distribution Linux tiling légère, sobre et prête pour le quotidien, le développement et la cybersécurité.</strong></p>

  <p>
    <a href="https://github.com/S0M2/apeOS/actions/workflows/ci.yml">
      <img src="https://github.com/S0M2/apeOS/actions/workflows/ci.yml/badge.svg" alt="CI" />
    </a>
    <a href="https://github.com/S0M2/apeOS/releases">
      <img src="https://github.com/S0M2/apeOS/actions/workflows/release.yml/badge.svg" alt="Release" />
    </a>
    <a href="LICENSE">
      <img src="https://img.shields.io/badge/License-MIT-be7ef2.svg" alt="License MIT" />
    </a>
    <img src="https://img.shields.io/badge/Base-Debian%2013%20Trixie-ff7a3d.svg" alt="Debian 13 Trixie" />
    <img src="https://img.shields.io/badge/Arch-ARM64%20%7C%20AMD64-7bc496.svg" alt="ARM64 & AMD64" />
    <img src="https://img.shields.io/badge/WM-i3%20%2B%20Polybar-f5a97f.svg" alt="i3 + Polybar" />
  </p>

  <p>
    <a href="#aperçu-visuel">Aperçu</a> •
    <a href="#points-forts">Points forts</a> •
    <a href="#démarrage-rapide--build">Build & Test</a> •
    <a href="#raccourcis-clavier">Raccourcis</a> •
    <a href="#suite-logicielle">Outils</a> •
    <a href="#architecture-du-dépôt">Architecture</a>
  </p>
</div>

---

## Aperçu visuel

<table>
  <tr>
    <td width="50%" align="center">
      <img src="docs/media/desktop.png" alt="Bureau ApeOS i3 + Polybar" />
      <br />
      <sub><strong>Bureau i3 + Polybar</strong> — 0 % CPU / 19 % RAM au repos, 6 bureaux dynamiques, canopée Dusk Gibbon</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/media/apeos-todo.png" alt="ApeOS Todo TUI" />
      <br />
      <sub><strong>ApeOS Todo (<code>Super + Shift + T</code>)</strong> — Projets, priorités <code>P1..P3</code>, échéances & tags en Go natif</sub>
    </td>
  </tr>
  <tr>
    <td colspan="2" align="center">
      <img src="docs/media/control-center.png" alt="Centre de Contrôle ApeOS" width="68%" />
      <br />
      <sub><strong>Centre de Contrôle <code>apeos</code> (<code>Super + A</code>)</strong> — Dashboard, Bureaux, Chrono, Presse-papiers & Raccourcis</sub>
    </td>
  </tr>
</table>

<details>
  <summary><strong>Voir le fond d'écran officiel « Dusk Gibbon » (1080p)</strong></summary>
  <br />
  <p align="center">
    <img src="config/includes.chroot/usr/share/backgrounds/apeos/wallpaper.png" alt="Wallpaper ApeOS Dusk Gibbon" width="85%" />
  </p>
</details>

---

## Points forts

- **Rapide & basse consommation** — Debian 13 (`trixie`) + noyau `trixie-backports` (Linux 7.3+), initramfs & SquashFS `zstd`, `zRAM`, `TLP`, `earlyoom`, `libvirtd` activé uniquement à la demande par socket, scratchpad Kitty lancé à la demande.
- **Suite native Go « Dusk Gibbon »** — 9 outils légers compilés statiquement (`apeos`, `apeplan`, `apefeed`, `apepass`, `apeaudio`, `apenet`, `apebt`, `apepod`, `apemon`) accessibles en 1 mot dans Zsh (`calendrier`, `rss`, `pass`, `audio`, `net`, `bt`, `pod`, `mon`), plus presse-papiers sécurisé anti-secrets (`apeos clipd`), mode nuit `3800K` sans daemon, bascule clavier `FR/US`, mise à jour (`apeos update`) et diagnostic (`apeos doctor`).
- **Sécurité & confidentialité intégrées** — Pare-feu **UFW** actif, **AppArmor**, verrouillage automatique à la mise en veille (`xss-lock` + `i3lock`), randomisation MAC Wi-Fi (NetworkManager), trousseau `gnome-keyring`, support chiffrement disque **LUKS** hors-ligne dans Calamares, filtrage automatique des clés privées / JWT / tokens dans le presse-papiers.
- **Multi-architecture & installable hors-ligne** — Build reproductible **ARM64** (Apple Silicon / serveurs ARM) et **AMD64** (PC / serveurs x86_64 avec microcodes Intel/AMD), démarrage UEFI + **PXE**, installateur SSD **Calamares** qui nettoie automatiquement la session Live (`liveGibbon`) et configure `fstrim.timer`.
- **Startpage Firefox hors-ligne** — Hub « Dusk Gibbon » intégré servant à la fois de page d'accueil (recherche multi-moteurs `!gh`, `!cve`, `!deb`, `!aw`, `!edb`, favoris éditables, bloc-notes local) et de documentation interactive / tutoriel ApeOS.

---

## Palette officielle « Dusk Gibbon »

| Rôle | Nom | Code Hex | Aperçu |
| :--- | :--- | :---: | :---: |
| Fond principal | Obsidian Plum | `#131016` | ![#131016](https://img.shields.io/badge/-%23131016-131016?style=flat-square) |
| Surface / Barre | Dark Velvet | `#1d1822` | ![#1d1822](https://img.shields.io/badge/-%231d1822-1d1822?style=flat-square) |
| Bordures / Sélection | Dusk Mauve | `#2f2738` | ![#2f2738](https://img.shields.io/badge/-%232f2738-2f2738?style=flat-square) |
| Texte principal | Warm Cream | `#f3ece7` | ![#f3ece7](https://img.shields.io/badge/-%23f3ece7-f3ece7?style=flat-square) |
| Accent Focus | Sunset Orange | `#ff7a3d` | ![#ff7a3d](https://img.shields.io/badge/-%23ff7a3d-ff7a3d?style=flat-square) |
| Accent Identité | Royal Mauve | `#be7ef2` | ![#be7ef2](https://img.shields.io/badge/-%23be7ef2-be7ef2?style=flat-square) |
| Validation / Réseau | Warm Sage | `#7bc496` | ![#7bc496](https://img.shields.io/badge/-%237bc496-7bc496?style=flat-square) |
| Critique / Alerte | Coral Red | `#f25f5c` | ![#f25f5c](https://img.shields.io/badge/-%23f25f5c-f25f5c?style=flat-square) |

---

## Démarrage rapide & Build

### Prérequis (macOS Apple Silicon ou Linux)
- **Docker** (avec support `--privileged`)
- Optionnel pour les tests locaux : `qemu` (`brew install qemu`) et `dnsmasq` pour le boot PXE

### Construire l'ISO

```bash
# Cloner le dépôt
git clone git@github.com:S0M2/apeOS.git
cd apeOS

# Build ARM64 -> output/apeos-arm64.iso (+ sha256)
make build

# Build AMD64 -> output/apeos-amd64.iso (+ sha256)
make build-amd64
```

### Tester & déployer

```bash
make test-qemu   # Lance l'ISO ARM64 en UEFI dans QEMU (accélération HVF sur Mac)
make qa          # QA automatisée headless (captures d'écran QEMU dans output/qa/)
make pxe-serve   # Démarre un serveur PXE UEFI (ProxyDHCP + HTTP) pour boot réseau
```

> **Session Live** : utilisateur `liveGibbon`, mot de passe `live` (autologin vers `i3`). Lors de l'installation sur SSD via **Calamares**, `liveGibbon`, l'autologin et le sudo sans mot de passe sont automatiquement supprimés.

### Publier une Release automatique (GitHub Actions)

```bash
git tag v2.0.0 && git push origin v2.0.0
```
Le workflow [release.yml](.github/workflows/release.yml) compile automatiquement les ISO **AMD64** et **ARM64** sur runners natifs, génère les sommes `SHA256` et publie la Release sur GitHub.

---

## Raccourcis clavier

> `Super` = touche **Cmd** (Mac) ou **Win** (PC)

| Raccourci | Action |
| :--- | :--- |
| `Super + A` | Centre de contrôle **ApeOS** (Dashboard, Bureaux, Chrono, Presse-papiers) |
| `Super + Shift + T` | **ApePlan** — Agenda (semaine/mois, `.ics`) & Tâches (`Super + Shift + A` capture rapide) |
| `Super + Enter` | Terminal **Kitty** (Zsh + Powerlevel10k) |
| `Super + Shift + Enter` | Terminal **Scratchpad** flottant (lancé à la demande) |
| `Super + E` | Explorateur de fichiers **Yazi** (alias `y` dans Zsh) |
| `Super + D` | Lanceur d'applications **Rofi** |
| `Super + Shift + V` | Historique presse-papiers **Rofi** (`Alt+1..5` : Pin, Suppr, Transform, Pause, Wipe) |
| `Super + C` | Menu actions rapides (cible, IP/VPN, chrono, audio, clavier) |
| `Super + Shift + N` / `K` | Mode nuit `3800K` / Bascule clavier `FR ↔ US` |
| `Super + Shift + D` / `H` | Mode Ne pas déranger / Revoir la dernière notification |
| `Super + B` | **Firefox ESR** (Startpage Dusk Gibbon + uBlock Origin + FoxyProxy) |
| `Super + X` / `Super + L` | Power Menu / Verrouiller l'écran (`i3lock`) |
| `Super + 1..6` | Changer de workspace (`Shift` pour y déplacer la fenêtre) |
| `Super + H` / `Super + V` | Split horizontal / vertical |
| `Super + F` / `Super + Shift + Q` | Plein écran / Fermer la fenêtre |
| `Super + F1` | Mémo complet des raccourcis |

---

## Suite logicielle

| Catégorie | Outils inclus |
| :--- | :--- |
| **Suite native ApeOS** | `apeos` (centre de contrôle), `apeplan` (`calendrier`), `apefeed` (`rss`), `apepass` (`pass`), `apeaudio` (`audio`), `apenet` (`net`), `apebt` (`bt`), `apepod` (`pod`), `apemon` (`mon`) |
| **Bureau & TUI** | `i3-wm`, `polybar`, `picom`, `rofi`, `dunst`, `kitty`, `yazi`, `clin`, `kew`, `aerc`, `glow`, `btop`, `ncdu`, `zathura`, `nsxiv`, `mpv`, `flameshot`, `autorandr` |
| **Développement** | `vsrustium` (`code`), `neovim`, `lazygit`, `golang-go`, `rustc`, `cargo`, `clang`, `cmake`, `build-essential`, `python3`, `podman` (`podman-docker`) |
| **CyberSec & Réseau** | `nmap`, `masscan`, `wireshark`, `termshark`, `tshark`, `tcpdump`, `ffuf`, `nikto`, `sqlmap`, `httpie`, `hydra`, `john`, `aircrack-ng`, `gdb`, `strace`, `binwalk`, `foremost`, `sleuthkit`, `exiftool`, `scapy`, `openvpn`, `wireguard`, `tor`, `proxychains4`, `macchanger`, wordlists légères (`/usr/share/wordlists/apeos/`) |
| **Virtualisation** | `qemu-system-x86`, `qemu-system-arm`, `libvirt` (socket on-demand), `virt-manager`, `ovmf`, `qemu-efi-aarch64`, `swtpm` |

---

## Architecture du dépôt

```text
.
├── .github/workflows/
│   ├── ci.yml                  # Gitleaks, Go vet/test/fuzz, cross-compile, shell & JSON checks
│   └── release.yml             # Build & publication automatique ISO AMD64 + ARM64
├── config/
│   ├── archives/               # Pinning trixie-backports (noyau & firmwares)
│   ├── hooks/                  # Branding, compilation apeos, GRUB, utilisateur Live
│   ├── includes.binary/        # Thème GRUB Retro Dusk Gibbon (Live ISO)
│   ├── includes.chroot/        # Configs /etc/skel, Calamares, startpage Firefox, sources Go apeos
│   ├── package-lists/          # Listes de paquets (base, tiling, security, virtualization, drivers)
│   └── theme/palette.env       # Référence officielle de la palette Dusk Gibbon
├── docs/media/                 # Captures d'écran utilisées dans le README
├── scripts/                    # build-iso.sh, run-qemu.sh, qa-test.sh, pxe-serve.sh
├── Dockerfile                  # Conteneur de build Debian 13 live-build
├── Makefile                    # Commandes make build / test-qemu / qa / pxe-serve
└── SECURITY.md                 # Politique de sécurité
```

---

## Sécurité & Licence

- Consulte [SECURITY.md](SECURITY.md) pour signaler une vulnérabilité.
- Distribué sous licence **MIT** — voir [LICENSE](LICENSE).
