# Besluiten 07 tot en met 10

De beperkingen hieronder gelden voor de experimentele lokale uitgave. De tests in [de bronboom](../../tests) gebruiken geen persoonlijke repositories of gebruikersaccounts.

## 07 · Afzonderlijke Git-indexen en gecontroleerd samenvoegen

De vaste recepten hebben geen algemene werkkopie nodig. De bronopslag schrijft Git-objecten met een tijdelijke eigen index en vergelijkt de verwachte vorige referentie. Dat begrenst het aantal paden dat een taak kan aanraken. De editor gebruikt bij een conflict een driewegvergelijking via [git merge-file](https://git-scm.com/docs/git-merge-file). Een onopgelost voorstel blijft buiten de geschiedenis.

Dit levert geen algemene IDE-werkboom voor willekeurige scripts op. Er is geen automatische PR- of samenvoegwachtrij. De Git-geschiedenis blijft lokaal controleerbaar in de geleverde bundel.

## 08 · Afgeschermde eenmalige registratie

Een native Forgejo Runner die onbekende werkstromen accepteert, zou meer mogen dan het eigen werkrecept. Daarom krijgt alleen de aparte proefworker het vastgelegde runnerprogramma. De dienst bindt de tijdelijke registratie aan één privérepository, label, commit en tijdsvenster. Hij leest de uitslag terug en verwijdert de registratie. Bij een afwijking is een nieuwe proef nodig. De normale download bevat geen ingebouwde runner voor algemene werkstromen.

De Linux-VM-proef gebruikt [QEMU](https://www.qemu.org/docs/master/system/invocation.html) en een [virtueel apparaat](https://docs.kernel.org/driver-api/virtio/virtio.html). Het harnas biedt slechts één verbinding naar de eigen testinstantie aan. De gast kan de bestemming niet wijzigen en heeft geen eigen netwerkkaart. Dit is een lokale controle van het workerprogramma. Een externe installatie vraagt een afzonderlijke netwerkbeoordeling.

## 09 · Eén koude herstelkopie

Een kopie van een draaiende database naast een veranderende Git-opslag zou een moeilijk te bewijzen herstelpunt opleveren. De kluis eist stilstand en verpakt het afgebakende volume. Een onafhankelijke sleutel beschermt de archiefstroom. Herstel moet in een lege bestemming gebeuren. De dienst zet de planning daarna op stop en verifieert de gegevens vóór het openen van de interface. De beheerlaag krijgt geen toegang tot de containerbeheerder.

De huidige bovengrens is 16 GiB. De leverancier van de infrastructuur moet bij uitbreiding een nieuwe herstelproef uitvoeren. Een databasewijziging wordt niet ongedaan gemaakt door alleen het oudere programma te starten.

## 10 · Leesadapter voor een bronversie

Bij een bestaande repository kiest de beheerder een vaste toegestane combinatie van dienst, eigenaar en repository. Bij het ophalen worden de revisie en de objecten gecontroleerd. De webgebruiker kan geen eigen netwerkbestemming opgeven. Een afwijkende revisie vraagt een nieuwe voorvertoning. De kopie krijgt een eigen historie en een eigen geïntegreerde Git-spiegel.

Volledige historie, submodules, LFS, schrijfbevoegdheid op de bron en een echte externe aanmelding horen buiten deze proef. De werkelijke Forgejo-interface is lokaal beproefd. Voor het externe REST-profiel zijn de [boombeschrijving](https://docs.github.com/en/rest/git/trees) en lokale contractproeven gebruikt.
