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

## Wachtwoordherstel en e-mail

Op `/wachtwoord-vergeten` kan een lid met gebruikersnaam (`voor.achternaam`) een herstellink aanvragen. De site stuurt een e-mail naar het gekoppelde e-mailadres met een absolute link naar `/wachtwoord-reset/<token>`. De link is standaard 1 uur geldig, kan maar één keer worden gebruikt en een nieuwe aanvraag maakt eerdere ongebruikte links ongeldig. Alleen de SHA-256-hash van het token wordt in de database opgeslagen.

Beheerders kunnen op `/admin/leden/{id}` in het profielformulier optioneel een nieuw wachtwoord voor een lid instellen. Laat de wachtwoordvelden leeg om het bestaande wachtwoord te behouden.

E-mailinstellingen komen uitsluitend uit omgevingsvariabelen. Zet nooit wachtwoorden of tokens in de repository:

* `MAIL_DRIVER` - `log` of `smtp`. Leeg betekent `log` in development en `smtp` in productie.
* `SMTP_HOST`, `SMTP_PORT` - SMTP-server en poort (standaard `587`, of `465` bij `implicit` als de poort leeg is).
* `SMTP_USERNAME`, `SMTP_PASSWORD` - SMTP-inloggegevens; beide leeg laten kan alleen als de SMTP-server geen authenticatie vereist.
* `SMTP_FROM` - afzenderadres, bijvoorbeeld `Sint Jansbrug <no-reply@sintjansbrug.nl>`.
* `SMTP_TLS_MODE` - `starttls` (standaard), `implicit` (meestal poort 465) of `none` voor een vertrouwde lokale relay.
* `SMTP_TIMEOUT` - timeout voor SMTP-verbindingen (standaard `10s`).
* `APP_BASE_URL` - publieke basis-URL voor herstellinks, bijvoorbeeld `https://www.sintjansbrug.nl`. Leeg gebruikt het verzoek-hostadres; stel in productie altijd `APP_BASE_URL` in.
* `PASSWORD_RESET_TTL` - geldigheidsduur van een herstellink (standaard `1h`).

In development (`ENVIRONMENT=development`) logt de `log`-mailer de volledige e-mail inclusief herstellink naar de applicatie-output, bijvoorbeeld met `make docker-dev` in de containerlogs. In productie gebruikt de applicatie standaard echte SMTP-mail en stopt bij een ongeldige SMTP-configuratie. De ontwikkelmock verstuurt geen echte e-mail. De toegangslogger redigeert tokens in `/wachtwoord-reset/...`, zodat ze niet in productielogs terechtkomen.

Op het beheerdashboard staat onder **Systeem** de knop **Testmail sturen**. Die verstuurt via de ingestelde mailer een testmail naar `itb@sintjansbrug.nl` en legt de actie vast in het activiteitenlog. In development verschijnt de testmail in de applicatie-output; in productie gaat hij via SMTP.

## Cloudflare Turnstile op de login

De loginpagina `/login` gebruikt Cloudflare Turnstile als captcha. Het Turnstile-script wordt uitsluitend op de loginpagina geladen en niet in de globale layout. De captcha wordt ingeschakeld met deze omgevingsvariabelen:

* `TURNSTILE_SITE_KEY` - publieke site key voor de widget op de loginpagina.
* `TURNSTILE_SECRET_KEY` - geheime sleutel voor server-side verificatie via Cloudflare siteverify.

Stel beide sleutels in om de captcha te activeren. Als beide leeg zijn, is de captcha uitgeschakeld en logt de applicatie een waarschuwing; als slechts één van de twee is ingesteld, stopt de applicatie bij het starten met een configuratiefout. Voor lokaal ontwikkelen kun je Cloudflare's testkeys gebruiken (deze keuren altijd goed en zijn niet voor productie bedoeld):

* `TURNSTILE_SITE_KEY=1x00000000000000000000AA`
* `TURNSTILE_SECRET_KEY=1x0000000000000000000000000000000AA`

## Media en XpoCie

De mediaomgeving is **alleen voor ingelogde leden** en staat niet openbaar. In de navigatie staat voor leden het kopje **Media** met de subkoppen **Foto's (en video's)**, **Muziek** en **Bromtol**:

* `/media` - overzicht van de mediaomgeving.
* `/media/fotos` - albums in een flex-grid, gesorteerd van nieuw naar oud. Elk album heeft een thumbnail en naam.
* `/media/fotos/{id}` - alle foto's en video's in het album als schone thumbnails zonder bestandsnamen eronder. Klik op een item voor de HTMX-viewer: daar is de bestandsnaam wel zichtbaar, verschijnt eerst de snelle thumbnail en wordt daarna een verkleinde weergaveversie (maximaal 2560 px) op de achtergrond ingeladen en overgezet. Video's krijgen een thumbnail als poster.
* `/media/muziek` - dynamische muziekpagina met koppen en daaronder afspeelbare nummers. Elk nummer heeft een native browser-audiospeler met seekbare tijdlijn.
* `/media/muziek/bestand/{id}` - beveiligde audio-stream voor ingelogde leden, met Range-ondersteuning zodat de tijdlijn kan spoelen en vooruit/terug kan gaan.
* `/media/bromtol` - de uitgebrachte nummers van het verenigingsblad **De Bromtol**, nieuwste eerst, met titel en verticale cover (de eerste pagina van de PDF). Klik op een nummer om de PDF te openen.
* `/media/bromtol/{id}/pdf` - beveiligde weergave van de PDF van een Bromtol.
* `/media/bromtol/{id}/thumbnail` - beveiligde weergave van de gegenereerde cover-thumbnail van een Bromtol.
* `/media/bestand/{albumId}/{pad}` - beveiligde weergave van het originele mediabestand voor ingelogde leden, ook voor mediabestanden in submappen. "Open origineel" in de viewer opent dit origineel in een nieuw tabblad.
* `/media/thumbnail/{albumId}/{thumbnail}` - beveiligde weergave van een gegenereerde JPEG-thumbnail of weergaveversie.
* `/media/foto/{albumId}/{pad}` - HTMX-fragment voor de fotoviewer. Via de pijltjesknoppen of toetsenbordpijltjes ga je naar de vorige/volgende media in het album; Escape of de sluitknop sluit de viewer.

