# Spike Ruby

## TIMEBOX

* Temps passé : ~XX minutes
* Timebox prévue : 30 minutes

## WHERE

Les trois points de la cible sont atteints :

* ✅ serveur en écoute sur le port 8080
* ✅ `GET /ping` répond `{"status":"ok"}` (Content-Type: application/json)
* ✅ port lu depuis une variable d'environnement (`PORT`), aucune valeur en dur dans le code

Vérifié avec `curl -i http://localhost:8080/ping`.

Démarrage simple :

* Installation : Ruby est dans les dépôts Ubuntu, un seul `sudo apt install ruby` suffit. Aucune dépendance externe : le module `socket` fait partie de la bibliothèque standard.
* Code : grâce à un tutoriel bien écrit, j'ai rapidement eu un serveur de base avec une route `/ping` qui répondait « pong ». Ruby est un langage orienté objet, donc le découpage en classes est naturel et lisible : `HttpServer` accepte les connexions, `Router` choisit la réponse selon la méthode et le chemin, `HttpResponse` construit la réponse HTTP.

## WHAT TOOK THE MOST TIME

Les détails réseau, parce qu'on écrit la réponse HTTP à la main, sans framework.

* Changer le port : le tutoriel utilisait le port 3000 écrit en dur. Le passer en variable d'environnement est simple (`ENV.fetch('PORT')`), mais le port 8080 était déjà occupé (`Errno::EADDRINUSE`) et `lsof -i :8080` ne montrait rien : sans `sudo`, `lsof` ne liste que nos propres processus.
* Le format HTTP : il faut utiliser `\r\n` comme fin de ligne, et sans `Content-Length` le client ne sait pas où s'arrête le corps de la réponse.
* Le corps exact : le heredoc du tutoriel ajoutait un saut de ligne après le corps, donc la réponse n'était pas exactement `{"status":"ok"}`.
* Les codes de statut : le tutoriel renvoyait toujours `200 OK`, même pour « Page non trouvée ». Il a fallu que le `Router` renvoie aussi le statut pour avoir un vrai 404.

## TO GO FURTHER

* Utiliser une bibliothèque comme WEBrick, Rack ou Sinatra pour ne plus gérer le protocole HTTP à la main : en-têtes, statuts, `Content-Length`…
* Lire la requête en entier (en-têtes et corps) : pour l'instant, le serveur ne lit que la première ligne.
* Gérer plusieurs connexions en parallèle, par exemple avec des threads : le serveur actuel traite les requêtes une par une.
* Générer le JSON avec la bibliothèque `json` (`{ status: 'ok' }.to_json`) au lieu d'écrire la chaîne à la main.