# Politique de sécurité — ApeOS

## Versions supportées

| Version | Supportée |
| ------- | --------- |
| 2.0 (Dusk Gibbon) | Oui |

## Signaler une vulnérabilité

Si tu découvres une faille de sécurité dans les scripts, hooks, configurations ou le binaire `apeos` :

1. **Ne crée pas d'issue publique** contenant un exploit actif.
2. Utilise l'onglet **Security → Advisories → Report a vulnerability** sur GitHub.
3. Décris les étapes de reproduction, l'architecture (`arm64` ou `amd64`) et l'impact estimé.

## Bonnes pratiques intégrées dans ApeOS

- Pare-feu **UFW** actif par défaut (`deny incoming`, `allow outgoing`).
- **AppArmor** activé au démarrage.
- Verrouillage automatique à la mise en veille (**xss-lock** + `i3lock`).
- Suppression automatique du compte Live (`liveGibbon`), de l'autologin et du sudo sans mot de passe lors de l'installation SSD (Calamares).
- Protection anti-secrets dans le presse-papiers `apeos clipd` (clés privées, JWT, tokens AWS/GitHub/API ignorés).
- Randomisation de l'adresse MAC lors des scans Wi-Fi (NetworkManager).
