# Politique de sécurité

English: [SECURITY.md](SECURITY.md)

## Signalement

Passer par le signalement privé de vulnérabilité de GitHub sur ce dépôt. Jamais
par une issue publique.

## Périmètre

**Le secret du client Blizzard.** L'outil le lit dans l'environnement et ne
l'envoie qu'au service d'authentification de Battle.net. Le retrouver dans une
fiche, un message d'erreur ou le cache est un défaut.

**La lecture de fichiers venus d'ailleurs.** Modèles et tables peuvent être
téléchargés. Un fichier malformé qui ferait autre chose qu'échouer proprement est
un défaut, comme un chemin d'écriture hors du cache ou de la sortie demandée.

## Hors périmètre

- La disponibilité et le contenu de wago.tools et de l'API de Blizzard.
- Une fiche `.json` modifiée à la main par la personne qui lance l'outil.
