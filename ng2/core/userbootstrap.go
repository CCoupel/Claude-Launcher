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

// SetprivPrefix : bascule définitive vers uid:gid — sans groupes hérités, sans capacité héritable. Pas de « --no-new-privs » (P5', #330) : `sudo` regagne root à la demande. Pas de « --bounding-set » :
// le réduire exige CAP_SETPCAP, hors des cinq capacités accordées ; le conteneur démarre déjà avec « drop ALL » + ces cinq (son bounding set en est donc
// limité), le passage de l'uid 0 à l'uid du traitement vide les capacités permises et effectives ; seul `sudo` (setuid) en rend, dans les limites des cinq.
func SetprivPrefix(uid, gid int64) string {
	return fmt.Sprintf("setpriv --reuid=%d --regid=%d --clear-groups --inh-caps=-all", uid, gid)
}

// Marqueurs du démarrage (ready, tools-missing, gh-install-tried) : propres au CONTENEUR (#318, P1), dans son système de fichiers hors volume — sous docker/podman, /space est le volume
// entier, commun aux projets du backend. Les conteneurs d'avant la v7.1.1 (sans le label cl.boot=2, script figé) gardent l'ancien dossier dans le volume.
const (
	UserMarkDir       = "/var/lib/claude-launcher"
	UserMarkDirLegacy = "/space/.claude-launcher"
	userBootLabel     = "cl.boot"
	userBootVersion   = "8" // 8 : changement de propriétaire (uid) au démarrage, CL_PREV_OWNER (#438) ; 7 : une étape = un shell (#437) ; 6 : groupes Commun / Projet (#335) ; 5 : démarrage « fichiers seulement » (#340) ; 2 : marqueurs hors volume (#318) ; 3 : modèle sudo, gh requis (#304, #330) ; 4 : paquets et setup avant « prêt » (#328)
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
	return fmt.Sprintf(`D=/space; M=/space/.claude/.cl-owner; K="${CL_MARK:-%[9]s}"; R=$K/ready; U=%[1]d; G=%[2]d
echo "cl-boot $(date -u +%%Y%%m%%dT%%H%%M%%SZ)" >&2
%[11]s
[ -L "$D/.claude-launcher" ] && rm -f "$D/.claude-launcher"; [ -L "$D/.claude" ] && rm -f "$D/.claude"; [ -L "$M" ] && rm -f "$M"
rm -f "$R" 2>/dev/null
cur=$(cat "$M" 2>/dev/null); own=$(stat -c %%u:%%g "$D" 2>/dev/null)
%[7]s
[ -L "$K" ] && rm -f "$K"; mkdir -p "$K" 2>/dev/null && chown -h %[1]d:%[2]d "$K" 2>/dev/null
rm -f "$K/phase" 2>/dev/null # F1 : jamais une phase périmée (« env ») lisible par le launcher après un redémarrage
%[13]s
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
  if [ -n "$ok" ]; then mkdir -p $D/.claude && rm -f "$M.tmp" && (set -C; printf '%%s' "$U:$G" > "$M.tmp") && mv -f "$M.tmp" "$M" && chown -h %[1]d:%[2]d $D/.claude "$M"; fi
elif [ "$own" != "$U:$G" ]; then chown -h %[1]d:%[2]d /space 2>/dev/null
fi
%[8]s
if ! E=$(%[3]s true 2>&1); then echo "échec de l'abandon des privilèges : $(printf %%s "$E" | head -c 300)" >&2; exit 1; fi
%[3]s sh -c 'test -w /space && test -w . && mkdir -p /space/.claude/home/.config && test -w /space/.claude' || { echo "%[4]s" >&2; exit 1; }
SP="%[3]s"
P='trap "exit 0" TERM INT; while :; do sleep 3600 & wait $!; done'
# démarrage « fichiers seulement » (#340, réglages du projet) : étapes 0 à 3 seulement — ni outils, ni gh, ni sudo, ni paquets, ni setup, ni phase env ; phase « files », JAMAIS « ready » ; pid 1 sous l'uid.
# Signal : marqueur root /etc/cl-files-only (docker/podman : déposé dans le conteneur arrêté par l'API archive ; hors de portée de l'uid), lu puis retiré avant toute autre action ; k8s : CL_START_MODE=files.
FO=""; if [ -f /etc/cl-files-only ]; then rm -f /etc/cl-files-only 2>/dev/null; FO=1; fi; [ "$CL_START_MODE" = files ] && FO=1
if [ -n "$FO" ]; then
  $SP sh -c 'mkdir -p "$1" && rm -f "$1/phase" && printf files > "$1/phase"' sh "$K" 2>/dev/null
  exec %[3]s env %[5]s sh -c "$P"
fi
%[6]s%[10]s%[12]s%[3]s env MISS="$miss" K="$K" sh -c 'mkdir -p "$K" 2>/dev/null; if [ -n "$MISS" ]; then echo "tools-missing:$MISS" > "$K/tools-missing"; else rm -f "$K/tools-missing"; fi; : > "$K/ready"' 2>/dev/null || { mkdir -p "$K" && rm -f "$K/tools-missing" && { [ -z "$miss" ] || ( set -C; echo "tools-missing:$miss" > "$K/tools-missing" ); } && ( set -C; : > "$R" ); }
exec %[3]s env %[5]s sh -c "$P"
`, u, g, SetprivPrefix(u, g), refusal, strings.Join(userEnvPairs, " "), UserToolsEssential, StorageForeignCheck, StorageWorkdirFix, UserMarkDir, UserSudoSetup, UserEnvReceive, UserEnvPhases, StorageOwnerMigrate)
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
# #438 : changement d'uid signalé PAR LE LAUNCHER (CL_PREV_OWNER = « <uid>:<gid> » appliqué jusque-là, jamais une saisie) : bien formé, jamais root, différent du nouvel uid ; sinon ignoré (refus #313 intact)
pv="$CL_PREV_OWNER"; case "$pv" in ''|*[!0-9:]*|:*|*:|*:*:*|0*|*:0*) pv="" ;; esac; [ "$pv" = "$U:$G" ] && pv=""
migrate=""; [ -n "$pv" ] && [ -n "$cur" ] && [ "$cur" = "$pv" ] && migrate=1
if [ -n "$cur" ] && [ "$cur" != "$U:$G" ] && [ -z "$migrate" ]; then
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

