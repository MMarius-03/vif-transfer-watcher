# Changelog

## 1.8.2 - 2026-10-23

- Reports transfer row-count differences up to 9 and continues; stops when the
  difference is greater than 9.
- Accepts 9-digit LOT values found in transfer rows.
- Carries forward the independent Trasabilitate + pret date selection from
  1.6.5; this release does not include BCM functionality.

## 1.6.6 - 2026-10-23

- Accepts transfer row-count differences up to 9 with a warning and continues
  processing; stops when the difference is greater than 9.
- Accepts 9-digit LOT values found in transfer rows.

## 1.6.5 - 2026-09-22

- Decupleaza raportul `Trasabilitate + pret` de fisierele de transfer.
- Comanda `process-prices` accepta `--trasabilitate` si `--pret`, plus optional `--transfer` ca indiciu de zi.
- Fluxul de transfer continua sa foloseasca fisierele `MVTRMUL1` separat.
- Raportul independent `Trasabilitate + pret` foloseste cea mai recenta zi de
  sacrificare din `RAPTRAS2`, chiar daca transferul are o data de miscare mai
  tarzie.
- Rapoartele de transfer asociaza fiecare LOT strict LOT-la-LOT si nu mai sunt
  blocate de diferenta dintre data transferului si data sacrificarii.

## 1.6.4 - 2026-08-11

- Selecteaza continutul raportului Trasabilitate + pret dupa LOT-urile din
  transferurile active, nu dupa egalitatea dintre data transferului si data
  abatorizarii.
- Pastreaza data si numele ambelor rapoarte din `MVTRMUL1`, in timp ce LOT-urile
  pot avea in `RAPTRAS2` date reale de abatorizare anterioare.
- Exclude din raportul Trasabilitate + pret LOT-urile generale care nu apar in
  transferul curent si continua sa asocieze pretul strict LOT-la-LOT.
- Normalizeaza variantele VITA3 cu separator zecimal deplasat, inclusiv
  `325,0000 -> 32,50` si `2.798,0000 -> 27,98`, evitand preturi medii false.

## 1.6.3 - 2026-08-10

- Stabileste data ambelor rapoarte finale exclusiv din data finala citita din
  continutul raportului `MVTRMUL1`.
- Asteapta cel putin un transfer inainte de generarea raportului
  Trasabilitate + pret; raportul de pret nu mai poate alege automat ultima zi
  dintr-un catalog general `VITA3`.
- Opreste intregul set fara iesiri partiale daca transferurile active indica
  date diferite sau daca un transfer nu poate fi citit complet.
- Include data transferului in amprenta starii si a raportului de pret, astfel
  incat aceleasi rapoarte generale sa poata fi reutilizate corect in zile
  diferite.
- Comanda `process-prices` cere si `--transfer`, folosit numai pentru stabilirea
  datei raportului Trasabilitate + pret.

## 1.6.2 - 2026-08-05

- Defineste `Vaci / 4` strict ca `numar total de linii / 4`, deoarece fiecare
  linie de transfer reprezinta o vaca. Calculul nu foloseste Kg total si nici
  totalul din coloana Buc.
- Pastreaza greutatea medie ca formula separata, bazata pe Kg total si
  `Buc total / 4`.

## 1.6.1 - 2026-08-05

- Schimba formula din raportul Transfer + trasabilitate + pret astfel incat
  `Bucati / 4` sa fie calculat din numarul total de bucati, nu din Kg total.
- Pastreaza greutatea medie ca `Kg total / (Bucati / 4)` si actualizeaza toate
  etichetele, explicatiile si testele PDF pentru formula noua.

## 1.6.0 - 2026-08-04

- Adauga suport nativ pentru `VITA3 - Pret carcasa Vita3`, inclusiv intervalul
  raportului, data efectiva a fiecarei linii si excluderea LOT-urilor legacy de
  6 cifre din match-ul VIF.
- Accepta mai multe PDF-uri de pret si le combina intr-un catalog exact pe LOT;
  orice cost conflictual pentru acelasi LOT opreste procesarea.
- Filtreaza raportul Trasabilitate + pret strict la data efectiva a raportului
  de pret. Testele vechi care permiteau asocierea intre zile diferite au fost
  inlocuite cu teste pentru regula corecta.
- Pastreaza toate LOT-urile de transfer si foloseste intregul catalog de pret,
  fara filtrare dupa zi, conform regulii LOT-la-LOT.
- Face arhivarea tranzactionala si reluabila: toate copiile sunt verificate
  SHA-256 inainte de eliminarea surselor.
- Nu mai sterge arhivele rularilor precedente si roteste logurile dupa 90 zile.
- Evita reparsarea repetata a unui set incomplet care nu s-a modificat.
- Verifica prin teste reale rezultatele din 31/07 si transferurile din 03/08.
- Corecteaza formula documentata si afisata pentru `Cantitate / 4` la
  `Kg total / 4` si publica denumirile finale lizibile.

## 1.5.0 - 2026-08-04

- Unifica operarea in trei foldere de intrare: `MVTRMUL1`, `RAPTRAS2` si
  `STVACTAA`, plus un singur folder `rapoarte finale`.
- Refoloseste acelasi raport de trasabilitate si acelasi raport de pret pentru
  ambele tipuri de iesire.
- Genereaza Trasabilitate + pret imediat ce exista perechea comuna, dar pastreaza
  sursele pana la finalizarea transferurilor `TR1_2` si `TR1_3`.
- Inlocuieste raportul simplu de transfer cu Transfer + trasabilitate + pret,
  pastrand separat iesirile SC2 si SC3.
