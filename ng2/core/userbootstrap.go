package core

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Démarrage ROOT du conteneur d'un projet d'utilisateur, traitement standard SANS root (LOT-3.2, D3 révisée P28, P30 ; contrat §5 bis) :
// le bootstrap (pid1, root) installe les paquets, donne UNE FOIS le stockage à l'uid du traitement (marqueur /space/.claude/.cl-owner : dans le volume « .claude », donc persistant sous k8s où /space n'est pas un volume),
// contrôle l'inscriptibilité sous cet uid, puis passe DÉFINITIVEMENT à l'uid du traitement par setpriv. Chaque exec du launcher se fait sous
// cet uid, jamais en root.

// SetprivPrefix : bascule définitive vers uid:gid — sans groupes hérités, sans nouveaux privilèges, sans capacité héritable. Pas de « --bounding-set » :
// le réduire exige CAP_SETPCAP, hors des cinq capacités accordées ; le conteneur démarre déjà avec « drop ALL » + ces cinq (son bounding set en est donc
// limité), le passage de l'uid 0 à l'uid du traitement vide les capacités permises et effectives, et no_new_privs interdit tout regain (setuid, capacités de fichier).
func SetprivPrefix(uid, gid int64) string {
	return fmt.Sprintf("setpriv --reuid=%d --regid=%d --clear-groups --no-new-privs --inh-caps=-all", uid, gid)
}

// Marqueurs du démarrage (ready, tools-missing, gh-install-tried) : propres au CONTENEUR (#318, P1), dans son système de fichiers hors volume — sous docker/podman, /space est le volume
// entier, commun aux projets du backend. Les conteneurs d'avant la v7.1.1 (sans le label cl.boot=2, script figé) gardent l'ancien dossier dans le volume.
const (
	UserMarkDir       = "/var/lib/claude-launcher"
	UserMarkDirLegacy = "/space/.claude-launcher"
	userBootLabel     = "cl.boot"
	userBootVersion   = "2"
)

// userEnvPairs : environnement fixé par le launcher pour le traitement.
var userEnvPairs = []string{"HOME=/space/.claude/home", "CLAUDE_CONFIG_DIR=/space/.claude", "XDG_CONFIG_HOME=/space/.claude/home/.config"}

