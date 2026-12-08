# Contrat — v8.0.0 « Règle unique et isolation par identité » **[DRAFT, à compléter au jalon V0]**

> Décisions de l'utilisateur (2026-12-01), analyse : `_work/reports/analyse-unification-admin-utilisateur.md` (révisions 2 à 5).
> **[BREAKING]** par rapport au contrat v7 (`user-backends.md` §1, H1 « racine de l'admin inchangée ») : identité unique
> `<auth>-<id>`, `_admin` supprimé, arborescence `<stockage>/<identité>/<catégorie>/<projet>`, ancien format non lu.
> V0 complétera §1 à §3 (identité, arborescence, objets). Seule la section V4 est fixée ici.
>
> **Note v7.2.0 (#363)** : le compagnon de fichiers (`user-backends.md` §4 bis) s'appelle `cl-<h8>--files-<backend>` et porte
> `cl.companion=files`, `cl.user`, `cl.backend`, sans `cl.launcher=ng2`. Son nom, ses labels et son montage
> (`PROJETS/` du stockage, jamais `.claude`) sont **à reprendre au jalon V0** avec le nommage commun de la v8 et
> l'arborescence `<stockage>/<identité>/…` (le compagnon montera le dossier de l'identité, toujours sans `.claude`).

## V4 — Launcher natif (exe Windows, hub Linux, mode poste)

### Deux configurations (décision de l'utilisateur)
| Mode | Racine configurée | Identité | Projets |
|---|---|---|---|
| **A — dossier d'identité** (indépendant de l'authentification) | la racine **est** le dossier d'une identité : `GITHUB_DIRS=/chemin/<auth>-<user>` | `IDENTITY` vide → identité **déduite** : le nom du dossier racine s'il est de la forme `<auth>-<id>`, sinon `local-<utilisateur du système>` | `<racine>/<catégorie>/<projet>` |
| **B — stockage + identité** (cohérent avec le SaaS) | la racine est **le stockage** : `GITHUB_DIRS=/chemin` | **obligatoire** : `IDENTITY=<auth>-<id>` (ex. `github-10201362`, `local-admin`) | `<racine>/<identité>/<catégorie>/<projet>`, la même arborescence qu'en mode serveur |

- **Syntaxe** (`config.conf`, rubrique Launcher) :
  - `GITHUB_DIRS` est inchangé (une ou plusieurs racines) ;
  - nouvelle clé **`IDENTITY`** : vide (mode A) ou `^(github-[1-9][0-9]{0,18}|local-[a-z0-9][a-z0-9-]{0,40})$` (mode B) ;
  - option de ligne de commande équivalente : `--identity <auth>-<id>` ; variable d'environnement : `CL_IDENTITY` ;
  - une valeur invalide → refus de démarrer avec un message nommé.
  - Une seule identité par launcher natif : plusieurs racines, toutes pour cette identité.
- **Choix du mode** : `IDENTITY` posée → mode B ; vide → mode A. Aucune autre clé.

### Comportement identique dans les deux modes
- **Isolation** : l'arbre ne montre **que** les projets de l'identité.
  - Mode A : tout ce qui est sous la racine.
  - Mode B : seulement `<racine>/<identité>/` ; les dossiers d'autres identités du même stockage ne sont ni listés ni lus.
  - Les objets créés (conteneurs, StatefulSets) portent `cl.user=<identité>` et le nom commun de la v8. La découverte ne retient que `cl.user=<identité>`, même sur un backend partagé.
- **`.claude`** : `<racine de l'identité>/.claude`, c'est-à-dire `<racine>/.claude` (A) ou `<racine>/<identité>/.claude` (B), sauf `CLAUDE_CONFIG_DIR` explicite. Il n'est pas partagé entre identités.
- **Consommation** : celle de l'identité, avec la même règle de source qu'en mode serveur : jeton `setup-token` collé (coffre de l'identité, sous la config du poste), sinon les identifiants `.credentials.json` du `.claude` de l'identité.
- **Fichiers dans le navigateur** :
  - serveur de maquettes du poste (8765) ;
  - correspondance `CL_BROWSER_PATH_MAP` calculée depuis la racine de l'identité ;
  - en mode B, l'URL a la **même forme que le SaaS**, `…/files/<identité>/<cat>/<proj>/…`.
- **Jetons** : jeton GitHub et jeton claude dans le coffre de l'identité ; injection dans les sessions par le canal unique (`source-file` tmpfs, `user-backends.md` §8).

### Sans authentification (mode A, et mode B déclaratif)
- Le launcher natif **ne vérifie pas** l'identité auprès de GitHub : c'est le poste de son propriétaire.
- L'identité sert à **ranger et isoler** (dossiers, labels, `.claude`). Ce n'est **pas** une frontière de sécurité : un processus du poste peut lire les autres dossiers du stockage. Cette limite est écrite dans la documentation.
- L'isolation forte (identité vérifiée) reste celle du **mode serveur** (oauth2-proxy).
- Un poste en mode B qui déclare l'identité d'un autre compte voit les projets de cet autre compte sur un stockage partagé. C'est la responsabilité du propriétaire du poste, comme le backend partagé (D2).

### Migration d'un poste v6/v7
- Mode A : rien à déplacer, la racine actuelle devient le dossier d'identité. Seuls les conteneurs locaux sont recréés (nouveau nommage, labels `cl.user`).
- Mode B : déplacer `<racine>/<cat>/<proj>` vers `<racine>/<identité>/<cat>/<proj>` (procédure de `migration-v8.md`, `migrate --check`).

### Estimation V4
- Mode A : 3 à 4 j.
- Mode B en plus : 1 à 2 j (identité déclarée, sous-dossier, URL de la forme SaaS).
- **Total V4 : 4 à 6 j.**