Media staan in de container altijd in `/app/media`. De applicatie gebruikt hiervoor de vaste map `./media` ten opzichte van de werkmap; in de containers (`WORKDIR /app`) is dat `/app/media` en bij lokaal draaien vanuit de projectmap is dat `media/`. De mediaopslag gebruikt vaste submappen:

* `albums/` - albummappen met foto's en video's. De albummap in de database is relatief ten opzichte van deze map.
* `bromtols/` - de PDF's van De Bromtol en hun gegenereerde thumbnails in `bromtols/thumbnails/`.
* `downloads/` - de documenten voor de ledenpagina Downloads en documenten.
* `muziek/` - de audiobestanden voor de muziekpagina.
* `uploads/` - geüploade afbeeldingen voor profielen, groepen, posts en promo's. Profielfoto's worden verwerkt tot vierkante JPEG-afbeeldingen van 512×512 en opgeslagen in `/app/media/uploads/user/`.

Bij het starten worden ontbrekende submappen automatisch aangemaakt. Bestaande albummappen die nog direct onder de mediaopslag staan, worden bij de eerste start automatisch naar `albums/` verplaatst. Bestanden uit de oude map `static/uploads/` worden gekopieerd naar `/app/media/uploads/`; de publieke URL blijft `/static/uploads/...` en de oude map blijft als fallback bestaan voor nog niet gemigreerde bestanden. Ondersteunde fotoformaten zijn `.jpg`, `.jpeg`, `.png`, `.gif`, `.webp` en `.avif`; videoformaten zijn `.mp4`, `.webm`, `.mov`, `.m4v` en `.ogv`.

In de development-compose (`dev/docker-compose.dev.yml`) wordt de projectmap `..` op `/app` gemount. Daardoor is `/app/media` direct de map `media/` in de repository op de host, zonder aparte mediamount; zo blijven mediabestanden tijdens debuggen op de host zichtbaar.

In de productie-compose (`dev/docker-compose.yml`) wordt `${MEDIA_HOST_PATH:-../media}` schrijfbaar gemount op `/app/media`. Dit gebruikt de omgevingsvariabele `MEDIA_HOST_PATH` als die is ingesteld en valt anders terug op `../media` (vanuit `dev/` gezien de map `media/` in de repository). Zet op de server `MEDIA_HOST_PATH` in de omgeving of het `.env`-bestand van Compose op het pad van de mediaopslag en zorg dat de container schrijfrechten heeft op de mount. De oude mount `../static/uploads` blijft aanwezig voor de eenmalige migratie en fallback van oude uploads. Een album verwijderen verwijdert ook de bijbehorende albummap met mediabestanden en thumbnails van de mediaopslag.

Profielfoto's worden bij het uploaden gecentreerd bijgesneden, geschaald naar 512×512 en als JPEG (kwaliteit 85) opgeslagen als `/app/media/uploads/user/<uuid>.jpg`; transparante delen worden wit. De publieke afbeelding blijft bereikbaar via `/static/uploads/user/<uuid>.jpg`. Toegestane invoerformaten zijn JPG, PNG, GIF en WebP, met een maximum van 20 MB en 50 megapixels. Bij het starten worden bestaande profielfoto's in de uploadsmap die nog niet als verwerkte JPEG zijn opgeslagen automatisch naar dit formaat omgezet en wordt het beeldpad in de database bijgewerkt. Groeps-, post- en promo-afbeeldingen worden bij het uploaden verkleind tot maximaal 1600 pixels aan de langste zijde en als JPEG (kwaliteit 85) opgeslagen; transparante delen worden wit en de oorspronkelijke hoge-resolutie-upload wordt niet bewaard.

### Bromtol

De uitgaven van De Bromtol worden als PDF opgeslagen in `/app/media/bromtols/`. De eerste pagina wordt met `pdftoppm` (uit `poppler-utils`) omgezet naar een verticale JPEG-cover in `/app/media/bromtols/thumbnails/`; zowel de Docker development- als productie-image installeren hiervoor `poppler-utils`. Op `/media/bromtol/beheer` kunnen bevoegde leden een nieuwe Bromtol uploaden (titel en PDF, maximaal 512 MB), de titel en uitbrengdatum aanpassen, de PDF vervangen of een Bromtol met PDF en thumbnail verwijderen. Bij vervangen wordt de oude PDF/thumbnail opgeruimd.

