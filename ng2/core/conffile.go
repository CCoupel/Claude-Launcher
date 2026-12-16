package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gopkg.in/yaml.v3"
)

// Configuration en JSON, repli YAML (v8.2.0, #408 ; contracts/config-json.md). Les fichiers de configuration du launcher, des identités et des projets s'écrivent en JSON ; un YAML
// existant est converti à sa première lecture (le YAML est alors déplacé en <nom>.yaml.back_<date>) ou, si la conversion est impossible, lu en mémoire.
// Le JSON étant un sous-ensemble du YAML, les analyseurs et validateurs existants (yaml.v3) lisent les deux formats : la validation est identique, quel que soit le format.
// Les chemins « logiques » du code (BackendsPath(), EnvPath()…) restent ceux du YAML ; ConfActualPath donne le fichier réel.

// ConfSource : d'où vient le contenu rendu par ReadConf.
type ConfSource string

const (
	ConfJSON         ConfSource = "json"          // <nom>.json lu (il fait foi)
	ConfConverted    ConfSource = "converted"     // YAML converti pendant cette lecture ; le JSON est lu
	ConfYAMLFallback ConfSource = "yaml-fallback" // conversion impossible : YAML lu en mémoire (comportement d'avant)
	ConfAbsent       ConfSource = "absent"        // ni l'un ni l'autre
)

// confLockStale : un verrou de conversion plus ancien est périmé et repris.
const confLockStale = 30 * time.Second

// ConfAuditHook : évènements d'audit des conversions (config.converted, config.convert.failed, config.yaml.ignored) — fichier logique et identité, jamais de contenu. Posé par la liaison ; nil sinon.
var (
	ConfAuditHook      func(event, file, identity string)
	confAuditMu        sync.RWMutex
	confOnce           sync.Map // « évènement|fichier » déjà consigné depuis le démarrage
	confTestNow        = time.Now
	confPreConvertHook func(yamlPath string) // point d'injection des tests : appelé sous verrou, avant la relecture du YAML
	confConvertHook    func(yamlPath string) // point d'injection des tests : appelé entre l'écriture du JSON et le déplacement du YAML
)

// SetConfAuditHook : pose le rappel d'audit (sous verrou : des lectures de fond d'un serveur précédent peuvent encore l'appeler).
func SetConfAuditHook(fn func(event, file, identity string)) {
	confAuditMu.Lock()
	ConfAuditHook = fn
	confAuditMu.Unlock()
}

// confAuditUser : évènement d'un fichier d'un projet d'utilisateur — identité (uid) et nom LOGIQUE du projet (catégorie/nom), jamais un chemin du conteneur ni un contenu.
func confAuditUser(event, uid, cat, name, base string) {
	confAuditMu.RLock()
	h := ConfAuditHook
	confAuditMu.RUnlock()
	if h != nil {
		h(event, cat+"/"+name+" : "+base+".yaml", uid)
	}
}

// confOnceMax : plafond des entrées retenues (au-delà, plus rien n'est mémorisé : un évènement peut alors se répéter, la mémoire reste bornée).
const confOnceMax = 1024

var confOnceN atomic.Int32

// confSeen : vrai si l'évènement a déjà été consigné depuis le démarrage.
func confSeen(key string) bool {
	if _, ok := confOnce.Load(key); ok {
		return true
	}
	if confOnceN.Load() >= confOnceMax {
		return false
	}
	if _, dup := confOnce.LoadOrStore(key, true); dup {
		return true
	}
	confOnceN.Add(1)
	return false
}

// confWarnOnce : avertissement au journal du launcher une seule fois par clé et par démarrage (une lecture répétée du même fichier ne le répète pas).
func confWarnOnce(key, msg string, attrs ...any) {
	if confSeen("warn|" + key) {
		return
	}
	slog.Warn(msg, attrs...)
}

func confAudit(event, path string, once bool) {
	file, ident := confLogical(path)
	if once {
		if confSeen(event + "|" + path) {
			return
		}
	}
	confAuditMu.RLock()
	h := ConfAuditHook
	confAuditMu.RUnlock()
	if h != nil {
		h(event, file, ident)
	}
}

