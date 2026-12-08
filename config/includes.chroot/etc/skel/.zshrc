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

# Wrapper Yazi : se place automatiquement dans le dossier sélectionné en quittant Yazi
function y() {
    local tmp="$(mktemp -t "yazi-cwd.XXXXXX")" cwd
    yazi "$@" --cwd-file="$tmp"
    if cwd="$(command cat -- "$tmp")" && [ -n "$cwd" ] && [ "$cwd" != "$PWD" ]; then
        builtin cd -- "$cwd"
    fi
    rm -f -- "$tmp"
}

# Alias utiles
alias ll='ls -lah --color=auto'
alias ls='ls --color=auto'
alias grep='grep --color=auto'
alias bat='batcat'
alias fd='fdfind'
alias myip='ip -br -c addr'
alias ports='ss -tulanp'
alias serve='python3 -m http.server 8000'
alias kb-fr='setxkbmap fr'
alias kb-us='setxkbmap us'
alias settarget='apeos target set'
alias cleartarget='apeos target clear'
alias timer='apeos timer'
alias chrono='apeos timer'
alias todo='apeplan'
alias taches='apeplan'
alias dooit='apeplan'
alias calendrier='apeplan'
alias agenda='apeplan'
alias plan='apeplan'
alias musique='kew'
alias music='kew'
alias note='clin'
alias notes='clin'
alias shark='termshark'
alias mail='aerc'
alias mdp='pass'
alias lg='lazygit'
alias maj='apeos update'
alias fetch='fastfetch'
alias neofetch='fastfetch'
alias night='apeos night'
alias clip='apeos clip'
alias apeclip='apeos clip'
alias apeos-ws='apeos ws'
alias apeos-zoom='apeos zoom'
alias apeos-info='apeos info'

# Charger la configuration Powerlevel10k "Dusk Gibbon"
[[ ! -f ~/.p10k.zsh ]] || source ~/.p10k.zsh

# Plugins Zsh (autosuggestions + coloration syntaxique en direct)
ZSH_AUTOSUGGEST_HIGHLIGHT_STYLE='fg=#6b5e73'
[ -f /usr/share/zsh-autosuggestions/zsh-autosuggestions.zsh ] && source /usr/share/zsh-autosuggestions/zsh-autosuggestions.zsh
[ -f /usr/share/zsh-syntax-highlighting/zsh-syntax-highlighting.zsh ] && source /usr/share/zsh-syntax-highlighting/zsh-syntax-highlighting.zsh