Het beheer staat achter het recht **Bromtols beheren** (`media.bromtols.manage`). Maak in `/admin/rollen` bijvoorbeeld een rol **Bromtol** met dit recht aan en koppel die rol aan de groep van de huidige Bromtol-commissie. Alleen leden met groepsstatus `lid` van die groep krijgen het recht; zo kan elk jaar een nieuwe commissiegroep worden gebruikt. Beheerders hebben altijd toegang.

### Downloads en documenten

De ledenpagina `/leden/downloads` is alleen voor ingelogde leden bereikbaar en wordt volledig vanuit de database gevuld. Documenten staan als een eenvoudige lijst direct onder een **kop**, bijvoorbeeld Statuten en reglementen of Handleidingen. Bij een document kan optioneel een naam worden opgegeven; laat je die leeg, dan wordt de bestandsnaam gebruikt. De pagina toont daarnaast het bestandstype, de grootte en de datum van de laatste wijziging. Een document wordt via `/leden/downloads/bestand/{downloadId}` als download (`Content-Disposition: attachment`) aangeboden; de downloadlink blijft gelijk wanneer het bestand later wordt vervangen.

Bestuurders en beheerders beheren de pagina via **Beheer → Downloads beheren** (`/admin/downloads`, ook bereikbaar vanaf de downloads-pagina). Dit beheer valt onder het admin-gedeelte (`admin.access`), dat standaard voor beheerders en de rol **Bestuur** geldt. In het beheer kunnen koppen en documenten worden aangemaakt, aangepast en verwijderd. De volgorde van koppen en van documenten binnen een kop bepaal je met de pijltjesknoppen op `/admin/downloads`; nieuwe koppen en documenten worden onderaan toegevoegd. Bij het bewerken van een document kun je de naam aanpassen en optioneel een nieuw bestand kiezen; laat je het bestand leeg, dan blijft het huidige bestand staan. Het nieuwe bestand neemt dezelfde downloadlink over en het oude bestand wordt na een geslaagde opslag verwijderd. Bij het verwijderen van een kop worden alle onderliggende downloads en bestanden opgeruimd.

Bestanden worden zonder overschrijven opgeslagen in `/app/media/downloads/`. Toegestaan zijn `.pdf`, `.doc`, `.docx`, `.xls`, `.xlsx`, `.ppt`, `.pptx`, `.odt`, `.ods`, `.odp`, `.rtf`, `.txt` en `.csv`, met een maximum van 512 MB per bestand. De oorspronkelijke bestandsnaam wordt in de database bewaard en bij het downloaden gebruikt.

### Muziek

De ledenpagina `/media/muziek` is alleen voor ingelogde leden bereikbaar en wordt vanuit de database gevuld. Nummers staan compact in een lijst direct onder een **muziekkop** (titel en optionele omschrijving), met per rij het volgnummer, de naam en een afspeelknop op één lijn. Elk nummer heeft een optionele naam; laat je die leeg, dan wordt de bestandsnaam gebruikt. Een kop heeft daarnaast de knop **Album afspelen** om de hele kop vanaf het eerste nummer af te spelen.

Er is één gedeelde audiospeler in plaats van een aparte player per nummer: een floating **now playing**-balk onderaan de pagina verschijnt zodra je een nummer of album start. Daarin kun je met icoonknoppen pauzeren/afspelen, naar het vorige of volgende nummer skippen, de positie op de tijdlijn bekijken en verslepen, en de speler sluiten. Speel je een nummer binnen een kop of gebruik je **Album afspelen**, dan gaat de speler automatisch door naar het volgende nummer in die kop wanneer het huidige nummer afgelopen is. Het afspelen, skippen en doorspelen gebeurt volledig in de pagina zelf zonder herladen. Elk nummer heeft daarnaast een downloadknopje dat het originele audiobestand via `/media/muziek/bestand/{id}/download` als attachment downloadt. De audiobestanden worden via `/media/muziek/bestand/{id}` geserveerd met Range-ondersteuning en `Cache-Control: private, no-cache`.

Bestuurders en beheerders beheren de muziekpagina via **Beheer → Muziek beheren** (`/admin/muziek`, ook bereikbaar vanaf de muziekpagina). Dit valt onder het admin-gedeelte (`admin.access`), dus standaard beheerders en de rol **Bestuur**. In het beheer kun je koppen en nummers aanmaken, aanpassen, verwijderen en met pijltjes herordenen. Bij het bewerken van een nummer kun je de naam wijzigen en optioneel een nieuw audiobestand kiezen; laat je het bestand leeg, dan blijft het huidige bestand staan. Het nieuwe bestand neemt dezelfde afspeellink over en het oude bestand wordt na een geslaagde opslag opgeruimd. Bij het verwijderen van een kop worden alle onderliggende nummers en audiobestanden opgeruimd.

Audiobestanden worden zonder overschrijven opgeslagen in `/app/media/muziek/`. Ondersteunde formaten zijn `.mp3`, `.m4a`, `.aac`, `.wav`, `.ogg`, `.oga`, `.opus`, `.flac` en `.webm`, met een maximum van 512 MB per bestand. De oorspronkelijke bestandsnaam wordt in de database bewaard en gebruikt als weergavenaam wanneer er geen aparte naam is ingevuld.

