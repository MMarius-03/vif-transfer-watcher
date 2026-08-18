# VIF Watcher - robustete si operare

## Rulare recomandata

Pentru productie, programul se instaleaza ca Windows Service din PowerShell
deschis ca Administrator:

```powershell
.\vif_watcher.exe install
.\vif_watcher.exe start
```

Pentru diagnostic interactiv:

```powershell
.\vif_watcher.exe once -no-move -ignore-stability
.\vif_watcher.exe run
```

## Garantii

- O singura instanta poate procesa acelasi set de foldere.
- In modul serviciu, un PDF trebuie sa ramana nemodificat cel putin
  `file_stable_sec` si sa contina `%PDF-` plus `%%EOF`.
- Fisierul este verificat din nou dupa parsare; o modificare in timpul citirii
  anuleaza ciclul.
- Codul raportului trebuie sa corespunda folderului: `MVTRMUL1`, `RAPTRAS2` sau
  `STVACTAA` sau `VITA3`.
- Numarul de linii extras este comparat cu numarul declarat de VIF, cand acesta
  exista.
- Fiecare PDF final este scris temporar, redeschis, validat si apoi publicat
  atomic.
- Match-ul de pret este exact pe LOT. Pretul zero este valid; lipsa LOT-ului din
  catalogul STVACTAA/VITA3 este marcata separat.
- Amprentele SHA-256 si bonurile din `processed\.vif-state` previn generarea
  duplicata dupa repornire.
- `RAPTRAS2` si toate rapoartele de pret raman in intrare dupa raportul
  Trasabilitate + pret.
- Nicio sursa nu este mutata pana cand sunt gata raportul de pret si toate
  transferurile din `required_transfer_types`.
- Inainte de eliminarea unei surse, copia din `processed` este verificata prin
  SHA-256. O arhivare intrerupta este reluata la pornirea urmatoare.
- Arhivele rularilor precedente nu sunt sterse automat.
- Logurile proprii mai vechi de 90 de zile sunt rotite automat.

## Scenarii

| Scenariu | Comportament |
|---|---|
| PDF in curs de copiere | Asteapta pana cand dimensiunea si data nu se mai schimba |
| PDF gol, trunchiat sau fara `%%EOF` | Ramane in folder; motivul apare in log |
| PDF prea mare | Refuzat conform `max_pdf_size_mb`; ramane in folder |
| PDF parolat, scanat sau corupt | Refuzat; ramane in folder |
| Fisier in folderul gresit | Refuzat dupa codul raportului; ramane pe loc |
| Lipseste `RAPTRAS2` sau orice raport de pret | Programul asteapta, fara sa mute fisiere |
| Exista mai multe `RAPTRAS2` | Set ambiguu; nu proceseaza nimic |
| Exista mai multe rapoarte de pret | Sunt combinate; orice pret conflictual pe acelasi LOT refuza setul |
| Exista numai trasabilitate + pret | Genereaza raportul continuu; sursele raman |
| Soseste numai primul tip de transfer | Genereaza raportul lui; toate sursele raman |
| Sosesc toate tipurile configurate | Genereaza rapoartele si arhiveaza intregul set |
| LOT de transfer fara trasabilitate | Randul ramane si este marcat `LIPSA TRASA` |
| LOT de transfer fara pret | Randul ramane si este marcat `FARA PRET` |
| LOT din trasabilitate fara pret | Nu intra in raportul continuu de pret |
| Niciun LOT comun intre trasabilitate si pret | Raportul de pret este refuzat |
| Doua preturi diferite pentru acelasi LOT | Setul este refuzat ca ambiguu |
| VITA3 contine LOT-uri vechi de 6 cifre | Sunt validate la extractie, dar nu intra in match-ul VIF de 8 cifre |
| Intervalul VITA3 se termina dupa ultima linie cu pret | Data raportului este ultima `Data de introd` efectiva |
| Acelasi PDF este copiat din nou | Raportul valid existent este reutilizat |
| Cadere in timpul scrierii PDF | Fisierul temporar nu este publicat |
| Cadere dupa un raport partial al setului | Starea persistenta continua de la etapa valida |
| Cadere in timpul arhivarii | Copiile verificate sunt pastrate si eliminarea surselor este reluata |
| Lipsa spatiu sau output fara permisiuni | Generarea esueaza; intrarile raman |
| Coliziune de nume in output sau `processed` | Este ales un nume unic |
| Camp gresit in `config.json` | Pornirea esueaza explicit |
| Doua foldere configurate identic | Configuratia este refuzata |
| UTF-8 BOM in `config.json` | Configuratia este acceptata |

## Recuperare

1. Verifica ultimul fisier din `logs`.
2. Corecteaza sau reexporta PDF-ul indicat de eroare. Fisierul original se afla
   inca in folderul sau de intrare.
3. Pastreaza exact un `RAPTRAS2`. In folderul de pret pot exista toate partile
   STVACTAA/VITA3 necesare catalogului.
4. Pentru probleme de disc sau permisiuni, remediaza infrastructura; fisierele
   vor fi reincercate automat.
5. Nu sterge `processed\.vif-state` decat daca doresti intentionat
   reprocesarea unui set deja finalizat.

PDF-urile fara strat de text nu sunt convertite prin OCR.
