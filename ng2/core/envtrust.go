package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

// ── Approbation de l'environnement d'un projet cloné (#215, contracts/desktop-dispatch.md) ──
//
// Un dépôt cloné n'est pas de confiance : son .claude-launcher/env.yaml et env-template.yaml (image, paquets, setup,
// on_start, mounts…) ne sont jamais appliqués sans accord. Le registre trust.json vit dans le dossier de config du
// launcher — JAMAIS dans le projet, qu'un dépôt pourrait fournir : un marqueur posé par le dépôt est sans effet.
// L'empreinte (sha) approuvée est comparée à chaque ouverture : si env.yaml / env-template.yaml a changé depuis
// l'approbation (accepted, ignored ou none), la question revient (état pending), sans afficher de différences. Les
// écritures du launcher lui-même (F2, réglages) mettent l'empreinte à jour. Un registre illisible échoue FERMÉ.

// TrustState : état d'approbation. TrustTrusted = pas d'entrée (projets existants, vide, template).
type TrustState string

const (
	TrustTrusted  TrustState = "trusted"
	TrustPending  TrustState = "pending"
	TrustAccepted TrustState = "accepted"
	TrustIgnored  TrustState = "ignored"
	TrustNone     TrustState = "none" // projet cloné sans fichier d'environnement : un env.yaml qui apparaît ensuite → pending
)

// ErrEnvNotApproved : l'environnement du dépôt cloné n'est pas approuvé (jamais approuvé, changé depuis, ou registre
// illisible).
var ErrEnvNotApproved = errors.New("environnement du dépôt cloné non approuvé : ouvrir le projet pour l'examiner")

// ErrEnvChanged : l'environnement a changé depuis l'approbation (errors.Is ErrEnvNotApproved).
var ErrEnvChanged = fmt.Errorf("%w — l'environnement du dépôt a changé depuis l'approbation", ErrEnvNotApproved)

// ErrTrustBroken : trust.json présent mais illisible — jamais réécrit, tout projet portant un environnement est refusé.
// Le message dit comment s'en sortir (trustBrokenError) ; errors.Is(err, ErrTrustBroken) et ErrEnvNotApproved.
var ErrTrustBroken = errors.New("registre d'approbation illisible")

type trustBrokenError struct{}

func (trustBrokenError) Error() string {
	return fmt.Sprintf("registre d'approbation illisible (%s) : supprimez-le pour repartir de zéro", "trust.json")
}

func (trustBrokenError) Is(t error) bool { return t == ErrTrustBroken || t == ErrEnvNotApproved }

// TrustEntry : une ligne du registre.
type TrustEntry struct {
	State  TrustState `json:"state"`
	SHA    string     `json:"sha,omitempty"`
	Source string     `json:"source,omitempty"` // URL clonée
	Image  string     `json:"image,omitempty"`  // socle choisi à la création (gardé par « Ouvrir sans »)
	At     string     `json:"at,omitempty"`
}

// ── Approbation scellée du chemin natif (v8, contrat §1.3) ─────────────────────────────────────────
//
// Plus de registre commun : l'approbation d'un dépôt est un trust.json SCELLÉ (HMAC, clé de l'identité du poste : users/local-admin/vault/approval.key)
// rangé DANS le projet (<projet>/.claude-launcher/trust.json, même format que usertrust.go). Échec FERMÉ : un projet qui porte un environnement
// (env.yaml, env-template.yaml) sans sceau valide pour SES fichiers actuels est « pending » — jamais approuvé par défaut, jamais lu par LoadEnv.

const sealedTrustRel = ".claude-launcher/trust.json"

func sealedTrustPath(proj string) string {
	return filepath.Join(proj, filepath.FromSlash(sealedTrustRel))
}

// sealedDirSafe : <projet>/.claude-launcher est un vrai dossier (jamais un lien symbolique du dépôt vers un autre emplacement) et trust.json, s'il existe, un
// fichier ordinaire — lecture ET écriture du sceau (Lstat).
func sealedDirSafe(proj string) error {
	d := filepath.Join(proj, ".claude-launcher")
	st, err := os.Lstat(d)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !st.IsDir() { // lien symbolique ou fichier : refusé
		return errors.New("« .claude-launcher » du projet n'est pas un dossier ordinaire (lien symbolique ?) : sceau refusé")
	}
	if fst, ferr := os.Lstat(sealedTrustPath(proj)); ferr == nil && !fst.Mode().IsRegular() {
		return errors.New("trust.json du projet n'est pas un fichier ordinaire : sceau refusé")
	}
	return nil
}

// sealProject : le projet dans le HMAC — un sceau copié dans un autre projet ne vaut rien.
func sealProject(proj string) string { return RemotePath(proj) }