// StorageOwnerMigrate : (#438, P3) changement d'uid. Seulement quand le launcher a signalé l'ancien propriétaire (CL_PREV_OWNER, validé par StorageForeignCheck : pv, migrate). Deux temps, chacun idempotent et repris au
// démarrage suivant : (1) migrate : « /space/.claude » passe de l'ancien uid au nouveau (chown -R -h --from, repli find -user/-group sur busybox), puis le marqueur .cl-owner ; (2) marqueur à nous et dossier du
// projet pas encore migré (<projet>/.claude-launcher/owner ≠ nouvel uid) : même opération sur le dossier du projet, puis son marqueur. Les fichiers d'un AUTRE propriétaire (root, autre uid) ne sont jamais touchés.
// Budget CL_CHOWN_TIMEOUT (900 s). Dépassement ou refus du stockage (root_squash) : refus nommé, marqueur non posé. Phase « owner » lue par le launcher, qui prolonge son attente tant qu'elle dure.
const StorageOwnerMigrate = `if [ -n "$pv" ]; then
  CT="${CL_CHOWN_TIMEOUT:-900}"; case "$CT" in ''|*[!0-9]*) CT=900 ;; esac
  TC=""; if hash timeout >/dev/null 2>&1; then TC="timeout $CT"; fi
  PU=${pv%%:*}; PG=${pv##*:}
  clphase() { rm -f "$K/phase"; (set -C; printf '%s' "$1" > "$K/phase") 2>/dev/null || echo "Le stockage : la phase « $1 » n'a pas pu être écrite ($K/phase) : le launcher n'étend pas son délai" >&2; }
  clchown() { rm -f "$K/chown.err"; (set -C; : > "$K/chown.err") 2>/dev/null || { echo "Le stockage : le journal du changement de propriétaire n'a pas pu être créé ($K/chown.err)" >&2; exit 1; }; if ! chown --help 2>&1 | grep -qi busybox; then $TC chown -R -h --from="$PU:$PG" "$U:$G" "$1" 2>"$K/chown.err"; else $TC find "$1" -user "$PU" -group "$PG" -exec chown -h "$U:$G" {} + 2>"$K/chown.err"; fi; }
  clownfail() { if [ "$1" = 124 ]; then echo "Le stockage : changement de propriétaire interrompu après $((CT/60)) min : rouvre le projet pour continuer (la reprise est automatique)" >&2; else echo "Le stockage : le stockage refuse le changement de propriétaire : remets l'ancien utilisateur ($pv) ou change le propriétaire sur le serveur de fichiers (détail : $K/chown.err)" >&2; fi; exit 1; }
  if [ -n "$migrate" ]; then
    clphase owner
    clchown /space/.claude; rc=$?
    [ "$rc" = 0 ] || clownfail "$rc"
    mkdir -p $D/.claude && rm -f "$M.tmp" && (set -C; printf '%s' "$U:$G" > "$M.tmp") && mv -f "$M.tmp" "$M" && chown -h "$U:$G" $D/.claude "$M" && cur="$U:$G"
    [ "$cur" = "$U:$G" ] || { echo "Le stockage : le marqueur de propriétaire n'a pas pu être écrit après le changement de propriétaire : rouvre le projet pour reprendre (aucun autre fichier n'est modifié)" >&2; exit 1; }
  fi
  PJD=$(pwd)
  if [ "$cur" = "$U:$G" ]; then case "$PJD" in /space|/space/*)
    PMK="$PJD/.claude-launcher/owner"; [ -L "$PMK" ] && rm -f "$PMK"
    if [ "$(cat "$PMK" 2>/dev/null)" != "$U:$G" ]; then
      clphase owner
      clchown "$PJD"; rc=$?
      [ "$rc" = 0 ] || clownfail "$rc"
      [ -L "$PJD/.claude-launcher" ] || { mkdir -p "$PJD/.claude-launcher" && rm -f "$PMK" && (set -C; printf '%s' "$U:$G" > "$PMK") && chown -h "$U:$G" "$PJD/.claude-launcher" "$PMK"; } 2>/dev/null
    fi ;; esac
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
	if m := psaLevelRE.FindStringSubmatch(stderr); m != nil && m[1] == "baseline" { // droits accordés par l'administrateur (#436) au-delà de ce que baseline admet
		return errors.New("le namespace applique le profil PodSecurity « baseline » : les droits accordés à ce compte exigent « privileged ». À faire par l'administrateur du cluster : kubectl label namespace <namespace> pod-security.kubernetes.io/enforce=privileged --overwrite ; ou réduire les droits (Administration › Comptes, ou Plateforme en mode poste)")
	}
	return nil
}

// UserToolsEssential : outils REQUIS fournis par le bootstrap (root) au conteneur d'un utilisateur, avec le gestionnaire de paquets de l'image — idempotent (rien si déjà là), AVANT « prêt » (#304) :
//   - tmux, git, curl, sudo (#330) ET gh (#304, #359) : une seule transaction, un seul délai CL_PKG_TIMEOUT (120 s), repli paquet par paquet (un échec isolé rejoue un « update ») ;
//   - gh (client GitHub) : requis lui aussi (BREAKING #304 : « si le démarrage ne réussit pas, le projet ne s'ouvre pas »). Absent des dépôts de
//     l'image (index à jour, paquet inconnu) → « gh:norepo », sinon « gh » (dépôt injoignable, délai). Paquets de la distribution de l'image (signatures du gestionnaire) : aucun binaire téléchargé hors dépôt.
//
// Journal unique /var/log/cl-install.log (0600 pendant l'installation, 0644 ensuite après masquage des identifiants d'URL ; hors volume, fin de 1 Mio gardée à chaque démarrage) ; marqueur de phase « $K/phase » écrit sous l'uid (jamais une écriture root dans un dossier de l'utilisateur).
// Pose $miss (outils encore absents : « tmux », « gh », « gh:norepo »…). claude est installé plus tard par l'uid du traitement (installUserClaude). Variable attendue : SP, K, L.
const UserToolsEssential = `L=/var/log/cl-install.log
[ -L "$L" ] && rm -f "$L"
if [ -f "$L" ] && [ "$(stat -c %s "$L" 2>/dev/null || echo 0)" -gt 1048576 ]; then tail -c 1048576 "$L" > "$L.new" 2>/dev/null && mv -f "$L.new" "$L"; fi
( umask 077; : >> "$L" ) 2>/dev/null; chmod 0600 "$L" 2>/dev/null # 0600 pendant l'installation ; 0644 après masquage des identifiants d'URL (fin de cette section)
echo "== $(date -u +%Y%m%dT%H%M%SZ) démarrage : outils requis (tmux git curl gh sudo)" >> "$L"
ph() { $SP /bin/sh -c 'rm -f "$2"; printf %s "$1" > "$2"' sh "$1" "$K/phase" 2>/dev/null; }
ph start # F1 : la phase d'un démarrage précédent (conteneur redémarré) est effacée dès le début — jamais une phase « env » périmée qui ferait déposer un environnement aussitôt supprimé
T=""; if command -v timeout >/dev/null 2>&1; then T="timeout ${CL_PKG_TIMEOUT:-120}"; fi
AO="-o Acquire::ForceIPv4=true -o Acquire::http::Timeout=10 -o Acquire::https::Timeout=10 -o Acquire::Retries=1"
PM=""; if command -v apt-get >/dev/null 2>&1; then PM=apt; elif command -v apk >/dev/null 2>&1; then PM=apk; elif command -v dnf >/dev/null 2>&1; then PM=dnf; fi
ghp=gh; [ "$PM" = apk ] && ghp=github-cli
upd=0; updok=1
aptupd() { [ "$upd" = 1 ] && return $updok; upd=1; DEBIAN_FRONTEND=noninteractive $1 apt-get $AO update -qq >>"$L" 2>&1; updok=$?; return $updok; }
inst() { # $1 : délai (préfixe), $2 : paquets
  case "$PM" in
    apt) aptupd "$1" && DEBIAN_FRONTEND=noninteractive $1 apt-get $AO install -y -qq $2 >>"$L" 2>&1 ;;
    apk) $1 apk add --no-cache $2 >>"$L" 2>&1 ;;
    dnf) $1 dnf install -y -q $2 >>"$L" 2>&1 ;;
    *) return 1 ;;
  esac
}
need=""
for c in tmux git curl sudo; do command -v $c >/dev/null 2>&1 || need="$need $c"; done
command -v gh >/dev/null 2>&1 || need="$need $ghp"
if [ -n "$need" ]; then
  ph tools; echo "-- installation :$need" >> "$L"
  # une seule passe (#359), délai unique CL_PKG_TIMEOUT ; repli paquet par paquet : un paquet introuvable (gh sous Debian < 12, Alpine sans community) ne fait pas échouer les autres
  if ! inst "$T" "$need"; then
    # repli : l'index est rejoué UNE fois pour tout le repli (index vidé par l'image), et le repli entier est borné (CL_PKG_TIMEOUT_FALLBACK, 90 s) pour rester sous l'attente de « prêt »
    upd=0; fb0=$SECONDS; fbmax=${CL_PKG_TIMEOUT_FALLBACK:-90}
    for c in $need; do
      r=$((fbmax-(SECONDS-fb0))); [ "$r" -gt 0 ] || { echo "-- repli : délai épuisé avant $c" >> "$L"; continue; }
      tp=${CL_PKG_TIMEOUT:-120}; [ "$r" -lt "$tp" ] && tp=$r; TF=""; command -v timeout >/dev/null 2>&1 && TF="timeout $tp"
      inst "$TF" "$c"
    done
  fi
