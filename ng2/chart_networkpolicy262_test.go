package main

import (
	"fmt"
	"strings"
	"testing"
)

// LOT-2 (#262) — NetworkPolicy des pods de projet. Écrit depuis contracts/helm-values.md §v8.0.0 (networkPolicy.projects.*) et
// contracts/v8-regle-unique.md §9. Aides de chart_helm_test.go / chart_networkpolicy200_test.go. Ignoré sans helm.
// ROUGE avant le DEV : aucune NetworkPolicy « <release>-projects » dans le chart.

// isProjectsPolicy : « <release>-projects » ou une variante « <release>-projects-<x> » (une politique ne vise qu'un jeu de labels : projets et compagnons peuvent former deux objets).
func isProjectsPolicy(n string) bool {
	return strings.HasSuffix(n, "-projects") || strings.Contains(n, "-projects-")
}

// netpolProjects : les NetworkPolicy dont le nom porte « -projects » (la politique du launcher, #200, n'en fait pas partie).
func netpolProjects(o map[string][]m) []m {
	var out []m
	for _, np := range o["NetworkPolicy"] {
		if n, _ := get(np, "metadata", "name").(string); isProjectsPolicy(n) {
			out = append(out, np)
		}
	}
	return out
}

func TestChartNetpolProjetsParDefaut262(t *testing.T) {
	needHelm(t)
	o := must(t, baseValues())
	ps := netpolProjects(o)
	if len(ps) == 0 {
		t.Fatalf("aucune NetworkPolicy <release>-projects par défaut (networkPolicy.projects.enabled vaut true) ; politiques : %d", len(o["NetworkPolicy"]))
	}
	// la politique du launcher (#200) reste en place, inchangée
	if len(o["NetworkPolicy"]) != len(ps)+1 {
		t.Errorf("%d NetworkPolicy dont %d « -projects » : la politique du launcher doit subsister seule en plus", len(o["NetworkPolicy"]), len(ps))
	}
}

func TestChartNetpolProjetsEntreeSeulementEtRienAdmis262(t *testing.T) {
	needHelm(t)
	for _, np := range netpolProjects(must(t, baseValues())) {
		name := get(np, "metadata", "name")
		types, _ := get(np, "spec", "policyTypes").([]any)
		if len(types) != 1 || types[0] != "Ingress" {
			t.Errorf("%v : policyTypes = %v, attendu [Ingress] (sortie non restreinte)", name, types)
		}
		if _, has := get(np, "spec").(m)["egress"]; has {
			t.Errorf("%v : règle egress présente : la sortie ne doit pas être restreinte", name)
		}
		// « sans aucune règle d'entrée » = tout refusé : jamais une règle, même étroite (un pod de A ne joint ni B ni un autre pod de A)
		if r, _ := get(np, "spec", "ingress").([]any); len(r) != 0 {
			t.Errorf("%v : %d règle(s) d'entrée, attendu aucune (tout refusé) : %v", name, len(r), r)
		}
	}
}

func TestChartNetpolProjetsCibleLesPodsDeProjetEtCompagnons262(t *testing.T) {
	needHelm(t)
	o := must(t, baseValues())
	var sel []string
	for _, np := range netpolProjects(o) {
		s := fmt.Sprint(get(np, "spec", "podSelector"))
		sel = append(sel, s)
		// jamais le pod du launcher : il doit rester joignable par l'Ingress (politique #200)
		if sts := fmt.Sprint(get(o["StatefulSet"][0], "spec", "selector", "matchLabels")); s == sts {
			t.Errorf("la politique des projets vise le pod du launcher : %s", s)
		}
		if strings.Contains(s, "{}") && !strings.Contains(s, "cl.") {
			t.Errorf("podSelector vide : vise TOUS les pods du namespace, launcher compris : %s", s)
		}
	}
	all := strings.Join(sel, " ")
	for _, want := range []string{"cl.launcher", "ng2", "cl.companion", "files"} {
		if !strings.Contains(all, want) {
			t.Errorf("les sélecteurs des politiques « -projects » ne contiennent pas %q (projets cl.launcher=ng2, compagnons cl.companion=files) : %s", want, all)
		}
	}
}