// UserBootstrapScript : script « sh -c » du conteneur (pid1). uid et gid sont des entiers non nuls (sinon le script refuse de démarrer) ; aucune
// valeur de l'utilisateur n'y figure.
func UserBootstrapScript(uid, gid int) string {
	if !validID(int64(uid)) || !validID(int64(gid)) {
		return `echo "identité du traitement invalide (jamais root)" >&2; exit 1`
	}
	u, g := int64(uid), int64(gid)
	refusal := fmt.Sprintf("Le stockage n'est pas accessible en écriture à l'utilisateur %d:%d et le launcher n'a pas pu en changer le propriétaire. "+
		"Exécute sur ton stockage : chown -R %d:%d <dossier> (procédure dans la documentation).", u, g, u, g)
	return fmt.Sprintf(`D=/space; M=/space/.claude/.cl-owner; K="${CL_MARK:-%[10]s}"; R=$K/ready; U=%[1]d; G=%[2]d
echo "cl-boot $(date -u +%%Y%%m%%dT%%H%%M%%SZ)" >&2
[ -L "$D/.claude-launcher" ] && rm -f "$D/.claude-launcher"; [ -L "$D/.claude" ] && rm -f "$D/.claude"; [ -L "$M" ] && rm -f "$M"
rm -f "$R" 2>/dev/null
cur=$(cat "$M" 2>/dev/null); own=$(stat -c %%u:%%g "$D" 2>/dev/null)
%[7]s
[ -L "$K" ] && rm -f "$K"; mkdir -p "$K" 2>/dev/null && chown -h %[1]d:%[2]d "$K" 2>/dev/null
if [ "$cur" != "$U:$G" ]; then
  ok=""; slow=""; part=""
  if [ -z "$cslow" ]; then
    nd=$($TF find "$D" \( ! -user "$U" -o ! -group "$G" \) -print -quit 2>/dev/null); rc=$?
    if [ "$rc" = 124 ]; then slow=1
    elif [ -z "$nd" ]; then ok=1
    else $TF chown -R -h %[1]d:%[2]d /space 2>/dev/null; rc=$?; if [ "$rc" = 0 ]; then ok=1; elif [ "$rc" = 124 ]; then part=1; fi
    fi
  else slow=1
  fi
  if [ -n "$slow" ]; then echo "vérification du stockage interrompue après $FT s (volume trop gros) : propriétaire inchangé" >&2; [ "$own" = "$U:$G" ] && ok=1; fi
  if [ -n "$part" ]; then echo "changement de propriétaire du stockage interrompu après $FT s (volume trop gros) : propriétaire partiellement modifié, marqueur non posé" >&2; fi
  if [ -n "$ok" ]; then mkdir -p $D/.claude && rm -f "$M" && (set -C; printf '%%s' "$U:$G" > "$M") && chown -h %[1]d:%[2]d $D/.claude "$M"; fi
elif [ "$own" != "$U:$G" ]; then chown -h %[1]d:%[2]d /space 2>/dev/null
fi
%[8]s
if ! E=$(%[3]s true 2>&1); then echo "échec de l'abandon des privilèges : $(printf %%s "$E" | head -c 300)" >&2; exit 1; fi
%[3]s sh -c 'test -w /space && test -w . && mkdir -p /space/.claude/home/.config && test -w /space/.claude' || { echo "%[4]s" >&2; exit 1; }
%[6]s%[3]s env MISS="$miss" K="$K" sh -c 'mkdir -p "$K" 2>/dev/null; if [ -n "$MISS" ]; then echo "tools-missing:$MISS" > "$K/tools-missing"; else rm -f "$K/tools-missing"; fi; : > "$K/ready"' 2>/dev/null || { mkdir -p "$K" && rm -f "$K/tools-missing" && { [ -z "$miss" ] || ( set -C; echo "tools-missing:$miss" > "$K/tools-missing" ); } && ( set -C; : > "$R" ); }
P='trap "exit 0" TERM INT; while :; do sleep 3600 & wait $!; done'
SP="%[3]s"
( %[9]s ) </dev/null >/var/log/cl-gh-install.log 2>&1 &
exec %[3]s env %[5]s sh -c "$P"
`, u, g, SetprivPrefix(u, g), refusal, strings.Join(userEnvPairs, " "), UserToolsEssential, StorageForeignCheck, StorageWorkdirFix, UserToolsGh, UserMarkDir)
}

// StorageForeignCheck : (I1, #313, #314) le bootstrap ne fait JAMAIS « chown -R » sur un stockage déjà rempli ou géré pour un AUTRE uid.
//   - marqueur « .cl-owner » mal formé : traité comme absent ($cur vidé, contrôle complet) ;
//   - marqueur bien formé d'un AUTRE uid:gid que le traitement (stockage partagé, run_as changé) : refus nommé strict, remède run_as ou chown manuel (#313) ;
//   - sans marqueur ($cur vide), s'il existe un fichier (hors dossiers et hors .claude-launcher) qui n'appartient pas à $U, le démarrage est refusé avec le remède nommé : déclarer run_as sur
//     l'uid:gid du propriétaire (partage avec l'administrateur) ou changer le propriétaire soi-même. Le parcours s'arrête au premier fichier étranger (-quit) et dure au plus
//     CL_FOREIGN_TIMEOUT s (60) : dépassement → $cslow=1, aucun chown -R (la suite en tient compte), ligne nommée, l'inscriptibilité décide (#314).
//
// Un stockage vide, ou à nous, n'est pas concerné. Variables : D, U, G, cur ; pose TF (préfixe « timeout N » ou vide) et cslow. Aucun « %% » ni valeur de l'utilisateur.
const StorageForeignCheck = `FT="${CL_FOREIGN_TIMEOUT:-60}"; case "$FT" in ''|*[!0-9]*) FT=60 ;; esac
TF=""; if hash timeout >/dev/null 2>&1; then TF="timeout $FT"; else echo "commande timeout absente de l'image : parcours du stockage non borné en durée" >&2; fi; cslow=""
case "$cur" in ''|*[!0-9:]*|:*|*:|*:*:*) cur="" ;; esac
if [ -n "$cur" ] && [ "$cur" != "$U:$G" ]; then
  echo "Le stockage est géré pour l'utilisateur $cur (marqueur du launcher), pas pour $U:$G : déclare dans le backend run_as: {uid: ${cur%%:*}, gid: ${cur##*:}} pour le partager, ou change le propriétaire toi-même (chown -R $U:$G <dossier>, puis supprime .claude/.cl-owner)." >&2
  exit 1
fi
if [ -z "$cur" ]; then
  F=$($TF find "$D" -mindepth 1 ! -type d ! -path "$D/.claude-launcher/*" ! -user "$U" -print -quit 2>/dev/null); rc=$?
  if [ "$rc" = 124 ]; then cslow=1
  elif [ -n "$F" ]; then
    fo=$(stat -c %u:%g "$F" 2>/dev/null); fu=${fo%%:*}; fg=${fo##*:}
    if [ "$fu" = 0 ]; then echo "Le stockage contient déjà des fichiers appartenant à root : le launcher ne change jamais le propriétaire d'un dossier existant non vide. Change-le toi-même sur ton stockage : chown -R $U:$G <dossier>." >&2
    else echo "Le stockage contient déjà des fichiers appartenant à un autre utilisateur ($fu:$fg) : le launcher ne change jamais le propriétaire d'un dossier existant non vide. Pour le partager, déclare dans le backend run_as: {uid: $fu, gid: $fg} (ou change le propriétaire toi-même)." >&2; fi
    exit 1
  fi
fi`

