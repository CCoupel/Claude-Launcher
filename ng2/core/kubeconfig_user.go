package core

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Kubeconfig d'un UTILISATEUR, durci (LOT-3.1 0c : S10, S13, S17–S21, S25). Mêmes refus que parseKubeconfig, plus : taille avant
// analyse, alias/ancres, clés en double, profondeur, proxy-url, fichiers du poste sous toutes leurs formes, « server: » https borné
// (tous les clusters). Les messages ne citent JAMAIS le contenu collé (un message d'analyse YAML cite des lignes du fichier : A6).

const maxKubeconfigDepth = 20

var errKubeUnreadable = errors.New("kubeconfig illisible : clusters et contexts attendus (YAML valide, sans alias ni clé en double)")

// yamlShape : refuse alias, ancres et profondeur excessive avant tout décodage.
func yamlShape(n *yaml.Node, depth int) error {
	if n == nil {
		return nil
	}
	if depth > maxKubeconfigDepth || n.Kind == yaml.AliasNode || n.Anchor != "" {
		return errKubeUnreadable
	}
	if n.Kind == yaml.MappingNode { // clé en double, casse comprise : kubectl lit en JSON (« Server » = « server »), le contrôle d'hôte aussi
		seen := map[string]bool{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := strings.Map(foldRune, strings.ToLower(n.Content[i].Value)) // mêmes équivalences que la zone JSON du pod (ſ=s, K=k)
			if seen[k] {
				return errKubeUnreadable
			}
			seen[k] = true
		}
	}
	for _, c := range n.Content {
		if err := yamlShape(c, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// yamlDupKeyCI : le document porte une clé en double (casse ignorée) dans un même objet.
func yamlDupKeyCI(content []byte) bool {
	var doc yaml.Node
	if yaml.Unmarshal(content, &doc) != nil {
		return false
	}
	var walk func(n *yaml.Node) bool
	walk = func(n *yaml.Node) bool {
		if n == nil {
			return false
		}
		if n.Kind == yaml.MappingNode {
			seen := map[string]bool{}
			for i := 0; i+1 < len(n.Content); i += 2 {
				k := strings.Map(foldRune, strings.ToLower(n.Content[i].Value))
				if seen[k] {
					return true
				}
				seen[k] = true
			}
		}
		for _, c := range n.Content {
			if walk(c) {
				return true
			}
		}
		return false
	}
	return walk(&doc)
}

// userKubeFileKeys : clés qui lisent un fichier du poste (toutes formes, toutes casses).
var userKubeFileKeys = []string{"certificate-authority", "client-certificate", "client-key", "tokenFile", "token-file", "tokenfile"}

// parseUserKubeconfig : contextes, contexte courant, avertissements ; erreur générique si refusé.
func parseUserKubeconfig(raw []byte) (contexts []string, current string, warnings []string, err error) {
	return parseUserKubeconfigP(raw, UsersAllowPrivate())
}

// parseUserKubeconfigP : parseUserKubeconfig avec la valeur effective du compte (AllowPrivateFor).
func parseUserKubeconfigP(raw []byte, priv bool) (contexts []string, current string, warnings []string, err error) {
	if len(raw) > maxUserKubeconfig {
		return nil, "", nil, errors.New("kubeconfig trop volumineux (64 Kio au plus)")
	}
	var doc yaml.Node
	if yaml.Unmarshal(raw, &doc) != nil || yamlShape(&doc, 0) != nil {
		return nil, "", nil, errKubeUnreadable
	}
	var k map[string]any
	if yaml.Unmarshal(raw, &k) != nil || len(ciList(k, "clusters")) == 0 || len(ciList(k, "contexts")) == 0 {
		return nil, "", nil, errKubeUnreadable
	}
	var serverNames []string
	for _, c := range ciList(k, "clusters") {
		cl, name := ciMap(c, "cluster"), ciStr(c, "name")
		for _, key := range []string{"proxy-url", "certificate-authority", "tls-server-name-file"} {
			if _, p := ciGet(cl, key); p {
				return nil, "", nil, errors.New("kubeconfig refusé : proxy ou fichier du poste dans un cluster (utiliser certificate-authority-data, sans proxy)")
			}
		}
		h, _, err := parseUserEndpointPathP(withDefaultHTTPSPort(ciStr(cl, "server")), "https", true, priv) // port absent : 443 (comme kubectl) pour la validation ; le server: stocké n'est jamais réécrit // forme (sans DNS) ; résolution groupée ci-dessous
		if err != nil {
			return nil, "", nil, kubeServerError(ciStr(cl, "server"), err)
		}
		serverNames = append(serverNames, h)
		if v, _ := ciGet(cl, "insecure-skip-tls-verify"); v == true {
			warnings = append(warnings, fmt.Sprintf("cluster %q : certificat de l'API non vérifié (insecure-skip-tls-verify)", name))
		}
	}
	for host, err := range checkResolvedAllP(serverNames, priv) { // en parallèle, dans un délai total borné
		if err != nil {
			return nil, "", nil, kubeServerError(host, err)
		}
	}
	for _, u := range ciList(k, "users") {
		user := ciMap(u, "user")
		for _, bad := range []string{"exec", "auth-provider"} {
			if _, p := ciGet(user, bad); p {
				return nil, "", nil, errors.New("kubeconfig refusé : exécution de commande (exec, auth-provider) ; fournir un jeton ou un certificat en ligne")
			}
		}
		for _, bad := range userKubeFileKeys[1:] {
			if _, p := ciGet(user, bad); p {
				return nil, "", nil, errors.New("kubeconfig refusé : fichier du poste ; utiliser la forme « -data » ou un jeton")
			}
		}
	}
	for _, c := range ciList(k, "contexts") {
		contexts = append(contexts, ciStr(c, "name"))
	}
	sort.Strings(contexts)
	sort.Strings(warnings)
	return contexts, ciStr(k, "current-context"), warnings, nil
}

// userKubeconfigServers : « server: » de chaque cluster d'un fichier du coffre (revérifiés avant chaque appel, D1).
func userKubeconfigRecheck(raw []byte, priv bool) error {
	_, _, _, err := parseUserKubeconfigP(raw, priv)
	return err
}

// withDefaultHTTPSPort : « https://hôte » (ou « https://hôte/chemin ») sans port reçoit 443, comme kubectl ; une valeur déjà munie d'un port, ou qui n'est
// pas en https, est rendue telle quelle (la forme est jugée ensuite).
func withDefaultHTTPSPort(server string) string {
	s := strings.TrimSpace(server)
	const pre = "https://"
	if len(s) <= len(pre) || !strings.EqualFold(s[:len(pre)], pre) {
		return server
	}
	rest := s[len(pre):]
	auth, tail := rest, ""
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		auth, tail = rest[:i], rest[i:]
	}
	hasPort := false
	if strings.HasPrefix(auth, "[") {
		hasPort = strings.Contains(auth, "]:")
	} else {
		hasPort = strings.Contains(auth, ":")
	}
	if auth == "" || hasPort {
		return server
	}
	return s[:len(pre)] + auth + ":443" + tail
}

// kubeFormHint : forme attendue du « server: » d'un kubeconfig.
const kubeFormHint = "forme attendue du server: https://hôte[:port] (port facultatif, 443 par défaut ; ni identifiant, ni requête)"

// kubeServerError : refus d'un « server: » de kubeconfig, avec sa raison quand elle se lit dans l'adresse elle-même : forme, IP privée (paramètre de
// l'administrateur), IP réservée ; pour un NOM, texte sans distinction (la résolution ne doit pas servir à cartographier le réseau interne).
func kubeServerError(server string, err error) error {
	he := &HostError{Reason: HostRefusalCategory(err)}
	if he.Reason == "" {
		he.Reason = "range"
	}
	var orig *HostError
	if errors.As(err, &orig) && orig.Reason == "form" {
		he.Detail = kubeFormHint
		return he
	}
	host := strings.TrimSpace(server)
	if i := strings.Index(host, "://"); i >= 0 {
		host = host[i+3:]
	}
	if i := strings.IndexByte(host, '/'); i >= 0 {
		host = host[:i]
	}
	if h, _, serr := net.SplitHostPort(host); serr == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if a, perr := netip.ParseAddr(host); perr == nil {
		a = a.Unmap()
		private := false
		for _, p := range privatePrefixes {
			private = private || p.Contains(a)
		}
		if private && !ipBlockedAlways(a) {
			he.Detail = "réseau privé non autorisé par l'administrateur (users.allowPrivateNetworks ou option du compte)"
		} else {
			he.Detail = "adresse réservée (loopback, link-local, métadonnées, multicast ou plage réservée), toujours refusée"
		}
		return he
	}
	he.Detail = "le serveur doit être un nom public qui se résout en une adresse publique, ou une IP publique"
	return he
}

// ipBlockedAlways : l'adresse est dans une plage toujours refusée (jamais admise par allowPrivateNetworks).
func ipBlockedAlways(a netip.Addr) bool {
	a = a.Unmap().WithZone("")
	if !a.IsValid() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsMulticast() || a.IsUnspecified() {
		return true
	}
	for _, p := range alwaysBlockedPrefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}