### Thumbnails, JSON-manifest en achtergrondverwerking

Voor de laadtijd van de site houdt de applicatie per album een gegenereerde map `thumbnails/` bij met gecomprimeerde JPEG-thumbnails, verkleinde weergaveversies en een compact JSON-bestand `thumbnails/manifest.json`. De albumlijst en albumweergave lezen het manifest en de thumbnails in plaats van bij elk verzoek de volledige mediamappen af te lopen. Thumbnailbestanden krijgen een hash van het relatieve mediabestand als naam. Zowel foto's als video's krijgen een thumbnail; voor video's wordt een frame met `ffmpeg` geëxtraheerd. Foto's krijgen daarnaast een verkleinde weergaveversie (maximaal 2560 px) zodat zeer grote camerafoto's de browser niet overbelasten tijdens het bekijken; het origineel blijft beschikbaar via "Open origineel". `ffmpeg` en `poppler-utils` (`pdftoppm` voor Bromtol-PDF's) worden in de Docker-images geïnstalleerd; draai je de binary buiten Docker, zorg dan dat `ffmpeg` en `pdftoppm` in de `PATH` staan.

De map `thumbnails/` is gereserveerd en wordt niet als album of mediabestand getoond. De indexering is incrementeel: bestaande manifestitems met geldige thumbnails en weergaveversies worden hergebruikt en niet opnieuw gerenderd. Alleen nieuwe of gewijzigde mediabestanden, ontbrekende rendities en hernoemde items worden verwerkt. Bij een nieuw album of zip-upload wordt de beginindexering op de achtergrond opgebouwd. Bij extra uploads worden alleen de nieuwe bestanden als wachtend item aan het manifest toegevoegd en op de achtergrond gerenderd. Bij hernoemen worden de bestaande thumbnail en weergaveversie naar de nieuwe hash verplaatst en wordt de bestandsnaam in het manifest bijgewerkt; alleen een ontbrekende renditie wordt nog gegenereerd. Bij verwijderen worden het manifestitem en de bijbehorende rendities direct opgeruimd. Alleen albumgegevens, publicatiestatus of de gekozen thumbnail opslaan start geen mediaverwerking. De periodieke controle (`MEDIA_SCAN_INTERVAL`, standaard `5m`) en de opstartcontrole vangen nieuwe of extern gewijzigde bestanden op en verwijderen verweesde rendities; zet `MEDIA_SCAN_INTERVAL` op `0` om periodiek herscannen uit te schakelen.

### Reacties op media

Leden kunnen in de viewer op een foto of video reageren met een van de vaste emoji's (❤️, 😂, 🔥 of 👍). Eén lid heeft per mediabestand één reactie: opnieuw op dezelfde emoji klikken haalt de reactie weg, een andere emoji kiest een nieuwe reactie. Reacties worden opgeslagen in `media_reactions`, gekoppeld aan album-ID en bestandsnaam.

In het albumoverzicht `/media/fotos` staat achter het aantal media ook het totaal aantal reacties van dat album. Op de albumpagina zelf staan mediabestanden met reacties vooraan (gesorteerd op aantal reacties, daarna in de oorspronkelijke volgorde) en tonen ze een klein hartjesteller op de tegel. Bij het hernoemen of verwijderen van een mediabestand worden bijbehorende reacties bijgewerkt of opgeruimd.

### Publicatiestatus

Albums hebben de status **concept** of **gepubliceerd**. Nieuwe en geüploade albums staan standaard op concept. Alleen gepubliceerde albums (en hun mediabestanden, thumbnails en viewer) zijn zichtbaar voor gewone leden; albumbeheerders en beheerders kunnen concepten bekijken met een duidelijke conceptmelding. In `/media/beheer` en op de album-bewerkpagina kan de status met een knop worden omgezet; in het albumformulier staat daarnaast een selectievakje **Gepubliceerd**.

Albumbeheer staat op `/media/beheer` en is gekoppeld aan het recht **Media-albums beheren** (`media.albums.manage`). Maak hiervoor bijvoorbeeld in `/admin/rollen` een rol **XpoCie** met dit recht aan en wijs die toe aan de commissie of haar leden. Beheerders hebben altijd toegang.

Albums aanmaken kan op twee manieren. Elk nieuw album krijgt automatisch één eigen map direct onder `/app/media/albums/`; er worden geen submapkeuzes of geneste albummappen meer gevraagd. De map bevat de mediabestanden en de gegenereerde `thumbnails/`-map.

* **Nieuw album** (`/media/beheer/nieuw`): vul alleen een albumnaam in (en eventueel direct publiceren). De mapnaam wordt automatisch afgeleid van de albumnaam, bijvoorbeeld `Zomerfeest 2026` wordt `zomerfeest-2026` (met een numeriek achtervoegsel bij een bestaande naam). De thumbnail wordt nog niet gekozen; die kies je later in het albumoverzicht zodra de bestanden erin staan.
* **Album uploaden als zip** (`/media/beheer/upload`): kies een zipbestand en geef één albumnaam op. De map wordt automatisch aangemaakt. Alle foto's en video's uit de zip worden direct in de albummap geplaatst; submappen in de zip worden afgevlakt en niet-mediabestanden worden overgeslagen. Dubbele bestandsnamen, onveilige paden (`..`, absolute paden), symlinks en zipbestanden zonder ondersteunde media worden geweigerd; uitpakken gebeurt eerst in een verborgen tijdelijke map en daarna atomair naar de albummap verplaatst. Ook hier wordt de thumbnail nog niet gekozen bij het aanmaken.

