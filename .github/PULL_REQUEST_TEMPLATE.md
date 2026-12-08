## Résumé des changements
- ...

## Checklist avant merge
- [ ] `go vet ./...` et `go test ./...` passent sur `config/includes.chroot/usr/local/src/apeos`
- [ ] `sh -n` passe sur tous les scripts et hooks modifiés
- [ ] Aucun secret, clé API, fichier `.DS_Store` ou binaire volumineux ajouté
- [ ] Testé sur `arm64` et/ou `amd64`