// trustLockTarget : verrou du sceau d'un projet, rangé dans le dossier de config du launcher (jamais dans le dépôt).
func trustLockTarget(proj string) string {
	h := sha256.Sum256([]byte(sealProject(proj)))
	return filepath.Join(Ng2ConfigDir(), "trust-locks", hex.EncodeToString(h[:8]))
}

// envFileBytes : fichiers d'environnement PRÉSENTS du projet (nom → contenu).
// Le JSON fait foi ; le YAML n'est lu (nom « env.yaml ») que tant qu'il n'est pas converti : le nom du fichier lu entre dans l'empreinte (#408).
func envFileBytes(proj string) map[string][]byte {
	out := map[string][]byte{}
	for _, f := range []string{EnvPath(proj), envTemplatePath(proj)} {
		j, y := confPaths(f)
		if b, err := os.ReadFile(j); err == nil {
			out[filepath.Base(j)] = b
		} else if b, err := os.ReadFile(y); err == nil {
			out[filepath.Base(y)] = b
		}
	}
	return out
}

// trustHeld : verrous de sceau tenus par CE processus (par projet) — une conversion d'environnement n'en reprend pas un (verrou non réentrant).
var trustHeld sync.Map

func withTrustLock(proj string, fn func() error) error {
	return WithFileLock(trustLockTarget(proj), func() error {
		n, _ := trustHeld.LoadOrStore(proj, new(atomic.Int32))
		c := n.(*atomic.Int32)
		c.Add(1)
		defer c.Add(-1)
		return fn()
	})
}

func trustHeldHere(proj string) bool {
	n, ok := trustHeld.Load(proj)
	return ok && n.(*atomic.Int32).Load() > 0
}

// projectOfEnvConf : le projet dont c'est un fichier d'environnement (env.json / env-template.json de .claude-launcher).
func projectOfEnvConf(jp string) (string, bool) {
	b := filepath.Base(jp)
	d := filepath.Dir(jp)
	if (b == "env.json" || b == "env-template.json") && filepath.Base(d) == ".claude-launcher" {
		return filepath.Dir(d), true
	}
	return "", false
}

// ConvertProjectEnv : conversion des fichiers d'environnement du projet (YAML → JSON) sous le verrou du sceau, UNE fois pour les deux fichiers : un environnement approuvé (sceau valide pour le YAML au moment de
// la conversion) le reste — le sceau est recalculé pour le JSON produit ; en attente ou refusé, il le reste. Une conversion n'approuve jamais rien (#408, contrat §5). Rend vrai si le JSON de `want` existe.
func ConvertProjectEnv(proj string) {
	convertProjectEnv(proj, "")
}

func convertProjectEnv(proj, want string) bool {
	yamlOnly := false
	for _, f := range []string{EnvPath(proj), envTemplatePath(proj)} {
		j, y := confPaths(f)
		if _, err := os.Stat(j); err != nil {
			if _, yerr := os.Stat(y); yerr == nil {
				yamlOnly = true
			}
		}
	}
	if !yamlOnly || trustHeldHere(proj) {
		return false
	}
	_ = withTrustLock(proj, func() error {
		before := envFileBytes(proj)
		decision, _ := sealedDecisionFor(proj, before)
		image := ""
		if decision == TrustIgnored {
			raw, _ := os.ReadFile(sealedTrustPath(proj))
			image = sealedImage(raw)
		}
		changed := false
		for _, f := range []struct{ path, name string }{{envTemplatePath(proj), envTemplateFile}, {EnvPath(proj), envFile}} {
			j, y := confPaths(f.path)
			if _, err := os.Stat(j); err == nil {
				continue
			}
			yb, err := os.ReadFile(y)
			if err != nil {
				continue
			}
			name := f.name
			want, had := before[filepath.Base(y)]
			if !had {
				continue // apparu après la décision : jamais converti sous elle
			}
			_ = yb
			if ok, _ := convertConf(j, y, want, func(b []byte) error { _, e := parseEnvFile(b, name); return e }, want); ok {
				changed = true
			}
		}
		if changed && decision != "" {
			// les fichiers sont relus UNE fois : le contrôle et le sceau portent sur ces octets. Un fichier converti doit être équivalent à celui de la décision, un non converti identique ; sinon rien n'est scellé (échec fermé : « pending »)
			after := envFileBytes(proj)
			ok := len(after) == len(before)
			for bn, bb := range before {
				jn := strings.TrimSuffix(bn, ".yaml") + ".json"
				switch {
				case after[jn] != nil:
					ok = ok && confEquivalent(bb, after[jn])
				default:
					ok = ok && bytes.Equal(after[bn], bb)
				}
			}
			if ok {
				if err := sealDecision(proj, after, decision, image); err == nil {
					confAudit("env.trust.converted", EnvPath(proj), false)
				}
			}
		}
		return nil
	})
	if want == "" {
		return false
	}
	_, err := os.Stat(want)
	return err == nil
}