// confLogical : nom logique du fichier (« backends.yaml », « env.yaml »…) et identité (« github-<id> » sous users/<id>/), sans chemin complet.
func confLogical(path string) (file, identity string) {
	base := filepath.Base(path)
	file = strings.TrimSuffix(base, ".json")
	if file == base {
		file = strings.TrimSuffix(base, ".yaml")
	}
	file += ".yaml"
	dir := filepath.Dir(path)
	if filepath.Dir(dir) == filepath.Clean(UsersDir()) {
		identity = filepath.Base(dir)
	}
	return file, identity
}

// confPaths : chemins JSON et YAML d'un fichier de configuration, que l'appelant ait donné l'un ou l'autre.
func confPaths(path string) (jsonPath, yamlPath string) {
	switch {
	case strings.HasSuffix(path, ".json"):
		return path, strings.TrimSuffix(path, ".json") + ".yaml"
	case strings.HasSuffix(path, ".yaml"):
		return strings.TrimSuffix(path, ".yaml") + ".json", path
	}
	return path + ".json", path + ".yaml"
}

// ConfJSONPath : le fichier JSON d'un fichier de configuration (là où le launcher écrit).
func ConfJSONPath(path string) string { j, _ := confPaths(path); return j }

// ConfActualPath : le fichier réellement lu — le JSON s'il existe, sinon le YAML s'il existe, sinon le JSON (où une écriture créerait le fichier).
func ConfActualPath(path string) string {
	j, y := confPaths(path)
	if _, err := os.Stat(j); err == nil {
		return j
	}
	if _, err := os.Stat(y); err == nil {
		return y
	}
	return j
}