fi
miss=""; for c in tmux git curl sudo; do command -v $c >/dev/null 2>&1 || miss="$miss $c"; done
if ! command -v gh >/dev/null 2>&1; then
  norepo=""
  case "$PM" in
    apt) if [ "$updok" = 0 ] && ! apt-cache show gh >/dev/null 2>&1; then norepo=1; fi ;;
    apk) if [ -z "$(apk search -U -x github-cli 2>/dev/null)" ]; then norepo=1; fi ;;
    dnf) if ! dnf -q info gh >/dev/null 2>&1; then norepo=1; fi ;;
  esac
  if [ -n "$norepo" ]; then miss="$miss gh:norepo"; echo "-- gh absent des dépôts de l'image" >> "$L"; else miss="$miss gh"; fi
fi
if sed 's#://[^ ]*@#://***@#g' "$L" > "$L.new" 2>/dev/null && mv -f "$L.new" "$L"; then chmod 0644 "$L" 2>/dev/null; else rm -f "$L.new" 2>/dev/null; fi # identifiants « user:pass@ » des URL masqués AVANT que l'uid puisse lire le journal : masquage en échec = reste en 0600
`

// UserSudoSetup : (#330, P5') le démarrage root donne « sudo » sans mot de passe à l'uid du traitement — entrée passwd/group de l'uid si l'image n'en a pas (« cl », HOME du projet, /bin/sh), puis
// /etc/sudoers.d/cl-user sur le NOM RÉEL de l'entrée (sudo résout l'uid par son nom), 0440, écrit sans suivre de lien, vérifié par visudo -cf s'il existe. Refus nommé si impossible. Sauté quand un outil
// requis manque ($miss non vide : le projet ne s'ouvre pas). Variables : U, G, L, miss.
const UserSudoSetup = `if [ -z "$miss" ]; then
  ph sudo
  N=$(awk -F: -v u="$U" '$3==u {print $1; exit}' /etc/passwd 2>/dev/null)
  [ -n "$N" ] || N=$(getent passwd "$U" 2>/dev/null | cut -d: -f1)
  if [ -z "$N" ]; then
    gn=$(awk -F: -v g="$G" '$3==g {print $1; exit}' /etc/group 2>/dev/null)
    [ -n "$gn" ] || gn=$(getent group "$G" 2>/dev/null | cut -d: -f1)
    if [ -z "$gn" ]; then
      GN=cl; grep -q '^cl:' /etc/group 2>/dev/null && GN="cl$G"
      { [ -z "$(tail -c1 /etc/group 2>/dev/null)" ] || echo >> /etc/group; } 2>/dev/null && echo "$GN:x:$G:" >> /etc/group 2>/dev/null
    fi
    N=cl; grep -q '^cl:' /etc/passwd 2>/dev/null && N="cl$U"
    { [ -z "$(tail -c1 /etc/passwd 2>/dev/null)" ] || echo >> /etc/passwd; } 2>/dev/null && echo "$N:x:$U:$G::/space/.claude/home:/bin/sh" >> /etc/passwd 2>/dev/null
    if ! awk -F: -v u="$U" -v n="$N" '$3==u && $1==n {f=1} END {exit !f}' /etc/passwd 2>/dev/null; then echo "sudo inutilisable dans l'image : entrée passwd de l'uid $U non créée (/etc/passwd inscriptible ?)" >&2; exit 1; fi
  fi
  printf %s "$N" | grep -Eq '^[a-z_][a-z0-9_.-]{0,31}$' || { echo "sudo inutilisable dans l'image : nom d'utilisateur de l'uid $U refusé (« $N » : lettres minuscules, chiffres, « _ », « . », « - »)" >&2; exit 1; }
  # PAM (pam_unix, phase « account ») refuse un compte sans entrée shadow (« Account validation failure ») : sudo échoue alors même avec un sudoers correct (#333). Entrée « * » (aucun mot de passe,
  # compte non verrouillé) ajoutée seulement si /etc/shadow existe et n'a pas ce nom ; copie qui garde droits et propriétaire, puis remplacement atomique ; jamais créé s'il est absent.
  if [ -f /etc/shadow ] && [ ! -L /etc/shadow ] && ! awk -F: -v n="$N" '$1==n {f=1} END {exit !f}' /etc/shadow 2>/dev/null; then
    rm -f /etc/shadow.cl-new 2>/dev/null
    if ! { cp -p /etc/shadow /etc/shadow.cl-new && { [ -z "$(tail -c1 /etc/shadow.cl-new 2>/dev/null)" ] || echo >> /etc/shadow.cl-new; } && echo "$N:*:20000:0:99999:7:::" >> /etc/shadow.cl-new && mv -f /etc/shadow.cl-new /etc/shadow; } 2>/dev/null; then
      rm -f /etc/shadow.cl-new 2>/dev/null; echo "sudo inutilisable dans l'image : entrée /etc/shadow de « $N » non écrite (PAM refuserait le compte)" >&2; exit 1
    fi
  fi
  SD=/etc/sudoers.d; SF=$SD/cl-user; ST=/etc/cl-user.sudoers.tmp
  mkdir -p "$SD" 2>/dev/null; rm -f "$SF" "$ST" 2>/dev/null
  if ! { ( umask 077; set -C; printf '%s ALL=(ALL) NOPASSWD: ALL\n' "$N" > "$ST" ) 2>/dev/null && chmod 0440 "$ST" && { ! command -v visudo >/dev/null 2>&1 || visudo -cf "$ST" >>"$L" 2>&1; } && mv -f "$ST" "$SF"; }; then
    rm -f "$ST" 2>/dev/null; echo "sudo inutilisable dans l'image : /etc/sudoers.d/cl-user non écrit ou refusé par visudo (voir /var/log/cl-install.log)" >&2; exit 1
  fi
  if ! SE=$($SP sudo -n true 2>&1); then SE=$(printf %s "$SE" | head -c 300 | tr -c '[:print:]' ' '); echo "sudo -n true : $SE" >> "$L"; echo "sudo inutilisable dans l'image : « sudo -n true » échoue pour l'uid $U : $SE (sudoers.d non inclus, écriture du journal d'audit refusée ? voir /var/log/cl-install.log)" >&2; exit 1; fi
