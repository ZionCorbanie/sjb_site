# Sjb site
Een nieuwe, snelle en veilige site voor Sint Jansbrug gemaakt met Go, Tailwind, Templ en HTMX.

* Go - Backend
* Tailwind - CSS
* Templ - Templating
* Htmx - Frontend framework

## Makefile
De makefile zorgt ervoor dat je makkelijk de site kan draaien en bouwen. 

`make docker-dev` zorgt ervoor dat je niet elke keer opnieuw moet builden bij veranderingen.

Momenteel werkt alleen de dev omgeving, maar er is ook een productie omgeving.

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

De kassakoppeling gebruikt uitsluitend omgevingsvariabelen. Zet nooit kassagegevens in de repository of in een gecommit bestand.

* `POS_URL` - SOAP-endpoint van de kassa, bijvoorbeeld `http://host:3063/soap/ITPAPIPOS`. Een WSDL-URL (`.../wsdl/ITPAPIPOS` of `...?wsdl`) wordt ook herkend; het echte SOAP-adres wordt dan uit de WSDL gehaald.
* `POS_USERNAME`, `POS_PASSWORD`, `POS_APP_TOKEN` - inloggegevens voor de TPAPI.
* `POS_APP_NAME` - naam van de applicatie richting de kassa (standaard `SintJansbrug`).
* `POS_TIMEOUT` - HTTP-timeout per kassa-verzoek (standaard `2m`).
* `BEER_SYNC_ENABLED` - automatische synchronisatie aan of uit (standaard `true`).
* `BEER_SYNC_TIME` - tijdstip van de dagelijkse sync in `Europe/Amsterdam` (standaard `10:15`).
* `BEER_CORRECTION_DAYS` - aantal afgesloten kassadagen dat automatisch opnieuw wordt opgehaald (standaard `7`).
* `BEER_WORKER_INTERVAL` - interval waarop de achtergrondworker de wachtrij controleert (standaard `1m`).

Handmatig synchroniseren of backfillen kan met de CLI:

```bash
go run ./cmd/beersync -sync
go run ./cmd/beersync -from 2026-01-01 -to 2026-06-30 -process -limit 25
go run ./cmd/beersync -day 2026-12-20 -process
```

## Veiligheid

Met gorm en templ zijn we volledig beschermd tegen sql injection en xss attacks.
Op alle niet-publieke routes staan middleware voor admin of leden privileges.
