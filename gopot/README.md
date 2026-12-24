# gopot

Honeypot léger à faible interaction, écrit en Go sans dépendance externe.

| Service | Port | Ce qui est capturé |
|---|---|---|
| FTP | 2121 | identifiants, commandes |
| Telnet | 2323 | identifiants |
| HTTP | 8080 | requêtes, user-agent, identifiants du faux panneau admin |

Aucune commande reçue n'est exécutée et aucune connexion n'est jamais acceptée.

## Utilisation

```bash
go run .                     # écoute en local seulement
go run . -host 0.0.0.0       # expose le honeypot
go run . -telnet ""          # désactive un service
go test ./...
```

Docker :

```bash
docker build -t gopot .
docker run --read-only --cap-drop ALL -p 21:2121 -p 23:2323 -p 80:8080 -v gopot-data:/data gopot
```

Les événements sont écrits au format JSON Lines sur la sortie standard et dans `events.jsonl`.

## Protections

200 connexions au total, 5 par IP (ou par réseau /64 en IPv6), 30 secondes par session, 16 Ko et 30 lignes par session.
Au-delà de `-max-log` (50 Mo), le journal est renommé en `.1` (une seule archive).

## Limites

- Faible interaction : un attaquant expérimenté peut reconnaître le leurre.
- Pas de service SSH.

## Avertissement

Déployez uniquement sur une machine que vous administrez, isolée du reste du réseau.
Le journal contient des adresses IP et des mots de passe saisis (parfois réels) :
protégez-le, limitez sa durée de conservation (RGPD) et ne le publiez pas.

Licence MIT.
