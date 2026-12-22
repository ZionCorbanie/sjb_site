# Sjb site
Een nieuwe, snelle en veilige site voor Sint Jansbrug gemaakt met Go, Tailwind, Templ en HTMX.

* Go - Backend
* Tailwind - CSS
* Templ - Templating
* Htmx - Frontend framework

## Makefile
De makefile zorgt ervoor dat je makkelijk de site kan draaien en bouwen. 

`make docker-dev` start de development-omgeving (met Air, templ-watch en Tailwind-watch).

`make docker-up` bouwt de productie-image opnieuw en start deze (`docker compose -f ./dev/docker-compose.yml up -d --build`). De productie-image bevat de gecompileerde Go-binary, alle gegenereerde `*_templ.go`-code, de gebouwde CSS en de gedownloade JavaScript-libraries. De build gebruikt `dev/.env` voor configuratie; zet daarin onder andere `ENVIRONMENT=production` en de database-/POS-instellingen. De container luistert op poort `4000` (met `APP_PORT` aan te passen in de host-poortmapping).

Alle gegenereerde bestanden staan niet in git: `internal/templates/**/*_templ.go`, `static/css/style*.css`, `static/css/sweetalert2.min.css` en de vendor-JavaScript-libraries in `static/script/` worden door Docker (of `make vendor-assets` / `make tailwind-build` / `make templ-generate`) aangemaakt. `npm ci` downloadt de vastgepinde versies uit `package-lock.json`.

## Ports

* 4000 - Site (80 in de dev env)
* 3333 - PhpMyAdmin (database)

## Dev database

In de development-omgeving vult de app bij het opstarten automatisch alle tabellen met voorbeelddata. Ontbrekende testleden en lidmaatschappen worden ook aangevuld als er al andere leden in de database staan. De testdata bevat leden uit meerdere jaarlagen (2021 t/m 2026) en lidmaatschappen van commissies, besturen, jaarclubs, het gilde, het huis, onderverenigingen, werkgroepen en de barploeg, inclusief historische lidmaatschappen en meelopers.

Accounts met een vast wachtwoord:

* `admin` / `admin123` (admin)
* `lid` / `lid123` (lid)
* `lotte` / `lotte123` (lid)
* `oudlid` / `oudlid123` (oud lid)

De overige testleden hebben allemaal het wachtwoord `lid123`. Hun gebruikersnamen zijn `voornaam.achternaam`, bijvoorbeeld `sanne.bakker` en `koen.vermeulen`.

## Dir structuur

`internal/`: Hier staat alle code buiten de router
`cmd/main.go`: Entrypoint van de site en waar de router staat
`static/`: static fileserver gaat hieruit
`dev/`: scriptjes en tools

## Pas en BEER

De kassakoppeling gebruikt de TPAPI-POS JSON REST API en uitsluitend omgevingsvariabelen. Zet nooit kassagegevens in de repository of in een gecommit bestand.

* `POS_URL` - basis-URL van de REST-API, bijvoorbeeld `http://host:3064/api` of via SSL `https://host/shield/api`. De client voegt zelf `/v1/<POS_DATABASE>/` toe.
* `POS_DATABASE` - naam van de unTill-database (verplicht, hoofdlettergevoelig). Deze staat in de unTill-omgeving/Backoffice of in de unTill-configuratie.
* `POS_USERNAME`, `POS_PASSWORD` - inloggegevens van een TPAPI-gebruiker voor Basic auth. Geef deze gebruiker in unTill Backoffice minimaal de rechten **Backoffice view** (artikelen), **Client management** (klanten) en **Reporting** (omzettransacties).
* `POS_APP_TOKEN` - TPAPI-apptoken van unTill; `POS_APP_NAME` is optioneel (standaard `SintJansbrug`). De client stuurt de header `AppToken: <token>:<appname>` mee.
* `POS_TIMEOUT` - HTTP-timeout per kassa-verzoek (standaard `2m`).
* `BEER_SYNC_ENABLED` - automatische synchronisatie aan of uit (standaard `true`).
* `BEER_SYNC_TIME` - tijdstip van de dagelijkse sync in `Europe/Amsterdam` (standaard `10:15`).
* `BEER_CORRECTION_DAYS` - aantal afgesloten kassadagen dat automatisch opnieuw wordt opgehaald (standaard `7`).
* `BEER_WORKER_INTERVAL` - interval waarop de achtergrondworker de wachtrij controleert (standaard `1m`).

De REST-API van unTill Server draait standaard op `UNTILLSRV_PORT + 4`. Bij de standaard `UNTILLSRV_PORT=3060` is dat poort `3064`. De OpenAPI-documentatie van de kassa is bereikbaar op `http://<kassa>:3064/api/` (specificatie op `/api/openapi.yaml`).

Synchroniseren en backfillen gebeurt via **Beheer → Pas en BEER** (`/admin/pas`). De webapplicatie start zelf de achtergrondworker; een losse CLI is niet nodig.

## Veiligheid

Met gorm en templ zijn we volledig beschermd tegen sql injection en xss attacks.
Op alle niet-publieke routes staan middleware voor admin of leden privileges.