- Pastreaza toate LOT-urile de transfer; lipsurile sunt marcate `LIPSA TRASA`
  si/sau `FARA PRET`. Pretul zero ramane valid.
- Transforma raportul Trasabilitate + pret intr-un singur tabel continuu, fara
  segmentare pe zile, cu data preluata numai din `STVACTAA`.
- Adauga greutatea medie si pretul mediu ponderat in ambele rapoarte.
- Adauga sumar initial, delimitari si totaluri zilnice, plus rezumat general in
  raportul de transfer. Elimina subtotalurile LOT SAMCOM.
- Publica PDF-urile atomic si arhiveaza toate sursele numai dupa rularea completa.

## 1.4.6 - 2026-08-03

- Corecteaza parsarea `STVACTAA` pentru rapoartele unde primul rand de pe
  fiecare pagina este grupat impreuna cu articolul si denumirea.
- Raportul de pret `pret 28_07.pdf` este extras complet: 301 linii din 301.

## 1.4.5 - 2026-07-31

- Corecteaza parsarea raportului `STVACTAA` cand PDF-ul are pagina mai ingusta
  si coloanele sunt mutate la stanga.
- Permite folosirea unei trasabilitati mai largi pentru raportul de preturi;
  PDF-ul final ramane filtrat strict la LOT-urile existente in `STVACTAA`.

## 1.4.4 - 2026-07-29

- Raportul de preturi include numai LOT-urile comune intre trasabilitate si
  `STVACTAA`.
- LOT-urile din trasabilitate fara linie in raportul de pret sunt omise din PDF
  si din totaluri.

## 1.4.3 - 2026-07-29

- Raportul de preturi include din nou toate zilele din trasabilitatea acceptata.
- `Data stocului` din `STVACTAA` este folosita pentru data/numele raportului
  final, nu ca filtru de linii.
- Preturile se adauga strict prin match `LOT` din trasabilitate cu `LOT` din
  raportul de pret.

## 1.4.2 - 2026-07-29

- Filtreaza raportul final de preturi dupa `Data stocului` din `STVACTAA`.
- Un PDF de trasabilitate cu mai multe zile este acceptat, dar in output intra
  numai LOT-urile din ziua raportului de pret.

## 1.4.1 - 2026-07-29

- Ridica limita raportului de trasabilitate cu preturi la maximum 5 zile.
- Pastreaza regula initiala de siguranta din 1.4.1: `Data stocului` din
  `STVACTAA` trebuia sa fie ultima zi din trasabilitate.

## 1.4.0 - 2026-07-29

- Adauga fluxul `RAPTRAS2` + `STVACTAA` pentru raportul de trasabilitate cu
  preturi.
- Identifica raportul de pret dupa codul `STVACTAA` din PDF.
- Parseaza raportul de stoc cu pret, inclusiv cele 301 linii din fisierul real
  `pret 28_07.pdf`.
- Normalizeaza costurile anormal de mari prin impartire la 100 si refuza
  valorile invalide dupa normalizare.
- Accepta initial una sau doua zile de abatorizare si cere ca `Data stocului` sa
  fie ultima zi din trasabilitate.
- Genereaza PDF A4 landscape cu cele 11 coloane stabilite, totaluri pe zi si
  `REZUMAT GENERAL` pentru raportul de doua zile.
- Adauga foldere dedicate pentru fluxul de preturi si comanda CLI
  `process-prices`.

## 1.3.0 - 2026-07-27

- Extrage din trasabilitate `Varsta`, `Rasa`, `Nr Matricol`, `Clasificare` si `Sex`.
- Reconstruieste corect valorile din celule impartite pe mai multe randuri.
- Valideaza campurile extinse si detecteaza extragerile partiale.
- Include datele noi in corelarea dupa LOT si in verificarea duplicatelor.
- Genereaza rapoartele `SC1->SC2` si `SC1->SC3` separat, in format A4 landscape.
- Afiseaza LOT-urile lipsa cu `-` si pastreaza avertizarea in raport si log.
- Adauga teste pentru parser, corelare si PDF-ul extins.

## 1.2.0 - 2026-07-22

- Pastreaza trasabilitatea comuna intre rularile `SC1->SC2` si `SC1->SC3`.
- Arhiveaza trasabilitatea numai dupa finalizarea ambelor transferuri cerute.
- Persista progresul si recupereaza mutarea dupa o inchidere neasteptata.
- Curata backup-ul precedent o singura data pentru fiecare trasabilitate noua.

## 1.1.0 - 2026-07-20

- Pastreaza numai sursele ultimei rulari reusite.
- Curata backup-ul precedent numai dupa validarea noilor rapoarte.
- Adauga testul de succesiune ziua 3 / ziua 4.
- Recupereaza transferul ramas singur dupa o mutare intrerupta.
- Adauga distributie Windows reproductibila.

## 1.0.0 - 2026-07-20

- Parsare transfer si trasabilitate VIF.
- Corelare LOT cu numar de abatorizare.
- Generare PDF atomica si validata.
- Serviciu Windows, protectie anti-duplicat si recuperare dupa intrerupere.
## 1.6.5 - selectia zilei pentru Trasabilitate+Pret

- Raportul `Trasabilitate+Pret` foloseste o singura zi: cea mai recenta zi reala
  din raportul de trasabilitate.
- Data transferului este folosita ca indiciu numai daca exista in trasabilitate;
  altfel se revine la ultima zi de sacrificare si se scrie avertizare.
- Fluxul de transferuri asociaza fiecare LOT strict LOT-la-LOT.
- Comanda `process-prices` accepta optional `--transfer`.
