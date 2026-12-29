package core

import (
	"bufio"
	"bytes"
	"context"
	"regexp"
	"strings"
)

// Liste à coches de l'ouverture (#466, contrat user-backends.md §5 bis « Liste à coches ») :
//   - DisplayPackages : la liste AFFICHABLE d'un groupe de paquets — le même filtrage que l'étape 4 bis du script de démarrage (userEnvPkgsTpl), jamais lue dans le conteneur ;
//   - la sonde : UN exec par tour, sous l'uid, script CONSTANT du launcher + noms déjà revalidés en arguments positionnels (jamais interpolés), qui dit quels paquets sont installés.
//
// Ni le script de démarrage ni cl.boot ne changent.

// displayPkgName : même expression que le script (étape 4 bis) et que ParsePackages (profil strict).
var displayPkgName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9+._-]{0,98}[A-Za-z0-9+])?$`)

// maxDisplayPkgs : paquets au plus par groupe (plafond du script).
const maxDisplayPkgs = 64

// DisplayPackages : noms des paquets d'un groupe que le script de démarrage va réellement traiter, dans l'ordre. Miroir de l'étape 4 bis : préfixe résolu (yum / microdnf → dnf), préfixe inconnu refusé, fichier de
// paquet (.deb / .rpm / .apk) refusé, nom revalidé, entrée d'un AUTRE gestionnaire que pm ignorée, noms dédoublonnés, 64 au plus. Les entrées refusées ou ignorées sont MASQUÉES (P2) : ni affichées, ni comptées, ni sondées.
// pm : gestionnaire de l'image (« apt », « apk », « dnf », « none » ; vide = pas encore connu : toute entrée d'un gestionnaire courant est gardée, seul « zypper » — jamais celui d'une image — est masqué).
func DisplayPackages(entries []string, pm string) []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range entries {
		p, n := "", w
		if i := strings.IndexByte(w, ':'); i >= 0 {
			p, n = w[:i], w[i+1:]
		}
		switch p {
		case "", "apt", "apk", "dnf", "zypper", "yum", "microdnf":
		default:
			continue
		}
		if p == "yum" || p == "microdnf" {
			p = "dnf"
		}
		if hasPkgFileSuffix(n) || !displayPkgName.MatchString(n) {
			continue
		}
		switch {
		case p == "":
		case p == "zypper":
			continue
		case pm == "":
		case p != pm:
			continue
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		if len(out) >= maxDisplayPkgs {
			continue
		}
		out = append(out, n)
	}
	return out
}

// hasPkgFileSuffix : « *.deb|*.rpm|*.apk|*.DEB|*.RPM|*.APK » du script (les deux casses, pas les mélanges).
func hasPkgFileSuffix(n string) bool {
	for _, s := range []string{".deb", ".rpm", ".apk", ".DEB", ".RPM", ".APK"} {
		if strings.HasSuffix(n, s) {
			return true
		}
	}
	return false
}

// pkgProbeScript : script CONSTANT de la sonde, exécuté sous l'uid (jamais root) par « sh -c <script> cl-probe <noms…> ». Les noms n'arrivent que comme arguments positionnels, jamais dans le texte du script.
// Détection du gestionnaire comme le démarrage (apt-get → apt, apk, dnf) ; sortie « pm <apt|apk|dnf|none> » puis « <nom> <0|1> » par nom. apt : état dpkg EXACTEMENT « install ok installed » (un paquet seulement
// « unpacked » ou « half-configured » reste en cours) ; apk : « apk info -e » ; dnf : « rpm -q ».
const pkgProbeScript = `PM=none
if command -v apt-get >/dev/null 2>&1; then PM=apt; elif command -v apk >/dev/null 2>&1; then PM=apk; elif command -v dnf >/dev/null 2>&1; then PM=dnf; fi
echo "pm $PM"
for n in "$@"; do
  r=0
  case "$PM" in
    apt) s=$(dpkg-query -W -f='${Status}' "$n" 2>/dev/null); [ "$s" = "install ok installed" ] && r=1 ;;
    apk) apk info -e "$n" >/dev/null 2>&1 && r=1 ;;
    dnf) rpm -q "$n" >/dev/null 2>&1 && r=1 ;;
  esac
  echo "$n $r"
done
`

// probeMaxOut : sortie de la sonde bornée (8 Kio).
const probeMaxOut = 8 << 10

// probeResult : réponse d'une sonde — gestionnaire annoncé et paquets installés.
type probeResult struct {
	PM        string
	Installed map[string]bool
}

// parseProbe : lit la sortie de la sonde. Borné (8 Kio) ; seules les lignes « pm <apt|apk|dnf|none> » et « <nom envoyé> <0|1> » comptent — toute autre ligne, ou le nom d'un paquet non envoyé, est ignorée.
func parseProbe(out []byte, sent []string) probeResult {
	if len(out) > probeMaxOut {
		out = out[:probeMaxOut]
	}
	ask := map[string]bool{}
	for _, n := range sent {
		ask[n] = true
	}
	res := probeResult{Installed: map[string]bool{}}
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 512), 1024)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) != 2 {
			continue
		}
		if f[0] == "pm" {
			switch f[1] {
			case "apt", "apk", "dnf", "none":
				res.PM = f[1]
			}
			continue
		}
		if ask[f[0]] && (f[1] == "0" || f[1] == "1") {
			res.Installed[f[0]] = f[1] == "1"
		}
	}
	return res
}

// probePackages : une sonde dans le conteneur, sous l'uid. Les noms sont REVALIDÉS ici (jamais un nom qui ne passe pas displayPkgName n'atteint l'argv). Un exec en échec rend ok faux : aucun état ne change, ce n'est
// jamais une erreur de l'ouverture.
func (e Engine) probePackages(ctx context.Context, obj string, names []string) (probeResult, bool) {
	var safe []string
	for _, n := range names {
		if displayPkgName.MatchString(n) && !hasPkgFileSuffix(n) {
			safe = append(safe, n)
		}
	}
	argv := append([]string{"sh", "-c", pkgProbeScript, "cl-probe"}, safe...)
	b, err := readBounded(e.newCmdCtx(ctx, userReadTimeout, e.ExecArgv(obj, false, false, argv...)), probeMaxOut)
	if err != nil && len(b) == 0 {
		return probeResult{}, false
	}
	r := parseProbe(b, safe)
	return r, r.PM != ""
}