// StorageWorkdirFix : le répertoire de travail du conteneur est le dossier du projet MONTÉ (sous-chemin du stockage) ; le kubelet le crée — avec ses parents — en root:root. Même quand le marqueur est
// présent (le .claude commun est déjà géré, donc aucun « chown -R »), ce dossier et ses parents jusqu'à /space sont donnés à l'uid du traitement, SANS récursion et seulement s'ils appartiennent à
// root : un dossier d'un autre uid n'est jamais touché (I1). Variables : U, G, ROOTU (0 ; tests).
const StorageWorkdirFix = `for p in /space/.claude; do [ -d "$p" ] && [ "$(stat -c %u "$p" 2>/dev/null)" = "${ROOTU:-0}" ] && chown -h "$U:$G" "$p" 2>/dev/null; done
W=$(pwd); case "$W" in /space/*) p="$W"; while [ "$p" != /space ] && [ "$p" != / ]; do
  if [ "$(stat -c %u "$p" 2>/dev/null)" = "${ROOTU:-0}" ]; then chown -h "$U:$G" "$p" 2>/dev/null || echo "changement de propriétaire de $p impossible (stockage sans droit de chown ?)" >&2; fi
  p=$(dirname "$p")
done ;; esac`

// StorageChownNeeded : le chown du stockage est-il nécessaire ? Marqueur « <uid>:<gid> » ET propriétaire de /space égaux à l'identité du traitement : non.
// Marqueur absent ou mal formé (premier démarrage, illisible) : oui (après le contrôle I1). Marqueur bien formé d'un AUTRE uid:gid (#313, BREAKING) : non — le
// démarrage est refusé (« chown -R » jamais fait ; remède nommé), donc aucun chown. Marqueur à nous mais propriétaire changé de l'extérieur : oui.
func StorageChownNeeded(marker string, ownerUID, ownerGID, uid, gid int) bool {
	want := fmt.Sprintf("%d:%d", uid, gid)
	m := strings.TrimSpace(marker)
	if !markerRE.MatchString(m) {
		return true
	}
	if m != want {
		return false
	}
	return ownerUID != uid || ownerGID != gid
}

// markerRE : marqueur .cl-owner bien formé (« <uid>:<gid> », chiffres) — même règle que le script (case de StorageForeignCheck).
var markerRE = regexp.MustCompile(`^[0-9]+:[0-9]+$`)

var safeDirRE = regexp.MustCompile(`^[A-Za-z0-9/_.,:@+-]+$`)

// StorageRefusal : refus nommé quand le stockage n'est pas inscriptible à l'uid du traitement et que le chown a échoué. Le dossier n'est jamais
// recopié tel quel dans la commande proposée s'il comporte autre chose que des caractères sûrs.
func StorageRefusal(uid, gid int, dir string) string {
	if !safeDirRE.MatchString(dir) || strings.Contains(dir, "..") {
		dir = "<dossier>"
	}
	return fmt.Sprintf("Le stockage n'est pas accessible en écriture à l'utilisateur %d:%d et le launcher n'a pas pu en changer le propriétaire. "+
		"Exécute sur ton stockage : chown -R %d:%d %s (procédure dans la documentation).", uid, gid, uid, gid, dir)
}