// ConfExists : le fichier de configuration existe, en JSON ou en YAML.
func ConfExists(path string) bool {
	j, y := confPaths(path)
	for _, p := range []string{j, y} {
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// ReadConfBytes : ReadConf sans validateur, avec la sémantique d'erreur de os.ReadFile (fichier absent : erreur qui satisfait os.IsNotExist).
func ReadConfBytes(path string) ([]byte, error) {
	b, src, err := ReadConf(path, nil)
	if err != nil {
		return nil, err
	}
	if src == ConfAbsent {
		_, y := confPaths(path)
		return nil, &fs.PathError{Op: "open", Path: y, Err: fs.ErrNotExist}
	}
	return b, nil
}

// ReadConf : contenu du fichier de configuration (contrat §2). JSON présent : lu, un YAML à côté est ignoré. Sinon YAML : converti puis JSON lu ; conversion impossible : YAML rendu tel quel
// (repli). validate (peut être nil) : validation actuelle du fichier — un YAML qui ne la passe pas n'est jamais converti (l'erreur reste celle d'aujourd'hui, levée par l'analyseur de l'appelant).
// Aucune erreur bloquante sur un système de fichiers en lecture seule : repli en mémoire.
func ReadConf(path string, validate func([]byte) error) ([]byte, ConfSource, error) {
	jp, yp := confPaths(path)
	if b, err := os.ReadFile(jp); err == nil {
		if _, yerr := os.Stat(yp); yerr == nil {
			confAudit("config.yaml.ignored", jp, true) // discret : une fois par démarrage et par fichier, jamais montré
		}
		return b, ConfJSON, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, ConfAbsent, err
	}
	yb, err := os.ReadFile(yp)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ConfAbsent, nil
	}
	if err != nil {
		return nil, ConfAbsent, err
	}
	var converted bool
	if proj, ok := projectOfEnvConf(jp); ok {
		converted = convertProjectEnv(proj, jp) // environnement de projet : conversion sous le sceau (#215)
	} else {
		converted, _ = convertConf(jp, yp, yb, validate)
	}
	if converted {
		if b, rerr := os.ReadFile(jp); rerr == nil {
			return b, ConfConverted, nil
		}
	}
	// repli : un autre processus a pu convertir entre-temps (verrou pris par lui)
	if b, rerr := os.ReadFile(jp); rerr == nil {
		return b, ConfJSON, nil
	}
	return yb, ConfYAMLFallback, nil
}

// EnsureConverted : la lecture qui déclenche la conversion (ouverture de l'éditeur, avant une écriture). Rend le chemin du JSON (où écrire).
func EnsureConverted(path string, validate func([]byte) error) string {
	_, _, _ = ReadConf(path, validate)
	return ConfJSONPath(path)
}

// confLock : verrou de conversion <json>.lock créé en exclusif (pid, hôte, date). Un verrou de plus de 30 s est repris. Pas d'attente : ok faux si pris par un autre (ou si le dossier n'est pas
// inscriptible).
func confLock(jp string) (release func(), ok bool) {
	lp := jp + ".lock"
	for try := 0; try < 2; try++ {
		f, err := os.OpenFile(lp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			host, _ := os.Hostname()
			fmt.Fprintf(f, "%d %s %s\n", os.Getpid(), host, confTestNow().UTC().Format(time.RFC3339))
			_ = f.Close()
			return func() { _ = os.Remove(lp) }, true
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, false
		}
		st, serr := os.Stat(lp)
		if serr != nil {
			continue // disparu entre-temps
		}
		if confTestNow().Sub(st.ModTime()) <= confLockStale {
			return nil, false
		}
		// périmé : repris par un renommage (un seul gagnant) ; si le fichier déplacé s'avère frais (un autre processus a repris le verrou entre-temps), il est remis en place (lien exclusif)
		moved := lp + ".stale-" + strconv.Itoa(os.Getpid()) + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
		if os.Rename(lp, moved) != nil {
			continue // un autre l'a pris
		}
		if mst, merr := os.Stat(moved); merr == nil && confTestNow().Sub(mst.ModTime()) <= confLockStale {
			_ = os.Link(moved, lp)
			_ = os.Remove(moved)
			return nil, false
		}
		_ = os.Remove(moved)
	}
	return nil, false
}

// confBackupName : <yaml>.back_<AAAAMMJJ>, puis -2, -3… — jamais un nom existant.
func confBackupName(yp string) string {
	day := confTestNow().Format("20060102")
	name := yp + ".back_" + day
	for n := 2; ; n++ {
		if _, err := os.Lstat(name); errors.Is(err, fs.ErrNotExist) {
			return name
		}
		name = yp + ".back_" + day + "-" + strconv.Itoa(n)
	}
}

// convertConf : conversion YAML → JSON (contrat §3.1). converted vrai : le JSON est écrit et vérifié (le YAML est déplacé, ou — déplacement impossible — il coexiste et le JSON fait foi). Tout échec laisse
// le YAML intact. Jamais appelée si le JSON existe.
func convertConf(jp, yp string, yb []byte, validate func([]byte) error, expect ...[]byte) (converted bool, err error) {
	release, ok := confLock(jp)
	if !ok {
		return false, errors.New("verrou de conversion pris ou dossier non inscriptible")
	}
	defer release()
	if _, serr := os.Stat(jp); serr == nil { // un autre processus a converti entre-temps
		return true, nil
	}
	if h := confPreConvertHook; h != nil {
		h(yp)
	}
	if fresh, rerr := os.ReadFile(yp); rerr == nil { // relecture sous verrou
		if len(expect) > 0 && !bytes.Equal(fresh, expect[0]) {
			return false, errors.New("le YAML a changé depuis la décision d'approbation : rien n'est converti") // échec fermé (#215)
		}
		yb = fresh
	} else {
		return false, rerr
	}
	if validate != nil {
		if verr := validate(yb); verr != nil {
			return false, verr // YAML invalide : rien n'est écrit, l'erreur reste celle de l'analyseur de l'appelant
		}
	}
	jb, jerr := ConfToJSON(yb)
	if jerr != nil {
		confAudit("config.convert.failed", yp, true)
		confWarnOnce("conv|"+yp, "configuration : conversion en JSON impossible, YAML lu en mémoire", "fichier", filepath.Base(yp), "err", confErrNoValue(jerr))
		return false, jerr
	}
	mode := os.FileMode(0o600)
	if st, serr := os.Stat(yp); serr == nil {
		mode = st.Mode().Perm()
	}
	if werr := WriteFileAtomic(jp, jb, mode); werr != nil {
		if !confSeen("write|" + yp) {
			slog.Warn("configuration : écriture du JSON impossible, YAML lu en mémoire (conversion retentée au prochain démarrage)", "fichier", filepath.Base(yp), "err", ScrubMessage(werr.Error()))
		}
		return false, werr
	}
	rb, rerr := os.ReadFile(jp)
	if rerr != nil || !confEquivalent(yb, rb) { // vérification de l'étape 4 : même configuration effective, sinon le JSON est retiré et le YAML gardé
		_ = os.Remove(jp)
		confAudit("config.convert.failed", yp, false)
		slog.Error("configuration : le JSON converti ne donne pas la même configuration, YAML conservé", "fichier", filepath.Base(yp))
		return false, errors.New("équivalence non vérifiée")
	}
	legacySave(jp, yb, rb) // octets d'origine gardés pour l'empreinte du bootstrap
	if h := confConvertHook; h != nil {
		h(yp)
	}
	if cur, cerr := os.ReadFile(yp); cerr != nil || !bytes.Equal(cur, yb) { // le YAML a changé depuis : il n'est pas déplacé (le JSON fait foi)
		slog.Warn("configuration : YAML modifié pendant la conversion, non déplacé", "fichier", filepath.Base(yp))
	} else if mverr := os.Rename(yp, confBackupName(yp)); mverr != nil { // JSON et YAML coexistent : le JSON fait foi
		slog.Warn("configuration : YAML converti mais non déplacé (le JSON fait foi)", "fichier", filepath.Base(yp), "err", ScrubMessage(mverr.Error()))
	}
	confAudit("config.converted", yp, false)
	return true, nil
}

// confEquivalent : les deux contenus donnent la même configuration effective (valeurs, pas commentaires ni ordre).
func confEquivalent(a, b []byte) bool {
	va, ea := confValue(a)
	vb, eb := confValue(b)
	return ea == nil && eb == nil && reflect.DeepEqual(va, vb)
}

func confValue(content []byte) (any, error) {
	var doc yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader(content))
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return map[string]any{}, nil
		}
		return nil, err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); err == nil {
		return nil, errors.New("plusieurs documents YAML")
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		return map[string]any{}, nil
	}
	v, err := nodeValue(doc.Content[0], 0, "")
	if v == nil && err == nil {
		return map[string]any{}, nil // fichier vide ou « null » : même chose que {}
	}
	return v, err
}