Nieuwe albums (zowel leeg aangemaakt als via zip) krijgen standaard de datum van vandaag als publicatiedatum. Op de bewerkpagina kan deze datum worden aangepast; het uploaden, hernoemen of verwijderen van mediabestanden verandert de gekozen datum niet meer.

Op de bewerkpagina van een bestaand album (`/media/beheer/{id}`) staan alle mediabestanden in de albummap als flex-grid met de bestandsnaam onder elke tegel. De huidige thumbnail staat vooraan en is gehighlight. Klik op een mediakaart om de vergrote viewer/preview te openen. Beweeg over een mediabestand om met icoonknoppen de thumbnail in te stellen (ster), het bestand te hernoemen (potlood; behoud dezelfde extensie) of te verwijderen (prullenbak). De lege tegel vooraan is de uploadknop: kies daar een of meer extra foto's en video's (maximaal 2 GB per upload); bestaande bestanden worden niet overschreven. Verwijderen haalt het bestand definitief van de mediaopslag; als de albumthumbnail wordt verwijderd, kiest het systeem automatisch een andere foto. Een thumbnail kiezen kan via het ster-icoon in dit overzicht; uploads kiezen niet automatisch een thumbnail. Onderaan de bewerkpagina staat ook de knop **Album verwijderen**, die het album inclusief de fysieke albummap, mediabestanden en thumbnails verwijdert.

Bij het verwijderen van een album worden de albummap, mediabestanden en thumbnails definitief verwijderd.

## Afschrijfmap

De afschrijfmap is alleen voor ingelogde leden en vervangt de oude declaratie-uitlegpagina op `/leden/afschrijfmap`. Leden kunnen ruimtes, tapinstallaties, beamers, speakers en andere objecten reserveren voor commissies, jaarclubs, gilden, huizen of eigen gebruik. Er zijn geen kosten of betalingen; die worden intern geregeld.

### Reserveren en goedkeuren

* `/leden/afschrijfmap` - dagoverzicht met per actief object een rij en de tijd horizontaal van 10:00 tot 10:00 de volgende ochtend. Een dag loopt van 10:00 tot 10:00; een reservering van 22:00 tot 02:00 hoort bij de borrelavond van de begindatum. De tijdlijn gebruikt compacte uurvakken met lichte stippellijnen voor de halve uren, zodat op desktop de hele dag zonder horizontaal scrollen past; reserveringen hebben een granulariteit van 30 minuten. De tijdheader en objectkolom blijven zichtbaar tijdens scrollen. Op mobiel kan de objectkolom met de knop in de tabelkop worden ingeklapt tot een smalle kolom met unieke afkortingen per object; tik op een afkorting om de kolom weer uit te klappen. De gekozen stand wordt in `localStorage` onthouden en is standaard uitgeklapt. Datum wisselen (datumveld, vorige/volgende dag en Vandaag) vervangt alleen het kaartgedeelte via HTMX, zonder de hele pagina te herladen. Klik op een blok voor een popup met aanvrager, groepering, titel, beschrijving, objecten, tijd en status. Klik op een leeg uurvak om direct een nieuwe reservering te openen met die datum, dat uur en dat object voorgeselecteerd; halve uren stel je in het formulier met de tijdkeuzes in.
* `/leden/afschrijfmap/object/{id}` - compacte weergave van één object met een rij per dag (14 dagen per pagina) en dezelfde horizontale tijdlijn, zodat beschikbaarheid snel te zien is. Datum wisselen vervangt ook hier alleen het kaartgedeelte via HTMX, en lege uurvakken openen een voorgevulde reservering voor die dag, tijd en dat object.
* `/leden/afschrijfmap/nieuw` - reservering aanvragen voor één of meerdere objecten met een vrije groepering, titel en optionele beschrijving. Een reservering kan dagelijks, op weekdagen (ma–vr), wekelijks, om de week of maandelijks herhalen tot een einddatum (maximaal één jaar vooruit). Onder het formulier staat een live voorbeeld van het blokkenschema voor de geselecteerde objecten op de gekozen dag, met bestaande reserveringen, blokkades en jouw afschrijving als blauw gestreept blok; dit voorbeeld werkt bij via HTMX als datum, tijden of objecten veranderen en toont de blauwe preview achter bestaande blokken. Alle reserveringen, ook van bestuurders (`admin.access`), doorlopen het goedkeuringsproces en krijgen eerst de status **aangevraagd**.
* `/leden/afschrijfmap/mijn` - eigen aanvragen en reserveringen bekijken. Zolang een aanvraag op **aangevraagd** staat, kan de aanvrager deze aanpassen of annuleren. Goedgekeurde reserveringen kunnen niet meer door het lid worden aangepast.
* **Statusflow**: `aangevraagd`, `goedgekeurd`, `afgewezen` en `geannuleerd`. Zowel aangevraagde als goedgekeurde reserveringen bezetten het tijdslot en blokkeren overlappende aanvragen en blokkades. Afgewezen en geannuleerde reserveringen geven het slot direct vrij en worden na 7 dagen automatisch opgeruimd door een achtergrondtaak.
* **E-mail**: bij het aanmaken ontvangt de aanvrager een bevestiging (bij een reeks één e-mail met het aantal momenten), bij goedkeuren of afwijzen een beslissingse-mail en bij annuleren een annuleringsbevestiging. E-mails worden op de achtergrond met een eigen timeout verstuurd, zodat goedkeuren, afwijzen of annuleren niet wacht op de mailserver.

