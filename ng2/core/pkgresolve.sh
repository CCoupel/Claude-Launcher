# cl_pkgs_for <gestionnaire> : noms de CL_PKGS à installer avec ce gestionnaire (apt, apk, dnf, zypper), un seul
# appel, résultat sur la sortie standard séparé par des espaces. Fonction commune au bootstrap de l'admin et à celui des
# utilisateurs (même règle que core.ResolvePackages) : entrée sans préfixe, ou préfixée par ce gestionnaire (yum et
# microdnf valent dnf) ; entrée d'un autre gestionnaire ignorée (ligne sur la sortie d'erreur) ; tout autre préfixe fait
# partie du nom (`libc6:i386`) ; doublons retirés sur le nom. Découpage de CL_PKGS sur les espaces seulement.
cl_pkgs_for() {
  _m=$1; _out=
  set -f
  for _e in $CL_PKGS; do
    case $_e in
      apt:*|apk:*|dnf:*|zypper:*|yum:*|microdnf:*)
        _p=${_e%%:*}; _n=${_e#*:}
        case $_p in yum|microdnf) _p=dnf ;; esac
        if [ "$_p" != "$_m" ]; then echo "  paquet ignoré (autre gestionnaire que $_m) : $_e" >&2; continue; fi ;;
      *) _n=$_e ;;
    esac
    [ -n "$_n" ] || continue
    case " $_out " in *" $_n "*) ;; *) _out="$_out $_n" ;; esac
  done
  echo $_out
  set +f
}
