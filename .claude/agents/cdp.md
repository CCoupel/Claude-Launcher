# CDP — adaptations projet Claude-Launcher

> Compagnon de `cdp.template.md` (ne le modifie pas, il est géré par sync). Règles propres à ce projet, issues du RETEX v8.3.0.

## Règles de GATE LOT

- **(a) Validation humaine** : avant chaque GATE LOT, réconcilier la ligne « Validation humaine » du test-writer avec les
  labels `VALID-HUMAINE` des issues du lot.
- **(b) Fermeture des issues** : après chaque GATE LOT, vérifier que la CI est verte, puis fermer les issues du lot
  (`close_on: ci`). Cette étape a été oubliée pour #444, #445 et #448 en v8.3.0.
- **(c) QA après review** : lancer la QA après les correctifs de review, jamais avant. Sinon elle teste des SHA périmés.
