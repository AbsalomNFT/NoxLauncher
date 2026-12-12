# Nox Launcher — Absalom Studio

`NoxLauncher.exe` regroupe les serveurs d'Absalom Studio par jeu, vérifie que le
jeu et son client multijoueur sont installés, puis lance la connexion.

| Jeu | Client | Lien de connexion |
|---|---|---|
| Hogwarts Legacy | Arcane MP (`ArcaneMPLauncher.exe`) | `arcanemp://hôte:port?password=…` |
| GTA V | FiveM (`FiveM.exe`) | `fivem://connect/hôte:port` |
| GTA VI | à venir (SixM non annoncé) | — |

## Publier une mise à jour
1. Modifie le code dans `source\`.
2. Dans ce dossier, lance :
   ```
   .\publier.ps1 1.0.1 "Ce qui change"
   ```
   Le script fait le commit, crée le tag `v1.0.1` et l'envoie sur GitHub.
3. GitHub Actions compile `NoxLauncher.exe` et crée la release (2 à 3 minutes).
4. Chaque launcher vérifie GitHub au démarrage puis toutes les 30 minutes,
   télécharge la nouvelle version en arrière-plan (empreinte SHA-256 vérifiée),
   et l'installe au lancement suivant ou dès que le joueur clique « Redémarrer ».

Les joueurs ne peuvent télécharger les releases que si le repo est **public**.
Tant qu'il est privé, les launchers restent sur leur version sans erreur.

## Serveurs : `servers.json`
Ce fichier est aussi lu en ligne depuis la branche `main` du repo (champ `remote`) :
pousser une modification suffit pour mettre à jour la liste chez tous les joueurs,
sans nouvelle version de l'exe.
```json
{ "id": "lumos", "game": "hogwarts", "name": "Lumos RP",
  "address": "ton-ip-ou-domaine:27020", "password": "",
  "status": "open", "discord": "", "website": "" }
```
- `game` : `hogwarts`, `gta5` ou `gta6` · `status` : `open`, `soon`, `maintenance`, `closed`.
- Attention : une fois le repo public, tout ce qui est dans ce fichier (mot de passe
  compris) est visible par tous.

## Détection
- **Jeux** : bibliothèques Steam, manifestes Epic Games, Rockstar Games Launcher, `XboxGames`.
- **Clients** : lien `arcanemp://` / `fivem://` enregistré dans Windows, puis dossiers
  habituels sur tous les disques. Sinon : bouton **Localiser**.
- Réglages du joueur : `%APPDATA%\NoxLauncher\settings.json`.

## Compiler à la main
Go 1.24+ et MinGW-w64, dans `source\` : dézippe `native.zip`, puis
```
set CGO_ENABLED=1
go build -trimpath -ldflags "-H windowsgui -s -w -X main.appVersion=1.0.0" -o ..\NoxLauncher.exe .
```
`native.zip` contient la bibliothèque webview (MIT) et l'en-tête WebView2 (licence
Microsoft). Polices : Cinzel, Cormorant Garamond, Inter (SIL OFL).