const confMaxDepth = 64

// confMaxJSON : taille maximale du JSON produit (des alias imbriqués peuvent s'étendre de façon exponentielle).
const confMaxJSON = 8 << 20

// confNoConv : valeur YAML qui ne se convertit pas fidèlement en JSON — la conversion est refusée (le YAML reste la source). Le message donne le chemin de la clé, la ligne et la CATÉGORIE : jamais la valeur (elle peut
// être un secret : PIN, mot de passe…) — dans l'éditeur, le journal, l'audit et migrate --check.
func confNoConv(n *yaml.Node, path, why string) error {
	return &confNoConvError{Line: n.Line, Path: path, Why: why}
}

type confNoConvError struct {
	Line int
	Path string
	Why  string
}

func (e *confNoConvError) Error() string {
	where := ""
	if e.Path != "" {
		where = " à « " + e.Path + " »"
	}
	return fmt.Sprintf("valeur YAML non convertible en JSON : %s%s (ligne %d) — mets-la entre guillemets ou réécris-la", e.Why, where, e.Line)
}

// confErrNoValue : texte d'une erreur de conversion SANS valeur du fichier (les erreurs d'analyse YAML autres que « non convertible » ne sont pas reprises).
func confErrNoValue(err error) string {
	var nc *confNoConvError
	if errors.As(err, &nc) {
		return nc.Error()
	}
	if m := reYAMLLine.FindStringSubmatch(err.Error()); m != nil {
		return "syntaxe YAML invalide (ligne " + m[1] + ")"
	}
	return "syntaxe YAML invalide"
}

var reYAMLLine = regexp.MustCompile(`line (\d+)`)

