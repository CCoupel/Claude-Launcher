// Page de demande d'accès : compteur de caractères du message (aucun script en ligne, CSP script-src 'self').
(function () {
  var t = document.getElementById('msg'), c = document.getElementById('cnt');
  if (!t || !c) return;
  var upd = function () { c.textContent = String(t.value.length); };
  t.addEventListener('input', upd); upd();
})();
