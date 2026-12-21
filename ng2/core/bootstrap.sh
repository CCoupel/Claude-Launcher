#!/bin/sh
# Bootstrap d'un conteneur vanilla de projet (Claude-Launcher-NG2).
# Envoyé par stdin (exec -i -u 0 … sh -s), précédé des variables CL_* :
#   CL_UID CL_GID CL_USER CL_HOME CL_PROJ CL_HASH CL_SKIP_CLAUDE
#   CL_PKGS (une seule liste d'entrées [gestionnaire:]nom, résolue par cl_pkgs_for)
#   CL_SETUP (étapes du projet : jetons « <base64 libellé>:<base64 texte> » séparés par une espace, #437) CL_SETUP_HASH (setup + fichiers watch)
#   CL_LOCAL (dossiers « local », chemins absolus, un par ligne)
# Idempotent : rien n'est refait si le marqueur porte déjà CL_HASH ; si seul
# CL_SETUP_HASH a changé (fichier watch modifié), seules les étapes setup sont rejouées.
#@PKGRESOLVE@
set -e
MARK=/var/lib/cl/bootstrap
SMARK=/var/lib/cl/setup
FULL=1
[ "$(cat "$MARK" 2>/dev/null)" = "$CL_HASH" ] && FULL=0
SETUP=$FULL
[ "$(cat "$SMARK" 2>/dev/null)" = "$CL_SETUP_HASH" ] || SETUP=1
step() { printf '\n\033[1;36m▸ %s\033[0m\n' "$1"; }
asuser() { su -s /bin/sh "$NAME" -c "export HOME='$CL_HOME' CLAUDE_CONFIG_DIR='$CLAUDE_CONFIG_DIR' LANG=C.UTF-8 PATH=\"$CL_HOME/.local/bin:\$PATH\"; $1"; }

if [ "$FULL" = 1 ]; then

step "paquets système"
BASE="tmux git bash sudo ca-certificates"
# curl seulement s'il manque : rockylinux:9 fournit curl-minimal, qui entre en
# conflit avec le paquet curl
command -v curl >/dev/null 2>&1 || BASE="$BASE curl"
if command -v apt-get >/dev/null 2>&1; then
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq
  apt-get install -y -qq --no-install-recommends $BASE procps $(cl_pkgs_for apt) >/dev/null
elif command -v dnf >/dev/null 2>&1; then
  dnf install -y -q $BASE procps-ng $(cl_pkgs_for dnf)
elif command -v microdnf >/dev/null 2>&1; then
  microdnf install -y $BASE procps-ng $(cl_pkgs_for dnf)
elif command -v yum >/dev/null 2>&1; then
  yum install -y -q $BASE procps-ng $(cl_pkgs_for dnf)
elif command -v apk >/dev/null 2>&1; then
  # claude (variante musl) a besoin de libgcc, libstdc++ et ripgrep
  apk add -q --no-cache $BASE procps libgcc libstdc++ ripgrep shadow setpriv $(cl_pkgs_for apk)
elif command -v zypper >/dev/null 2>&1; then
  zypper -nq install $BASE procps $(cl_pkgs_for zypper)
else
  echo "aucun gestionnaire de paquets connu (apt, dnf, yum, apk, zypper)" >&2
  exit 2
fi
command -v tmux >/dev/null || { echo "tmux introuvable après installation (dépôts de l'image ?)" >&2; exit 2; }
# le launcher pilote ce tmux par son mode contrôle (attach -f ignore-size,no-output) : 3.2 minimum
TV=$(tmux -V | sed -E 's/[^0-9]*([0-9]+)\.([0-9]+).*/\1 \2/')
set -- $TV
if [ "${1:-0}" -lt 3 ] || { [ "$1" -eq 3 ] && [ "${2:-0}" -lt 2 ]; }; then
  echo "$(tmux -V) trop ancien : tmux 3.2 minimum (image plus récente, ex. Debian 12, Rocky 9, Alpine 3.16+)" >&2
  exit 2
fi

step "utilisateur $CL_USER ($CL_UID:$CL_GID)"
if ! getent group "$CL_GID" >/dev/null; then
  groupadd -g "$CL_GID" "$CL_USER" 2>/dev/null || addgroup -g "$CL_GID" "$CL_USER"
fi
if ! getent passwd "$CL_UID" >/dev/null; then
  useradd -u "$CL_UID" -g "$CL_GID" -d "$CL_HOME" -M -s /bin/bash "$CL_USER" 2>/dev/null ||
    adduser -u "$CL_UID" -G "$(getent group "$CL_GID" | cut -d: -f1)" -h "$CL_HOME" -H -D -s /bin/bash "$CL_USER"
