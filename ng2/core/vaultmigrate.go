package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"claude-launcher-ng2/platform"
)

// Migration du coffre vers le chiffrement au repos (#279, contracts/user-backends.md §7 « Migration » et « Retour arrière ») : en place, sous le verrou du
// coffre, un fichier à la fois, idempotente et reprenable. Un échec sur un fichier est compté et n'arrête jamais les autres ; jamais d'écrasement d'un
// chiffré illisible ; ni valeur de jeton ni clé dans les messages.

// VaultCounts : état (ou résultat) d'une identité. Nombres seulement.
type VaultCounts struct {
	Identity   string `json:"identity"`
	Clear      int    `json:"clear"`      // fichiers de la liste fermée en clair
	Encrypted  int    `json:"encrypted"`  // chiffrés et lisibles
	Unreadable int    `json:"unreadable"` // chiffrés mais illisibles (clé changée, altérés), ou fichier refusé (lien, droits)
	Done       int    `json:"done"`       // fichiers transformés par l'opération
	Failed     int    `json:"failed"`     // fichiers en échec
	Warned     int    `json:"warned"`     // clairs trouvés dans un coffre déjà marqué chiffré, chiffrés sur ordre explicite
	Err        string `json:"-"`          // première cause d'échec (sans valeur secrète)
}

// InstanceLockPath : verrou d'instance du launcher (tenu par un launcher en marche, jamais lu).
func InstanceLockPath() string { return filepath.Join(Ng2ConfigDir(), "instance.lock") }

var instanceRelease func()

// instanceAlivePath : seconde preuve de vie du launcher (le verrou de fichier n'est pas fiable sur tous les stockages partagés : flock incohérent entre
// hôtes) : fichier réécrit toutes les aliveEvery ; sa date, vue par le serveur de fichiers, dit si un launcher tourne.
func instanceAlivePath() string { return filepath.Join(Ng2ConfigDir(), "instance.alive") }

var (
	aliveEvery = 10 * time.Second
	aliveFresh = 30 * time.Second
)

func touchAlive() {
	_ = writeSecretFile(instanceAlivePath(), []byte(LauncherID()+" "+time.Now().UTC().Format(time.RFC3339)+"\n"))
}

// AcquireInstance : un launcher long (hub, exe) prend le verrou d'instance au démarrage et entretient sa preuve de vie ; un autre launcher déjà là n'empêche
// rien (held faux, signalé).
func AcquireInstance() (held bool) {
	rel, ok, err := platform.TryLockInstance(InstanceLockPath())
	if err != nil || !ok {
		return false
	}
	instanceRelease = rel
	if err := os.MkdirAll(Ng2ConfigDir(), 0o700); err == nil {
		touchAlive()
		go func() {
			for range time.Tick(aliveEvery) {
				touchAlive()
			}
		}()
	}
	return true
}

// InstanceRunning : un launcher tourne — verrou tenu, preuve de vie récente, ou verrou inutilisable (échec fermé : dans le doute, il tourne).
func InstanceRunning() bool {
	if st, err := os.Stat(instanceAlivePath()); err == nil && time.Since(st.ModTime()) < aliveFresh {
		return true
	}
	rel, ok, err := platform.TryLockInstance(InstanceLockPath())
	if err != nil {
		return true
	}
	if ok {
		rel()
		return false
	}
	return true
}

// vaultClosedPaths : les fichiers de la liste fermée qui existent (ou sont des liens) sous vdir ; chemins absolus, triés.
func vaultClosedPaths(vdir string) []string {
	var out []string
	add := func(rel string) {
		p := filepath.Join(vdir, filepath.FromSlash(rel))
		if _, err := os.Lstat(p); err == nil {
			out = append(out, p)
		}
	}
	for _, r := range []string{"_claude/token", "_claude/meta.json", "_github/token", "_github/meta.json", "approval.key"} {
		add(r)
	}
	if ents, err := os.ReadDir(filepath.Join(vdir, "_claude", "projects")); err == nil {
		for _, e := range ents {
			if e.IsDir() {
				add("_claude/projects/" + e.Name() + "/token")
				add("_claude/projects/" + e.Name() + "/meta.json")
			}
		}
	}
	if ents, err := os.ReadDir(filepath.Join(vdir, "_github", "projects")); err == nil {
		for _, e := range ents {
			if e.IsDir() {
				add("_github/projects/" + e.Name() + "/token")
				add("_github/projects/" + e.Name() + "/meta.json")
			}
		}
	}
	sort.Strings(out)
	return out
}