// confSub : chemin d'une clé ou d'un indice sous le chemin parent.
func confSub(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// confConvertProblems : un texte qui ne se convertirait pas fidèlement en JSON est signalé À LA VALIDATION (éditeur, enregistrement), avec sa ligne — jamais un échec muet à l'écriture.
func confConvertProblems(content []byte) []ConfigProblem {
	if len(bytes.TrimSpace(content)) == 0 {
		return nil
	}
	var nc *confNoConvError
	if _, err := ConfToJSON(content); err != nil && errors.As(err, &nc) {
		return []ConfigProblem{{Line: nc.Line, Severity: SevError, Message: nc.Error()}}
	}
	return nil
}

// confNum : un nombre YAML gardé par son TEXTE source. yaml.v3 décode un scalaire numérique dans un champ texte (env: {GO_VERSION: 1.20}) par ce texte : la conversion ne doit jamais le changer (1.20 → 1.2, 0x1F → 31…),
// ni l'équivalence l'ignorer (#408, audit M1). Émis tel quel en JSON s'il en respecte la grammaire ; sinon la conversion est refusée (le YAML reste la source, lu en mémoire).
type confNum string

// reJSONNumber : grammaire des nombres JSON (RFC 8259).
var reJSONNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

// confBoolWords : mots booléens de YAML 1.1 (yaml.v3 les lit comme chaîne en y mais comme booléen dans un champ bool) : leur conversion en JSON les figerait en chaîne.
var confBoolWords = map[string]bool{"y": true, "Y": true, "yes": true, "Yes": true, "YES": true, "n": true, "N": true, "no": true, "No": true, "NO": true, "on": true, "On": true, "ON": true, "off": true, "Off": true, "OFF": true}

// reListenParent : chemins des sections web où « listen » est la chaîne documentée du schéma : defaults.<section> et hubs.<hub>[.<système>].<section>, <section> = desktop_web | browser_server.
var reListenParent = regexp.MustCompile(`^(defaults|hubs\.[^.\[\]]+(\.[^.\[\]]+)?)\.(desktop_web|browser_server)$`)

// confStringField : « listen: off » est une valeur DOCUMENTÉE (chaîne : interface désactivée), pas un booléen — SEULEMENT pour la clé « listen » de ces sections (chemin exact) ; ailleurs « off » reste refusé.
func confStringField(k, v *yaml.Node, parent string) *yaml.Node {
	if k.Value == "listen" && reListenParent.MatchString(parent) && v.Kind == yaml.ScalarNode && v.Tag == "!!str" && v.Style == 0 && confBoolWords[v.Value] {
		c := *v
		c.Style = yaml.DoubleQuotedStyle
		return &c
	}
	return v
}

func scalarValue(n *yaml.Node, path string) (any, error) {
	switch n.Tag {
	case "!!null":
		return nil, nil
	case "!!bool":
		var v bool
		if err := n.Decode(&v); err != nil {
			return nil, confNoConv(n, path, "booléen non lisible")
		}
		return v, nil
	case "!!int":
		var i int64
		var u uint64
		if err := n.Decode(&i); err != nil && n.Decode(&u) != nil {
			return nil, confNoConv(n, path, "entier hors limites")
		}
		if !reJSONNumber.MatchString(n.Value) {
			return nil, confNoConv(n, path, "nombre octal, hexadécimal, avec « _ » ou « + », ou écriture non JSON")
		}
		return confNum(n.Value), nil
	case "!!float":
		var f float64
		if err := n.Decode(&f); err != nil {
			return nil, confNoConv(n, path, "nombre non lisible")
		}
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, confNoConv(n, path, "nombre non représentable en JSON")
		}
		if !reJSONNumber.MatchString(n.Value) {
			return nil, confNoConv(n, path, "nombre octal, hexadécimal, avec « _ » ou « + », ou écriture non JSON")
		}
		return confNum(n.Value), nil
	case "!!str":
		if n.Style == 0 && confBoolWords[n.Value] {
			return nil, confNoConv(n, path, "booléen YAML 1.1 non quoté")
		}
	}
	return n.Value, nil // !!str, !!timestamp, !!binary… : texte tel qu'écrit
}