// nativeApprovalKey : clé d'approbation de l'identité du poste ; create faux : jamais créée par une lecture (sans clé, rien n'a pu être scellé).
func nativeApprovalKey(create bool) ([]byte, bool) {
	sp := StationIdentity()
	if !create {
		b, err := vaultReadFile(sp.VaultDir(), filepath.Join(sp.VaultDir(), approvalKeyFile))
		return b, err == nil && len(b) == 32
	}
	k, err := sp.ApprovalKey()
	return k, err == nil
}

// sealIgnoredTag : étiquette de la décision « ignoré » dans le sceau (champ backend du HMAC, vide pour « approuvé ») : un sceau ne peut pas être converti d'une décision à l'autre.
const sealIgnoredTag = "\x00ignored"

// sealedDecisionFor : décision que le sceau du projet porte POUR files (lus UNE fois par l'appelant) : TrustAccepted, TrustIgnored ou "" (absent, forgé, périmé). sealed : un trust.json existe.
func sealedDecisionFor(proj string, files map[string][]byte) (decision TrustState, sealed bool) {
	if sealedDirSafe(proj) != nil {
		return "", false
	}
	raw, err := os.ReadFile(sealedTrustPath(proj))
	if err != nil {
		return "", false
	}
	key, ok := nativeApprovalKey(false)
	if !ok {
		return "", true
	}
	id := StationIdentity().ID
	switch {
	case VerifyTrust(key, id, "", sealProject(proj), files, raw):
		return TrustAccepted, true
	case VerifyTrust(key, id, sealIgnoredTag+sealedImage(raw), sealProject(proj), files, raw):
		return TrustIgnored, true
	}
	return "", true
}

// sealedImage : socle porté par un sceau « ignoré » ("" si absent) ; la valeur n'est digne de foi qu'APRÈS vérification du HMAC (elle y est incluse).
func sealedImage(raw []byte) string {
	var t struct {
		Image string `json:"image"`
	}
	if json.Unmarshal(raw, &t) != nil || len(t.Image) > 255 {
		return ""
	}
	return t.Image
}

// imageHintPath : socle choisi à la création, noté tant que la décision n'est pas prise (rangée dans la config du launcher, jamais dans le dépôt ; indication AFFICHÉE à l'utilisateur, jamais une autorisation : il n'est repris par
// « ignorer » que scellé dans la décision).
func imageHintPath(proj string) string {
	h := sha256.Sum256([]byte(sealProject(proj)))
	return filepath.Join(Ng2ConfigDir(), "trust-hints", hex.EncodeToString(h[:8]))
}

func readImageHint(proj string) string {
	if st, err := os.Lstat(imageHintPath(proj)); err != nil || !st.Mode().IsRegular() || st.Size() > 255 {
		return ""
	}
	b, _ := os.ReadFile(imageHintPath(proj))
	img := strings.TrimSpace(string(b))
	if img == "" || strings.ContainsAny(img, " \t\r\n\x00") {
		return ""
	}
	return img
}

func writeImageHint(proj, image string) error {
	if image == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(imageHintPath(proj)), 0o755); err != nil {
		return err
	}
	return WriteFileAtomic(imageHintPath(proj), []byte(image+"\n"), 0o644)
}

// sealApproval : scelle files (les octets approuvés, jamais relus du disque), sous le verrou du projet.
func sealApproval(proj string, files map[string][]byte) error {
	return sealDecision(proj, files, TrustAccepted, "")
}

// sealDecision : scelle files avec la décision (TrustAccepted ou TrustIgnored — « ignoré » : socle seul, l'environnement n'est jamais appliqué).
func sealDecision(proj string, files map[string][]byte, decision TrustState, image string) error {
	if err := sealedDirSafe(proj); err != nil {
		return err
	}
	key, ok := nativeApprovalKey(true)
	if !ok {
		return errors.New("clé d'approbation indisponible")
	}
	tag := ""
	if decision == TrustIgnored {
		tag = sealIgnoredTag + image
	}
	b, err := BuildTrust(key, StationIdentity().ID, tag, sealProject(proj), files)
	if err != nil {
		return err
	}
	if decision == TrustIgnored && image != "" { // le socle voyage dans le sceau (couvert par le HMAC via l'étiquette)
		var t trustJSON
		if err := json.Unmarshal(b, &t); err != nil {
			return err
		}
		t.Image = image
		if b, err = json.Marshal(t); err != nil {
			return err
		}
	}
	p := sealedTrustPath(proj)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if err := sealedDirSafe(proj); err != nil { // recontrôle après création
		return err
	}
	return WriteFileAtomic(p, b, 0o600)
}

