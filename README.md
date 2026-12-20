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

## Veiligheid

Met gorm en templ zijn we volledig beschermd tegen sql injection en xss attacks.
Op alle niet-publieke routes staan middleware voor admin of leden privileges.