fi
NAME=$(getent passwd "$CL_UID" | cut -d: -f1)
# utilisateur déjà présent dans l'image (ubuntu:24.04 : « ubuntu », uid 1000) :
# même HOME que l'hôte (su le prend dans passwd) et bash
if [ "$(getent passwd "$CL_UID" | cut -d: -f6)" != "$CL_HOME" ] || [ "$(getent passwd "$CL_UID" | cut -d: -f7)" != /bin/bash ]; then
  usermod -d "$CL_HOME" -s /bin/bash "$NAME" 2>/dev/null || sed -i "s#^\($NAME:[^:]*:[^:]*:[^:]*:[^:]*\):[^:]*:[^:]*\$#\1:$CL_HOME:/bin/bash#" /etc/passwd
fi
mkdir -p "$CL_HOME" /etc/sudoers.d
chown "$CL_UID:$CL_GID" "$CL_HOME"
echo "$NAME ALL=(ALL) NOPASSWD: ALL" > /etc/sudoers.d/cl
chmod 440 /etc/sudoers.d/cl

step "tmux du projet"
# préfixe Ctrl+B transmis par le hub ; double-clic = zoom ; R = relayout demandé au
# launcher (compteur surveillé par layout-watch) ; bash : les teammates sont exec-és
cat > /etc/cl-tmux.conf <<'CONF'
set -g default-shell /bin/bash
set -g default-terminal tmux-256color
set -g prefix C-b
set -g status off
set -g mouse on
set -g escape-time 10
set -g history-limit 50000
bind-key -n DoubleClick1Pane select-pane -t = \; resize-pane -Z -t =
bind-key R set -wF @cl_relayout "#{e|+:#{?@cl_relayout,#{@cl_relayout},0},1}" \; display-message "relayout demandé"
CONF

if [ "$CL_SKIP_CLAUDE" != 1 ]; then
  if asuser 'command -v claude' >/dev/null 2>&1; then
    step "claude déjà installé : $(asuser 'claude --version' 2>/dev/null)"
  else
    step "installation de claude"
    asuser 'curl -fsSL https://claude.ai/install.sh | bash'
  fi
fi

fi # FULL
[ "$FULL" = 1 ] || NAME=$(getent passwd "$CL_UID" | cut -d: -f1)

# dossiers « local » : volumes neufs du conteneur, créés root — à l'utilisateur
if [ -n "$CL_LOCAL" ]; then
  printf '%s\n' "$CL_LOCAL" | while IFS= read -r d; do
    [ -n "$d" ] || continue
    mkdir -p "$d"
    chown "$CL_UID:$CL_GID" "$d"
  done
fi

if [ "$SETUP" = 1 ] && [ -n "$CL_SETUP" ]; then
  if [ "$FULL" = 1 ]; then
    step "étapes du projet (env.yaml : setup)"
  else
    step "fichiers surveillés modifiés (env.yaml : watch) : étapes setup rejouées"
  fi
  # #437 : une étape = un script, un shell (bash -e, repli sh -e), dans le dossier du projet ; CL_SETUP = jetons « <base64 libellé>:<base64 texte> » séparés par une espace
  set -f; n=0; for tk in $CL_SETUP; do n=$((n+1)); done; i=0
  for tk in $CL_SETUP; do
    i=$((i+1)); lab=$(printf %s "${tk%%:*}" | base64 -d | tr -d '\000-\037'); [ -n "$lab" ] || lab="étape $i"
    printf '  setup %d/%d : %s\n' "$i" "$n" "$lab"
    printf %s "${tk#*:}" | base64 -d > /tmp/cl-setup.sh
    chmod 755 /tmp/cl-setup.sh
    rc=0
    asuser "cd '$CL_PROJ' && if command -v bash >/dev/null 2>&1; then bash -e /tmp/cl-setup.sh; else sh -e /tmp/cl-setup.sh; fi" || rc=$?
    if [ "$rc" != 0 ]; then rm -f /tmp/cl-setup.sh; echo "setup en échec : $lab (code $rc)" >&2; exit 1; fi
  done
  set +f; rm -f /tmp/cl-setup.sh
fi

mkdir -p /var/lib/cl
echo "$CL_SETUP_HASH" > "$SMARK"
if [ "$FULL" = 1 ]; then
  echo "$CL_HASH" > "$MARK"
  step "bootstrap terminé"
elif [ "$SETUP" = 1 ]; then
  step "étapes setup terminées"
else
  echo "  ✓ bootstrap à jour"
fi