func nodeValue(n *yaml.Node, depth int, path string) (any, error) {
	if depth > confMaxDepth {
		return nil, errors.New("document trop profond")
	}
	switch n.Kind {
	case yaml.AliasNode:
		return nodeValue(n.Alias, depth+1, path)
	case yaml.MappingNode:
		m := make(map[string]any, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind == yaml.AliasNode {
				k = k.Alias
			}
			if k.Kind != yaml.ScalarNode || k.Tag == "!!merge" {
				return nil, confNoConv(k, path, "fusion « << » ou clé non scalaire")
			}
			v, err := nodeValue(confStringField(k, n.Content[i+1], path), depth+1, confSub(path, k.Value))
			if err != nil {
				return nil, err
			}
			if _, dup := m[k.Value]; dup {
				return nil, confNoConv(k, confSub(path, k.Value), "clé dupliquée")
			}
			m[k.Value] = v
		}
		return m, nil
	case yaml.SequenceNode:
		s := make([]any, 0, len(n.Content))
		for i, c := range n.Content {
			v, err := nodeValue(c, depth+1, path+"["+strconv.Itoa(i)+"]")
			if err != nil {
				return nil, err
			}
			s = append(s, v)
		}
		return s, nil
	case yaml.ScalarNode:
		return scalarValue(n, path)
	}
	return nil, nil
}

// sealJSONFault : point d'injection des tests — fait échouer la conversion destinée au re-scellement d'une approbation.
var sealJSONFault func() error

// SetSealJSONFault : pose (ou retire, nil) le point d'injection de EnvJSONForSeal (tests).
func SetSealJSONFault(fn func() error) { sealJSONFault = fn }

// EnvJSONForSeal : le JSON d'un env d'après le texte écrit, pour re-sceller une approbation — l'erreur est à traiter (rien n'est alors scellé).
func EnvJSONForSeal(content []byte) ([]byte, error) {
	if f := sealJSONFault; f != nil {
		if err := f(); err != nil {
			return nil, err
		}
	}
	return ConfToJSON(content)
}

// ConfToJSON : le texte (YAML ou JSON) en JSON indenté de 2 espaces, clés dans l'ordre du texte, fin de ligne « \n ». Plusieurs documents, fusions (<<), clés non scalaires, nombres non
// représentables : erreur (le YAML reste alors la source).
func ConfToJSON(content []byte) ([]byte, error) {
	var doc yaml.Node
	dec := yaml.NewDecoder(bytes.NewReader(content))
	err := dec.Decode(&doc)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return []byte("{}\n"), nil
		}
		return nil, err
	}
	var extra yaml.Node
	if dec.Decode(&extra) == nil {
		return nil, errors.New("plusieurs documents YAML")
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		return []byte("{}\n"), nil
	}
	var buf bytes.Buffer
	root := doc.Content[0]
	if root.Kind == yaml.AliasNode {
		root = root.Alias
	}
	if root.Kind == yaml.ScalarNode && root.Tag == "!!null" {
		return []byte("{}\n"), nil
	}
	if err := writeNodeJSON(&buf, root, 0, 0, ""); err != nil {
		return nil, err
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

func writeNodeJSON(buf *bytes.Buffer, n *yaml.Node, indent, depth int, path string) error {
	if depth > confMaxDepth {
		return errors.New("document trop profond")
	}
	pad := func(k int) { buf.WriteString(strings.Repeat("  ", k)) }
	if buf.Len() > confMaxJSON {
		return errors.New("document trop volumineux une fois les alias développés")
	}
	switch n.Kind {
	case yaml.AliasNode:
		return writeNodeJSON(buf, n.Alias, indent, depth+1, path)
	case yaml.MappingNode:
		if len(n.Content) == 0 {
			buf.WriteString("{}")
			return nil
		}
		seen := map[string]bool{}
		buf.WriteString("{\n")
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind == yaml.AliasNode {
				k = k.Alias
			}
			if k.Kind != yaml.ScalarNode || k.Tag == "!!merge" {
				return confNoConv(k, path, "fusion « << » ou clé non scalaire")
			}
			if seen[k.Value] {
				return confNoConv(k, confSub(path, k.Value), "clé dupliquée")
			}
			seen[k.Value] = true
			kb, _ := json.Marshal(k.Value)
			pad(indent + 1)
			buf.Write(kb)
			buf.WriteString(": ")
			if err := writeNodeJSON(buf, confStringField(k, n.Content[i+1], path), indent+1, depth+1, confSub(path, k.Value)); err != nil {
				return err
			}
			if i+2 < len(n.Content) {
				buf.WriteByte(',')
			}
			buf.WriteByte('\n')
		}
		pad(indent)
		buf.WriteByte('}')
		return nil
	case yaml.SequenceNode:
		if len(n.Content) == 0 {
			buf.WriteString("[]")
			return nil
		}
		buf.WriteString("[\n")
		for i, c := range n.Content {
			pad(indent + 1)
			if err := writeNodeJSON(buf, c, indent+1, depth+1, path+"["+strconv.Itoa(i)+"]"); err != nil {
				return err
			}
			if i+1 < len(n.Content) {
				buf.WriteByte(',')
			}
			buf.WriteByte('\n')
		}
		pad(indent)
		buf.WriteByte(']')
		return nil
	case yaml.ScalarNode:
		v, err := scalarValue(n, path)
		if err != nil {
			return err
		}
		if cn, ok := v.(confNum); ok {
			buf.WriteString(string(cn)) // le texte source, inchangé
			return nil
		}
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		buf.Write(b)
		return nil
	}
	buf.WriteString("null")
	return nil
}

