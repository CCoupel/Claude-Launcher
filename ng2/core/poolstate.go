package core

import (
	"claude-launcher-ng2/internal/tun"
	"sync"
)

// États des backends et charge des pools pour l'interface de configuration
// (#118) : lus dans le CACHE du diagnostic (DiagnoseCached, une minute), sans
// bloquer l'affichage. Un backend jamais diagnostiqué est « en cours » et son
// diagnostic est lancé en tâche de fond ; l'interface relit un peu plus tard.

// BackendState : état d'un backend pour la liste.
type BackendState struct {
	OK      bool   `json:"ok"`
	Text    string `json:"text"`
	Pending bool   `json:"pending,omitempty"` // diagnostic en cours
}

// diagnoseBg : diagnostic lancé en tâche de fond (remplacé dans les tests : aucun
// accès au réseau ni aux moteurs).
var diagnoseBg = tun.Of(func(b BackendConf) { DiagnoseCached(b) })

var diagInflight = struct {
	sync.Mutex
	m map[string]bool
}{m: map[string]bool{}}
