# Cibles en anglais, commentaires en français : convention des autres projets.

BINAIRE   ?= figurine-wow
VERSION   ?= dev
LDFLAGS    = -s -w -X main.version=$(VERSION)
SORTIE    ?= .tmp

# makefile.local porte ce qui est propre au poste — GOTMPDIR, GOCACHE — et n'est
# pas versionné. Passer par le Makefile plutôt que d'appeler go à la main : une
# commande tapée directement perd ces variables, et l'échec est intermittent.
-include makefile.local

.PHONY: build test race lint vulncheck sec cover binaries clean tools

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(SORTIE)/ ./cmd/figurine-wow

# PKG et RUN restreignent la portée sans sortir du Makefile.
PKG ?= ./...
RUN ?=

test:
	go test $(if $(RUN),-run '$(RUN)') $(PKG)

race:
	CGO_ENABLED=1 go test -race ./...

lint:
	golangci-lint run

vulncheck:
	govulncheck ./...

# gosec tourne dans golangci-lint et non en outil séparé : sa dernière version
# publiée ne lit pas les données d'export de Go 1.27, celle qu'embarque
# golangci-lint les lit. Les tests en sont exclus, ils fabriquent des fichiers
# binaires à coups de conversions que gosec signale toutes.
sec:
	golangci-lint run --tests=false --enable-only gosec --max-same-issues 0

cover:
	go test -coverprofile=$(SORTIE)/couverture.out ./...
	go tool cover -html=$(SORTIE)/couverture.out

# Go pur, sans cgo : une seule machine produit toutes les cibles.
CIBLES = windows/amd64 linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

binaries:
	@for cible in $(CIBLES); do \
	  os=$${cible%/*}; arch=$${cible#*/}; ext=; \
	  [ "$$os" = windows ] && ext=.exe; \
	  echo "$$os/$$arch"; \
	  CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "$(LDFLAGS)" \
	    -o "dist/$(BINAIRE)_$${os}_$${arch}$$ext" ./cmd/figurine-wow || exit 1; \
	done

clean:
	rm -rf $(SORTIE) dist

# Versions épinglées et partagées avec le workflow : un numéro changé ici se
# change aussi là-bas. En @latest, le poste prend du retard dès qu'une version
# sort, et le contrôle échoue en intégration continue sur du code que personne
# n'a touché.
GOLANGCI_VERSION    ?= v2.14.0
GOVULNCHECK_VERSION ?= v1.7.0

tools:
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)
	go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