// rawEntry : approuvé = sceau valide ; un environnement sans sceau valide est « pending » (échec fermé) ; sans environnement : pas d'entrée (rien à approuver).
func rawEntry(proj string) (e TrustEntry, ok, broken bool) {
	if !HasEnv(proj) {
		return TrustEntry{}, false, false
	}
	dec, sealed := sealedDecisionFor(proj, envFileBytes(proj))
	switch {
	case dec == TrustAccepted:
		return TrustEntry{State: TrustAccepted, SHA: EnvFilesSHA(proj)}, true, false
	case dec == TrustIgnored: // décision « socle seul » scellée : persistante tant que l'environnement ne change pas (moins de droits, jamais plus)
		raw, _ := os.ReadFile(sealedTrustPath(proj))
		return TrustEntry{State: TrustIgnored, SHA: EnvFilesSHA(proj), Image: sealedImage(raw)}, true, false
	case sealed: // un sceau existe mais ne vaut plus pour ces fichiers (changés depuis l'approbation, ou forgé) : la question revient « changé »
		return TrustEntry{State: TrustAccepted, SHA: "périmé"}, true, false
	}
	return TrustEntry{State: TrustPending, SHA: EnvFilesSHA(proj), Image: readImageHint(proj)}, true, false
}

// effectiveTrust : entrée et état EFFECTIF — pending aussi quand l'empreinte approuvée ne correspond plus aux
// fichiers (changed) ou que le registre est illisible (broken).
func effectiveTrust(proj string) (e TrustEntry, st TrustState, changed, broken bool) {
	e, ok, broken := rawEntry(proj)
	if !ok {
		return e, TrustTrusted, false, broken
	}
	switch e.State {
	case TrustAccepted, TrustIgnored, TrustNone:
		if e.SHA != EnvFilesSHA(proj) {
			return e, TrustPending, true, false
		}
		return e, e.State, false, false
	}
	return e, TrustPending, false, broken
}

func envTrustEntry(proj string) (TrustEntry, bool) {
	e, ok, _ := rawEntry(proj)
	return e, ok
}

// EnvTrustEntry : entrée du registre pour le projet (absent : de confiance).
func EnvTrustEntry(proj string) (TrustEntry, bool) { return envTrustEntry(proj) }

// EnvTrust : état d'approbation EFFECTIF du projet (TrustTrusted : pas d'entrée ; pending aussi si les fichiers ont
// changé depuis l'approbation, ou si le registre est illisible).
func EnvTrust(proj string) TrustState {
	_, st, _, _ := effectiveTrust(proj)
	return st
}

// setTrust : « accepted » scelle les fichiers actuels ; tout autre état (ou nil) retire le sceau (le projet redevient pending s'il porte un environnement).
func setTrust(proj string, e *TrustEntry) error {
	return withTrustLock(proj, func() error {
		if e != nil && e.State == TrustAccepted {
			return sealApproval(proj, envFileBytes(proj))
		}
		if e != nil && e.State == TrustIgnored {
			return sealDecision(proj, envFileBytes(proj), TrustIgnored, e.Image)
		}
		if e != nil && e.Image != "" {
			if err := writeImageHint(proj, e.Image); err != nil {
				return err
			}
		}
		if err := sealedDirSafe(proj); err != nil {
			return err
		}
		if err := os.Remove(sealedTrustPath(proj)); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	})
}