### Beheer, objecten en blokkades

Al het beheer staat onder `/admin/afschrijfmap` en vereist het admin-gedeelte (`admin.access`), dus standaard beheerders en de rol **Bestuur**. Er is geen apart recht voor de afschrijfmap.

* `/admin/afschrijfmap` - openstaande aanvragen goedkeuren of afwijzen en aankomende goedgekeurde reserveringen bekijken of annuleren. Bij goedkeuren wordt opnieuw gecontroleerd of het tijdslot niet inmiddels bezet of geblokkeerd is.
* `/admin/afschrijfmap/objecten` - objecten aanmaken, hernoemen, activeren/deactiveren en verwijderen. Inactieve objecten zijn niet meer te reserveren en verdwijnen uit het dagoverzicht tenzij er nog een reservering of blokkade voor bestaat. Bij het verwijderen van een object worden blokkades en reserveringen die alleen dat object gebruiken opgeruimd.
* `/admin/afschrijfmap/blokkades` - objecten blokkeren voor een dag of tijdsvak, met optie **hele dag** (10:00 tot 10:00) en herhaling (dagelijks, op weekdagen, wekelijks, om de week of maandelijks tot een einddatum). Een titel is optioneel. Blokkades zijn in de afschrijfmap zichtbaar als aparte grijs gestreepte blokken met popup en blokkeren nieuwe reserveringen. Een blokkade kan niet worden aangemaakt als er al een aangevraagde of goedgekeurde reservering of blokkade overlapt. Bij een herhalende blokkade kan de hele reeks in één keer verwijderd worden.

In development seedt `SeedDev` voorbeeldobjecten (Achterzaal, Benedenzaal, Vergaderruimte, Keuken, Eetzaal, Achterzaaltap, Tapinstallatie benedenzaal, Beamer 1, Beamer 2, Busje en Speakers) als er nog geen objecten bestaan; in productie gebeurt dit niet en beheert het bestuur de objecten zelf.

## Agenda

De agenda op `/agenda` toont de activiteiten uit de tabel `calendar_items` in een maandkalender van maandag tot en met zondag. Je kunt met de pijlknoppen naar de vorige of volgende maand. Klikken op een activiteit opent de bestaande popup met details, aanwezigheid en reacties. Die tabel kan ongewijzigd gevuld blijven worden vanuit de bestaande Google Calendar-mirror. De website voegt daar eigen interactie aan toe in aparte tabellen, zodat de mirror blijft werken:

* leden geven per activiteit aan of ze komen (**Ik ga**, **Misschien** of **Ik kan niet**); de popup toont alleen de aantallen (hoeveel gaan en hoeveel misschien), niet de namen van individuele leden, en de teller staat ook op de agendakaart;
* leden kunnen bij een activiteit reacties plaatsen en hun eigen reacties (of beheerders alle reacties) verwijderen;
* een activiteit kan optioneel aan een groep, huis of commissie gekoppeld worden; deze groep wordt in de agenda en popup getoond;
* beheerders beheren activiteiten op `/admin/agenda` met hetzelfde maandoverzicht, een maand- en jaarkeuze, een activiteitenlijst voor de gekozen maand en het bewerkformulier ernaast; ze kunnen activiteiten aanmaken, aanpassen, verwijderen en aan een groep koppelen.

Aanmeldingen, reacties en herinneringen staan in `calendar_attendances`, `calendar_comments` en `calendar_reminders`; daardoor blijven ze behouden als de agenda-mirror alleen `calendar_items` bijwerkt. Automatisch terugschrijven naar Google Calendar is niet ingebouwd; daarvoor is een Google Calendar API-koppeling met inloggegevens nodig. De website is wel de plek voor aanmeldingen en herinneringen.

Achtergrondtaak: leden die **Ik ga** of **Misschien** hebben gekozen, ontvangen twee e-mails en bijbehorende in-app meldingen: de dag ervoor (zodra een activiteit binnen 24 uur begint) en nog een keer binnen 4 uur voor aanvang. Elke herinnering wordt per activiteit, lid en soort vastgelegd, zodat iemand niet dubbel gemaild wordt. De taak gebruikt dezelfde mailer als de afschrijfmap en controleert elke minuut.

### Toevoegen aan agenda

In de popup van een activiteit staat de knop **Voeg toe aan agenda**. Die downloadt een `.ics`-bestand voor die activiteit (`/agenda/{eventId}/agenda.ics`) met titel, datum en tijd, locatie, omschrijving en de gekoppelde groep. Op de agendapagina zelf staat **Download agenda (.ics)** (`/agenda/export.ics`) voor alle aankomende activiteiten in één bestand. Op mobiel kunnen Google Agenda en Apple Agenda deze `.ics`-bestanden openen en importeren.