// ExplainApplyError : traduit un refus d'admission de kubectl en message nommé — PodSecurity « restricted » (le bootstrap root exige baseline).
func ExplainApplyError(stderr string) error {
	if strings.Contains(stderr, `violates PodSecurity "restricted`) {
		return errors.New("le namespace impose le profil restricted : le démarrage d'un projet exige baseline")
	}
	return nil
}

// UserToolsScript : outils fournis par le bootstrap (root) au conteneur d'un utilisateur, avec le gestionnaire de paquets de l'image — idempotent (rien si déjà là).
//   - tmux, git, curl : requis pour ouvrir un projet ;
//   - gh (client GitHub, #281 P3) : même chaîne, mais AU MIEUX et séparément — un dépôt sans « gh » (hors ligne, image sans le paquet) n'empêche ni l'installation
//     des trois autres ni le démarrage ; l'ouverture dit alors « gh absent de l'image » (bandeau nommé) et git https reste sans jeton. Les paquets sont ceux de la
//     distribution de l'image (signatures du gestionnaire de paquets) : aucun binaire téléchargé hors dépôt.
//
// claude est installé plus tard par l'uid du traitement (installUserClaude). Aucun « % » dans ce texte (inséré dans un Sprintf).
const UserToolsEssential = `T=""; command -v timeout >/dev/null 2>&1 && T="timeout ${CL_PKG_TIMEOUT:-120}"
TG=""; command -v timeout >/dev/null 2>&1 && TG="timeout ${CL_PKG_TIMEOUT_GH:-90}"
AO="-o Acquire::ForceIPv4=true -o Acquire::http::Timeout=10 -o Acquire::https::Timeout=10 -o Acquire::Retries=1"
upd=0
aptupd() { [ "$upd" = 1 ] || { DEBIAN_FRONTEND=noninteractive $1 apt-get $AO update -qq; upd=1; }; }
need=""
for c in tmux git curl; do command -v $c >/dev/null 2>&1 || need="$need $c"; done
if [ -n "$need" ]; then
  if command -v apt-get >/dev/null 2>&1; then { aptupd "$T" && DEBIAN_FRONTEND=noninteractive $T apt-get $AO install -y -qq $need; } >/dev/null 2>&1
  elif command -v apk >/dev/null 2>&1; then $T apk add --no-cache $need >/dev/null 2>&1
  elif command -v dnf >/dev/null 2>&1; then $T dnf install -y -q $need >/dev/null 2>&1
  fi
fi
miss=""; for c in tmux git curl; do command -v $c >/dev/null 2>&1 || miss="$miss $c"; done
`

// UserToolsGh : gh, APRÈS ready et en arrière-plan (au mieux) — partage la mise à jour d'index déjà faite (upd), idempotent (marqueur gh-install-tried).
const UserToolsGh = `gt="${CL_GH_TRIED:-${K:-/var/lib/claude-launcher}/gh-install-tried}"
if ! command -v gh >/dev/null 2>&1 && ! { [ -f "$gt" ] && [ $(( $(date +%s) - $(stat -c %Y "$gt" 2>/dev/null || echo 0) )) -lt ${CL_GH_RETRY:-900} ]; }; then
  upd=0 # les images Debian/Ubuntu vident l'index apt après une installation (docker-clean) : gh demande son PROPRE « update »
  if command -v apt-get >/dev/null 2>&1; then { aptupd "$TG" && DEBIAN_FRONTEND=noninteractive $TG apt-get $AO install -y -qq gh; }
  elif command -v apk >/dev/null 2>&1; then $TG apk add --no-cache github-cli
  elif command -v dnf >/dev/null 2>&1; then $TG dnf install -y -q gh
  fi
  # marqueur d'ÉCHEC seulement (horodaté) : la prochaine ouverture réessaie après CL_GH_RETRY secondes ; rien n'est posé quand gh est installé
  # le bootstrap tourne en ROOT : le marqueur (dossier du volume, modifiable par l'utilisateur — liens) est écrit SOUS L'UID DU TRAITEMENT ($SP), jamais en root ; le journal va sous /var/log (root seul)
  if command -v gh >/dev/null 2>&1; then rm -f "$gt" 2>/dev/null; else $SP /bin/sh -c 'mkdir -p "$(dirname "$1")" && : > "$1"' sh "$gt" 2>/dev/null; fi
fi
`

// UserToolsScript : les deux blocs à la suite (tests).
const UserToolsScript = UserToolsEssential + UserToolsGh
