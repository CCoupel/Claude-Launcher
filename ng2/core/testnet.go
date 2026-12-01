package core

// DisableExternalNetworkForTests : à appeler au début de TestMain — tout service EXTERNE joint par le code du launcher (API GitHub, raw GitHub, résolution des comptes, relevé de la
// consommation de claude) est dirigé vers une adresse de boucle locale fermée : refus immédiat, jamais le réseau réel (un test qui dépend de la réponse d'un service externe est
// instable : ce qu'il voit change avec le réseau du poste). Un test qui veut une réponse installe son propre faux serveur (SetClaudeUsageURLForTest, GithubUsersURL, ApiBase, SetRawBase…).
// La garde de la CI (scripts/netguard-proxy.py) échoue si un test atteint tout de même un hôte externe.
func DisableExternalNetworkForTests() {
	const dead = "http://127.0.0.1:1"
	ApiBase.Set(dead)
	SetRawBase(dead)
	githubAPIBase = dead
	GithubUsersURL = dead + "/users/"
	usageURL = dead + "/api/oauth/usage"
	claudeUsageBase.Store(strPtr(dead + "/api/oauth/usage"))
}

func strPtr(s string) *string { return &s }