Dit is een statische momentopname: de metadata (titel, tijd, locatie, omschrijving en groep) wordt op het moment van downloaden in het bestand gezet. Latere wijzigingen of annuleringen op de site worden niet automatisch doorgegeven aan een al geïmporteerde agenda. Elke activiteit heeft wel een vaste UID (`sjb-event-{id}@sintjansbrug.nl`), zodat opnieuw importeren dezelfde afspraak kan bijwerken. Echte live-synchronisatie zou kunnen via een abonnement op een beveiligde ICS-feed-URL per lid; dat is nog niet ingebouwd.

## Meldingen

Alle in-app meldingen komen samen op `/meldingen`. Ingelogde leden zien in de navigatie een belletje met een ongelezen-teller; de teller wordt via HTMX geladen, periodiek bijgewerkt en bij terugnavigeren in de browser altijd opnieuw opgehaald. De teller- en meldingenresponses hebben `no-store`-cacheheaders en de navigatie luistert naar `pageshow` zodat een oude teller niet uit de browsercache terugkomt.

Klikken op het belletje opent een kleine popup direct onder het belletje met de laatste vijf meldingen (ongelezen meldingen zijn daarin gemarkeerd); de rest van het scherm wordt daarbij verduisterd en klikken op de achtergrond sluit de popup. Het openen van de popup markeert alle meldingen als gelezen en werkt de teller direct bij. Onderaan de popup staat **Alle meldingen bekijken** naar `/meldingen`. Op de meldingenpagina staan meldingen nieuwste eerst, kunnen ze één voor één geopend worden (waarbij ze als gelezen worden gemarkeerd) en kan alles in één keer als gelezen worden gemarkeerd.

Meldingen worden opgeslagen in de tabel `notifications`. De eerste koppelingen zijn:

* agendameldingen: de dag- en paar-uur-herinneringen voor activiteiten waarvoor een lid “Ik ga” of “Misschien” koos;
* afschrijfmap: bevestigingen, goedkeuringen, afwijzingen en annuleringen van reserveringen;
* reacties op berichten: een lid dat reageert op een post van iemand anders, stuurt de auteur een melding.

Meldingen zijn alleen voor de betreffende gebruiker zichtbaar; openen van andermans melding geeft een 404. Een melding linkt naar de relevante pagina (bijvoorbeeld de agendapopup of het bericht) en mag alleen interne paden openen.

## Vandaag bij SJB

Het dagoverzicht **Vandaag bij SJB** staat niet op de homepagina (daar staan al de vaste widgets), maar in de zijbalk van de Webalmanak-pagina's voor leden en groepen. Het blok wordt via HTMX geladen (`/vandaag`) en ververst zichzelf elke vijf minuten. Het toont:

* de datum van vandaag;
* het eettafel-menu van vandaag (basis, vlees, vega en toe) of een nette melding als er geen menu bekend is;
* de komende activiteiten uit de agenda (maximaal vijf) met datum, tijd, locatie, gekoppelde groep en het aantal aanmeldingen. Klikken op een activiteit opent direct dezelfde agendapopup als in de agenda;
* optioneel een willekeurige actieve promotie als aanklikbaar plaatje, als er promo's lopen.

De kaart gebruikt dezelfde deelmantels als de rest van de site (menu, agenda, aanwezigheid) en is alleen zichtbaar voor ingelogde leden. In dezelfde zijbalk staat een compacte ledenzoeker die een willekeurige set leden toont, met de knop **Andere leden** om een nieuwe set op te halen.

## Sinds je laatste bezoek

De homepagina onthoudt per lid wanneer die voor het laatst de homepagina opende (`users.last_seen_at`). Bij een volgend bezoek toont de kaart **Sinds je laatste bezoek** welke nieuwe, voor leden zichtbare onderdelen er sindsdien zijn verschenen:

* nieuwe gepubliceerde berichten;
* nieuwe of bijgewerkte gepubliceerde fotoalbums;
* nieuwe uitgaven van De Bromtol;
* nieuwe muzieknummers.

De kaart toont maximaal zes items, gesorteerd van nieuw naar oud, met een directe link. Zijn er geen wijzigingen, dan wordt de kaart helemaal niet getoond. Bij het allereerste bezoek wordt alleen het tijdstip vastgelegd en verschijnt de kaart nog niet. De laatste-bezoek-tijd wordt uitsluitend bijgewerkt bij het laden van de volledige homepagina voor ingelogde leden, niet bij HTMX-fragmenten. De homepagina wordt met `Cache-Control: no-store` geserveerd en bij terugnavigeren via de browsergeschiedenis wordt de homepagina opnieuw geladen, zodat een oude kaart niet uit de cache terugkomt.

## Woonkaart

De woonkaart op `/leden/woonkaart` is alleen voor ingelogde leden en staat in het ledenmenu en het ledenportaal. De kaart gebruikt OpenStreetMap-tiles via Leaflet (lokaal gevendord uit `leaflet`) met een licht thema dat aansluit bij de huisstijl: geel, groen en rood zijn uit de kaart verwijderd, huizen zijn wit, straten lichtgrijs en water heeft een blauwgrijze tint. Met Ctrl + scrollen zoom je op de kaart; zonder Ctrl scrollt de pagina gewoon verder. De kaart toont:

* huidige leden als eenvoudige rode pin, met in de popup hun naam en een link naar hun Webalmanakpagina;
* verenigingshuizen als huisicoon;
* ambassadeurshuizen als huisicoon in een afwijkende kleur;
* Sint Jansbrug zelf op Oude Delft 50-52 met het logo-bestand `/static/img/sjb-kippebrug.svg`.

Leden met dezelfde wooncoördinaten (hetzelfde adres) krijgen samen één pin. De popup en tooltip tonen alle namen op dat adres, elk met een link naar de Webalmanak; bij meer dan één inwoner geeft een klein cijfertje op de pin het aantal aan. Ligt er op die coördinaten ook een verenigingshuis, ambassadeurshuis of Sint Jansbrug, dan blijft het huis- of SJB-icoon staan en worden de bewoners onderaan die pin opgesomd in plaats van overlappende pins.

Oud-leden (`user_type = oud_lid`) en leden met een verstreken einddatum worden niet op de kaart gezet. Klikken op een marker opent een popup met de namen en links naar de bijbehorende leden of groep. Leden of huizen zonder volledig adres met coördinaten verschijnen niet op de kaart.

### Adressen en geocoding

Leden geven hun adres in als postcode, straatnaam en huisnummer. Dezelfde drie velden staan bij het bewerken van een groep, maar alleen voor het groepstype **Huis**. De huisgegevens (adres, coördinaten en de vlag **Ambassadeurshuis**) staan in de aparte tabel `houses`, gekoppeld aan `groups.id`; niet-huisgroepen krijgen dus geen adreskolommen. De oude vrije-tekst `adres`-kolom van leden blijft bestaan als fallback voor bestaande data en wordt bij een gestructureerd adres bijgewerkt.

Bij het opslaan van een volledig adres wordt het geocodificeerd via de OpenStreetMap Nominatim Search API. De coördinaten worden in de database opgeslagen zodat de kaart niet bij elk bezoek opnieuw hoeft te geocoderen. Bij een ongewijzigd adres worden bestaande coördinaten hergebruikt; bij leegmaken van het adres worden de coördinaten gewist. Als Nominatim niet bereikbaar is, wordt het adres alsnog opgeslagen zonder coördinaten en verschijnt het lid of huis niet op de kaart.

Nominatim-instellingen komen uit omgevingsvariabelen:

* `NOMINATIM_URL` - basis-URL van Nominatim (standaard `https://nominatim.openstreetmap.org`).
* `NOMINATIM_USER_AGENT` - herkenbare User-Agent voor de Nominatim-verzoeken (standaard `SintJansbrugWoonkaart/1.0 (https://www.sintjansbrug.nl)`). Pas dit in productie aan naar een geldige contactwaarde.
* `NOMINATIM_CITY` - plaats waarmee geocodificatie wordt beperkt (standaard `Delft`).

Het logo op de Sint Jansbrug-pin is een tijdelijke placeholder in `static/img/sjb-kippebrug.svg`. Vervang dat bestand door het echte kip-op-de-brug-logo; de kaart gebruikt hetzelfde pad automatisch.

## Printportaal

In het ledenmenu en het ledenportaal staat een link **Printportaal** naar `https://print.sintjansbrug.nl`. De link opent het printportaal in een nieuw tabblad; de externe site wordt niet in een iframe geladen. De link is alleen zichtbaar voor ingelogde leden.

## Prikbord en promoties

Op de homepagina staat de widget **Promoties** met alle actieve promo's. De promo's worden bij elke weergave in willekeurige volgorde gezet, zodat telkens een andere promo als eerste verschijnt. De promo's staan in een horizontaal scrollbare carousel die automatisch doorschuift; op mobiel veeg je tussen de promo's, op desktop kun je de pijlknoppen of toetsenbordpijlen gebruiken. Automatisch scrollen pauzeert bij hover, focus of handmatige interactie en staat uit bij `prefers-reduced-motion`. Elke promo toont zijn afbeelding met daarin de titel.

Klik op een promo om de popup te openen met de beschrijving, afbeelding en een reactiesectie. Ingelogde leden kunnen reageren en hun eigen reacties verwijderen; beheerders kunnen alle reacties verwijderen. Promo's zelf beheer je via `/admin/promo`.

## Posts

Op de homepagina staan de drie nieuwste berichten onder **Recente berichten** verticaal onder elkaar. Elke kaart toont de afbeelding, datum, auteur, titel en een tekstpreview van de inhoud zonder HTML-opmaak.

De pagina `/posts` toont alle berichten als kaarten met een zoekbalk. Zoeken gebeurt via HTMX in de titel en inhoud van berichten; de gevonden resultaten, teller en paginering (5 berichten per pagina) worden verversingvrij bijgewerkt en de zoekterm blijft bij het wisselen van pagina behouden.

De zichtbaarheid blijft gelijk aan de rest van de site: bezoekers zien alleen gepubliceerde externe berichten, ingelogde leden zien alle gepubliceerde berichten en beheerders zien ook concepten en interne berichten.

## Veiligheid

Met gorm en templ zijn we volledig beschermd tegen sql injection en xss attacks.
Op alle niet-publieke routes staan middleware voor admin of leden privileges.