// WriteConf : écrit le fichier de configuration en JSON (contrat §4), atomique, droits donnés. content est du YAML ou du JSON : il est normalisé en JSON indenté. Ne fait ni copie .bak ni contrôle de
// date : ce sont ceux de l'appelant (saveBackendsLocked, SaveConfig…), qui travaillent sur ConfJSONPath(path). Rend le JSON écrit.
func WriteConf(path string, content []byte, mode os.FileMode) ([]byte, error) {
	jb, err := ConfToJSON(content)
	if err != nil {
		return nil, err
	}
	jp := ConfJSONPath(path)
	if err := os.MkdirAll(filepath.Dir(jp), 0o755); err != nil {
		return nil, err
	}
	return jb, WriteFileAtomic(jp, jb, mode)
}

// ReadConfFile : lit un fichier de configuration (JSON, sinon YAML converti à la lecture) ; validate (peut être nil) : validation du YAML avant conversion. Sémantique de os.ReadFile pour l'absence
// (erreur qui satisfait os.IsNotExist) : les appelants existants gardent leur traitement de « fichier absent ».
func ReadConfFile(path string, validate func([]byte) error) ([]byte, error) {
	b, src, err := ReadConf(path, validate)
	if err != nil {
		return nil, err
	}
	if src == ConfAbsent {
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	}
	return b, nil
}

// validateBackendsConf : le YAML des backends passe la validation actuelle (même code que LoadBackends).
func validateBackendsConf(b []byte) error {
	_, err := loadBackendsData(b, nil)
	return err
}

// readBackendsConf : fichier des backends (plateforme ou identité), converti à la lecture.
func readBackendsConf(path string) ([]byte, error) { return ReadConfFile(path, validateBackendsConf) }

// readEnvFileConf : fichier d'environnement (launcher, projet, modèle), converti à la lecture.
func readEnvFileConf(path, name string) ([]byte, error) {
	return ReadConfFile(path, func(b []byte) error { _, err := parseEnvFile(b, name); return err })
}

// readEnvFileConfStrict : comme readEnvFileConf, profil strict des paquets (espace d'un utilisateur).
func readEnvFileConfStrict(path, name string) ([]byte, error) {
	return ReadConfFile(path, func(b []byte) error { _, err := parseEnvFileStrict(b, name); return err })
}

// WriteConfFile : écrit un fichier de configuration (chemin JSON) à partir d'un texte YAML ou JSON, normalisé en JSON indenté ; atomique. Texte illisible : erreur, rien n'est écrit.
func WriteConfFile(path string, content []byte, mode os.FileMode) error {
	jb, err := ConfToJSON(content)
	if err != nil {
		return err
	}
	return WriteFileAtomic(ConfJSONPath(path), jb, mode)
}

