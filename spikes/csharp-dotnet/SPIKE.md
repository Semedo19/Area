# Spike C# / .NET

## TIMEBOX

- **Temps passé :** ~10 minutes
- **Timebox prévue :** 30 minutes

## WHERE

Les trois points de la cible sont atteints :

- ✅ serveur en écoute sur le port 8080
- ✅ `GET /ping` répond `{"status":"ok"}` (`Content-Type: application/json`)
- ✅ port lu depuis une variable d'environnement (`ASPNETCORE_HTTP_PORTS`), aucune valeur en dur dans le code

Vérifié avec `curl -i http://localhost:8080/ping`.

**Démarrage simple :**

- **Installation :** le SDK est dans les dépôts Ubuntu, donc un seul `sudo apt install dotnet-sdk-10.0`.
- **Template :** `dotnet new web` génère un serveur minimal prêt à lancer. Il a suffi de remplacer la route par défaut par `/ping`.

## WHAT TOOK THE MOST TIME

**Comprendre comment .NET choisit le port à partir de l'environnement.**

- Le port n'est pas défini dans le code mais dans la configuration, répartie sur plusieurs couches : `appsettings.json`, `appsettings.{Environment}.json`, variables d'environnement, arguments de ligne de commande.
- `Properties/launchSettings.json` définit les variables d'environnement utilisées par `dotnet run`, et ne sert qu'en local.
- Son `applicationUrl` est converti en `ASPNETCORE_URLS`, qui est **prioritaire** sur `ASPNETCORE_HTTP_PORTS`. Tant que cette ligne était là, le serveur restait sur 5099 malgré la variable. Ordre de priorité : code > `URLS` > `HTTP_PORTS` > défaut.

## TO GO FURTHER

- **Écrire le code « proprement » :** le spike reste très « Python-like », avec du code en script directement dans `Program.cs` et un objet anonyme `new { status = "ok" }` renvoyé à la volée. Pour aller plus loin, il faudrait passer par des variables et des types explicites (par exemple un type dédié pour la réponse), plus proches des conventions C#.