fi
`

// UserEnvReceive : (#328) marque d'un conteneur lancé par le launcher — DISABLE_AUTOUPDATER=1 est posé par lui dans tout conteneur d'utilisateur (liste fermée de ses variables) : l'environnement du projet n'est alors pas dans
// les variables du processus mais déposé par le launcher (exec sous l'uid, stdin) dans $K/env, que les phases attendent. Hors launcher (tests de ce script) : variables du processus telles quelles.
const UserEnvReceive = `EF="$K/env"`

// UserEnvPhases : (#328, contrat §5 bis, étapes 4 bis et 4 ter) paquets du projet en ROOT, puis `setup` sous l'uid du traitement, avant « prêt ». Sauté quand un outil requis manque ($miss non vide).
//   - 4 bis : chaque mot de CL_PKGS est revalidé (même expression que core.ParsePackages, profil strict) — un mot refusé n'atteint jamais le gestionnaire (journal) ; préfixe résolu (yum, microdnf → dnf ; autre
//     gestionnaire ignoré) ; noms dédoublonnés ; déjà présents : rien ; une transaction puis paquet par paquet ; policy-rc.d (apt) retiré par trap ; dépôts de l'image seulement, aucune option libre ;
//     délai CL_TIMEOUT_PACKAGES pour l'ensemble. Échec : refus nommé, exit 1 (« prêt » non posé).
//   - 4 ter : CL_SETUP (base64) ligne par ligne sous l'uid (setpriv, environnement propre env -i, stdin fermé, sortie au journal), délais CL_TIMEOUT_SETUP_COMMAND par ligne et CL_TIMEOUT_SETUP au total (le groupe de
//     processus entier est arrêté), marqueur setup-<empreinte> (CL_SETUP + fichiers CL_WATCH) écrit sous l'uid : jamais rejoué pour la même empreinte.
//   - les variables CL_* du projet sont retirées de l'environnement avant la suite (jamais dans le pid1 final).
//
// Variables attendues : SP, K, L, U, G, miss, ph(), aptupd() et upd (UserToolsEssential), PM.
const userEnvPhasesHead = `num() { case "$1" in ''|*[!0-9]*) echo "$2" ;; *) echo "$1" ;; esac; }
# #437 : une étape = un shell. stext : texte regroupé d'un groupe de jetons (étapes jointes par un saut de ligne — identique à celui des versions d'avant pour des chaînes seules) ou, si CL_STEPS_V2=1 (au moins une étape objet), texte v2 (« cl.steps.v2 » puis <longueur en octets, wc -c>:<texte>).
stext() { s=""; f=1; set -f; for tk in $1; do tx=$(printf %s "${tk#*:}" | base64 -d 2>/dev/null); if [ "$CL_STEPS_V2" = 1 ]; then n=$(printf %s "$tx" | LC_ALL=C wc -c); n=$((n+0)); s="$s$n:$tx"; elif [ -n "$f" ]; then s=$tx; f=""; else s="$s
$tx"; fi; done; set +f; if [ "$CL_STEPS_V2" = 1 ] && [ -n "$s" ]; then s="cl.steps.v2$s"; fi; printf %s "$s"; }
STEPRUN='rm -f "$1" 2>/dev/null; if command -v bash >/dev/null 2>&1; then exec bash -e -c '\''trap "printf %s \"\$BASH_COMMAND\" > \"\$1\"" ERR; eval "$2"'\'' bash "$1" "$2"; fi; exec sh -e -c "$2"'
lmask() { if sed 's#://[^ ]*@#://***@#g' "$L" > "$L.new" 2>/dev/null && mv -f "$L.new" "$L"; then chmod 0644 "$L" 2>/dev/null; else rm -f "$L.new" 2>/dev/null; fi; } # masque les identifiants d'URL AVANT de rendre le journal lisible par l'uid (masquage en échec = reste en 0600)
if [ -z "$miss" ]; then
  chmod 0600 "$L" 2>/dev/null # le journal ne redevient lisible qu'après masquage (lmask), y compris sur échec
  # ── réception : l'environnement du projet est lu par le launcher (fichiers du volume, approbation scellée) puis déposé par un exec (stdin) — jamais dans l'argv ni le spec ──
  if [ "$DISABLE_AUTOUPDATER" = 1 ] && [ -z "${CL_PKGS+x}" ]; then
    rm -f "$EF" 2>/dev/null; ph env # le fichier d'un démarrage précédent est retiré AVANT d'annoncer la phase : le launcher dépose l'environnement frais après l'avoir vue
    while [ ! -f "$EF" ]; do sleep 1; done
    # lecture SANS exécution : NOM=valeur, noms de la liste fermée ; chaque valeur est revalidée plus bas (le fichier est écrit sous l'uid)
    while IFS= read -r envl; do
      v=${envl#*=}
      case "${envl%%=*}" in
        CL_PKGS) CL_PKGS=$v ;; CL_PKGS_COMMON) CL_PKGS_COMMON=$v ;; CL_SETUP) CL_SETUP=$v ;; CL_SETUP_COMMON) CL_SETUP_COMMON=$v ;; CL_STEPS_V2) CL_STEPS_V2=$v ;; CL_WATCH) CL_WATCH=$v ;; CL_ENV_FP) CL_ENV_FP=$v ;;
        CL_TIMEOUT_PACKAGES) CL_TIMEOUT_PACKAGES=$v ;; CL_TIMEOUT_SETUP_COMMAND) CL_TIMEOUT_SETUP_COMMAND=$v ;; CL_TIMEOUT_SETUP) CL_TIMEOUT_SETUP=$v ;;
      esac
    done < "$EF"
    rm -f "$EF" 2>/dev/null
    case "$CL_ENV_FP" in *[!0-9a-f]*) CL_ENV_FP="" ;; esac
  fi
  case "$CL_SETUP" in *[!A-Za-z0-9+/=:\ ]*) echo "setup en échec : environnement du projet invalide (CL_SETUP)" >&2; lmask; exit 1 ;; esac
  case "$CL_SETUP_COMMON" in *[!A-Za-z0-9+/=:\ ]*) echo "setup en échec : environnement commun invalide (CL_SETUP_COMMON)" >&2; lmask; exit 1 ;; esac
  TP=$(num "$CL_TIMEOUT_PACKAGES" 300); TSC=$(num "$CL_TIMEOUT_SETUP_COMMAND" 300); TS=$(num "$CL_TIMEOUT_SETUP" 900)
  # ── 4 bis : paquets, en root ──
  PRC="${CL_POLICY_RC_PATH:-/usr/sbin/policy-rc.d}"; cp=""
  # F4 : un policy-rc.d ORPHELIN du lanceur (SIGKILL, OOM : repère « # cl-boot ») bloquerait les services pour toute la vie du conteneur ; celui de l'image (sans repère) n'est jamais touché
  if [ -f "$PRC" ] && head -n 3 "$PRC" 2>/dev/null | grep -qx '# cl-boot'; then rm -f "$PRC" 2>/dev/null; fi
  case "$CL_STEPS_V2" in 1) ;; *) CL_STEPS_V2="" ;; esac; SLC=$(stext "$CL_SETUP_COMMON"); pdl=""; sdl="" # setup commun décodé (empreinte du groupe projet) ; budgets de temps communs aux deux groupes
