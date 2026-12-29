# Construction

Le binaire est le mode d'installation : quelqu'un télécharge un fichier et
l'exécute, sans Go, sans runtime, sans dépendance système.

## En local

```
make build      # binaire dans .tmp/
make test
make race       # demande un compilateur C
make lint
make sec
make vulncheck
make cover
make tools      # installe golangci-lint et govulncheck
```

Sans `make` :

```
go build -o .tmp/ ./cmd/figurine-wow
```

`makefile.local` porte ce qui est propre au poste et n'est pas versionné. C'est
là que se posent `GOTMPDIR` et `GOCACHE` sur une machine dont l'antivirus met en
quarantaine les exécutables au moment où le linker les produit.

## Les cibles publiées

Windows, Linux et macOS en `amd64`, plus `arm64` pour les deux derniers. Le
module est en Go pur, sans cgo : une seule machine les produit toutes, avec
`make binaries`. La même cible sert en local et à la publication.

macOS est compilé, pas testé.

## Publier une version

1. Donner son numéro, sa date et son titre à la section `[Non publié]` du
   `CHANGELOG.md`, et la faire relire en pull request.
2. Poser le tag `vX.Y.Z` sur `master`.
3. Relire le brouillon créé par le workflow, puis le publier.

Une section absente arrête la publication avant la compilation.

Chaque archive porte le binaire, `LICENSE`, `NOTICE` et `THIRD-PARTY-NOTICES`.
`SHA256SUMS` est calculé sur les archives, et l'attestation de provenance se
vérifie avec `gh attestation verify`.

Le binaire Windows n'est pas signé : SmartScreen affichera un avertissement au
premier lancement.
