# Adaptations projet — publish PROD (Claude-Launcher)

Complète `publish.prod.template.md` (rebuild-ci, tag `v*`, `release.yml`). Ce fichier prime sur le gabarit pour les points suivants.

## Version (étape 1bis du gabarit)

`version_file` = `.claude/project-config.json` : le fichier est un JSON, **pas** une version nue — ne pas le `cat`. Remplacer
`DEV_VERSION=$(cat …)` par :

```bash
DEV_VERSION=$(jq -r .version .claude/project-config.json)   # ex : 8.3.0.4
VERSION=$(echo "$DEV_VERSION" | cut -d. -f1-3)               # 8.3.0
# écriture avant le merge : jq --arg v "$VERSION" '.version=$v' .claude/project-config.json > _work/tmp/pc.json && mv _work/tmp/pc.json .claude/project-config.json
```

## Chart Helm

`release-ng2-cluster` (l.193-194 de `release.yml`) exige `deploy/helm/claude-launcher/Chart.yaml` : `version: X.Y.Z` et
`appVersion: "vX.Y.Z"` égaux au tag. Contrôler avant le tag : `grep -E '^(version|appVersion)' deploy/helm/claude-launcher/Chart.yaml`.
