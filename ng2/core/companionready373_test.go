package core

// Fixtures de création (LOT-2.3, revue 3e passe) : CreateProjectFull attend un compagnon PRÊT avant toute création (awaitCompanion). Les faux docker/kubectl écrits à la main
// pour d'autres sujets (nom pris, annulation, outils manquants…) doivent donc décrire un compagnon en marche et prêt.

// compReadyDocker : à insérer dans un faux docker, APRÈS `[ "$1" = "-H" ] && shift 2` et l'écriture du journal. Compagnon `cl-96c3d93c--files-d` (utilisateur github-9, backend d) en marche ;
// la lecture de ses marqueurs répond « ready » ; tout autre exec sur lui réussit sans sortie.
const compReadyDocker = `case "$*" in
  ps*label=cl.companion=files*) echo "cl-96c3d93c--files-d|running|docker.io/library/debian:12|cl.companion=files,cl.backend=d,cl.user=github-9,cl.image=docker.io/library/debian:12"; exit 0 ;;
  exec*--files-d\ *) case "$*" in *ready*) echo ready ;; esac; exit 0 ;;
esac
`

// compReadyKubectl : même rôle pour un faux kubectl (backend k, utilisateur github-9) — à placer dans le `case "$*"` AVANT les autres motifs.
const compReadyKubectl = `  *" get statefulsets"*companion*) echo '{"items":[{"metadata":{"name":"cl-96c3d93c--files-k","labels":{"cl.companion":"files","cl.backend":"k","cl.user":"github-9"}},"spec":{"replicas":1},"status":{"readyReplicas":1}}]}' ;;
  *" exec "*--files-k*) case "$*" in *ready*) echo ready ;; esac ;;
`