// withTrustRefresh : exécute write (écriture de env.yaml PAR LE LAUNCHER : F2, réglages), qui rend les OCTETS qu'il vient
// d'écrire (nil : rien écrit). Sous le verrou du registre : l'empreinte des fichiers est recalculée JUSTE AVANT write et
// ne suit l'écriture que si elle égale celle de l'entrée (sinon les fichiers avaient déjà été changés par le dépôt :
// aucun scellement, le projet reste à redemander). L'empreinte scellée est celle des octets écrits (en mémoire, jamais
// relue du disque : un remplacement entre l'écriture et la lecture ne peut pas être béni) ; pour un projet ignoré, le
// socle gardé est l'image de ces octets.
func withTrustRefresh(proj string, write func() ([]byte, error)) error {
	ConvertProjectEnv(proj) // avant le verrou : un YAML seul est converti (sceau suivi), l'écriture porte alors sur le JSON (#408)
	return withTrustLock(proj, func() error {
		// les octets sont lus UNE fois, avant l'écriture : le sceau vérifié et le sceau posé portent sur CES octets (jamais un fichier relu après coup que le dépôt aurait changé)
		before := envFileBytes(proj)
		decision, _ := sealedDecisionFor(proj, before)
		image := ""
		if decision == TrustIgnored {
			raw, _ := os.ReadFile(sealedTrustPath(proj))
			image = sealedImage(raw)
		}
		was := decision != "" || len(before) == 0 // sans environnement : le launcher crée le sien
		if decision == "" {
			decision = TrustAccepted
		}
		written, err := write()
		if err != nil || !was || written == nil {
			return err
		}
		files := map[string][]byte{"env.json": written}
		for _, tn := range []string{"env-template.json", "env-template.yaml"} {
			if t, ok := before[tn]; ok {
				files[tn] = t // celui d'avant l'écriture : s'il a changé depuis, le sceau ne vaut plus pour le disque → pending
				break
			}
		}
		prevB := before["env.json"]
		if prevB == nil {
			prevB = before["env.yaml"]
		}
		if decision == TrustIgnored {
			// « ignoré » = socle seul : l'image du DÉPÔT n'y entre jamais. Le socle ne change que si l'écriture du launcher a CHANGÉ l'image (choix explicite de l'utilisateur dans F2) ;
			// une écriture qui laisse l'image du dépôt telle quelle garde le socle du sceau.
			prev, _ := parseEnvFile(prevB, "env.json")
			if sp, perr := parseEnvFile(written, "env.json"); perr == nil && sp.Image != "" && sp.Image != prev.Image {
				image = sp.Image
			}
		}
		return sealDecision(proj, files, decision, image)
	})
}

// shaOfEnvFiles : SHA-256 du contenu de env-template.json puis env.json (absent = vide) — noms JSON.
func shaOfEnvFiles(tpl, env []byte) string {
	return shaOfEnvMap(map[string][]byte{"env-template.json": tpl, "env.json": env})
}

// shaOfEnvMap : empreinte des fichiers LUS (JSON, ou YAML tant qu'il n'est pas converti) ; le nom du fichier entre dans l'empreinte (#408).
func shaOfEnvMap(files map[string][]byte) string {
	name := func(base string) string {
		if _, ok := files[base+".json"]; ok {
			return base + ".json"
		}
		if _, ok := files[base+".yaml"]; ok {
			return base + ".yaml"
		}
		return base + ".json"
	}
	tn, en := name("env-template"), name("env")
	h := sha256.New()
	h.Write([]byte(tn + "\n"))
	h.Write(files[tn])
	h.Write([]byte("\n" + en + "\n"))
	h.Write(files[en])
	return hex.EncodeToString(h.Sum(nil))
}

// EnvFilesSHA : empreinte des fichiers d'environnement actuels du projet.
func EnvFilesSHA(proj string) string {
	return shaOfEnvMap(envFileBytes(proj))
}

// RegisterClone : AVANT le clonage — l'entrée pending du projet (un clone interrompu ne devient jamais de confiance).
// Retirée par l'undo de la création si elle échoue (CreateProjectDir).
func RegisterClone(proj, source, image string) error {
	return setTrust(proj, &TrustEntry{State: TrustPending, SHA: EnvFilesSHA(proj), Source: source, Image: image,
		At: time.Now().UTC().Format(time.RFC3339)})
}

// MarkEnvPending : fin d'un clonage réussi — l'entrée du projet cloné est écrite : « pending » si le dépôt porte
// env.yaml ou env-template.yaml (rend vrai), sinon « none » (aucun environnement ; un env.yaml qui apparaît ensuite
// → pending). source = URL, image = socle choisi.
func MarkEnvPending(proj, source, image string) (bool, error) {
	e := TrustEntry{State: TrustNone, SHA: EnvFilesSHA(proj), Source: source, Image: image, At: time.Now().UTC().Format(time.RFC3339)}
	if HasEnv(proj) {
		e.State = TrustPending
	}
	return e.State == TrustPending, setTrust(proj, &e)
}

// ReviewEnvTrust : « Revoir » — remet à pending l'entrée d'un projet cloné (la question revient à la prochaine ouverture).
func ReviewEnvTrust(proj string) error {
	e, ok, broken := rawEntry(proj)
	if broken {
		return trustBrokenError{}
	}
	if !ok {
		return errors.New("projet de confiance : rien à revoir")
	}
	e.State, e.SHA, e.At = TrustPending, EnvFilesSHA(proj), time.Now().UTC().Format(time.RFC3339)
	return setTrust(proj, &e)
}

// ── Question posée à l'utilisateur ────────────────────────────────────────

// EnvTrustMount : montage demandé par le dépôt.
type EnvTrustMount struct {
	Path string `json:"path"`
	RO   bool   `json:"ro"`
}