// ConfSetKey : fixe une clé de premier niveau d'un texte (YAML ou JSON) à une valeur texte ; sortie en JSON. Les autres clés gardent leur ordre ; absente, la clé est placée en tête.
func ConfSetKey(content []byte, key, val string) ([]byte, error) {
	var doc yaml.Node
	err := yaml.Unmarshal(content, &doc)
	if err != nil {
		return nil, err
	}
	var root *yaml.Node
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 && doc.Content[0].Kind == yaml.MappingNode {
		root = doc.Content[0]
	} else if doc.Kind == 0 || (doc.Kind == yaml.DocumentNode && (len(doc.Content) == 0 || doc.Content[0].Tag == "!!null")) {
		root = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}
	} else {
		return nil, errors.New("la racine n'est pas un objet")
	}
	v := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: val}
	set := false
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == key {
			root.Content[i+1], set = v, true
			break
		}
	}
	if !set {
		k := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}
		root.Content = append([]*yaml.Node{k, v}, root.Content...)
	}
	var buf bytes.Buffer
	if err := writeNodeJSON(&buf, root, 0, 0, ""); err != nil {
		return nil, err
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

// ReadBackendsConf : fichier des backends (plateforme ou identité) converti à la lecture ; pour la liaison.
func ReadBackendsConf(path string) ([]byte, error) { return readBackendsConf(path) }

// readConfNoConvert : lecture SANS effet de bord (ni conversion, ni verrou, ni audit) : le JSON, sinon le YAML tel quel. Pour les commandes en lecture seule (migrate --check).
func readConfNoConvert(path string) ([]byte, error) {
	j, y := confPaths(path)
	if b, err := os.ReadFile(j); err == nil {
		return b, nil
	}
	return os.ReadFile(y)
}

// ConfBackups : sauvegardes <nom>.yaml.back_<date>[-n] d'un fichier de configuration (chemins complets, triés).
func ConfBackups(path string) []string {
	_, y := confPaths(path)
	m, _ := filepath.Glob(y + ".back_*")
	sort.Strings(m)
	return m
}

// ConfParses : le texte (JSON ou YAML) est syntaxiquement lisible. Un texte illisible n'est jamais écrit : la validation donne sa ligne (#408).
func ConfParses(b []byte) bool {
	var v any
	return yaml.Unmarshal(b, &v) == nil
}

// JSONSyntaxProblems : l'éditeur de texte écrit du JSON (#408, P8) — un texte qui n'en est pas (virgule en trop, commentaire…) est refusé avec la ligne de l'erreur. Nil : JSON valide.
func JSONSyntaxProblems(content []byte) []ConfigProblem {
	if t := bytes.TrimSpace(content); len(t) == 0 || (t[0] != '{' && t[0] != '[') || json.Valid(content) {
		return nil // un texte qui ne se présente pas comme du JSON (YAML d'un ancien client) passe par la validation habituelle
	}
	var v any
	err := json.Unmarshal(content, &v)
	line := 1
	var se *json.SyntaxError
	if errors.As(err, &se) {
		line = 1 + bytes.Count(content[:min(int(se.Offset), len(content))], []byte("\n"))
	}
	return []ConfigProblem{{Line: line, Severity: SevError, Message: "JSON invalide : " + err.Error()}}
}

// readEnvFileHashed : fichier d'environnement pour le calcul de l'environnement effectif. Converti, il rend le YAML d'origine (sa sauvegarde .back_<date>) tant qu'il donne la même configuration que le JSON : l'empreinte
// du bootstrap (EnvSpec.hash, sur les octets lus) reste celle de la 8.1.x, aucun conteneur ne rejoue son setup à la mise à niveau (#408). JSON modifié depuis : ses octets, l'empreinte change comme pour toute modification.
func readEnvFileHashed(path, name string) ([]byte, error) {
	b, err := readEnvFileConf(path, name)
	if err != nil {
		return b, err
	}
	if yb := legacyLoad(ConfJSONPath(path), b); yb != nil {
		return yb, nil
	}
	for _, bk := range ConfBackups(path) {
		if yb, rerr := os.ReadFile(bk); rerr == nil && confEquivalent(yb, b) {
			return yb, nil
		}
	}
	return b, nil
}
