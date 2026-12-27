package core

import (
	"bufio"
	"context"
	"io"
)

// ── Ouverture d'un projet en conteneur ────────────────────────────────────
//
// Commune à la coque tmux (ctr-attach, ui/tmux/ctr.go) et à l'interface native
// (ui/desktop) : la sortie va dans le terminal du projet (out), les questions
// (serveur d'un groupe, autre launcher propriétaire) y sont posées et la
// réponse lue dans in.
//  1. conteneur créé/démarré, bootstrap (idempotent : rapide s'il est à jour) ;
//  2. si le tmux du projet n'a pas de session : création, puis envoi du script
//     de démarrage (le même qu'en local : questions /init-project et reprise,
//     claude, marqueur de sortie propre) ;
//  3. propriétaire de la session (#48) : un seul launcher pilote.

// CtrOpen : projet en conteneur prêt, dans son tmux.
type CtrOpen struct {
	E        Engine   // moteur (serveur du conteneur pour un groupe)
	Name     string   // conteneur (pod sous k8s)
	ReadOnly bool     // un autre launcher a la main : lecture seule
	Canceled bool     // l'utilisateur a annulé (autre propriétaire)
	Notices  []string // avertissements nommés de l'ouverture (jeton GitHub, gh, tmux) — ouverture poursuivie
}

// CtrOpenIO : terminal du projet et fonctions de l'interface.
type CtrOpenIO struct {
	Out io.Writer
	In  *bufio.Reader
	// Ctx : annule l'ouverture (onglet fermé, Fermer / Forcer) — l'attente du démarrage et celle du verrou de projet s'arrêtent en moins de 2 s et libèrent le projet ; nil : jamais annulée (#353)
	Ctx   context.Context
	Start func() []byte          // script de démarrage (vide : attendu jusqu'à 5 s)
	Size  func() (int, int)      // taille de la première fenêtre du tmux du projet
	Done  func()                 // appelée une fois la session prête (script consommé)
	Owner func(OwnerInfo) string // question du propriétaire (défaut : OwnerChoiceIO)
	// GithubToken : jeton GitHub de l'utilisateur (projets d'utilisateur, #281) ; "" = aucun. Jamais journalisé : passé par le stdin d'un exec fixe.
	GithubToken string
	// ClaudeToken : jeton claude de l'utilisateur (vault/_claude, #286), le MÊME pour toutes ses sessions : posé dans la session comme CLAUDE_CODE_OAUTH_TOKEN par le stdin
	// (jamais argv, manifeste ni disque) ; "" = aucun, la session demandera /login.
	ClaudeToken string
	// ClaudeTokenFn : relit le jeton claude EFFECTIF du projet (projet > utilisateur) une fois la session prête : un jeton posé ou retiré PENDANT l'ouverture (la propagation
	// ne trouvait pas encore de session) est alors appliqué à la session (#287). nil : aucune relecture.
	ClaudeTokenFn func() string
	// SessionEnv : variables NOM=valeur du launcher de l'utilisateur (Config.UserSessionEnv) posées dans la session tmux, par le stdin (jamais en argv)
	SessionEnv []string
	// Resume : configuration de l'utilisateur (RESUME_MODE, RESUME_MAX_AGE_H, CLAUDE_OPTIONS) — la dernière conversation est alors lue dans le conteneur et reprise selon
	// ses règles (UserStartCommandResume) ; nil : démarrage ordinaire de Start
	Resume *Config
	// LaunchArgs : arguments --model / --effort à ajouter aux options de claude (#451, EffectiveLaunch) ; appelé quand le conteneur tourne (settings.json du projet lu par le compagnon). nil : rien.
	LaunchArgs func() string
}