// EnvTrustSpec : ce que le dépôt demande, lu des fichiers bruts.
type EnvTrustSpec struct {
	Image            string          `json:"image"`
	Packages         []string        `json:"packages"`
	PackagesWarnings []string        `json:"packagesWarnings"` // avertissements de l'analyse (obsolète, découpage)
	Timeouts         map[string]int  `json:"timeouts"`         // délais du démarrage fusionnés (clés présentes)
	Setup            []Step          `json:"setup"`
	OnStart          []Step          `json:"onStart"`
	Watch            []string        `json:"watch"`
	Mounts           []EnvTrustMount `json:"mounts"`
	Local            []string        `json:"local"`
	Prefer           string          `json:"prefer"`
	Env              []EnvTrustVar   `json:"env"` // variables du projet (env:, #285) : montrées à l'approbation, nom, valeur et origine
}

// EnvTrustVar : une variable de env: dans le résumé d'approbation. Refused : la raison si elle sera refusée (réservée, sensible, ressemble à un secret) — la valeur d'un
// secret reconnu n'est jamais renvoyée.
type EnvTrustVar struct {
	Name    string `json:"name"`
	Value   string `json:"value,omitempty"`
	From    string `json:"from"` // « projet » ou « template »
	Refused string `json:"refused,omitempty"`
}

// EnvTrustVars : variables env: du projet et du template avec leur origine (le projet l'emporte), triées ; valeurs tronquées, jamais celle d'un secret reconnu.
func EnvTrustVars(project, template EnvSpec) []EnvTrustVar {
	from := map[string]string{}
	val := map[string]string{}
	for k, v := range template.Env {
		from[k], val[k] = "template", v
	}
	for k, v := range project.Env {
		from[k], val[k] = "projet", v
	}
	names := make([]string, 0, len(from))
	for k := range from {
		names = append(names, k)
	}
	sort.Strings(names)
	out := []EnvTrustVar{}
	for _, k := range names {
		tv := EnvTrustVar{Name: nameForMsg(k), From: from[k]}
		if msgs := CheckProjectEnvVars(map[string]string{k: val[k]}, true); len(msgs) > 0 {
			tv.Refused = msgs[0]
		}
		if !SecretLooking(val[k]) {
			v := val[k]
			if r := []rune(v); len(r) > 200 {
				v = string(r[:200]) + "…"
			}
			tv.Value = v
		}
		out = append(out, tv)
	}
	return out
}

// EnvTrustRisk : nombre de commandes exécutées (setup + on_start) et de montages hors du projet.
type EnvTrustRisk struct {
	Exec       int `json:"exec"`
	HostMounts int `json:"hostMounts"`
	Packages   int `json:"packages"` // paquets installés (forme unique)
	Watch      int `json:"watch"`
	Local      int `json:"local"`
	Env        int `json:"env"` // variables d'environnement du projet (env:) : visibles à l'approbation, jamais « 0 commande » en silence
	// Scripts : scripts DU DÉPÔT que setup / on_start appellent (chemins relatifs, ./x, *.sh…) — leur version courante est
	// exécutée, elle n'est pas couverte par l'approbation (seuls env.yaml / env-template.yaml le sont)
	Scripts []string `json:"scripts"`
}

// EnvTrustInfo : charge utile d'envTrustInfo et de l'évènement envTrust. Les textes sont rendus TELS QUELS : l'interface
// les échappe (jamais interprétés en HTML ni en séquences de terminal).
type EnvTrustInfo struct {
	Path        string            `json:"path"`
	State       TrustState        `json:"state"`
	ScriptNote  string            `json:"scriptNote,omitempty"` // message si Risk.Scripts n'est pas vide
	Broken      string            `json:"broken,omitempty"`     // registre illisible : message de reprise (restaurer .bak ou supprimer)
	Changed     bool              `json:"changed"`              // la question revient : les fichiers ont changé depuis l'approbation (aucune différence affichée)
	Source      string            `json:"source"`
	SHA         string            `json:"sha"`
	ChosenImage string            `json:"chosenImage"`
	Spec        EnvTrustSpec      `json:"spec"`
	Files       map[string]string `json:"files"`
	Risk        EnvTrustRisk      `json:"risk"`
}

const trustFileMax = 64 * 1024

func readLimited(p string) string {
	j, y := confPaths(p)
	b, err := os.ReadFile(j)
	if err != nil { // le JSON fait foi ; le YAML se lit tant qu'il n'est pas converti
		if b, err = os.ReadFile(y); err != nil {
			return ""
		}
	}
	if len(b) > trustFileMax {
		b = append(b[:trustFileMax], []byte("\n… (tronqué)")...)
	}
	return string(b)
}

