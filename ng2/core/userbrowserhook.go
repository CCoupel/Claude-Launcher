package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Hook SessionStart du navigateur dans le conteneur d'un utilisateur (#284, parité avec l'admin) : sans lui, claude ne voit jamais CL_BROWSER_HINT (où lire les
// fichiers du projet dans Chrome). Fusion IDEMPOTENTE dans /space/.claude/settings.json : le reste du fichier est conservé, un fichier illisible n'est jamais
// écrasé (refus nommé), écriture atomique 0600 sans lien (safeWrite). Le hook n'affiche que CL_BROWSER_HINT : aucune valeur secrète, jamais le jeton.

const (
	userSettingsPath     = UserClaudeDir + "/settings.json"
	maxUserSettingsBytes = 64 << 10
)

// userSettingsReadScript : $1 = fichier. Première ligne : L (lien), X (ni fichier ordinaire ni absent), N (absent) ou F (suivie du contenu, 64 Kio + 1 au plus).
const userSettingsReadScript = `if [ -L "$1" ]; then echo L; elif [ -f "$1" ]; then echo F; head -c 65537 -- "$1"; elif [ -d "$1" ]; then echo X; else echo N; fi`

func (e Engine) readUserSettings(obj string) (cur []byte, err error) {
	out, xerr := e.execOut(obj, userReadTimeout, maxUserSettingsBytes+64, nil, "sh", "-c", userSettingsReadScript, "sh", userSettingsPath)
	if xerr != nil && !errors.Is(xerr, ErrOutputTooLarge) {
		return nil, errors.New("settings.json de claude illisible (conteneur injoignable)")
	}
	head, body, _ := strings.Cut(string(out), "\n")
	switch head {
	case "N":
		return nil, nil
	case "F":
		if len(body) > maxUserSettingsBytes {
			return nil, errors.New("settings.json de claude trop gros")
		}
		return []byte(body), nil
	}
	return nil, errors.New("settings.json de claude est un lien ou n'est pas un fichier ordinaire")
}

var errSettingsChanged = errors.New("settings.json modifié pendant la fusion")

// writeSettingsIf : écrit content si le fichier a toujours l'empreinte lue (vide : absent), sous verrou ; errSettingsChanged sinon.
func (e Engine) writeSettingsIf(obj string, content []byte, want string) error {
	c := e.newCmd(userCmdTimeout, e.ExecArgv(obj, false, false, "sh", "-c", userSettingsWriteSrc, "sh", fmt.Sprint(maxUserSettingsBytes), userSettingsPath, want))
	c.Stdin = bytes.NewReader(content)
	eb := &cappedBuf{max: 1 << 10}
	c.Stdout, c.Stderr = eb, eb
	err := c.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &ee) && ee.ExitCode() == 4:
		return errors.New("écriture refusée : un lien symbolique se trouve dans le chemin du dossier")
	case errors.As(err, &ee) && ee.ExitCode() == 5:
		return errors.New("écriture refusée : la cible est un lien ou n'est pas un fichier ordinaire")
	case errors.As(err, &ee) && ee.ExitCode() == 6:
		return errSettingsChanged
	case errors.As(err, &ee) && ee.ExitCode() == 7:
		return errors.New("settings.json de claude verrouillé par une autre ouverture")
	}
	return errors.New("écriture impossible dans ton stockage")
}

// editUserBrowserHook (hook navigateur + teammateMode=tmux, #433) : lecture, fusion, écriture CONDITIONNELLE (verrou et empreinte du contenu lu) ; si une autre ouverture ou claude l'a modifié entre-temps,
// relecture et nouvelle fusion (3 essais) — jamais une mise à jour perdue.
func (e Engine) editUserBrowserHook(obj string, remove bool) error {
	for try := 0; try < 3; try++ {
		cur, err := e.readUserSettings(obj)
		if err != nil {
			return err
		}
		out, changed, err := editLauncherSettings(cur, remove)
		if err != nil {
			return errors.New("settings.json de claude illisible (JSON invalide) : laissé tel quel")
		}
		if !changed {
			return nil
		}
		want := ""
		if cur != nil {
			sum := sha256.Sum256(cur)
			want = hex.EncodeToString(sum[:])
		}
		if err := e.writeSettingsIf(obj, out, want); !errors.Is(err, errSettingsChanged) {
			return err
		}
	}
	return errors.New("settings.json de claude modifié en continu : réessaie à la prochaine ouverture")
}

// InstallUserBrowserHook : pose (ou met à jour) le hook dans le conteneur obj. Une note nommée si impossible ; la session s'ouvre toujours.
func (e Engine) InstallUserBrowserHook(obj string) (notes []string) {
	if err := e.editUserBrowserHook(obj, false); err != nil {
		return []string{"réglages de claude illisibles dans ton stockage : consigne du navigateur non installée (" + ScrubMessage(err.Error()) + ")"}
	}
	return nil
}

// RemoveUserBrowserHook : retire le hook du launcher (les autres hooks et réglages restent).
func (e Engine) RemoveUserBrowserHook(obj string) error { return e.editUserBrowserHook(obj, true) }

// userSettingsWriteScript : écriture du settings.json SOUS VERROU (mkdir atomique) et seulement si le contenu actuel est celui qui a été lu : $1 = taille maximale,
// $2 = chemin, $3 = empreinte sha256 attendue ("" : fichier absent). Sortie 6 : le fichier a changé entre-temps (relire et refusionner) ; 7 : verrou non obtenu.
// Mêmes garanties que safeWrite (aucun lien, fichier temporaire du dossier puis rename).
const userSettingsWriteSrc = `t="$2"; d=${t%/*}; want="$3"
[ -n "$d" ] || exit 2
[ ! -L "$d" ] || exit 4
mkdir -p -- "$d" || exit 2
[ "$(realpath -- "$d")" = "$d" ] || exit 4
if [ -L "$t" ] || [ -d "$t" ] || [ -p "$t" ] || [ -S "$t" ] || [ -b "$t" ] || [ -c "$t" ]; then exit 5; fi
l="$d/.cl-settings.lock"; n=0
while ! mkdir "$l" 2>/dev/null; do
  n=$((n+1)); [ "$n" -gt 25 ] && exit 7
  if [ -d "$l" ] && [ -n "$(find "$l" -maxdepth 0 -mmin +1 2>/dev/null)" ]; then rmdir "$l" 2>/dev/null; fi
  sleep 0.2 2>/dev/null || sleep 1
done
tmp=""
trap 'rmdir "$l" 2>/dev/null; [ -z "$tmp" ] || rm -f -- "$tmp"' EXIT
if command -v sha256sum >/dev/null 2>&1; then
  if [ -f "$t" ]; then cur=$(sha256sum < "$t" | cut -d' ' -f1); else cur=""; fi
  [ "$cur" = "$want" ] || exit 6
fi
tmp=$(mktemp -- "$d/.cl-tmp.XXXXXX") || exit 2
head -qc "$1" | tee -- "$tmp" >/dev/null
mv -f -- "$tmp" "$t" && tmp=""`