`

// userEnvPkgsTpl : un groupe de paquets (@PKGS@ : variable, @PHPK@ : phase, @LABEL@ : libellé du journal).
const userEnvPkgsTpl = `  pk=""; np=0; seen=" "; unk=""; set -f
  for w in $@PKGS@; do
    p=""; n=$w
    case $w in *:*) p=${w%%:*}; n=${w#*:} ;; esac
    case $p in ''|apt|apk|dnf|zypper|yum|microdnf) ;; *) echo "paquet refusé (gestionnaire inconnu) : $w" >> "$L"; continue ;; esac
    case $p in yum|microdnf) p=dnf ;; esac
    case $n in *.deb|*.rpm|*.apk|*.DEB|*.RPM|*.APK) echo "paquet refusé (fichier de paquet, pas un nom) : $w" >> "$L"; continue ;; esac
    if ! printf %s "$n" | grep -Eq '^[A-Za-z0-9]([A-Za-z0-9+._-]{0,98}[A-Za-z0-9+])?$'; then echo "paquet refusé (nom invalide) : $w" >> "$L"; continue; fi
    case "$p" in
      '') ;;
      "$PM") ;;
      *) echo "paquet ignoré (autre gestionnaire que $PM) : $w" >> "$L"; continue ;;
    esac
    case "$seen" in *" $n "*) continue ;; esac
    seen="$seen$n "; np=$((np+1)); [ "$np" -le 64 ] || { echo "paquet refusé (plus de 64) : $w" >> "$L"; continue; }
    pk="$pk $n"
  done
  set +f
  if [ -n "$pk" ]; then
    ph @PHPK@; echo "-- @LABEL@ :$pk" >> "$L"
    todo=""
    aexact() { apt-cache pkgnames "$1" 2>/dev/null | grep -qxF -- "$1"; } # M1 : apt-get install lit un nom inconnu comme une EXPRESSION (« x.deb » = des centaines de paquets) : le nom doit exister À L'IDENTIQUE
    for n in $pk; do
      case "$PM" in
        apt) dpkg -s "$n" 2>/dev/null | grep -q '^Status: install ok installed' && continue ;;
        apk) if apk info -e "$n" >/dev/null 2>/dev/null; then continue; fi ;;
        dnf) if rpm -q "$n" >/dev/null 2>/dev/null; then continue; fi ;;
      esac
      if [ "$PM" = apt ] && command -v apt-cache >/dev/null 2>/dev/null; then
        if ! aexact "$n"; then
          aptupd ""
          if ! aexact "$n"; then echo "paquet inconnu des dépôts de l'image : $n (nom exact absent)" >> "$L"; unk="$unk $n"; continue; fi
        fi
      fi
      todo="$todo $n"
    done
    if [ -n "$unk" ]; then
      m="paquets introuvables dans les dépôts (nom exact) :$unk — voir le journal /var/log/cl-install.log ; corrige la liste (Mes paramètres › Conteneurs ou env.yaml du projet)"
      printf '%s\n' "$m" >> "$L"; lmask; printf '%s\n' "$m" >&2; exit 1
    fi
    if [ -n "$todo" ]; then
      prc=""
      if [ "$PM" = apt ] && [ ! -e "$PRC" ] && [ -d "$(dirname "$PRC")" ]; then
        if printf '#!/bin/sh\n# cl-boot\nexit 101\n' > "$PRC" 2>/dev/null && chmod 0755 "$PRC" 2>/dev/null; then prc=1; trap 'rm -f "$PRC"' EXIT; trap 'kill $cp 2>/dev/null; rm -f "$PRC"; exit 143' INT TERM; fi
      fi
      [ -n "$pdl" ] || pdl=$(( $(date +%s) + TP )) # timeouts.packages vaut pour les deux transactions réunies
      pt() { r=$(( pdl - $(date +%s) )); [ "$r" -gt 0 ] || return 124; if command -v timeout >/dev/null 2>&1; then echo "timeout $r"; else echo ""; fi; }
      bgrun() { "$@" >>"$L" 2>&1 </dev/null & cp=$!; wait $cp; } # en arrière-plan + wait : un SIGTERM interrompt l'attente (le trap tue l'enfant, retire policy-rc.d et sort)
      pm() { # $1 : préfixe de délai, $2... : paquets
        t=$1; shift
        case "$PM" in
          apt) bgrun env DEBIAN_FRONTEND=noninteractive $t apt-get $AO install -y -qq --no-install-recommends "$@" ;;
          apk) bgrun $t apk add --no-cache "$@" ;;
          dnf) bgrun $t dnf install -y -q "$@" ;;
          *) return 1 ;;
        esac
      }
      pgo() { t=$(pt) || return 124; pm "$t" "$@"; }
      ok=""
      if pgo $todo; then ok=1
      elif [ "$PM" = apt ] && [ "$upd" != 1 ]; then
        t=$(pt) && aptupd "$t" && pgo $todo && ok=1
      fi
      bad=""
      if [ -z "$ok" ]; then
        echo "-- transaction groupée en échec : paquet par paquet" >> "$L"
        for n in $todo; do pgo "$n" || bad="$bad $n"; done
      fi
      if [ "$prc" = 1 ]; then rm -f "$PRC"; trap - EXIT INT TERM; fi
      if [ -n "$bad" ]; then
        m="paquets non installés :$bad — voir le journal /var/log/cl-install.log ; corrige la liste (Mes paramètres › Conteneurs ou env.yaml du projet) ou rouvre le projet pour réessayer"
        printf '%s\n' "$m" >> "$L"; lmask; printf '%s\n' "$m" >&2; exit 1
      fi
    fi
  fi
