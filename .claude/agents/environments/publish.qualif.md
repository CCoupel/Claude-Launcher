# Publish — QUALIF (projet Claude-Launcher)

Procédure projet de PUBLISH QUALIF (chargée par `deployer`, Tâche PUBLISH QUALIF). Remplace la construction locale
par buildah, impossible dans un projet d'identité du launcher (décision utilisateur, `_work/reports/infra-buildah.md`).

## 1. Binaires de test (MooseFS)

Promotion du candidat de BUILD vers `build/qualif_v<X.Y.Z>/` (copie, zéro rebuild), comme avant.

## 2. Image du launcher du cluster — workflow GitHub

L'image `ghcr.io/ccoupel/claude-launcher-qualif:v<X.Y.Z.a>` est construite et poussée par le workflow
`.github/workflows/qualif-image.yml` (même `deploy/image/Dockerfile` et `deploy/image/build.sh` que la release,
`BUILDAH=sudo buildah` sur le runner, jeton `GITHUB_TOKEN`, aucun secret nouveau). Jamais écrit dans le paquet PROD.

Déclencheur : push du tag `qualif/v<X.Y.Z.a>` (utilisable depuis la branche milestone sans passer par main ;
ne touche ni `main`, ni les tags de release `v*`). La version du tag doit égaler `version` de `.claude/project-config.json`.

```bash
V=v<X.Y.Z.a>
git tag "qualif/$V" <commit-milestone-poussé> && git push origin "qualif/$V"
gh run watch "$(gh run list --workflow qualif-image.yml --limit 1 --json databaseId --jq '.[0].databaseId')" --exit-status
```

Lire l'empreinte : résumé du job (`gh run view <id> --log | grep 'ghcr.io/.*@sha256'`) ou
`docker buildx imagetools inspect ghcr.io/ccoupel/claude-launcher-qualif:$V --format '{{json .Manifest.Digest}}'`.
Puis DEPLOY QUALIF (`deploy.qualif.md`) avec `image.tag=$V` et `image.digest=<empreinte>`.

Prérequis : le jeton qui pousse le tag `qualif/*` doit pouvoir écrire `.github/workflows/` (permission
« Workflows: Read and write ») tant que le fichier n'est pas sur la branche poussée ; première publication :
rendre le paquet `claude-launcher-qualif` public (voir `deploy.qualif.md`).

## Échec

Run rouge → `PUBLISH FAILED` au teamleader avec le log du job ; retag après correction : supprimer le tag
(`git push origin :refs/tags/qualif/$V`) puis le reposer sur le nouveau commit.