type vaultFileKind int

const (
	vfClear vaultFileKind = iota
	vfCipher
	vfUnreadable // chiffré mais non déchiffrable
	vfKeyLost    // chiffré, clé maîtresse introuvable
	vfRefused    // lien, non ordinaire, droits trop larges, taille
	vfForged     // en clair alors que le coffre est marqué chiffré (altération probable)
)

// vaultClassify : le contenu lu (nil si refusé) et la nature du fichier p du coffre d'identité id.
func vaultClassify(id, vdir, p string) (data []byte, plain []byte, k vaultFileKind) {
	st, err := os.Lstat(p)
	if err != nil || st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() || userVaultPermsChecked && st.Mode().Perm()&0o077 != 0 || st.Size() > vaultMaxFile(maxVaultPlain) {
		return nil, nil, vfRefused
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, nil, vfRefused
	}
	if !VaultCipher(b) {
		if vaultMarked(vdir) {
			return b, nil, vfForged
		}
		return b, nil, vfClear
	}
	_, rel, _ := vaultRel(vdir, p)
	pl, err := VaultDecrypt(id, rel, b)
	if errors.Is(err, ErrVaultKeyMissing) {
		return b, nil, vfKeyLost
	}
	if err != nil {
		return b, nil, vfUnreadable
	}
	return b, pl, vfCipher
}

func usersDirIdentities(usersDir, only string) []string {
	ents, err := os.ReadDir(usersDir)
	if err != nil {
		return nil
	}
	var ids []string
	for _, e := range ents {
		if !e.IsDir() || only != "" && e.Name() != only {
			continue
		}
		if st, err := os.Stat(filepath.Join(usersDir, e.Name(), "vault")); err == nil && st.IsDir() {
			ids = append(ids, e.Name())
		}
	}
	return ids
}

// VaultState : relevé en lecture seule (rien n'est créé, la clé non plus) du coffre de chaque identité sous usersDir.
func VaultState(usersDir string) (counts []VaultCounts, keyFound bool, keyDetail string) {
	keyFound, keyDetail = VaultKeyStatus()
	for _, id := range usersDirIdentities(usersDir, "") {
		vdir := filepath.Join(usersDir, id, "vault")
		c := VaultCounts{Identity: id}
		for _, p := range vaultClosedPaths(vdir) {
			switch _, _, k := vaultClassify(id, vdir, p); k {
			case vfClear:
				c.Clear++
			case vfCipher:
				c.Encrypted++
			default:
				c.Unreadable++
			}
		}
		counts = append(counts, c)
	}
	return counts, keyFound, keyDetail
}

