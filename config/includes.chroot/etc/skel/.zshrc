# ApeOS — Zsh Configuration (Oh My Zsh + Powerlevel10k "Dusk Gibbon")

# Instant prompt Powerlevel10k (doit rester en haut du .zshrc)
if [[ -r "${XDG_CACHE_HOME:-$HOME/.cache}/p10k-instant-prompt-${(%):-%n}.zsh" ]]; then
  source "${XDG_CACHE_HOME:-$HOME/.cache}/p10k-instant-prompt-${(%):-%n}.zsh"
fi

export ZSH="$HOME/.oh-my-zsh"
ZSH_THEME="powerlevel10k/powerlevel10k"

plugins=(git sudo extract)

[ -f "$ZSH/oh-my-zsh.sh" ] && source "$ZSH/oh-my-zsh.sh"

# Environnement ApeOS
export EDITOR=nvim
export TERMINAL=kitty
export GOPATH="$HOME/go"
export PATH="$HOME/.local/bin:$HOME/go/bin:$HOME/.cargo/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

HISTFILE=~/.zsh_history
HISTSIZE=5000
SAVEHIST=5000
setopt SHARE_HISTORY HIST_IGNORE_DUPS AUTO_CD

# Zoxide (navigation rapide)
if command -v zoxide >/dev/null 2>&1; then
    eval "$(zoxide init zsh)"
fi

# --- Fonctions rapides ---

# Yazi : se place automatiquement dans le dossier sélectionné en quittant
function y() {
    local tmp="$(mktemp -t "yazi-cwd.XXXXXX")" cwd
    yazi "$@" --cwd-file="$tmp"
    if cwd="$(command cat -- "$tmp")" && [ -n "$cwd" ] && [ "$cwd" != "$PWD" ]; then
        builtin cd -- "$cwd"
    fi
    rm -f -- "$tmp"
}

# Tâche rapide : td 12/12 "rendre TP #ecole !1"  |  td "acheter câble"  |  td (ouvre apeplan)
function td() {
    if [ $# -eq 0 ]; then
        apeplan
    else
        apeplan add "todo: $*"
    fi
}

# Événement rapide : ev 12/12 14h "dentiste"  |  ev demain 10h "réunion"
function ev() {
    if [ $# -eq 0 ]; then
        apeplan
    else
        apeplan add "$*"
    fi
}

# Créer un dossier et y entrer directement
function mkcd() {
    mkdir -p "$1" && cd "$1"
}

# --- Suite native ApeOS ---
alias calendrier='apeplan'
alias rss='apefeed'
alias pass='apepass'
alias audio='apeaudio'
alias net='apenet'
alias bt='apebt'
alias pod='apepod'
alias mon='apemon'

# --- Outils & raccourcis CLI ---
alias ll='ls -lah --color=auto'
alias ls='ls --color=auto'
alias grep='grep --color=auto'
alias bat='batcat'
alias fd='fdfind'
alias lg='lazygit'
alias note='clin'
alias musique='kew'
alias mail='aerc'
alias shark='termshark'
alias ippub='curl -fsS --max-time 4 https://ifconfig.me && echo'
alias serve='python3 -m http.server 8000'
alias fetch='fastfetch'
alias maj='apeos update'
alias night='apeos night'
alias clip='apeos clip'
alias timer='apeos timer'
alias settarget='apeos target set'
alias cleartarget='apeos target clear'

# Charger la configuration Powerlevel10k "Dusk Gibbon"
[[ ! -f ~/.p10k.zsh ]] || source ~/.p10k.zsh

# Plugins Zsh (autosuggestions + coloration syntaxique en direct)
ZSH_AUTOSUGGEST_HIGHLIGHT_STYLE='fg=#6b5e73'
[ -f /usr/share/zsh-autosuggestions/zsh-autosuggestions.zsh ] && source /usr/share/zsh-autosuggestions/zsh-autosuggestions.zsh
[ -f /usr/share/zsh-syntax-highlighting/zsh-syntax-highlighting.zsh ] && source /usr/share/zsh-syntax-highlighting/zsh-syntax-highlighting.zsh
