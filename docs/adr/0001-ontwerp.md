# Ontwerpbesluiten voor de lokale ontwikkelversie

Vastgelegd op 12 december 2026. De releasegrens is een herhaalbaar lokaal lab. Een geslaagde deelproef opent geen productiepoort.

## 01 · Verpakking

De beheerlaag krijgt één OCI-recept met een eigen supervisor, drie procesidentiteiten, PostgreSQL, Forgejo en een ingebouwde webinterface. Alleen de TLS-poort wordt gepubliceerd. De installatie krijgt een eigen gegevensvolume. Multica blijft een apart, vervangbaar upstream-systeem via de officiële CLI. De extra licentievoorwaarden, eigen database en aanvullende diensten maken het onverstandig de server ongemerkt mee te distribueren. De gewone wizard blijft een afzonderlijke acceptatieproef.

## 02 · Isolatie

Workers halen taken uitgaand op. Elke identiteit heeft één rol. Gebruikersinvoer kan alleen gegevens voor een vast recept zijn. Geen uitvoer van geïmporteerde scripts via de beheerlaag. Handmatig gekoppelde VM's zijn de standaard zolang de host niet aantoonbaar beperkte bevoegdheden biedt. Aparte lokale proefprocessen geven geen bewijs van VM- of netwerkisolatie. Onbeheerd gebruik blijft uit.

## 03 · Bewaren en herstellen

Go beheert een PostgreSQL-transactie met de planningsstatus, gebeurtenissen en uitgaande acties. Eén vergrendelde toestand per persoonlijke installatie voorkomt gelijktijdige toewijzingen. Bij groei moet de planner worden opgesplitst per project met een afzonderlijk reserveringsregister. Forgejo heeft een eigen database en gebruiker. Git bewaart broncode. Een digest koppelt bewijs en uitvoer aan een specifieke bronversie.

## 04 · Aanmelding

Native programma's behouden hun eigen aanmeldproces. De beheerlaag krijgt geen toegang tot hun gegevens. Een versiemeting bewijst geen aanmelding, ondersteunde uitvoermodus of recht op verbruik. Een niet-getoetste integratie blijft geblokkeerd.

## 05 · Verbruik

De toegestane extra kosten zijn nul. Onbekend tegoed wordt als onbekend weergegeven. Na een limiet blijft de taak bewaard. Er is geen wissel naar een andere rekening of betaalde dienst. De lokale recepten zijn deterministische testprogramma's.

## 06 · Uitgifte

Een kandidaat blijft gebonden aan de exacte commit, getoetste bestanden, beoordeling en het recept. Alleen een afzonderlijke identiteit mag de beoordeling leveren. Een lokale proefuitgave is geen productie-uitgave. Ontbrekend platformbewijs en open veiligheidscontroles blijven zichtbaar. Productieacties en self-update zijn in deze versie uitgeschakeld.