// VaultMigrate : chiffre (encrypt) ou déchiffre (!encrypt) la liste fermée de chaque identité sous UsersDir() (une seule si only). createKey : la clé est créée au
// premier besoin (hub, poste), jamais par-dessus une existante ni en mode CL_VAULT_KEY_FILE.
//
// force : appel explicite de l'administrateur (`migrate vault --encrypt`) : un clair trouvé dans un coffre marqué chiffré est chiffré aussi (l'administrateur
// en décide) ; au démarrage (force faux) il est refusé et compté en échec. Le marqueur est posé quand tout est chiffré, retiré par le déchiffrement complet.
func VaultMigrate(encrypt bool, only string, createKey keyMode, force bool) []VaultCounts {
	var res []VaultCounts
	for _, id := range usersDirIdentities(UsersDir(), only) {
		vdir := filepath.Join(UsersDir(), id, "vault")
		c := VaultCounts{Identity: id}
		fail := func(msg string) {
			c.Failed++
			if c.Err == "" {
				c.Err = msg
			}
		}
		for _, p := range vaultClosedPaths(vdir) {
			rel, _ := filepath.Rel(vdir, p)
			rel = filepath.ToSlash(rel)
			err := WithFileLock(filepath.Join(vdir, vaultLockName), func() error {
				return WithFileLock(p, func() error {
					raw, plain, k := vaultClassify(id, vdir, p)
					if k == vfForged && force {
						k = vfClear
						c.Warned++
						vaultAudit(AuditEntry{User: id, Method: "vault.plaintext.encrypted", Reason: "file=" + rel}) // chiffré sur ordre explicite, jamais la valeur
					}
					switch {
					case k == vfForged && !encrypt: // --decrypt : déjà en clair, rien à faire
						return nil
					case k == vfForged:
						vaultAudit(AuditEntry{User: id, Method: "vault.plaintext.refused", Reason: "file=" + rel})
						return errors.New(rel + " : en clair dans un coffre chiffré (altéré ?) : ressaisis-le")
					case k == vfRefused:
						return errors.New(rel + " : fichier refusé (lien symbolique, droits trop larges ou taille)")
					case k == vfKeyLost:
						return errors.New(rel + " : " + ErrVaultKeyLost.Error())
					case k == vfUnreadable:
						return errors.New(rel + " : " + ErrVaultUnreadable.Error())
					case encrypt && k == vfClear:
						enc, err := VaultEncrypt(id, rel, raw, createKey)
						if err != nil {
							return err
						}
						if err := writeSecretFile(p, enc); err != nil {
							return errors.New(rel + " : écriture impossible")
						}
						c.Done++
					case !encrypt && k == vfCipher:
						if err := writeSecretFile(p, plain); err != nil {
							return errors.New(rel + " : écriture impossible")
						}
						c.Done++
					}
					return nil
				})
			})
			if err != nil {
				fail(err.Error())
			}
		}
		if c.Failed == 0 {
			if encrypt {
				vaultSetMarker(vdir)
			} else {
				_ = os.Remove(filepath.Join(vdir, vaultMarker))
			}
		}
		res = append(res, c)
	}
	return res
}

// MigrateVaultAtStartup : au démarrage d'un launcher long, chiffre les jetons encore en clair. Sans effet si la clé est introuvable alors que des fichiers
// chiffrés existent (la clé n'est créée qu'à la première ressaisie), ou en mode CL_VAULT_KEY_FILE sans clé (refus de démarrer ailleurs). Un échec est journalisé.
func MigrateVaultAtStartup(logf func(format string, a ...any)) {
	counts, keyFound, _ := VaultState(UsersDir())
	clear, enc := 0, 0
	for _, c := range counts {
		clear += c.Clear
		enc += c.Encrypted + c.Unreadable
	}
	if clear == 0 || !keyFound && enc > 0 {
		return
	}
	for _, c := range VaultMigrate(true, "", keyInitial, false) {
		if c.Done == 0 && c.Failed == 0 {
			continue
		}
		vaultAudit(AuditEntry{User: c.Identity, Method: "vault.migrate", Reason: fmt.Sprintf("encrypted=%d failed=%d", c.Done, c.Failed)})
		if c.Failed > 0 && logf != nil {
			logf("coffre %s : %d fichier(s) non chiffré(s) : %s", c.Identity, c.Failed, strings.TrimSpace(c.Err))
		}
	}
}

// KeyInitial : permission de création de la clé pour la commande `migrate vault` : initiale au chiffrement, aucune au déchiffrement.
func KeyInitial(create bool) keyMode {
	if create {
		return keyInitial
	}
	return keyNever
}

// LegacyAdminClear : fichiers de la liste fermée EN CLAIR sous <config>/admins/<compte>/vault/ (chemin v7, plus lu par la 8.x : fusionné dans users/<identité>/).
// Jamais chiffrés en place (la clé dépend de l'identité : déplacés ensuite, ils seraient illisibles) ; relevés pour que `migrate --check` ne mente pas.
func LegacyAdminClear(cfg string) (found []string) {
	ents, err := os.ReadDir(filepath.Join(cfg, "admins"))
	if err != nil {
		return nil
	}
	for _, e := range ents {
		if !e.IsDir() {
			continue
		}
		vdir := filepath.Join(cfg, "admins", e.Name(), "vault")
		for _, p := range vaultClosedPaths(vdir) {
			if b, err := os.ReadFile(p); err == nil && !VaultCipher(b) {
				if rel, rerr := filepath.Rel(vdir, p); rerr == nil {
					found = append(found, e.Name()+"/"+filepath.ToSlash(rel))
				}
			}
		}
	}
	sort.Strings(found)
	return found
}