func TestChartNetpolProjetsNeVisePasLeLauncherParLabels262(t *testing.T) {
	needHelm(t)
	o := must(t, baseValues())
	lab, _ := get(o["StatefulSet"][0], "spec", "template", "metadata", "labels").(m)
	for _, np := range netpolProjects(o) {
		ml, _ := get(np, "spec", "podSelector", "matchLabels").(m)
		if len(ml) == 0 {
			continue
		}
		all := true
		for k, v := range ml {
			if lab[k] != v {
				all = false
			}
		}
		if all {
			t.Errorf("le pod du launcher porte tous les labels du sélecteur %v : il serait cloisonné", ml)
		}
	}
}

func TestChartNetpolProjetsDesactivable262(t *testing.T) {
	needHelm(t)
	v := clone(baseValues())
	sub(v, "networkPolicy", "projects")["enabled"] = false
	o := must(t, v)
	if n := len(netpolProjects(o)); n != 0 {
		t.Errorf("%d NetworkPolicy « -projects » avec networkPolicy.projects.enabled=false", n)
	}
	if len(o["NetworkPolicy"]) != 1 {
		t.Errorf("%d NetworkPolicy, attendu 1 (celle du launcher, #200)", len(o["NetworkPolicy"]))
	}
}

func TestChartNetpolProjetsIndependanteDeCelleDuLauncher262(t *testing.T) {
	needHelm(t)
	// networkPolicy.enabled=false ne retire que la politique du launcher (#200) ; les deux interrupteurs sont distincts
	v := clone(baseValues())
	sub(v, "networkPolicy")["enabled"] = false
	o := must(t, v)
	for _, np := range o["NetworkPolicy"] {
		if n, _ := get(np, "metadata", "name").(string); !isProjectsPolicy(n) {
			t.Errorf("politique du launcher %q rendue avec networkPolicy.enabled=false", n)
		}
	}
}

// roleResources : toutes les ressources visées par les règles des Role du chart.
func roleVerbs(o map[string][]m, resource string) []string {
	var verbs []string
	for _, r := range o["Role"] {
		rules, _ := get(r, "rules").([]any)
		for _, ru := range rules {
			res, _ := get(ru, "resources").([]any)
			for _, x := range res {
				if x == resource {
					vs, _ := get(ru, "verbs").([]any)
					for _, v := range vs {
						verbs = append(verbs, fmt.Sprint(v))
					}
				}
			}
		}
	}
	return verbs
}

func TestChartNetpolRoleSansDroitNetworkPoliciesParDefaut262(t *testing.T) {
	needHelm(t)
	o := must(t, baseValues())
	if v := roleVerbs(o, "networkpolicies"); len(v) != 0 {
		t.Errorf("le launcher a des droits sur les networkpolicies par défaut : %v (le moindre droit prime, allowSameIdentity=false)", v)
	}
	if len(o["ClusterRole"]) != 0 {
		t.Errorf("%d ClusterRole : aucun droit hors du namespace", len(o["ClusterRole"]))
	}
}

func TestChartNetpolAllowSameIdentityAjouteLeVerbeSeulement262(t *testing.T) {
	needHelm(t)
	v := clone(baseValues())
	sub(v, "networkPolicy", "projects")["allowSameIdentity"] = true
	o := must(t, v)
	got := strings.Join(roleVerbs(o, "networkpolicies"), ",")
	for _, want := range []string{"create", "delete"} {
		if !strings.Contains(got, want) {
			t.Errorf("allowSameIdentity=true : verbe %q absent de la Role (%q)", want, got)
		}
	}
	for _, bad := range []string{"*", "patch", "update", "deletecollection"} {
		for _, g := range strings.Split(got, ",") {
			if g == bad {
				t.Errorf("verbe %q accordé sur les networkpolicies : seuls create/delete (et lecture) sont nécessaires", bad)
			}
		}
	}
	if len(o["ClusterRole"]) != 0 {
		t.Errorf("%d ClusterRole avec allowSameIdentity=true", len(o["ClusterRole"]))
	}
	// la politique statique reste « tout refusé » : l'ouverture par identité est posée à la volée par le launcher, jamais par le chart
	for _, np := range netpolProjects(o) {
		if r, _ := get(np, "spec", "ingress").([]any); len(r) != 0 {
			t.Errorf("politique statique %v : règle d'entrée avec allowSameIdentity=true : %v", get(np, "metadata", "name"), r)
		}
	}
}

func TestChartNetpolProjetsDansLeNamespaceDeLaRelease262(t *testing.T) {
	needHelm(t)
	for _, np := range netpolProjects(must(t, baseValues())) {
		if ns := get(np, "metadata", "namespace"); ns != nil && ns != "" && ns == "default" {
			t.Errorf("politique posée dans %v : doit suivre le namespace de la release", ns)
		}
	}
}