`

// userEnvSetupTpl : un groupe de setup (#437 : une étape = un shell). @SETUP@ : variable des jetons (« <base64 libellé>:<base64 texte> », séparés par une espace), @HASH@ : calcul de l'empreinte H, @MARK@ : préfixe du marqueur,
// @RMGLOB@ : anciens marqueurs du groupe, @PHS@ : phase, @SLABEL@ : libellé du journal. Le script root ne lit le texte d'une étape que pour le passer en argument au shell de l'étape, sous l'uid (setpriv, env -i, stdin fermé) :
// bash -e -c si bash est dans le PATH (piège ERR : la commande en échec est écrite dans $K/stepfail), sinon sh -e -c.
const userEnvSetupTpl = `  if [ -n "$@SETUP@" ]; then
    SL=$(stext "$@SETUP@")
@HASH@    if ! $SP test -f "$K/@MARK@-$H"; then
      n=0; set -f; for tk in $@SETUP@; do n=$((n+1)); done; set +f; i=0; [ -n "$sdl" ] || sdl=$(( $(date +%s) + TS )) # timeouts.setup vaut pour les deux groupes réunis
      HM=/space/.claude/home; SF="$K/stepfail"; rc=0
      echo "== @SLABEL@ : $n étape(s)" >> "$L"
      set -f
      for tk in $@SETUP@; do
        i=$((i+1)); lab=$(printf %s "${tk%%:*}" | base64 -d 2>/dev/null | tr -d '\000-\037'); [ -n "$lab" ] || lab="étape $i"
        txt=$(printf %s "${tk#*:}" | base64 -d 2>/dev/null); ph "@PHS@ $i/$n"
        printf '%s\n' "-- @PHS@ $i/$n : $lab" >> "$L"; printf '%s\n' "$txt" | sed 's/^/    /' >> "$L"
        r=$(( sdl - $(date +%s) )); tshow=$r
        if [ "$r" -le 0 ]; then rc=124; tshow=$TS; break; fi
        [ "$r" -gt "$TSC" ] && r=$TSC; tshow=$r
        T=""; if command -v timeout >/dev/null 2>/dev/null; then T="timeout -k 5 $r"; fi
        $T $SP env -i HOME="$HM" CLAUDE_CONFIG_DIR=/space/.claude XDG_CONFIG_HOME="$HM/.config" LANG=C.UTF-8 PATH="$HM/.local/bin:$PATH" sh -c "$STEPRUN" sh "$SF" "$txt" </dev/null >>"$L" 2>&1; rc=$?
        if [ "$rc" != 0 ]; then break; fi
      done
      set +f
      if [ "${rc:-0}" != 0 ]; then
        fc=$($SP head -c 300 "$SF" 2>/dev/null | tr -d '\000-\037'); $SP rm -f "$SF" 2>/dev/null
        if [ "$rc" = 124 ]; then m="setup en échec : $lab — délai de $tshow s dépassé (code 124) — voir le journal /var/log/cl-install.log ; le projet est conservé arrêté ; corrige le setup ou rouvre pour réessayer"
        elif [ -n "$fc" ]; then m="setup en échec : $lab — $fc (code $rc) — voir le journal /var/log/cl-install.log ; le projet est conservé arrêté ; corrige le setup ou rouvre pour réessayer"
        else m="setup en échec : $lab (code $rc) — voir le journal /var/log/cl-install.log ; le projet est conservé arrêté ; corrige le setup ou rouvre pour réessayer"; fi
        printf '%s\n' "$m" >> "$L"; lmask; printf '%s\n' "$m" >&2; exit 1
      fi
      $SP sh -c 'rm -f "$1"/@RMGLOB@; : > "$2"' sh "$K" "$K/@MARK@-$H" 2>/dev/null
    fi
  fi