// EnvTrustInfoFor : la question pour proj (entrée du registre, fichiers bruts, spécification, risque).
func EnvTrustInfoFor(proj string) (EnvTrustInfo, error) {
	ent, st, changed, broken := effectiveTrust(proj)
	if st != TrustPending {
		return EnvTrustInfo{}, errors.New("aucune approbation en attente")
	}
	info := EnvTrustInfo{Path: proj, State: TrustPending, Changed: changed, Source: ent.Source, SHA: EnvFilesSHA(proj), ChosenImage: ent.Image,
		Files: map[string]string{
			"env.json":          readLimited(EnvPath(proj)),
			"env-template.json": readLimited(envTemplatePath(proj)),
		}}
	if broken {
		info.Broken = trustBrokenError{}.Error()
	}
	info.Risk.Scripts = []string{}
	info.Spec = EnvTrustSpec{Packages: []string{}, PackagesWarnings: []string{}, Timeouts: map[string]int{}, Setup: []Step{}, OnStart: []Step{},
		Watch: []string{}, Mounts: []EnvTrustMount{}, Local: []string{}, Env: []EnvTrustVar{}}
	if e, err := loadEnvRawNoConvert(proj); err == nil || e.Image != "" || len(e.Setup) > 0 || len(e.Mounts) > 0 {
		nz := func(l []string) []string {
			if l == nil {
				return []string{}
			}
			return l
		}
		info.Spec.Image, info.Spec.Packages, info.Spec.Setup, info.Spec.OnStart = e.Image, nz(e.Packages), nzSteps(e.Setup), nzSteps(e.OnStart)
		info.Spec.Watch, info.Spec.Local, info.Spec.Prefer = nz(e.Watch), nz(e.Local), e.Prefer
		info.Spec.PackagesWarnings, info.Spec.Timeouts = append([]string{}, e.PackageWarnings()...), e.Timeouts
		if info.Spec.Timeouts == nil {
			info.Spec.Timeouts = map[string]int{}
		}
		rp := RemotePath(proj)
		for _, m := range e.Mounts {
			ro := m.RO == nil || *m.RO
			info.Spec.Mounts = append(info.Spec.Mounts, EnvTrustMount{Path: m.Path, RO: ro})
			if !pathWithin(filepath.ToSlash(filepath.Clean(m.Path)), rp) {
				info.Risk.HostMounts++
			}
		}
		info.Risk.Exec = len(e.Setup) + len(e.OnStart)
		info.Risk.Packages = len(e.Packages)
		info.Risk.Watch, info.Risk.Local = len(e.Watch), len(e.Local)
		pe, _ := parseEnvFile([]byte(readLimited(EnvPath(proj))), envFile)
		te, _ := parseEnvFile([]byte(readLimited(envTemplatePath(proj))), envTemplateFile)
		info.Spec.Env = EnvTrustVars(pe, te)
		info.Risk.Env = len(info.Spec.Env)
		info.Risk.Scripts = repoScripts(append(StepTexts(e.Setup), StepTexts(e.OnStart)...))
		if len(info.Risk.Scripts) > 0 {
			info.ScriptNote = ScriptNote
		}
	}
	return info, nil
}

// AnswerEnvTrust : réponse à la question. choice : accept (accepted, définitif), ignore (ignored : socle choisi seul),
// cancel (rien n'est écrit). sha : celui d'EnvTrustInfoFor ; fichier modifié pendant la question → retry.
func AnswerEnvTrust(proj, choice, sha string) (retry bool, err error) {
	_, st, _, broken := effectiveTrust(proj)
	if broken {
		return false, trustBrokenError{}
	}
	if st != TrustPending {
		return false, errors.New("aucune approbation en attente")
	}
	switch choice {
	case "cancel":
		return false, nil
	case "accept", "ignore":
	default:
		return false, errors.New("choix inconnu : " + choice)
	}
	// fichiers lus UNE fois sous le verrou : le sha vérifié et les octets scellés sont les mêmes (un git pull entre les deux ne peut pas être béni)
	retryNeeded := false
	err = withTrustLock(proj, func() error {
		files := envFileBytes(proj)
		if shaOfEnvMap(files) != sha {
			retryNeeded = true
			return errors.New("l'environnement a encore changé")
		}
		if choice == "accept" {
			return sealApproval(proj, files)
		}
		return sealDecision(proj, files, TrustIgnored, readImageHint(proj)) // « ignorer » : décision PERSISTANTE scellée (socle seul, l'environnement n'est jamais appliqué)
	})
	return retryNeeded, err
}

// invisibleRune : caractères invisibles ou de réorganisation bidirectionnelle (« Trojan Source ») : zéro largeur,
// marques et surcharges directionnelles, isolats, marque de lettre arabe, BOM.
func invisibleRune(r rune) bool {
	switch {
	case r >= 0x200B && r <= 0x200F, r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069:
		return true
	}
	return r == 0x061C || r == 0xFEFF
}

