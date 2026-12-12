package core

// Identité (v8.0.0, #297 ; contracts/v8-regle-unique.md §1) : une identité a des CAPACITÉS (droits en plus), jamais une autre pile. Le code de gestion de
// projet est le même pour toutes ; une capacité autorise un champ ou une méthode.

// IdentityKind : « github » (compte GitHub, utilisateur ou admin) ou « local » (compte local de secours, identité d'un poste).
type IdentityKind string

const (
	KindGitHub IdentityKind = "github"
	KindLocal  IdentityKind = "local"
)

// Caps : ensemble de capacités (contrat §1.2).
type Caps uint8

const (
	CapServer           Caps = 1 << iota // méthodes R1 : Plateforme, userList, ForgetUserLogin…
	CapPlatformBackends                  // backends de la plateforme (<config>/backends.yaml, ServiceAccount du pod), en plus des siens
	CapLAN                               // réseau privé pour un backend (sinon : users.allowPrivateNetworks)
	CapHostPath                          // stockage « path: » = bind d'un dossier de l'hôte
)

// AdminCaps : capacités du rôle admin (CL_AUTH_ADMINS, admin@local).
const AdminCaps = CapServer | CapPlatformBackends | CapLAN | CapHostPath

// Has : toutes les capacités de c sont présentes.
func (s Caps) Has(c Caps) bool { return s&c == c }

// Identity : l'identité d'une instance d'interface (mode serveur : une par compte ; mode poste : celle du poste).
type Identity struct {
	ID   string       // github-<id numérique> | local-<nom>
	Kind IdentityKind //
	Caps Caps         //
}

// WithCaps : la même identité avec ces capacités (en plus).
func (s Identity) WithCaps(c Caps) Identity { s.Caps |= c; return s }

// IsAdmin : l'identité a la capacité « server » (rôle admin).
func (s Identity) IsAdmin() bool { return s.Caps.Has(CapServer) }
