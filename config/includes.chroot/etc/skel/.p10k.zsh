# ApeOS — Powerlevel10k Configuration ("Dusk Gibbon" — Single-Line Rainbow Angled)
'builtin' 'local' '-a' 'p10k_config_opts'
[[ ! -o 'aliases'         ]] || p10k_config_opts+=('aliases')
[[ ! -o 'sh_glob'         ]] || p10k_config_opts+=('sh_glob')
[[ ! -o 'no_brace_expand' ]] || p10k_config_opts+=('no_brace_expand')
'builtin' 'setopt' 'no_aliases' 'no_sh_glob' 'brace_expand'

() {
  emulate -L zsh -o extended_glob

  unset -m '(POWERLEVEL9K_*|DEFAULT_USER)~POWERLEVEL9K_GITSTATUS_DIR'

  typeset -g POWERLEVEL9K_MODE=nerdfont-complete
  typeset -g POWERLEVEL9K_ICON_PADDING=moderate
  typeset -g POWERLEVEL9K_PROMPT_ADD_NEWLINE=false
  typeset -g POWERLEVEL9K_DISABLE_CONFIGURATION_WIZARD=true

  # Segments gauche & droite (identiques à ton aperçu)
  typeset -g POWERLEVEL9K_LEFT_PROMPT_ELEMENTS=(
    os_icon
    dir
    vcs
  )

  typeset -g POWERLEVEL9K_RIGHT_PROMPT_ELEMENTS=(
    status
    command_execution_time
    background_jobs
    time
  )

  # Chevrons Powerline angulaires (comme sur ton aperçu)
  typeset -g POWERLEVEL9K_LEFT_SUBSEGMENT_SEPARATOR='\uE0B1'
  typeset -g POWERLEVEL9K_RIGHT_SUBSEGMENT_SEPARATOR='\uE0B3'
  typeset -g POWERLEVEL9K_LEFT_SEGMENT_SEPARATOR='\uE0B0'
  typeset -g POWERLEVEL9K_RIGHT_SEGMENT_SEPARATOR='\uE0B2'
  typeset -g POWERLEVEL9K_LEFT_PROMPT_LAST_SEGMENT_END_SYMBOL='\uE0B0'
  typeset -g POWERLEVEL9K_RIGHT_PROMPT_FIRST_SEGMENT_START_SYMBOL='\uE0B2'
  typeset -g POWERLEVEL9K_LEFT_PROMPT_FIRST_SEGMENT_START_SYMBOL=''
  typeset -g POWERLEVEL9K_RIGHT_PROMPT_LAST_SEGMENT_END_SYMBOL=''
  typeset -g POWERLEVEL9K_EMPTY_LINE_LEFT_PROMPT_LAST_SEGMENT_END_SYMBOL=

  # 1. OS Icon (Debian) — Royal Mauve (#be7ef2)
  typeset -g POWERLEVEL9K_OS_ICON_FOREGROUND='#131016'
  typeset -g POWERLEVEL9K_OS_ICON_BACKGROUND='#be7ef2'
  typeset -g POWERLEVEL9K_OS_ICON_CONTENT_EXPANSION=''

  # 2. Dossier courant — Sunset Orange (#ff7a3d)
  typeset -g POWERLEVEL9K_DIR_BACKGROUND='#ff7a3d'
  typeset -g POWERLEVEL9K_DIR_FOREGROUND='#131016'
  typeset -g POWERLEVEL9K_DIR_SHORTENED_FOREGROUND='#131016'
  typeset -g POWERLEVEL9K_DIR_ANCHOR_FOREGROUND='#131016'
  typeset -g POWERLEVEL9K_DIR_ANCHOR_BOLD=true
  typeset -g POWERLEVEL9K_SHORTEN_STRATEGY=truncate_to_unique
  typeset -g POWERLEVEL9K_SHORTEN_DIR_LENGTH=2
  typeset -g POWERLEVEL9K_DIR_MAX_LENGTH=40

  # 3. Git (VCS) — Warm Sage (#7bc496) propre / Warm Peach (#f5a97f) modifié
  typeset -g POWERLEVEL9K_VCS_CLEAN_BACKGROUND='#7bc496'
  typeset -g POWERLEVEL9K_VCS_CLEAN_FOREGROUND='#131016'
  typeset -g POWERLEVEL9K_VCS_MODIFIED_BACKGROUND='#f5a97f'
  typeset -g POWERLEVEL9K_VCS_MODIFIED_FOREGROUND='#131016'
  typeset -g POWERLEVEL9K_VCS_UNTRACKED_BACKGROUND='#f5a97f'
  typeset -g POWERLEVEL9K_VCS_UNTRACKED_FOREGROUND='#131016'
  typeset -g POWERLEVEL9K_VCS_LOADING_BACKGROUND='#2f2738'
  typeset -g POWERLEVEL9K_VCS_LOADING_FOREGROUND='#f3ece7'

  # Droite 1 : Statut dernière commande (✔ / ✘) sur Dark Velvet (#1d1822)
  typeset -g POWERLEVEL9K_STATUS_EXTENDED_STATES=true
  typeset -g POWERLEVEL9K_STATUS_OK=true
  typeset -g POWERLEVEL9K_STATUS_OK_VISUAL_IDENTIFIER_EXPANSION='✔'
  typeset -g POWERLEVEL9K_STATUS_OK_FOREGROUND='#7bc496'
  typeset -g POWERLEVEL9K_STATUS_OK_BACKGROUND='#1d1822'
  typeset -g POWERLEVEL9K_STATUS_OK_PIPE=true
  typeset -g POWERLEVEL9K_STATUS_OK_PIPE_VISUAL_IDENTIFIER_EXPANSION='✔'
  typeset -g POWERLEVEL9K_STATUS_OK_PIPE_FOREGROUND='#7bc496'
  typeset -g POWERLEVEL9K_STATUS_OK_PIPE_BACKGROUND='#1d1822'
  typeset -g POWERLEVEL9K_STATUS_ERROR=true
  typeset -g POWERLEVEL9K_STATUS_ERROR_VISUAL_IDENTIFIER_EXPANSION='✘'
  typeset -g POWERLEVEL9K_STATUS_ERROR_FOREGROUND='#f25f5c'
  typeset -g POWERLEVEL9K_STATUS_ERROR_BACKGROUND='#1d1822'
  typeset -g POWERLEVEL9K_STATUS_ERROR_SIGNAL=true
  typeset -g POWERLEVEL9K_STATUS_ERROR_SIGNAL_FOREGROUND='#f25f5c'
  typeset -g POWERLEVEL9K_STATUS_ERROR_SIGNAL_BACKGROUND='#1d1822'

  # Droite 2 : Durée d'exécution sur Dark Velvet (#1d1822)
  typeset -g POWERLEVEL9K_COMMAND_EXECUTION_TIME_THRESHOLD=1
  typeset -g POWERLEVEL9K_COMMAND_EXECUTION_TIME_PRECISION=0
  typeset -g POWERLEVEL9K_COMMAND_EXECUTION_TIME_FOREGROUND='#9e919b'
  typeset -g POWERLEVEL9K_COMMAND_EXECUTION_TIME_BACKGROUND='#1d1822'

  # Droite 3 : Jobs en arrière-plan
  typeset -g POWERLEVEL9K_BACKGROUND_JOBS_FOREGROUND='#f5a97f'
  typeset -g POWERLEVEL9K_BACKGROUND_JOBS_BACKGROUND='#1d1822'

  # Droite 4 : Horloge (HH:MM:SS) — Royal Mauve (#be7ef2)
  typeset -g POWERLEVEL9K_TIME_FOREGROUND='#131016'
  typeset -g POWERLEVEL9K_TIME_BACKGROUND='#be7ef2'
  typeset -g POWERLEVEL9K_TIME_FORMAT='%D{%H:%M:%S}'
  typeset -g POWERLEVEL9K_TIME_VISUAL_IDENTIFIER_EXPANSION=''

  typeset -g POWERLEVEL9K_TRANSIENT_PROMPT=off
  typeset -g POWERLEVEL9K_INSTANT_PROMPT=quiet
  typeset -g POWERLEVEL9K_HOT_RELOAD=true

  (( ! $+functions[p10k] )) || p10k reload
}

(( ${#p10k_config_opts} )) && setopt ${p10k_config_opts[@]}
'builtin' 'unset' 'p10k_config_opts'