// SafeTerminalText : texte du dépôt rendu sans séquence de terminal ni caractère de contrôle (ESC, C0, C1, DEL) : les
// retours à la ligne et tabulations sont gardés, le reste devient « · ». À utiliser avant tout affichage en terminal.
func SafeTerminalText(s string) string {
	var b []rune
	for _, r := range s {
		switch {
		case r == '\n' || r == '\t':
			b = append(b, r)
		case r == '\r':
			b = append(b, '\n')
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) || invisibleRune(r):
			b = append(b, '·')
		default:
			b = append(b, r)
		}
	}
	return string(b)
}

// EnvContainerProject : le projet tourne (ou va tourner) en conteneur : affecté à un backend à moteur.
func EnvContainerProject(proj string) bool {
	if !Assigned(proj) {
		return false
	}
	_, ok := EngineOf(ProjectBackend(proj))
	return ok
}

// ScriptNote : avertissement affiché quand setup / on_start appellent un script du dépôt.
const ScriptNote = "ce script n'est pas couvert par l'approbation : sa version courante sera exécutée"

var scriptExts = []string{".sh", ".bash", ".zsh", ".py", ".rb", ".pl", ".js", ".mjs", ".ps1", ".bat", ".cmd", ".mk"}

// repoScripts : références à des scripts du dépôt dans des commandes (setup / on_start) — jetons de chemin relatif
// (« ./x », « ../x », « scripts/x ») ou d'extension de script (.sh, .py…) ; ni URL, ni option, ni chemin absolu ou « ~ » ;
// sans doublon, triés. Heuristique : elle signale, elle ne prouve rien.
func repoScripts(cmds []string) []string {
	seen := map[string]bool{}
	out := []string{} // jamais nil : « scripts »: [] et non null
	for _, c := range cmds {
		for _, tok := range strings.FieldsFunc(c, func(r rune) bool {
			return unicode.IsSpace(r) || strings.ContainsRune(";&|()<>`'\"=,", r)
		}) {
			if isScriptToken(tok) && !seen[tok] {
				seen[tok] = true
				out = append(out, tok)
			}
		}
	}
	sort.Strings(out)
	return out
}

func isScriptToken(t string) bool {
	switch {
	case t == "" || strings.HasPrefix(t, "-") || strings.Contains(t, "://") || strings.HasPrefix(t, "/") ||
		strings.HasPrefix(t, "~") || strings.HasPrefix(t, "$"):
		return false
	case strings.HasPrefix(t, "./") || strings.HasPrefix(t, "../"):
		return true
	}
	low := strings.ToLower(t)
	for _, e := range scriptExts {
		if strings.HasSuffix(low, e) {
			return true
		}
	}
	return strings.Contains(t, "/")
}

// MoveTrustEntry : l'approbation SUIT le projet (réserve de la revue LOT-1.2) : le sceau est lié au chemin du projet, un simple déplacement l'invaliderait. Le dossier est déjà à
// `to` (étape dir faite ; pour un retour, `to` est l'ancien chemin). Sous le verrou du projet : les octets d'environnement sont lus UNE fois à `to`, le sceau n'est relié que s'il VAUT
// pour `from` avec ces octets (un sceau absent reste absent, un sceau forgé ou périmé n'est jamais réparé), puis scellé pour `to` avec CES mêmes octets (jamais une relecture).
func MoveTrustEntry(from, to string) (moved bool, err error) {
	err = withTrustLock(to, func() error {
		if sealedDirSafe(to) != nil {
			return nil // dossier du sceau douteux : rien n'est relié, le projet reste « pending » (échec fermé)
		}
		files := envFileBytes(to)
		raw, rerr := os.ReadFile(sealedTrustPath(to))
		if len(files) == 0 || rerr != nil {
			return nil
		}
		key, ok := nativeApprovalKey(false)
		if !ok {
			return nil
		}
		decision, image := TrustState(""), ""
		switch {
		case VerifyTrust(key, StationIdentity().ID, "", sealProject(from), files, raw):
			decision = TrustAccepted
		case VerifyTrust(key, StationIdentity().ID, sealIgnoredTag+sealedImage(raw), sealProject(from), files, raw):
			decision, image = TrustIgnored, sealedImage(raw)
		default:
			return nil
		}
		if err := sealDecision(to, files, decision, image); err != nil {
			return err
		}
		moved = true
		return nil
	})
	return moved, err
}

// sealedApprovedFor : le sceau du projet vaut pour files comme APPROBATION. sealed : un trust.json existe (valide ou non).
func sealedApprovedFor(proj string, files map[string][]byte) (approved, sealed bool) {
	d, sealed := sealedDecisionFor(proj, files)
	return d == TrustAccepted, sealed
}