`

const userEnvPhasesTail = `  lmask
  if [ -n "$CL_ENV_FP" ]; then $SP sh -c 'printf %s "$1" > "$2"' sh "$CL_ENV_FP" "$K/env-fp" 2>/dev/null; fi
fi
unset CL_PKGS CL_PKGS_COMMON CL_ENV_FP CL_SETUP CL_SETUP_COMMON CL_STEPS_V2 CL_WATCH CL_TIMEOUT_PACKAGES CL_TIMEOUT_SETUP CL_TIMEOUT_SETUP_COMMAND
`

// UserEnvPhases : les deux groupes, dans l'ordre du contrat — paquets communs (root), setup commun (uid), paquets du projet (root), setup du projet (uid). Un groupe vide est sauté (aucune phase écrite).
var UserEnvPhases = userEnvPhasesHead +
	userEnvGroup(userEnvPkgsTpl, map[string]string{"@PKGS@": "CL_PKGS_COMMON", "@PHPK@": "pkgs-common", "@LABEL@": "paquets communs"}) +
	userEnvGroup(userEnvSetupTpl, map[string]string{
		"@SETUP@": "CL_SETUP_COMMON", "@MARK@": "setup-common", "@RMGLOB@": "setup-common-*", "@PHS@": "setup-common", "@SLABEL@": "setup commun",
		"@HASH@": "    H=$(printf %s \"$SL\" | cksum | cut -d' ' -f1,2 | tr ' ' -)\n"}) +
	userEnvGroup(userEnvPkgsTpl, map[string]string{"@PKGS@": "CL_PKGS", "@PHPK@": "packages", "@LABEL@": "paquets du projet"}) +
	userEnvGroup(userEnvSetupTpl, map[string]string{
		"@SETUP@": "CL_SETUP", "@MARK@": "setup", "@RMGLOB@": "setup-[0-9]*", "@PHS@": "setup", "@SLABEL@": "setup",
		"@HASH@": `    H=$(printf %s "$SLC$SL" | cksum | cut -d' ' -f1,2 | tr ' ' -)
    wh=""; oldifs=$IFS; IFS=:; set -f
    for w in $CL_WATCH; do [ -n "$w" ] && wh="$wh $(cd "${PWD:-/}" 2>/dev/null && $SP sh -c 'cat -- "$1" 2>/dev/null; echo "-$?"' sh "$w" | cksum | cut -d' ' -f1)"; done
    IFS=$oldifs; set +f
    H="$H$(printf %s "$wh" | cksum | cut -d' ' -f1)"
`}) +
	userEnvPhasesTail

func userEnvGroup(tpl string, r map[string]string) string {
	for k, v := range r {
		tpl = strings.ReplaceAll(tpl, k, v)
	}
	return tpl
}
