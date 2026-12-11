package desktop

import (
	"testing"
	"time"

	"claude-launcher-ng2/core"
)

// #198 sur le VRAI chemin : Stop pendant l'ouverture d'un projet du poste attend la fin de l'ouverture (la session existe, claude prêt), puis détache l'onglet ; la session survit.
func TestStopAttendUneOuvertureDeLInstance198(t *testing.T) {
	_, dir := hostStation14(t)
	fakeClaudeSession214(t)
	var r recorder
	a := newApp(t, r.emit)
	id := core.UserProjectID("host", "INFRA", "alpha")
	published, release := make(chan struct{}), make(chan struct{})
	old := userTermPublishedHook.Get()
	userTermPublishedHook.Set(func(*projTerm) { close(published); <-release })
	t.Cleanup(func() { userTermPublishedHook.Set(old) })
	u := a.local.get(core.StationIdentity(), "")
	opened := make(chan struct{})
	go func() { _, _ = u.openUserProject(id); close(opened) }()
	<-published // l'onglet est publié, l'ouverture n'a pas commencé : l'arrêt ne doit pas l'annuler
	stopped := make(chan struct{})
	go func() { a.Stop(); close(stopped) }()
	select {
	case <-stopped:
		t.Fatal("Stop n'a pas attendu l'ouverture en cours")
	case <-time.After(400 * time.Millisecond):
	}
	close(release)
	<-opened
	select {
	case <-stopped:
	case <-time.After(30 * time.Second):
		t.Fatal("Stop ne rend pas la main après la fin de l'ouverture")
	}
	if !hostSessionAlive(deskSocket(), hostSession(dir)) {
		t.Error("l'ouverture a été annulée par l'arrêt : la session du projet n'existe pas")
	}
}
