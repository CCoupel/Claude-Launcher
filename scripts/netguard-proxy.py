#!/usr/bin/env python3
"""Garde « aucun réseau externe » des tests (CI) — proxy HTTP(S) factice qui ENREGISTRE chaque tentative et la refuse (502).

Les tests tournent avec HTTP_PROXY / HTTPS_PROXY vers ce proxy : tout test qui tente de joindre un hôte externe (api.anthropic.com, api.github.com…) par net/http ou curl
y laisse une ligne « MÉTHODE hôte », et la CI échoue. Les adresses de boucle locale (httptest, 127.0.0.1) ne passent pas par un proxy : elles ne sont pas vues.

Usage : netguard-proxy.py <fichier-journal> <fichier-port>   (écrit le port choisi dans <fichier-port>, tourne jusqu'à SIGTERM)
Limite : une résolution DNS directe (net.LookupHost) ou une connexion TCP sans proxy échappe à cette garde ; les tests la couvrent par SetUserHostResolverForTest.
"""
import http.server, socketserver, sys, time

log, portfile = sys.argv[1], sys.argv[2]


class H(http.server.BaseHTTPRequestHandler):
    def _deny(self):
        with open(log, "a") as f:
            f.write("%.3f %s %s\n" % (time.time(), self.command, self.path if self.command == "CONNECT" else self.headers.get("Host", self.path)))
        self.send_response(502)
        self.send_header("content-length", "0")
        self.end_headers()

    do_GET = do_POST = do_PUT = do_DELETE = do_HEAD = do_OPTIONS = do_PATCH = do_CONNECT = _deny

    def log_message(self, *a):
        pass


class S(socketserver.ThreadingMixIn, http.server.HTTPServer):
    daemon_threads = True


s = S(("127.0.0.1", 0), H)
open(portfile, "w").write(str(s.server_address[1]))
s.serve_forever()
